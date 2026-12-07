package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
)

// KPOP-MULTI-001: several stores per account, one primary, each administered
// by choosing it with X-KiuPop-Store (ownership checked server-side).
func TestMultipleStoresPerAccountAgainstPostgres(t *testing.T) {
	e := newAgentEnv(t)
	c := e.c
	tok := token("u" + randomID())
	withStore := func(method, path, slug string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("X-KiuPop-Store", slug)
		rec := httptest.NewRecorder()
		c.h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&out)
		return rec.Code, out
	}
	start := func(fresh bool) (int, string) {
		t.Helper()
		var body any
		if fresh {
			body = map[string]any{"new": true}
		}
		code, s, _ := c.do("POST", "/api/v1/agent/sessions", tok, body)
		id, _ := s["id"].(string)
		return code, id
	}
	talk := func(sid, text string, n int) {
		t.Helper()
		if code, _, raw := c.do("POST", "/api/v1/agent/sessions/"+sid+"/messages", tok, map[string]any{"text": text, "client_message_id": fmt.Sprintf("multi-%s-%04d", sid[:8], n)}); code != 200 {
			t.Fatalf("message: %d %s", code, raw)
		}
	}
	me := func() []map[string]any {
		t.Helper()
		_, v, _ := c.do("GET", "/api/v1/me", tok, nil)
		var out []map[string]any
		for _, s := range v["stores"].([]any) {
			out = append(out, s.(map[string]any))
		}
		return out
	}

	_, s1 := start(false)
	talk(s1, "Soy Florería Uno "+randomID()[:4]+", vendo ramos de rosas a 15000", 0)
	// A reload resumes the same conversation (AC-3).
	if _, again := start(false); again != s1 {
		t.Fatalf("reload must resume %s, got %s", s1, again)
	}
	// "Crear otra tienda" opens another one while the first draft stays (AC-1).
	_, s2 := start(true)
	if s2 == "" || s2 == s1 {
		t.Fatalf("new store must open a new conversation: %s", s2)
	}
	talk(s2, "Soy Gorras Dos "+randomID()[:4]+", vendo gorras a 10000", 0)
	list := me()
	if len(list) != 2 || list[0]["primary"] != true || list[1]["primary"] != false {
		t.Fatalf("first store is the primary (AC-4): %v", list)
	}
	first, second := list[0]["slug"].(string), list[1]["slug"].(string)
	if list[0]["session_id"] != s1 || list[1]["session_id"] != s2 || list[0]["plan_active"] != false {
		t.Fatalf("each store links its conversation (AC-5): %v", list)
	}
	// Admin picks the store by header; without it, the primary (AC-6).
	if code, cur := withStore("GET", "/api/v1/admin/stores/current", second); code != 200 || cur["store"].(map[string]any)["slug"] != second {
		t.Fatalf("admin by header: %d %v", code, cur)
	}
	if code, cur, _ := c.do("GET", "/api/v1/admin/stores/current", tok, nil); code != 200 || cur["store"].(map[string]any)["slug"] != first {
		t.Fatalf("admin defaults to the primary: %d %v", code, cur)
	}
	// Another user's store can't be chosen.
	other := token("u" + randomID())
	_, so, _ := c.do("POST", "/api/v1/agent/sessions", other, nil)
	if code, _, raw := c.do("POST", "/api/v1/agent/sessions/"+so["id"].(string)+"/messages", other, map[string]any{"text": "Soy Ajena " + randomID()[:4], "client_message_id": "multi-other-0000"}); code != 200 {
		t.Fatalf("other: %d %s", code, raw)
	}
	_, ov, _ := c.do("GET", "/api/v1/me", other, nil)
	otherSlug := ov["stores"].([]any)[0].(map[string]any)["slug"].(string)
	if code, _ := withStore("GET", "/api/v1/admin/stores/current", otherSlug); code != 404 {
		t.Fatalf("someone else's store must be refused, got %d", code)
	}
	if code, _, _ := c.do("POST", "/api/v1/me/stores/"+otherSlug+"/primary", tok, nil); code != 404 {
		t.Fatalf("primary on someone else's store: %d", code)
	}

	// Switch the primary: always exactly one (AC-4).
	if code, _, raw := c.do("POST", "/api/v1/me/stores/"+second+"/primary", tok, nil); code != 204 {
		t.Fatalf("set primary: %d %s", code, raw)
	}
	if list = me(); list[0]["slug"] != second || list[0]["primary"] != true || list[1]["primary"] != false {
		t.Fatalf("primary switched: %v", list)
	}

	// Archive a draft: it leaves the list, its conversation closes, nothing is deleted.
	if code, _, raw := c.do("POST", "/api/v1/me/stores/"+first+"/archive", tok, nil); code != 204 {
		t.Fatalf("archive: %d %s", code, raw)
	}
	if list = me(); len(list) != 1 || list[0]["slug"] != second {
		t.Fatalf("archived store must leave the list: %v", list)
	}
	var status string
	if err := e.pool.QueryRow(e.ctx, `SELECT status FROM agent_sessions WHERE id = $1`, s1).Scan(&status); err != nil || status != "abandoned" {
		t.Fatalf("archived conversation: %v %s", err, status)
	}
	if code, _, _ := c.do("POST", "/api/v1/me/stores/"+first+"/archive", tok, nil); code != 404 {
		t.Fatalf("archived twice: %d", code)
	}
	// An archived conversation can't be revived by a late message or job.
	if code, _, _ := c.do("POST", "/api/v1/agent/sessions/"+s1+"/messages", tok, map[string]any{"text": "sigo", "client_message_id": "multi-late-0000"}); code != 404 {
		t.Fatalf("message to an archived store: %d", code)
	}
	e.drain(t)
	if err := e.pool.QueryRow(e.ctx, `SELECT status FROM agent_sessions WHERE id = $1`, s1).Scan(&status); err != nil || status != "abandoned" {
		t.Fatalf("archived conversation revived: %v %s", err, status)
	}
	// Archiving the primary hands the role to a remaining store.
	_, s3 := start(true)
	talk(s3, "Soy Tercera "+randomID()[:4]+", vendo bolsos a 9000", 0)
	second = me()[0]["slug"].(string) // drafts are re-slugged from the business name while built
	if code, _, raw := c.do("POST", "/api/v1/me/stores/"+second+"/archive", tok, nil); code != 204 {
		t.Fatalf("archive primary: %d %s", code, raw)
	}
	if list = me(); len(list) != 1 || list[0]["primary"] != true {
		t.Fatalf("a remaining store becomes primary: %v", list)
	}

	// An untouched new conversation is reused; the account caps at 5 (AC-2).
	_, a := start(true)
	if _, b := start(true); a != b {
		t.Fatalf("an untouched new conversation is reused: %s %s", a, b)
	}
	talk(a, "Soy Cuarta "+randomID()[:4], 0)
	for i := 0; i < 3; i++ {
		code, sid := start(true)
		if code != 200 {
			t.Fatalf("store %d: %d", i, code)
		}
		talk(sid, fmt.Sprintf("Soy Extra %d %s", i, randomID()[:4]), 0)
	}
	if code, _ := start(true); code != 409 {
		t.Fatalf("6th store must hit the limit, got %d", code)
	}
	if code, _ := start(false); code != 200 {
		t.Fatalf("resuming still works at the limit: %d", code)
	}
}
