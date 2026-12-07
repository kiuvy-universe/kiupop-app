package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/kiuvy-universe/kiupop-app/backend/internal/platform/gcp"
)

// PurposeImage is a generated catalog photo.
const PurposeImage = "product_image"

// MaxGeneratedImages bounds generated photos per session (cost: ~US$0.03 each).
const MaxGeneratedImages = 6

// imageCostFloorMicros is charged per drawn photo when the provider reports
// fewer tokens than a 1024 px image really costs.
const imageCostFloorMicros = 34_000

// imageHTTPTimeout stays under the image job timeout so the job can still record the failure.
const imageHTTPTimeout = 45 * time.Second

// ErrNoImages means image generation is off (flag off or no credentials).
var ErrNoImages = errors.New("image generation disabled")

// ImageGenerator draws an illustrative catalog photo from a prompt KiuPop
// builds itself (the merchant's words only describe the product).
type ImageGenerator interface {
	Generate(ctx context.Context, prompt string) ([]byte, Usage, error)
}

// NoImages is the generator when the feature is off.
type NoImages struct{}

// Generate always returns ErrNoImages.
func (NoImages) Generate(context.Context, string) ([]byte, Usage, error) {
	return nil, Usage{}, ErrNoImages
}

// imageRequestRe grounds generate_images: the merchant must have asked for pictures.
var imageRequestRe = regexp.MustCompile(`(?i)(imagen|imágen|fotos?\b|fotograf|ilustraci|dibuj)`)

// noImagesRe: the merchant does not want generated photos ("no inventes
// fotos", "yo te paso mis fotos"). It wins over any image request in the same
// message and stops the automatic ones.
var noImagesRe = regexp.MustCompile(`(?i)(\bno\s+((quiero|necesito|ocupo)\s+)?(que\s+)?((me|le|les)\s+)?(invent|gener|dibuj|hag|pong|crees\b|creés\b|crees\b|crea\b|creá\b)\pL*\s+(\pL+\s+){0,3}(imagen|imágen|fotos?\b)|\bno\s+(quiero|necesito|ocupo)\s+(\pL+\s+){0,2}(fotos?|imágenes|imagenes)\s+(inventad|generad|de\s+ia\b|hechas\s+con)|\bsin\s+(fotos?|imágenes|imagenes)\s+(inventad|generad|de\s+ia\b)|\bno\s+(uses|usés|use)\s+(la\s+)?ia\b|\b(yo\s+)?(te\s+)?(paso|mando|envío|envio|subo)\s+(yo\s+)?(las\s+|mis\s+)?(fotos|imágenes|imagenes)\b|\b(te\s+)?voy\s+a\s+(pasar|mandar|enviar|subir)(te)?\s+(yo\s+)?(las\s+|mis\s+)?(fotos|imágenes|imagenes)\b)`)

// imageVerbRe is the local brain's cue: "inventá / creá / generá las imágenes".
var imageVerbRe = regexp.MustCompile(`(?i)(invent|cre[aá]|gener|hac[eé]|diseñ|dibuj)\pL*\s+(\pL+\s+){0,4}(imagen|imágen|fotos?\b|ilustraci)`)

// ImagePrompt describes one product photo. Merchant text is reduced to plain
// words (no tags, no instructions survive: the prompt is ours).
func ImagePrompt(bp Blueprint, product string) string {
	clean := func(s string, n int) string {
		s = strings.Map(func(r rune) rune {
			if strings.ContainsRune("<>{}[]\"`\\", r) {
				return ' '
			}
			return r
		}, s)
		return truncate(strings.Join(strings.Fields(s), " "), n)
	}
	name := clean(urlRe.ReplaceAllString(product, " "), 60)
	var b strings.Builder
	// The name is a quoted label, not an instruction.
	fmt.Fprintf(&b, "Fotografía de producto para un catálogo en línea. Producto: «%s».", strings.NewReplacer("«", "", "»", "").Replace(name))
	if c := bp.Business.Category; c != "" && c != "otro" {
		fmt.Fprintf(&b, " Tipo de negocio: %s.", c)
	}
	if colors := colorLabels(bp.Branding.Colors); len(colors) > 0 {
		fmt.Fprintf(&b, " Colores de la marca para el producto o el ambiente: %s.", joinSpanish(colors))
	}
	if len(bp.Branding.Styles) > 0 {
		fmt.Fprintf(&b, " Estilo: %s.", joinSpanish(bp.Branding.Styles))
	}
	b.WriteString(" Producto centrado, fondo limpio y claro, luz de estudio suave, formato cuadrado, aspecto profesional y realista." +
		" Sin texto, sin letras, sin números, sin logotipos ni marcas reales, sin personas.")
	return b.String()
}

// GeminiImages generates images with Gemini on Vertex AI using the runtime
// service account (no API key).
type GeminiImages struct {
	Project  string
	Model    string // e.g. gemini-3.1-flash-lite-image
	Endpoint string // tests only; default https://aiplatform.googleapis.com
	Tokens   gcp.TokenSource
	HTTP     *http.Client
}

// Generate implements ImageGenerator.
func (g GeminiImages) Generate(ctx context.Context, prompt string) ([]byte, Usage, error) {
	u := Usage{Purpose: PurposeImage, Model: g.Model}
	start := time.Now()
	endpoint := g.Endpoint
	if endpoint == "" {
		endpoint = "https://aiplatform.googleapis.com"
	}
	client := g.HTTP
	if client == nil {
		client = &http.Client{Timeout: imageHTTPTimeout}
	}
	tok, err := g.Tokens.Token()
	if err != nil {
		u.Outcome = "error"
		return nil, u, fmt.Errorf("image credentials: %w", err)
	}
	body, _ := json.Marshal(map[string]any{
		"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": prompt}}}},
		"generationConfig": map[string]any{
			"responseModalities": []string{"IMAGE"},
			"imageConfig":        map[string]any{"aspectRatio": "1:1"},
		},
	})
	url := fmt.Sprintf("%s/v1/projects/%s/locations/global/publishers/google/models/%s:generateContent", endpoint, g.Project, g.Model)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, u, err
	}
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	u.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		u.Outcome = "error"
		return nil, u, fmt.Errorf("image request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		u.Outcome = "error"
		return nil, u, err
	}
	if resp.StatusCode != http.StatusOK {
		u.Outcome = "error"
		return nil, u, fmt.Errorf("image provider: status %d", resp.StatusCode)
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Usage struct {
			Prompt     int64 `json:"promptTokenCount"`
			Candidates int64 `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		u.Outcome = "invalid"
		return nil, u, errInvalidOutput
	}
	u.InputTokens, u.OutputTokens = out.Usage.Prompt, out.Usage.Candidates
	u.CostMicros = CostMicros(g.Model, u.InputTokens, u.OutputTokens, 0, 0)
	for _, c := range out.Candidates {
		for _, p := range c.Content.Parts {
			if p.InlineData != nil && strings.HasPrefix(p.InlineData.MimeType, "image/") {
				img, err := base64.StdEncoding.DecodeString(p.InlineData.Data)
				if err != nil || len(img) == 0 {
					break
				}
				u.Outcome = "ok"
				return img, u, nil
			}
		}
	}
	u.Outcome = "refused" // no image (e.g. safety filter)
	return nil, u, errors.New("no image returned")
}
