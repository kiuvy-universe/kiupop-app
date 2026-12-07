package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/kiuvy-universe/kiupop-app/backend/internal/modules/agent"
)

func TestAgentNotificationInboxAgainstPostgres(t *testing.T) {
	e := newAgentEnvWith(t, agent.Config{NotificationInbox: true})
	ownerToken := token("inbox-owner-" + randomID())
	otherToken := token("inbox-other-" + randomID())
	if code, _, _ := e.c.do(http.MethodGet, "/api/v1/me", otherToken, nil); code != http.StatusOK {
		t.Fatalf("initialize second user: %d", code)
	}
	code, session, raw := e.c.do(http.MethodPost, "/api/v1/agent/sessions", ownerToken, nil)
	if code != http.StatusOK {
		t.Fatalf("start session: %d %s", code, raw)
	}
	sessionID := session["id"].(string)
	path := "/api/v1/agent/sessions/" + sessionID + "/notifications"

	if code, _, _ := e.c.do(http.MethodGet, path, "", nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated inbox: %d", code)
	}
	if code, _, raw := e.c.do(http.MethodGet, path, otherToken, nil); code != http.StatusNotFound ||
		!strings.Contains(raw, "session_not_found") {
		t.Fatalf("other user accessed the owner's inbox: %d", code)
	}
	if code, _, _ := e.c.do(http.MethodGet, "/api/v1/agent/sessions/invalid/notifications", ownerToken, nil); code != http.StatusNotFound {
		t.Fatalf("malformed session id: %d", code)
	}

	code, empty, raw := e.c.do(http.MethodGet, path, ownerToken, nil)
	if code != http.StatusOK || empty["schemaVersion"] != float64(1) || !strings.Contains(raw, `"items":[]`) {
		t.Fatalf("empty inbox should serialize an array: %d %s", code, raw)
	}
	repo := agent.NewRepo(e.pool)
	for _, event := range []struct{ kind, key string }{
		{"store.ready", "inbox-ready"},
		{"message.created", "inbox-message"},
		{"store.published", "inbox-published"},
	} {
		payload := map[string]string{"text": "private-qa-message", "url": "https://example.test/private"}
		if added, err := repo.Emit(e.ctx, sessionID, event.kind, payload, event.key); err != nil || !added {
			t.Fatalf("insert %s fixture: added=%t err=%v", event.kind, added, err)
		}
		if added, err := repo.Emit(e.ctx, sessionID, event.kind, payload, event.key); err != nil || added {
			t.Fatalf("dedupe %s fixture: added=%t err=%v", event.kind, added, err)
		}
	}

	code, inbox, raw := e.c.do(http.MethodGet, path, ownerToken, nil)
	if code != http.StatusOK || strings.Contains(raw, "private") || strings.Contains(raw, "payload") || strings.Contains(raw, "action") {
		t.Fatalf("inbox projection exposed internal event fields or failed: %d", code)
	}
	example := exampleMap(t, "agent_notification_inbox.json")
	assertSameKeys(t, "notification inbox", example, inbox)
	items, _ := inbox["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("inbox has %d items, want two distinct milestones", len(items))
	}
	idFormat := regexp.MustCompile(`^[0-9a-f]{32}$`)
	exampleItem := example["items"].([]any)[0].(map[string]any)
	for i, kind := range []string{"store.published", "store.ready"} {
		item := items[i].(map[string]any)
		assertSameKeys(t, "notification item", exampleItem, item)
		if item["type"] != kind || item["templateId"] != "kiupop."+kind || !idFormat.MatchString(item["eventId"].(string)) {
			t.Fatalf("incorrect projection at position %d: %v", i, item)
		}
	}
	alternatePath := strings.Replace(path, sessionID, strings.ToUpper(sessionID), 1)
	req := httptest.NewRequest(http.MethodGet, alternatePath, nil)
	req.Header.Set("Authorization", "Bearer "+ownerToken)
	rec := httptest.NewRecorder()
	e.c.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != raw || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("ids must be stable for the same session and inbox results must be private")
	}

	// Long histories project only the most recent 50 eligible milestones.
	if _, err := e.pool.Exec(e.ctx, `INSERT INTO agent_events (session_id, type, payload, dedupe_key)
		SELECT $1, 'store.published', '{}', 'inbox-limit:' || n::text FROM generate_series(1, 50) n`, sessionID); err != nil {
		t.Fatal(err)
	}
	_, inbox, _ = e.c.do(http.MethodGet, path, ownerToken, nil)
	latest := inbox["items"].([]any)
	if len(latest) != 50 || latest[49].(map[string]any)["eventId"] == items[0].(map[string]any)["eventId"] {
		t.Fatalf("expected a bounded newest-first inbox, got %d entries", len(latest))
	}
}

func TestAgentNotificationInboxFlagOffAgainstPostgres(t *testing.T) {
	e := newAgentEnv(t)
	userToken := token("inbox-off-" + randomID())
	code, session, raw := e.c.do(http.MethodPost, "/api/v1/agent/sessions", userToken, nil)
	if code != http.StatusOK {
		t.Fatalf("start session: %d %s", code, raw)
	}
	path := fmt.Sprintf("/api/v1/agent/sessions/%s/notifications", session["id"])
	if code, _, raw := e.c.do(http.MethodGet, path, userToken, nil); code != http.StatusNotFound ||
		!strings.Contains(raw, `"code":"not_found"`) {
		t.Fatalf("disabled route must be unmounted, got %d", code)
	}
}
