package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/bedrock"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// Claude on Amazon Bedrock without stored keys: the Cloud Run service
// account's Google ID token (metadata server) is exchanged with STS
// (AssumeRoleWithWebIdentity) for a 1-hour session of an invoke-only role.

const (
	gcpIdentityURL        = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity"
	defaultBedrockAud     = "kiupop-bedrock"
	defaultBedrockRegion  = "us-east-1"
	defaultBedrockProfile = "us.anthropic."
)

// BedrockConfig selects Claude on Amazon Bedrock.
type BedrockConfig struct {
	Region string
	// RoleARN is assumed with the Google identity token. Empty means the
	// default AWS credential chain (local development with an SSO profile).
	RoleARN  string
	Audience string
	// ModelPrefix turns a bare model ID (claude-haiku-5-5) into a Bedrock
	// inference profile (us.anthropic.claude-haiku-5-5). Pricing, budgets and
	// routing keep using the bare ID.
	ModelPrefix string

	// tests only
	stsEndpoint, metadataURL string
	httpClient               *http.Client
}

func (b *BedrockConfig) defaults() {
	if strings.TrimSpace(b.Region) == "" {
		b.Region = defaultBedrockRegion
	}
	if strings.TrimSpace(b.Audience) == "" {
		b.Audience = defaultBedrockAud
	}
	if b.ModelPrefix == "" {
		b.ModelPrefix = defaultBedrockProfile
	}
	if b.metadataURL == "" {
		b.metadataURL = gcpIdentityURL
	}
	if b.httpClient == nil {
		b.httpClient = &http.Client{Timeout: 10 * time.Second}
	}
}

// bedrockOptions returns the SDK options for Bedrock, or an error when no
// credentials can be configured (the caller degrades to the local brain).
func bedrockOptions(ctx context.Context, b BedrockConfig) ([]option.RequestOption, error) {
	b.defaults()
	var cfg aws.Config
	if role := strings.TrimSpace(b.RoleARN); role != "" {
		// The STS call is unsigned; anonymous credentials keep the SDK from
		// ever looking for keys in the environment or on disk.
		stsClient := sts.New(sts.Options{
			Region:      b.Region,
			Credentials: aws.AnonymousCredentials{},
			HTTPClient:  b.httpClient,
			BaseEndpoint: func() *string {
				if b.stsEndpoint == "" {
					return nil
				}
				return aws.String(b.stsEndpoint)
			}(),
		})
		provider := stscreds.NewWebIdentityRoleProvider(stsClient, role,
			gcpIdentityToken{audience: b.Audience, endpoint: b.metadataURL, client: b.httpClient},
			func(o *stscreds.WebIdentityRoleOptions) {
				o.RoleSessionName = "kiupop-api"
				o.Duration = time.Hour
			})
		cfg = aws.Config{Region: b.Region, Credentials: aws.NewCredentialsCache(provider, func(o *aws.CredentialsCacheOptions) {
			o.ExpiryWindow = 5 * time.Minute
		})}
	} else {
		loaded, err := config.LoadDefaultConfig(ctx, config.WithRegion(b.Region))
		if err != nil {
			return nil, fmt.Errorf("bedrock: aws config: %w", err)
		}
		if loaded.Credentials == nil {
			return nil, fmt.Errorf("bedrock: no AWS credentials")
		}
		cfg = loaded
	}
	return []option.RequestOption{bedrock.WithConfig(cfg)}, nil
}

// gcpIdentityToken implements stscreds.IdentityTokenRetriever with the Cloud
// Run metadata server. Errors never carry the token or the server's answer.
type gcpIdentityToken struct {
	audience string
	endpoint string
	client   *http.Client
}

type identityTokenError struct{ reason string }

func (e *identityTokenError) Error() string { return "identity token: " + e.reason }

func (g gcpIdentityToken) GetIdentityToken() ([]byte, error) {
	u := g.endpoint + "?audience=" + url.QueryEscape(g.audience) + "&format=full"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, &identityTokenError{reason: "request"}
	}
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, &identityTokenError{reason: "metadata server unreachable"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &identityTokenError{reason: fmt.Sprintf("metadata status %d", resp.StatusCode)}
	}
	token, err := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	if err != nil || len(bytes.TrimSpace(token)) == 0 {
		return nil, &identityTokenError{reason: "empty token"}
	}
	return bytes.TrimSpace(token), nil
}
