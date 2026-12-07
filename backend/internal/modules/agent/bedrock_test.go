package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const fakeSTSResponse = `<AssumeRoleWithWebIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/">
<AssumeRoleWithWebIdentityResult>
<Credentials><AccessKeyId>ASIATESTNOTREAL</AccessKeyId><SecretAccessKey>test-secret-not-real</SecretAccessKey>
<SessionToken>test-session-not-real</SessionToken><Expiration>2099-01-01T00:00:00Z</Expiration></Credentials>
<SubjectFromWebIdentityToken>100000000000000000001</SubjectFromWebIdentityToken>
</AssumeRoleWithWebIdentityResult></AssumeRoleWithWebIdentityResponse>`

type fakeAWS struct {
	mu                 sync.Mutex
	metaAudience       string
	metaFormat, flavor string
	stsAction, stsRole string
	stsToken           string
	paths              []string
	auth               []string
	bodies             []map[string]any
}

func newFakeAWS(t *testing.T, reply string) (*fakeAWS, BedrockConfig, string) {
	t.Helper()
	f := &fakeAWS{}
	meta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.metaAudience, f.metaFormat, f.flavor = r.URL.Query().Get("audience"), r.URL.Query().Get("format"), r.Header.Get("Metadata-Flavor")
		f.mu.Unlock()
		_, _ = w.Write([]byte("google.id.token\n"))
	}))
	stsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.stsAction, f.stsRole, f.stsToken = r.Form.Get("Action"), r.Form.Get("RoleArn"), r.Form.Get("WebIdentityToken")
		f.mu.Unlock()
		w.Header().Set("Content-Type", "text/xml")
		_, _ = w.Write([]byte(fakeSTSResponse))
	}))
	bedrockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.paths = append(f.paths, r.URL.Path)
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.bodies = append(f.bodies, body)
		f.mu.Unlock()
		text, _ := json.Marshal(reply)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"` + strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/model/"), "/invoke") + `",
			"content":[{"type":"text","text":` + string(text) + `}],"stop_reason":"end_turn",
			"usage":{"input_tokens":900,"output_tokens":180,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}}`))
	}))
	t.Cleanup(func() { meta.Close(); stsSrv.Close(); bedrockSrv.Close() })
	return f, BedrockConfig{Region: "us-east-1", RoleARN: "arn:aws:iam::000000000000:role/kiupop-bedrock-invoker",
		stsEndpoint: stsSrv.URL, metadataURL: meta.URL}, bedrockSrv.URL
}

// Bedrock: Google ID token → STS web identity → SigV4-signed invoke of the
// inference profile, without server-side fallbacks (Sonnet 5.5 supports them on the 1P API); cost uses the bare ID.
func TestClaudeOnBedrockWithWebIdentity(t *testing.T) {
	f, bc, url := newFakeAWS(t, goodExtraction)
	c := NewClaude(ClaudeConfig{Bedrock: &bc, BaseURL: url, Router: DefaultRouter(), Timeout: 3 * time.Second},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if !c.noFallback || c.modelPrefix != "us.anthropic." {
		t.Fatalf("bedrock setup: noFallback=%t prefix=%q", c.noFallback, c.modelPrefix)
	}
	in := TurnInput{SessionID: "s", Blueprint: NewBlueprint(), Text: "Soy Ana, vendo ramos a 15000.", First: true, Missing: missingFields(NewBlueprint())}
	ex, usages, err := c.Understand(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if ex.BusinessName != "Florería Bella" {
		t.Fatalf("extraction: %+v", ex)
	}
	if f.metaAudience != "kiupop-bedrock" || f.metaFormat != "full" || f.flavor != "Google" {
		t.Errorf("metadata request: aud=%q format=%q flavor=%q", f.metaAudience, f.metaFormat, f.flavor)
	}
	if f.stsAction != "AssumeRoleWithWebIdentity" || f.stsToken != "google.id.token" || !strings.HasSuffix(f.stsRole, "role/kiupop-bedrock-invoker") {
		t.Errorf("sts: action=%q role=%q", f.stsAction, f.stsRole)
	}
	if len(f.paths) != 1 || f.paths[0] != "/model/us.anthropic.claude-sonnet-5-5/invoke" {
		t.Fatalf("bedrock path: %v", f.paths)
	}
	if !strings.HasPrefix(f.auth[0], "AWS4-HMAC-SHA256 Credential=ASIATESTNOTREAL/") {
		t.Errorf("request is not SigV4-signed with the STS session: %q", f.auth[0])
	}
	if _, ok := f.bodies[0]["fallbacks"]; ok {
		t.Error("fallbacks must not be sent to bedrock")
	}
	if _, ok := f.bodies[0]["output_config"]; !ok {
		t.Error("structured output must be sent")
	}
	if len(usages) == 0 || usages[0].Model != "claude-sonnet-5-5" || usages[0].CostMicros == 0 {
		t.Fatalf("usage must keep the bare model for pricing: %+v", usages)
	}
}

// Metadata server unreachable (not on Cloud Run): the call fails and the agent
// falls back to the local brain; no panic, no secret in the error.
func TestClaudeOnBedrockWithoutIdentity(t *testing.T) {
	_, bc, url := newFakeAWS(t, goodExtraction)
	bc.metadataURL = "http://127.0.0.1:1/unreachable"
	c := NewClaude(ClaudeConfig{Bedrock: &bc, BaseURL: url, Router: DefaultRouter(), Timeout: 3 * time.Second},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	in := TurnInput{SessionID: "s", Blueprint: NewBlueprint(), Text: "Soy Ana", First: true}
	_, _, err := c.Understand(context.Background(), in)
	if !errors.Is(err, ErrBrainUnavailable) {
		t.Fatalf("want ErrBrainUnavailable, got %v", err)
	}
	if strings.Contains(err.Error(), "google.id.token") {
		t.Fatal("error leaks the identity token")
	}
}

func TestBareModel(t *testing.T) {
	for in, want := range map[string]string{"us.anthropic.claude-haiku-5-5": "claude-haiku-5-5",
		"global.anthropic.claude-opus-5-5": "claude-opus-5-5", "anthropic.claude-sonnet-5-5": "claude-sonnet-5-5",
		"claude-opus-5-5": "claude-opus-5-5"} {
		if got := bareModel(in); got != want {
			t.Errorf("bareModel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBedrockDefaults(t *testing.T) {
	b := BedrockConfig{}
	b.defaults()
	if b.Region != "us-east-1" || b.Audience != "kiupop-bedrock" || b.ModelPrefix != "us.anthropic." || b.metadataURL != gcpIdentityURL {
		t.Fatalf("defaults: %+v", b)
	}
}
