package agent

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"
)

// Real call to Claude on Bedrock with the local AWS credential chain
// (AWS_PROFILE). Costs well under US$0.01. Run:
//
//	KIUPOP_BEDROCK_LIVE=1 AWS_PROFILE=kiuvy go test ./internal/modules/agent/ -run BedrockLive -v
func TestBedrockLive(t *testing.T) {
	if os.Getenv("KIUPOP_BEDROCK_LIVE") != "1" {
		t.Skip("set KIUPOP_BEDROCK_LIVE=1 to call Bedrock")
	}
	r := DefaultRouter()
	r.First = "claude-haiku-5-5"
	c := NewClaude(ClaudeConfig{Bedrock: &BedrockConfig{}, Router: r, Timeout: 30 * time.Second},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	in := TurnInput{SessionID: "live", Blueprint: NewBlueprint(), First: true, Missing: missingFields(NewBlueprint()),
		Text: "Hola, soy Ana de Florería Bella en Grecia. Vendo ramos de rosas a 15000 y arreglos para eventos a 35000."}
	ex, usages, err := c.Understand(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("name=%q products=%d reply=%q", ex.BusinessName, len(ex.Products), ex.Reply)
	for _, u := range usages {
		t.Logf("model=%s in=%d out=%d cacheRead=%d cost=US$%.5f latency=%dms", u.Model, u.InputTokens, u.OutputTokens, u.CacheReadTokens, float64(u.CostMicros)/1e6, u.LatencyMs)
	}
}
