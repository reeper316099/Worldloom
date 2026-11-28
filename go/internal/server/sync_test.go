package server

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSyncBundlesAndFolders(t *testing.T) {
	if testing.Short() {
		t.Skip("multi-device sync scenario")
	}
	root := t.TempDir()
	shared := filepath.Join(root, "shared")
	_ = os.MkdirAll(shared, 0o755)
	opts := RepoOptions{NoDebounce: true}
	devA := device(t, filepath.Join(root, "A"), opts, 0)
	devB := device(t, filepath.Join(root, "B"), opts, 0)
	devA.do("POST", A+"/starter-worlds/the-ashen-ascent/install", nil)
	W := A + "/worlds/the-ashen-ascent"
	BW := A + "/worlds/b-copy"
	export := func(body map[string]any) string { return devA.do("POST", W+"/sync/export", body).Body }
	rawBody := func(d *testEnv, w, ref string) string {
		return d.do("GET", w+"/pages/"+ref+"/raw?mode=author", nil).Map()["body"].(string)
	}
	total := func(d *testEnv, w string) float64 {
		return d.do("GET", w+"/pages?mode=author&limit=1000", nil).Map()["total"].(float64)
	}
	action := func(prev map[string]any, key, val string) any {
		for _, it := range asSlice(prev["items"]) {
			if asMap(it)[key] == val {
				return asMap(it)["action"]
			}
		}
		return nil
	}
	defs := loadLeakDefs(t)

	// export -> import as a new world
	bundle := export(map[string]any{"spoilers": true})
	var bj map[string]any
	_ = json.Unmarshal([]byte(bundle), &bj)
	if bj["format"] != "worldloom-bundle" || bj["includesSpoilers"] != true {
		t.Fatalf("bundle: %.200s", bundle)
	}
	r := devB.do("POST", A+"/import/backup", map[string]any{"backup": bj, "name": "B copy"})
	if r.Code != 201 || r.Map()["slug"] != "b-copy" || r.Map()["syncId"] != asMap(bj["origin"])["worldId"] {
		t.Fatalf("import: %d %.300s", r.Code, r.Body)
	}
	if total(devB, BW) != float64(len(defs[0].Pages)) {
		t.Fatalf("pages imported: %v", total(devB, BW))
	}

	// progress is personal
	devA.do("PUT", W+"/progress", map[string]any{"sources": map[string]any{"wn": 222}})
	var b2 map[string]any
	_ = json.Unmarshal([]byte(export(map[string]any{"spoilers": true})), &b2)
	wj, _ := json.Marshal(b2["world"])
	if strings.Contains(string(wj), "222") || asMap(b2["world"])["progress"] != nil {
		t.Fatal("progress shipped")
	}
	devA.do("PUT", W+"/progress", map[string]any{"sources": map[string]any{"wn": 0}})

	// non-overlapping edits merge and are undoable
	devA.do("PATCH", W+"/pages/ashmere", map[string]any{"body": "Ashmere, edited on A."})
	devA.do("POST", W+"/pages", map[string]any{"type": "character", "title": "Only On A", "body": "new on A"})
	devB.do("PATCH", BW+"/pages/keld-pass", map[string]any{"body": "Keld Pass, edited on B."})
	fromA := export(map[string]any{"spoilers": true})
	prev := devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": fromA}).Map()
	if action(prev, "title", "Ashmere") != "update" || action(prev, "title", "Only On A") != "add" || action(prev, "title", "Keld Pass") != "keep-local" || asMap(prev["counts"])["conflict"] != nil {
		t.Fatalf("preview: %v", prev["counts"])
	}
	if strings.Contains(rawBody(devB, BW, "ashmere"), "edited on A") {
		t.Fatal("preview wrote")
	}
	ap := devB.do("POST", BW+"/sync/apply", map[string]any{"bundle": fromA})
	if ap.Code != 200 || rawBody(devB, BW, "ashmere") != "Ashmere, edited on A." || rawBody(devB, BW, "keld-pass") != "Keld Pass, edited on B." || devB.do("GET", BW+"/pages/only-on-a?mode=author", nil).Code != 200 {
		t.Fatalf("apply: %d %.300s", ap.Code, ap.Body)
	}
	bk, _ := os.ReadDir(filepath.Join(root, "B", "backups", "b-copy"))
	pre := false
	for _, f := range bk {
		pre = pre || strings.Contains(f.Name(), "pre-sync")
	}
	if !pre {
		t.Fatal("no pre-sync backup")
	}
	again := asMap(devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": fromA}).Map()["counts"])
	if again["update"] != nil || again["add"] != nil {
		t.Fatalf("re-merge not a no-op: %v", again)
	}
	if devB.do("POST", BW+"/tx/"+ap.Map()["txId"].(string)+"/undo", nil).Code != 200 || devB.do("GET", BW+"/pages/only-on-a?mode=author", nil).Code != 404 || strings.Contains(rawBody(devB, BW, "ashmere"), "edited on A") {
		t.Fatal("undo sync")
	}

	// real conflicts never lose text
	devB.do("POST", BW+"/sync/apply", map[string]any{"bundle": export(map[string]any{"spoilers": true})})
	devA.do("PATCH", W+"/pages/cinder-guild", map[string]any{"body": "Guild, A version."})
	time.Sleep(15 * time.Millisecond)
	devB.do("PATCH", BW+"/pages/cinder-guild", map[string]any{"body": "Guild, B version."})
	fromA = export(map[string]any{"spoilers": true})
	if a := action(devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": fromA}).Map(), "title", "Cinder Guild"); a != "conflict" {
		t.Fatalf("conflict: %v", a)
	}
	devB.do("POST", BW+"/sync/apply", map[string]any{"bundle": fromA})
	if rawBody(devB, BW, "cinder-guild") != "Guild, B version." {
		t.Fatal("newer edit lost")
	}
	var copySlug string
	for _, it := range asSlice(devB.do("GET", BW+"/pages?mode=author&limit=1000", nil).Map()["items"]) {
		if strings.HasPrefix(asMap(it)["title"].(string), "Cinder Guild (conflict") {
			copySlug = asMap(it)["slug"].(string)
		}
	}
	cp := devB.do("GET", BW+"/pages/"+copySlug+"/raw?mode=author", nil).Map()
	if copySlug == "" || cp["body"] != "Guild, A version." || cp["status"] != "draft" || !contains(toStrings(cp["tags"]), "sync-conflict") {
		t.Fatalf("conflict copy: %v", cp)
	}
	devB.do("PATCH", BW+"/pages/ashmere", map[string]any{"body": "B again"})
	devA.do("PATCH", W+"/pages/ashmere", map[string]any{"body": "A again"})
	r2 := export(map[string]any{"spoilers": true})
	before := total(devB, BW)
	devB.do("POST", BW+"/sync/apply", map[string]any{"bundle": r2, "resolution": "remote"})
	if rawBody(devB, BW, "ashmere") != "A again" || total(devB, BW) != before {
		t.Fatal("remote resolution")
	}

	// deletions are respected
	x := devA.do("POST", W+"/pages", map[string]any{"type": "character", "title": "Doomed", "body": "x"}).Map()
	devB.do("POST", BW+"/sync/apply", map[string]any{"bundle": export(map[string]any{"spoilers": true})})
	if devB.do("GET", BW+"/pages/doomed?mode=author", nil).Code != 200 {
		t.Fatal("doomed not synced")
	}
	devB.do("DELETE", BW+"/pages/doomed", nil)
	if a := action(devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": export(map[string]any{"spoilers": true})}).Map(), "id", x["id"].(string)); a != "skip" {
		t.Fatalf("deleted page action: %v", a)
	}

	// same-titled pages are added, not overwritten
	devA.do("POST", W+"/pages", map[string]any{"type": "character", "title": "Twin", "body": "A twin"})
	devB.do("POST", BW+"/pages", map[string]any{"type": "character", "title": "Twin", "body": "B twin"})
	devB.do("POST", BW+"/sync/apply", map[string]any{"bundle": export(map[string]any{"spoilers": true})})
	titles := titlesOf(devB.do("GET", BW+"/pages?mode=author&limit=1000", nil).Map()["items"])
	if !contains(titles, "Twin") || !contains(titles, "Twin (from sync)") {
		t.Fatal("twin titles")
	}

	// spoiler-free bundles
	devA.do("PUT", W+"/progress", map[string]any{"sources": map[string]any{"wn": 0, "adapt": 0, "recap": 0}, "showAll": false})
	text := export(map[string]any{"spoilers": false})
	for _, s := range defs[0].Secrets {
		if strings.Contains(text, s) {
			t.Errorf("spoiler-free bundle leaked %q", s)
		}
	}
	pv := devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": text}).Map()
	if pv["includesSpoilers"] != false {
		t.Fatal("includesSpoilers")
	}
	for _, it := range asSlice(pv["items"]) {
		if a := asMap(it)["action"]; a == "update" || a == "conflict" {
			t.Fatalf("spoiler-free bundle would overwrite: %v", it)
		}
	}
	k := rawBody(devB, BW, "kael-marrow")
	devB.do("POST", BW+"/sync/apply", map[string]any{"bundle": text})
	if rawBody(devB, BW, "kael-marrow") != k {
		t.Fatal("spoiler-free bundle overwrote")
	}

	// sealed bundles
	sealed := export(map[string]any{"spoilers": true, "passphrase": "share secret 1"})
	var sj map[string]any
	_ = json.Unmarshal([]byte(sealed), &sj)
	if sj["format"] != "worldloom-sealed" || strings.Contains(sealed, "Kael Marrow") {
		t.Fatal("not sealed")
	}
	if asMap(devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": sealed}).Map()["error"])["code"] != "bundle_passphrase_required" {
		t.Fatal("passphrase required")
	}
	if devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": sealed, "passphrase": "nope nope"}).Code != 401 || devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": sealed, "passphrase": "share secret 1"}).Code != 200 {
		t.Fatal("sealed passphrase")
	}
	d := sj["data"].(string)
	sj["data"] = d[:len(d)-8] + "AAAAAAAA"
	tampered, _ := json.Marshal(sj)
	if devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": string(tampered), "passphrase": "share secret 1"}).Code != 401 {
		t.Fatal("tamper accepted")
	}
	for _, bad := range []string{"not json", "{}", `{"format":"worldloom-bundle","version":1,"origin":{"worldId":"x"},"pages":[{"id":1}]}`} {
		if r := devB.do("POST", BW+"/sync/preview", map[string]any{"bundle": bad}); r.Code != 400 {
			t.Errorf("junk %q: %d %s", bad, r.Code, r.Body)
		}
	}

	// folder sync
	first := devA.do("POST", W+"/sync/folder", map[string]any{"path": shared, "apply": true})
	if first.Code != 200 || first.Map()["wrote"] != true {
		t.Fatalf("push: %d %s", first.Code, first.Body)
	}
	files := devA.do("GET", A+"/sync/folder-files?path="+url.QueryEscape(shared), nil).List()
	if len(files) != 1 || asMap(files[0])["name"] != "The Ashen Ascent" {
		t.Fatalf("files: %v", files)
	}
	devC := device(t, filepath.Join(root, "C"), opts, 0)
	if j := devC.do("POST", A+"/sync/join", map[string]any{"path": shared, "file": asMap(files[0])["file"], "name": "Joined"}); j.Code != 201 {
		t.Fatalf("join: %d %s", j.Code, j.Body)
	}
	WC := A + "/worlds/joined"
	if total(devC, WC) != total(devA, W) {
		t.Fatal("joined page count")
	}
	devC.do("PATCH", WC+"/pages/ashmere", map[string]any{"body": "Edited on C."})
	if devC.do("POST", WC+"/sync/folder", map[string]any{"path": shared, "apply": true}).Map()["wrote"] != true {
		t.Fatal("C push")
	}
	devA.do("PATCH", W+"/pages/keld-pass", map[string]any{"body": "Edited on A."})
	pulled := devA.do("POST", W+"/sync/folder", map[string]any{"path": shared, "apply": true}).Map()
	if asMap(asMap(pulled["plan"])["counts"])["update"] != float64(1) || rawBody(devA, W, "ashmere") != "Edited on C." {
		t.Fatalf("A pull: %v", asMap(pulled["plan"])["counts"])
	}
	devC.do("POST", WC+"/sync/folder", map[string]any{"path": shared, "apply": true})
	if rawBody(devC, WC, "keld-pass") != "Edited on A." {
		t.Fatal("C pull")
	}

	// preview writes nothing
	ents, _ := os.ReadDir(shared)
	sf := filepath.Join(shared, ents[0].Name())
	beforeFile, _ := os.ReadFile(sf)
	devA.do("PATCH", W+"/pages/ashmere", map[string]any{"body": "preview only"})
	if devA.do("POST", W+"/sync/folder", map[string]any{"path": shared, "apply": false}).Map()["wrote"] != false {
		t.Fatal("preview wrote")
	}
	if afterFile, _ := os.ReadFile(sf); string(afterFile) != string(beforeFile) {
		t.Fatal("file changed by preview")
	}

	// path validation
	for _, c := range []struct {
		u    string
		body map[string]any
	}{
		{W + "/sync/folder", map[string]any{"path": "relative/dir", "apply": true}},
		{W + "/sync/folder", map[string]any{"path": filepath.Join(root, "nope"), "apply": true}},
		{A + "/sync/join", map[string]any{"path": shared, "file": "../../etc/passwd"}},
		{A + "/sync/join", map[string]any{"path": shared, "file": "x.txt"}},
	} {
		if r := devA.do("POST", c.u, c.body); r.Code != 400 {
			t.Errorf("%s %v: %d", c.u, c.body, r.Code)
		}
	}

	// encrypted worlds require sealed sync files
	devD := device(t, filepath.Join(root, "D"), opts, 0)
	devD.do("POST", A+"/worlds", map[string]any{"name": "Private", "slug": "private"})
	devD.do("POST", A+"/worlds/private/pages", map[string]any{"type": "character", "title": "Hidden Person", "body": "MARKER-ENC-SYNC"})
	devD.do("POST", A+"/worlds/private/encryption/enable", map[string]any{"passphrase": "a long passphrase"})
	encDir := filepath.Join(root, "shared-enc")
	_ = os.MkdirAll(encDir, 0o755)
	if devD.do("POST", A+"/worlds/private/sync/folder", map[string]any{"path": encDir, "apply": true}).Code != 400 || devD.do("POST", A+"/worlds/private/sync/export", map[string]any{"spoilers": true}).Code != 400 {
		t.Fatal("unsealed sync of an encrypted world allowed")
	}
	if r := devD.do("POST", A+"/worlds/private/sync/folder", map[string]any{"path": encDir, "apply": true, "passphrase": "bundle pass phrase"}); r.Code != 200 {
		t.Fatalf("sealed folder sync: %d %s", r.Code, r.Body)
	}
	ee, _ := os.ReadDir(encDir)
	content, _ := os.ReadFile(filepath.Join(encDir, ee[0].Name()))
	if strings.Contains(string(content), "MARKER-ENC-SYNC") || strings.Contains(string(content), "Hidden Person") {
		t.Fatal("sync file is plaintext")
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range asSlice(v) {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
