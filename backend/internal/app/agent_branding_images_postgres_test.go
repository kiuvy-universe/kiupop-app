package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kiuvy-universe/kiupop-app/backend/internal/modules/agent"
)

// fakeImages draws a tiny PNG and counts calls (no network, no cost).
type fakeImages struct {
	png   []byte
	calls int
	last  string
}

func (f *fakeImages) Generate(_ context.Context, prompt string) ([]byte, agent.Usage, error) {
	f.calls++
	f.last = prompt
	return f.png, agent.Usage{Purpose: agent.PurposeImage, Model: "gemini-3.1-flash-lite-image", OutputTokens: 1120,
		CostMicros: agent.CostMicros("gemini-3.1-flash-lite-image", 60, 1120, 0, 0), Outcome: "ok"}, nil
}

// KPOP-AI-002: the merchant's colours drive the store, a missing price is asked
// by name, later colour changes apply, and "inventá las imágenes" draws one
// illustrative photo per product.
func TestAgentColoursPricesAndGeneratedImages(t *testing.T) {
	e := newAgentEnvWith(t, agent.Config{TestCheckout: true, ShareBase: "http://localhost:8080",
		AIBudgetMicros: 400_000, UserDailyMicros: 1_000_000, GlobalDailyMicros: 5_000_000})
	imgs := &fakeImages{png: tinyPNG(t)}
	e.svc.WithImages(imgs)
	c := e.c
	tok := token("u" + randomID())
	_, s, _ := c.do("POST", "/api/v1/agent/sessions", tok, nil)
	sid := s["id"].(string)
	msg := func(text, clientID string) map[string]any {
		t.Helper()
		code, v, raw := c.do("POST", "/api/v1/agent/sessions/"+sid+"/messages", tok, map[string]any{"text": text, "client_message_id": clientID})
		if code != 200 {
			t.Fatalf("message %q: %d %s", text, code, raw)
		}
		return v
	}
	preview := func() map[string]any {
		t.Helper()
		code, pv, raw := c.do("GET", "/api/v1/agent/sessions/"+sid+"/preview", tok, nil)
		if code != 200 {
			t.Fatalf("preview: %d %s", code, raw)
		}
		return pv
	}
	primary := func(pv map[string]any) string {
		return pv["theme"].(map[string]any)["colors"].(map[string]any)["primary"].(string)
	}

	name := "BaseBall Fire " + randomID()[:4]
	msg("Soy "+name+", vendo gorras de béisbol. Inventá las imágenes de las gorras. "+
		"Quiero los colores azul con blanco y dorado, estilo deportivo.", "client-msg-0000")
	v := msg("Gorra azul ₡10.000\nGorra roja ₡15.000\nGorra negra", "client-msg-0001")
	// The unpriced cap is asked for by name before anything else.
	if got := pendingField(v); got != agent.FieldPrices {
		t.Fatalf("missing price must be asked first, got %q", got)
	}
	if q := v["pending_question"].(map[string]any)["text"].(string); !strings.Contains(strings.ToLower(q), "negra") {
		t.Fatalf("price question must name the product: %q", q)
	}
	v = msg("La gorra negra cuesta 22 mil", "client-msg-0002")
	if sum := v["summary"].(map[string]any); sum["priced_products"].(float64) != 3 {
		t.Fatalf("three priced caps expected: %v", sum)
	}
	msg("Mi WhatsApp es 8888-1234", "client-msg-0003")
	e.drain(t)

	pv := preview()
	if got := primary(pv); got != "#1E3A8A" {
		t.Fatalf("store must use the merchant's blue, got %s", got)
	}
	prods := pv["products"].([]any)
	if len(prods) != 3 {
		t.Fatalf("3 products expected, got %d", len(prods))
	}
	for _, p := range prods {
		if url, _ := p.(map[string]any)["image_url"].(string); url == "" {
			t.Fatalf("every cap needs its generated photo: %v", p)
		}
	}
	if imgs.calls != 3 || !strings.Contains(imgs.last, "azul, blanco y dorado") || !strings.Contains(imgs.last, "Sin texto") {
		t.Fatalf("image calls=%d prompt=%q", imgs.calls, imgs.last)
	}
	var cost int64
	if err := e.pool.QueryRow(e.ctx, `SELECT coalesce(sum(cost_micros),0) FROM ai_usage WHERE session_id = $1 AND purpose = 'product_image'`, sid).Scan(&cost); err != nil || cost <= 0 {
		t.Fatalf("image cost must be recorded: %v %d", err, cost)
	}

	// A template picked by hand shows its own palette...
	msg("Probar Mint Fresh", "client-msg-0004")
	e.drain(t)
	if got := primary(preview()); got != "#0F7A5C" {
		t.Fatalf("Mint Fresh palette expected, got %s", got)
	}
	// ...until the merchant asks for colours again: the latest words win.
	msg("Mejor cambiá los colores a rojo y negro", "client-msg-0005")
	e.drain(t)
	if got := primary(preview()); got == "#0F7A5C" || got == "#1E3A8A" {
		t.Fatalf("colour change must apply, still %s", got)
	}
	if imgs.calls != 3 {
		t.Fatalf("photos must not be redrawn on a colour change: %d", imgs.calls)
	}
}

type failingImages struct{ calls int }

func (f *failingImages) Generate(context.Context, string) ([]byte, agent.Usage, error) {
	f.calls++
	return nil, agent.Usage{Purpose: agent.PurposeImage, Model: "gemini-3.1-flash-lite-image", Outcome: "error"}, errors.New("provider down")
}

// A provider that keeps failing never leaves a product "pending" (retry once, then failed).
func TestAgentImageFailureNeverStaysPending(t *testing.T) {
	e := newAgentEnvWith(t, agent.Config{TestCheckout: true, ShareBase: "http://localhost:8080",
		AIBudgetMicros: 400_000, UserDailyMicros: 1_000_000, GlobalDailyMicros: 5_000_000})
	imgs := &failingImages{}
	e.svc.WithImages(imgs)
	tok := token("u" + randomID())
	_, s, _ := e.c.do("POST", "/api/v1/agent/sessions", tok, nil)
	sid := s["id"].(string)
	for i, text := range []string{"Soy Gorras Tica " + randomID()[:4] + ". Creá las fotos de mis productos.", "Gorra azul ₡10.000\nGorra roja ₡15.000"} {
		if code, _, raw := e.c.do("POST", "/api/v1/agent/sessions/"+sid+"/messages", tok, map[string]any{"text": text, "client_message_id": fmt.Sprintf("client-fail-%04d", i)}); code != 200 {
			t.Fatalf("message: %d %s", code, raw)
		}
	}
	for i := 0; i < 5; i++ { // retries run after a short back-off
		e.drain(t)
		time.Sleep(1200 * time.Millisecond)
	}
	e.drain(t)
	var statuses []string
	if err := e.pool.QueryRow(e.ctx, `SELECT coalesce(array_agg(p->>'image_status'), '{}') FROM agent_sessions, jsonb_array_elements(blueprint->'products') p WHERE id = $1`, sid).Scan(&statuses); err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 2 || statuses[0] != "failed" || statuses[1] != "failed" || imgs.calls != 4 {
		t.Fatalf("statuses=%v calls=%d (want failed×2, 2 tries each)", statuses, imgs.calls)
	}
}

// productReader recognises every photo as one known product (no network).
type productReader struct{ match string }

func (r productReader) Photo(context.Context, []byte, string, []string) (agent.PhotoResult, agent.Usage, error) {
	return agent.PhotoResult{IsProduct: true, MatchesName: r.match}, agent.Usage{}, nil
}

func (productReader) Catalog(context.Context, []byte) ([]agent.ExtractedProduct, agent.Usage, error) {
	return nil, agent.Usage{}, errors.New("not used")
}

// KPOP-AI-003: with no photos shared, Kiu draws one per product without being
// asked and says so; "yo te paso mis fotos" stops it; a real photo replaces a
// drawn one.
func TestAgentDrawsPhotosUnlessTheMerchantBringsThem(t *testing.T) {
	cfg := agent.Config{TestCheckout: true, ShareBase: "http://localhost:8080",
		AIBudgetMicros: 400_000, UserDailyMicros: 1_000_000, GlobalDailyMicros: 5_000_000}
	start := func(e agentEnv, tok string) (string, func(string, string) map[string]any) {
		_, s, _ := e.c.do("POST", "/api/v1/agent/sessions", tok, nil)
		sid := s["id"].(string)
		return sid, func(text, clientID string) map[string]any {
			t.Helper()
			code, v, raw := e.c.do("POST", "/api/v1/agent/sessions/"+sid+"/messages", tok, map[string]any{"text": text, "client_message_id": clientID})
			if code != 200 {
				t.Fatalf("message %q: %d %s", text, code, raw)
			}
			return v
		}
	}
	saidImages := func(e agentEnv, sid string) bool {
		var n int
		if err := e.pool.QueryRow(e.ctx, `SELECT count(*) FROM agent_messages WHERE session_id = $1 AND body LIKE '%imágenes ilustrativas%'`, sid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n > 0
	}

	// 1) Nobody asked for pictures: every product still gets one.
	e := newAgentEnvWith(t, cfg)
	imgs := &fakeImages{png: tinyPNG(t)}
	e.svc.WithImages(imgs).WithAttachments(agent.LocalFiles{Dir: t.TempDir()}, productReader{match: "Gorra azul"})
	tok := token("u" + randomID())
	sid, msg := start(e, tok)
	msg("Soy Béisbol por el World "+randomID()[:4]+", colores azul, blanco y dorado, estilo deportivo.", "client-auto-0000")
	msg("Gorra azul ₡10.000\nBate deportivo ₡30.000", "client-auto-0001")
	msg("Mi WhatsApp es 8888-1234", "client-auto-0002")
	e.drain(t)
	if imgs.calls != 2 || !saidImages(e, sid) {
		t.Fatalf("auto photos: calls=%d announced=%v", imgs.calls, saidImages(e, sid))
	}
	_, pv, _ := e.c.do("GET", "/api/v1/agent/sessions/"+sid+"/preview", tok, nil)
	first := pv["products"].([]any)[0].(map[string]any)["image_url"].(string)
	if first == "" {
		t.Fatalf("drawn photo missing: %v", pv["products"])
	}
	// A real photo replaces the drawn one of the first product.
	if code, a := upload(t, e, tok, sid, "gorra.png", tinyPNG(t)); code != 201 {
		t.Fatalf("photo upload: %d %v", code, a)
	}
	e.drain(t)
	var generated []bool
	if err := e.pool.QueryRow(e.ctx, `SELECT array_agg(coalesce((p->>'image_generated')::bool, false) ORDER BY ord) FROM agent_sessions, jsonb_array_elements(blueprint->'products') WITH ORDINALITY x(p, ord) WHERE id = $1`, sid).Scan(&generated); err != nil {
		t.Fatal(err)
	}
	if len(generated) != 2 || generated[0] || !generated[1] {
		t.Fatalf("real photo must replace the first drawn one: %v", generated)
	}
	if imgs.calls != 2 {
		t.Fatalf("no redraw after a real photo: %d", imgs.calls)
	}

	// 2) "Yo te paso mis fotos": nothing is drawn.
	imgs2 := &fakeImages{png: tinyPNG(t)}
	e.svc.WithImages(imgs2)
	sid2, msg2 := start(e, token("u"+randomID()))
	msg2("Soy Medias Ticas "+randomID()[:4]+". Yo te paso mis fotos después.", "client-own-0000")
	msg2("Medias rojas ₡5.000\nMedias azules ₡6.000", "client-own-0001")
	msg2("Mi WhatsApp es 8888-1235", "client-own-0002")
	e.drain(t)
	if imgs2.calls != 0 || saidImages(e, sid2) {
		t.Fatalf("merchant brings photos: calls=%d announced=%v", imgs2.calls, saidImages(e, sid2))
	}
}
