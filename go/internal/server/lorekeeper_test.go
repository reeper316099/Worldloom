package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestLoopbackGuard(t *testing.T) {
	for _, ok := range []string{"http://127.0.0.1:4317", "http://localhost:9", "http://[::1]:4317/", "http://127.0.0.1"} {
		if _, err := assertLoopback(ok); err != nil {
			t.Errorf("%s rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"https://127.0.0.1:4317", "http://example.com", "http://192.168.1.5:4317", "http://localhost.evil.com", "http://127.0.0.1@evil.com", "http://user:pw@127.0.0.1", "file:///etc/passwd", "ftp://127.0.0.1", "not a url", "http://0.0.0.0:80", "http://127.0.0.1.evil.com"} {
		if _, err := assertLoopback(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestLorekeeper(t *testing.T) {
	const tok = "lk-token"
	entries := map[string]map[string]any{
		"e1": {"id": "e1", "title": "Ashen Saga", "library": "reading", "status": "reading", "totalUnits": 300, "current": map[string]any{"raw": "120", "number": 120, "season": nil, "kind": "number"}, "consumedUpTo": map[string]any{"raw": "60", "number": 60, "season": nil, "kind": "number"}},
		"e2": {"id": "e2", "title": "Ashen Saga (anime)", "library": "watching", "status": "watching", "totalUnits": 24, "current": map[string]any{"raw": "8", "number": 8, "season": 1, "kind": "number"}, "consumedUpTo": map[string]any{"raw": nil, "number": nil, "season": nil, "kind": nil}},
		"e3": {"id": "e3", "title": "Finished Show", "library": "watching", "status": "completed", "totalUnits": 12, "current": map[string]any{"raw": "complete", "number": nil, "season": nil, "kind": "complete"}, "consumedUpTo": map[string]any{"raw": nil, "number": nil, "season": nil, "kind": nil}},
	}
	var mu sync.Mutex
	var hits []string
	var redirect atomic.Bool
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.String())
		mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+tok {
			w.WriteHeader(401)
			return
		}
		send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch {
		case r.URL.Path == "/api/v1/health" && redirect.Load():
			http.Redirect(w, r, "http://example.invalid/steal", http.StatusFound)
		case r.URL.Path == "/api/v1/health":
			send(map[string]any{"ok": true})
		case r.URL.Path == "/api/v1/meta":
			send(map[string]any{"entries": 3})
		case r.URL.Path == "/api/v1/entries":
			q := strings.ToLower(r.URL.Query().Get("q"))
			items := []any{}
			for _, id := range []string{"e1", "e2", "e3"} {
				if strings.Contains(strings.ToLower(entries[id]["title"].(string)), q) {
					items = append(items, entries[id])
				}
			}
			send(map[string]any{"items": items, "total": len(items), "page": 1, "limit": 100})
		case strings.HasPrefix(r.URL.Path, "/api/v1/entries/"):
			if e, ok := entries[strings.TrimPrefix(r.URL.Path, "/api/v1/entries/")]; ok {
				send(e)
			} else {
				w.WriteHeader(404)
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer fake.Close()
	e := newEnv(t, "the-ashen-ascent")
	L := A + "/integrations/lorekeeper"
	WW := A + "/worlds/the-ashen-ascent"

	// off by default, never contacts anything
	if e.do("GET", L, nil).Map()["enabled"] != false || e.do("POST", L+"/test", nil).Code != 400 || e.do("POST", WW+"/integrations/lorekeeper/sync", map[string]any{}).Code != 400 {
		t.Fatal("not off by default")
	}
	if len(hits) != 0 {
		t.Fatal("contacted Lorekeeper while disabled")
	}
	if e.do("PUT", L, map[string]any{"enabled": true, "baseUrl": "http://example.com", "token": "x"}).Code != 400 || e.do("GET", L, nil).Map()["enabled"] != false {
		t.Fatal("non-local URL stored")
	}

	// token is never returned
	r := e.do("PUT", L, map[string]any{"enabled": true, "baseUrl": fake.URL, "token": tok})
	if b, _ := json.Marshal(r.Map()); string(b) != `{"baseUrl":"`+fake.URL+`","enabled":true,"hasToken":true}` {
		t.Fatalf("public config: %s", b)
	}
	if strings.Contains(e.do("GET", A+"/settings", nil).Body, tok) {
		t.Fatal("token leaked via settings")
	}
	e.do("PUT", L, map[string]any{"enabled": true, "baseUrl": fake.URL})
	if st := e.do("POST", L+"/test", nil).Map(); st["ok"] != true || st["entries"] != float64(3) {
		t.Fatalf("test: %v", st)
	}

	// search
	s := e.do("GET", L+"/search?q=ashen", nil).List()
	if len(s) != 2 || asMap(s[0])["id"] != "e1" || asMap(s[1])["id"] != "e2" || asMap(s[0])["current"] != float64(120) || asMap(s[0])["consumedUpTo"] != float64(60) || asMap(s[0])["totalUnits"] != float64(300) {
		t.Fatalf("search: %v", s)
	}

	// clear errors
	e.do("PUT", L, map[string]any{"enabled": true, "baseUrl": fake.URL, "token": "wrong"})
	bad := e.do("POST", L+"/test", nil)
	if bad.Code != 502 || asMap(bad.Map()["error"])["code"] != "lorekeeper_unauthorized" {
		t.Fatalf("bad token: %d %s", bad.Code, bad.Body)
	}
	e.do("PUT", L, map[string]any{"enabled": true, "baseUrl": "http://127.0.0.1:1", "token": tok})
	if asMap(e.do("POST", L+"/test", nil).Map()["error"])["code"] != "lorekeeper_unreachable" {
		t.Fatal("unreachable")
	}
	e.do("PUT", L, map[string]any{"enabled": true, "baseUrl": fake.URL, "token": tok})

	// redirects are refused
	redirect.Store(true)
	if _, err := NewLorekeeperClient(LorekeeperConfig{Enabled: true, BaseURL: fake.URL, Token: tok}).Status(); err == nil || err.(*APIError).Code != "lorekeeper_unreachable" {
		t.Fatalf("redirect followed: %v", err)
	}
	redirect.Store(false)

	// link sources and sync progress
	sources := e.do("GET", WW+"/sources?mode=author", nil).List()
	link := func(id string, l map[string]any) []any {
		var out []any
		for _, s := range sources {
			m := map[string]any{}
			for k, v := range asMap(s) {
				m[k] = v
			}
			if m["id"] == id {
				m["link"] = l
			}
			out = append(out, m)
		}
		return out
	}
	linked := link("wn", map[string]any{"app": "lorekeeper", "entryId": "e1", "title": "Ashen Saga", "field": "current"})
	for i, s := range linked {
		switch asMap(s)["id"] {
		case "adapt":
			asMap(linked[i])["link"] = map[string]any{"app": "lorekeeper", "entryId": "e2", "field": "current"}
		case "recap":
			asMap(linked[i])["link"] = map[string]any{"app": "lorekeeper", "entryId": "missing", "field": "current"}
		}
	}
	if r := e.do("PUT", WW+"/sources", linked); r.Code != 200 {
		t.Fatalf("link sources: %d %s", r.Code, r.Body)
	}
	e.do("PUT", WW+"/progress", map[string]any{"sources": map[string]any{"wn": 150, "adapt": 2}, "showAll": false})
	prog := func() map[string]any { return asMap(e.do("GET", WW+"/progress", nil).Map()["sources"]) }
	if d := e.do("POST", WW+"/integrations/lorekeeper/sync", map[string]any{"dryRun": true}).Map(); d["applied"] != false || prog()["wn"] != float64(150) || prog()["adapt"] != float64(2) {
		t.Fatal("dry run changed progress")
	}
	max := e.do("POST", WW+"/integrations/lorekeeper/sync", map[string]any{}).Map()
	by := func(m map[string]any, id string) map[string]any {
		for _, r := range asSlice(m["report"]) {
			if asMap(r)["sourceId"] == id {
				return asMap(r)
			}
		}
		return nil
	}
	if w := by(max, "wn"); w["from"] != float64(150) || w["to"] != float64(150) || w["action"] != "unchanged" {
		t.Errorf("wn: %v", w)
	}
	if a := by(max, "adapt"); a["from"] != float64(2) || a["to"] != float64(8) || a["action"] != "raised" {
		t.Errorf("adapt: %v", a)
	}
	if by(max, "recap")["action"] != "error" || prog()["wn"] != float64(150) || prog()["adapt"] != float64(8) {
		t.Error("max mode")
	}
	follow := e.do("POST", WW+"/integrations/lorekeeper/sync", map[string]any{"mode": "follow"}).Map()
	if w := by(follow, "wn"); w["to"] != float64(120) || w["action"] != "lowered" || prog()["wn"] != float64(120) {
		t.Errorf("follow: %v", w)
	}

	// progressOf
	ent := func(id string) LkEntry {
		b, _ := json.Marshal(entries[id])
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		x, _ := toEntry(m)
		return x
	}
	if p := progressOf(ent("e1"), "consumedUpTo"); p == nil || *p != 60 {
		t.Error("consumedUpTo")
	}
	if p := progressOf(ent("e3"), "current"); p == nil || *p != 12 {
		t.Error("complete -> total units")
	}
	if progressOf(ent("e2"), "consumedUpTo") != nil {
		t.Error("null progress")
	}

	// synced progress drives spoiler filtering
	e.do("PUT", WW+"/progress", map[string]any{"sources": map[string]any{"wn": 5}})
	e.do("POST", WW+"/integrations/lorekeeper/sync", map[string]any{})
	if !strings.Contains(e.do("GET", WW+"/pages/kael-marrow?mode=reader", nil).Map()["html"].(string), "splinter of the Cold Furnace") {
		t.Error("synced progress did not reveal")
	}
	e.do("PUT", WW+"/progress", map[string]any{"sources": map[string]any{"wn": 10}})
	if strings.Contains(e.do("GET", WW+"/pages/kael-marrow?mode=reader", nil).Map()["html"].(string), "splinter of the Cold Furnace") {
		t.Error("lowered progress still reveals")
	}
}
