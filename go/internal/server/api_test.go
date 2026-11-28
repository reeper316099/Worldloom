package server

import (
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
)

func apiEnv(t *testing.T) *testEnv {
	e := newEnvOpts(t, RepoOptions{NoDebounce: true, Watch: true})
	r := e.do("POST", A+"/worlds", map[string]any{"name": "Test World", "slug": "tw",
		"continuities": []any{map[string]any{"id": "wn", "name": "Web Novel", "isPrimary": true}, map[string]any{"id": "ln", "name": "Light Novel"}},
		"sources":      []any{map[string]any{"id": "wn", "name": "Web Novel", "kind": "web_novel", "continuityId": "wn", "units": map[string]any{"label": "Chapter"}}}})
	if r.Code != 201 {
		t.Fatalf("create world: %d %s", r.Code, r.Body)
	}
	return e
}

func (e *testEnv) page(title string, extra map[string]any) res {
	b := map[string]any{"type": "character", "title": title}
	for k, v := range extra {
		b[k] = v
	}
	return e.do("POST", A+"/worlds/tw/pages", b)
}

func TestAuthAndErrors(t *testing.T) {
	e := apiEnv(t)
	for _, mu := range [][2]string{{"GET", "/worlds"}, {"GET", "/worlds/tw/pages"}, {"POST", "/worlds/tw/pages"}, {"GET", "/settings"}, {"GET", "/events"}} {
		if r := e.doH(mu[0], A+mu[1], nil, nil); r.Code != 401 {
			t.Errorf("%v without token: %d", mu, r.Code)
		}
		if r := e.doH(mu[0], A+mu[1], nil, map[string]string{"Authorization": "Bearer nope"}); r.Code != 401 {
			t.Errorf("%v bad token: %d", mu, r.Code)
		}
	}
	if r := e.doH("GET", "/healthz", nil, nil); r.Code != 200 {
		t.Errorf("healthz: %d", r.Code)
	}
	r := e.do("GET", A+"/worlds/nope", nil)
	er := asMap(r.Map()["error"])
	if r.Code != 404 || er["code"] != "not_found" || er["requestId"] == "" || er["requestId"] == nil {
		t.Errorf("error shape: %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", A+"/worlds/tw/pages", map[string]any{"type": "character"}); r.Code != 400 {
		t.Errorf("missing title: %d", r.Code)
	}
	if r := e.do("GET", A+"/worlds/..%2F..%2Fetc", nil); r.Code != 404 {
		t.Errorf("traversal slug: %d", r.Code)
	}
	if r := e.do("GET", A+"/worlds/tw/assets/..%2Fworld.json", nil); r.Code != 404 {
		t.Errorf("traversal asset: %d %s", r.Code, r.Body)
	}
}

func TestWorldsAndPages(t *testing.T) {
	e := apiEnv(t)
	wdir := filepath.Join(e.m.DataDir, "worlds", "tw")
	raw := func(ref string) string {
		return e.do("GET", A+"/worlds/tw/pages/"+ref+"/raw?mode=author", nil).Map()["body"].(string)
	}
	view := func(ref string) map[string]any { return e.do("GET", A+"/worlds/tw/pages/"+ref, nil).Map() }

	r := e.page("Alice", map[string]any{"aliases": []string{"Al"}, "body": "Hello [[Bob]].", "fields": map[string]any{"species": "human"}})
	if r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	text, err := os.ReadFile(filepath.Join(wdir, "pages", "character", "alice.md"))
	if err != nil || !strings.HasPrefix(string(text), "---\nid: p_") || !strings.Contains(string(text), "Hello [[Bob]].") {
		t.Fatalf("page file: %v %q", err, text)
	}
	if e.page("Alice", nil).Code != 409 {
		t.Error("duplicate title should conflict")
	}

	// lookups and field coercion
	a := view("alice")
	if view(a["id"].(string))["title"] != "Alice" || view("Al")["title"] != "Alice" {
		t.Error("lookup by id/alias")
	}
	if r := e.do("PATCH", A+"/worlds/tw/pages/"+a["id"].(string), map[string]any{"fields": map[string]any{"status": "zombie"}}); r.Code != 400 {
		t.Errorf("bad select value: %d", r.Code)
	}

	// red links, backlinks, health
	if !strings.Contains(view("alice")["html"].(string), "redlink") {
		t.Error("expected red link")
	}
	e.page("Bob", map[string]any{"body": "Friend of [[Al]].", "status": "complete"})
	bob := view("bob")
	if strings.Contains(bob["html"].(string), "redlink") {
		t.Error("unexpected red link")
	}
	if bl := titlesOf(e.do("GET", A+"/worlds/tw/backlinks/"+bob["id"].(string), nil).JSON()); strings.Join(bl, ",") != "Alice" {
		t.Errorf("backlinks: %v", bl)
	}
	h := e.do("GET", A+"/worlds/tw/health-report?mode=author", nil).Map()
	if len(asSlice(h["redLinks"])) != 0 || !contains(titlesOf(h["stubs"]), "Alice") {
		t.Errorf("health: %v", h)
	}
	if e.do("GET", A+"/worlds/tw/health-report", nil).Code != 403 {
		t.Error("health must be author-only")
	}

	// redirects
	e.page("Robert", map[string]any{"redirectsTo": "Bob"})
	e.page("Carol", map[string]any{"body": "See [[Robert]]."})
	if !strings.Contains(view("carol")["html"].(string), "/p/bob") {
		t.Error("redirect not followed")
	}

	// rename rewrites links and is undoable
	carolFile := filepath.Join(wdir, "pages", "character", "carol.md")
	before, _ := os.ReadFile(carolFile)
	rn := e.do("POST", A+"/worlds/tw/pages/"+bob["id"].(string)+"/rename", map[string]any{"title": "Robert Prime"})
	if rn.Code != 200 {
		t.Fatalf("rename: %d %s", rn.Code, rn.Body)
	}
	if !strings.Contains(raw("alice"), "[[Robert Prime]]") || view("robert-prime")["title"] != "Robert Prime" {
		t.Error("rename did not rewrite")
	}
	if e.do("GET", A+"/worlds/tw/pages/bob", nil).Code != 404 {
		t.Error("old slug should be gone")
	}
	if u := e.do("POST", A+"/worlds/tw/tx/"+rn.Map()["txId"].(string)+"/undo", nil); u.Code != 200 {
		t.Fatalf("undo: %d %s", u.Code, u.Body)
	}
	if !strings.Contains(raw("alice"), "[[Bob]]") || view("bob")["title"] != "Bob" {
		t.Error("undo did not restore")
	}
	if after, _ := os.ReadFile(carolFile); string(after) != string(before) {
		t.Errorf("carol changed:\n%s\n---\n%s", before, after)
	}

	// rename with redirect keeps old links working via alias
	dan := e.page("Dan", nil).Map()
	e.page("Eve", map[string]any{"body": "[[Dan]]"})
	e.do("POST", A+"/worlds/tw/pages/"+dan["id"].(string)+"/rename", map[string]any{"title": "Daniel", "links": "redirect"})
	if raw("eve") != "[[Dan]]" || strings.Contains(view("eve")["html"].(string), "redlink") {
		t.Error("redirect rename")
	}

	// revisions, diffs and restore
	e.do("PATCH", A+"/worlds/tw/pages/"+a["id"].(string), map[string]any{"body": "Version two."})
	hist := e.do("GET", A+"/worlds/tw/history/alice?mode=author", nil).List()
	if len(hist) < 2 {
		t.Fatalf("history: %v", hist)
	}
	oldest := asMap(hist[len(hist)-1])["ts"].(string)
	d := e.do("GET", A+"/worlds/tw/history/alice/diff?mode=author&from="+url.QueryEscape(oldest), nil).Map()
	changed := false
	for _, c := range asSlice(d["body"]) {
		changed = changed || asMap(c)["op"] != "eq"
	}
	if !changed {
		t.Errorf("diff: %v", d)
	}
	e.do("POST", A+"/worlds/tw/history/alice/restore", map[string]any{"ts": oldest})
	if !strings.Contains(raw("alice"), "Hello") {
		t.Error("restore")
	}

	// assets
	png, _ := hex.DecodeString("89504e470d0a1a0a0000000d49484452")
	auth := map[string]string{"Authorization": "Bearer " + testToken}
	up := e.doH("POST", A+"/worlds/tw/assets", png, map[string]string{"Authorization": "Bearer " + testToken, "Content-Type": "image/png"})
	if up.Code != 201 || !strings.HasSuffix(up.Map()["file"].(string), ".png") {
		t.Fatalf("upload: %d %s", up.Code, up.Body)
	}
	file := up.Map()["file"].(string)
	if e.doH("GET", A+"/worlds/tw/assets/"+file, nil, auth).Code != 200 || e.doH("GET", A+"/worlds/tw/assets/"+file+"?access_token="+testToken, nil, nil).Code != 200 {
		t.Error("asset read")
	}
	svgH := map[string]string{"Authorization": "Bearer " + testToken, "Content-Type": "image/svg+xml"}
	if r := e.doH("POST", A+"/worlds/tw/assets", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`, svgH); r.Code != 400 {
		t.Errorf("evil svg: %d", r.Code)
	}
	if r := e.doH("POST", A+"/worlds/tw/assets", []byte("not an image"), map[string]string{"Authorization": "Bearer " + testToken, "Content-Type": "image/png"}); r.Code != 400 {
		t.Errorf("fake png: %d", r.Code)
	}
	if r := e.doH("POST", A+"/worlds/tw/assets", `<svg xmlns="http://www.w3.org/2000/svg"><rect width="1" height="1"/></svg>`, svgH); r.Code != 201 {
		t.Errorf("good svg: %d %s", r.Code, r.Body)
	}
}

func TestSearchOperators(t *testing.T) {
	e := apiEnv(t)
	e.page("Zorblax", map[string]any{"aliases": []string{"Great Zorb"}, "tags": []string{"villain"}, "body": "A quantum gremlin."})
	q := func(s string) []string {
		return titlesOf(e.do("GET", A+"/worlds/tw/search?mode=author&q="+url.QueryEscape(s), nil).JSON())
	}
	for _, s := range []string{"zorblax", "great zorb", "quantum"} {
		if !contains(q(s), "Zorblax") {
			t.Errorf("search %q: %v", s, q(s))
		}
	}
	if strings.Join(q("tag:villain"), ",") != "Zorblax" || len(q("type:faction quantum")) != 0 {
		t.Error("operators")
	}
}

func TestServerSideSpoilers(t *testing.T) {
	e := apiEnv(t)
	get := func(u string) res { return e.do("GET", A+"/worlds/tw"+u, nil) }
	e.page("Hero", map[string]any{"body": "Public text.\n\n:::spoiler{src=\"wn\" at=120}\nHERO IS SECRETLY ROYAL\n:::\n\nLinks [[Mystic Orb]]."})
	secretID := e.page("Mystic Orb", map[string]any{"aliases": []string{"Glimmerstone"}, "body": "The orb powers ORBPOWER.", "reveal": map[string]any{"sourceId": "wn", "at": 200}, "fields": map[string]any{"species": "artifact"}}).Map()["id"].(string)
	e.page("Fieldy", map[string]any{"fields": map[string]any{"species": map[string]any{"value": "dragon", "reveal": map[string]any{"sourceId": "wn", "at": 300}}}})
	gated := []string{"HERO IS SECRETLY ROYAL", "ORBPOWER"}

	hero := get("/pages/hero").Map()["html"].(string)
	if !strings.Contains(hero, "Public text") || !strings.Contains(hero, "Spoiler for") {
		t.Errorf("hero: %s", hero)
	}
	for _, g := range gated {
		if strings.Contains(hero, g) {
			t.Errorf("leak %s", g)
		}
	}
	orb := get("/pages/" + secretID)
	if orb.Map()["hidden"] != true || strings.Contains(orb.Body, "ORBPOWER") || strings.Contains(orb.Body, "Glimmerstone") {
		t.Errorf("orb: %s", orb.Body)
	}
	var all strings.Builder
	for _, u := range []string{"/search?q=ORBPOWER", "/search?q=SECRETLY", "/search?q=Glimmerstone", "/search?q=orb", "/suggest?q=glimmer", "/backlinks/" + secretID, "/pages", "/categories", "/pages/fieldy"} {
		all.WriteString(get(u).Body)
	}
	for _, g := range append(gated, "Glimmerstone", "dragon") {
		if strings.Contains(all.String(), g) {
			t.Errorf("leaked %s", g)
		}
	}
	if get("/search?q=SECRETLY").Body != "[]" {
		t.Error("search must be empty")
	}

	// hideTitles
	e.do("PUT", A+"/settings", map[string]any{"hideTitles": true})
	for _, u := range []string{"/pages", "/search?q=Mystic", "/search?q=hero", "/search?q=public", "/pages/hero"} {
		if strings.Contains(get(u).Body, "Mystic") {
			t.Errorf("hideTitles leak via %s", u)
		}
	}
	e.do("PUT", A+"/settings", map[string]any{"hideTitles": false})
	if !strings.Contains(get("/pages").Body, "Mystic Orb") {
		t.Error("title should show without hideTitles")
	}

	// progress and per-item reveal
	e.do("PUT", A+"/worlds/tw/progress", map[string]any{"sources": map[string]any{"wn": 150}})
	if !strings.Contains(get("/pages/hero").Map()["html"].(string), "HERO IS SECRETLY ROYAL") || len(get("/search?q=SECRETLY").List()) != 1 {
		t.Error("progress 150 should reveal the block")
	}
	if get("/pages/" + secretID).Map()["hidden"] != true {
		t.Error("orb gated at 200")
	}
	e.do("POST", A+"/worlds/tw/progress/reveal", map[string]any{"key": "page:" + secretID})
	if get("/pages/" + secretID).Map()["hidden"] != false {
		t.Error("per-item reveal")
	}
	e.do("POST", A+"/worlds/tw/progress/reveal", map[string]any{"key": "page:" + secretID, "undo": true})
	if get("/pages/" + secretID).Map()["hidden"] != true {
		t.Error("undo reveal")
	}
	e.do("PUT", A+"/worlds/tw/progress", map[string]any{"sources": map[string]any{"wn": 1}})
	if strings.Contains(get("/pages/hero").Map()["html"].(string), "SECRETLY") {
		t.Error("lowering progress should hide again")
	}

	// author mode and showAll
	if !strings.Contains(get("/pages/"+secretID+"?mode=author").Body, "ORBPOWER") {
		t.Error("author sees all")
	}
	e.do("PUT", A+"/worlds/tw/progress", map[string]any{"showAll": true})
	if !strings.Contains(get("/pages/hero").Body, "SECRETLY") {
		t.Error("showAll")
	}
	e.do("PUT", A+"/worlds/tw/progress", map[string]any{"showAll": false})

	// dm-only
	e.page("Dungeon Secret", map[string]any{"dmOnly": true, "body": "DMONLYTEXT"})
	if strings.Contains(get("/search?q=DMONLYTEXT&player=1&mode=reader").Body, "Dungeon") || len(get("/search?q=DMONLYTEXT&mode=author").List()) != 1 {
		t.Error("dm-only")
	}
}

func TestLiveReloadAndCorruption(t *testing.T) {
	e := apiEnv(t)
	e.page("Zorblax", map[string]any{"body": "A quantum gremlin."})
	file := filepath.Join(e.m.DataDir, "worlds", "tw", "pages", "character", "zorblax.md")
	orig, _ := os.ReadFile(file)
	raw := func() string {
		return e.do("GET", A+"/worlds/tw/pages/zorblax/raw?mode=author", nil).Map()["body"].(string)
	}
	_ = os.WriteFile(file, []byte(strings.Replace(string(orig), "A quantum gremlin.", "Hand edited text.", 1)), 0o644)
	waitFor(t, func() bool { return strings.Contains(raw(), "Hand edited") })
	_ = os.WriteFile(file, []byte("---\nid: [oops\n---\nbroken"), 0o644)
	waitFor(t, func() bool {
		return len(asSlice(e.do("GET", A+"/worlds/tw/health-report?mode=author", nil).Map()["fileErrors"])) > 0
	})
	if !strings.Contains(raw(), "Hand edited") {
		t.Error("invalid edit clobbered the page")
	}

	// world.json corruption restores from backup
	wf := filepath.Join(e.m.DataDir, "worlds", "tw", "world.json")
	e.do("PATCH", A+"/worlds/tw", map[string]any{"description": "one"})
	e.do("PATCH", A+"/worlds/tw", map[string]any{"description": "two"})
	_ = os.WriteFile(wf, []byte("{ broken"), 0o644)
	f := jsonstore.NewJSONFile(wf, jsonstore.Options[shared.World]{Decode: shared.Decode[shared.World], Version: 1, BackupDir: filepath.Join(e.m.DataDir, "backups", "files", "tw")})
	w, err := f.Load()
	if err != nil || w.Name != "Test World" {
		t.Fatalf("restore: %v %v", err, w.Name)
	}
}

func TestConcurrentFirstOpen(t *testing.T) {
	e := apiEnv(t)
	e.page("Someone", nil)
	fresh := NewWorldManager(e.m.DataDir, RepoOptions{NoDebounce: true}, "")
	if err := fresh.Init(false); err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	app := NewApp(AppOptions{Token: testToken, Manager: fresh})
	defer app.Close()
	e2 := &testEnv{t: t, m: fresh, app: app}
	var wg sync.WaitGroup
	codes := make([]int, 60)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = e2.do("GET", A+"/worlds/tw/pages?mode=author", nil).Code
		}(i)
	}
	wg.Wait()
	for _, c := range codes {
		if c != 200 {
			t.Fatalf("codes: %v", codes)
		}
	}
	fresh.mu.Lock()
	n := len(fresh.repos)
	fresh.mu.Unlock()
	if n != 1 {
		t.Fatalf("repos opened: %d", n)
	}
}

var _ = json.Marshal
