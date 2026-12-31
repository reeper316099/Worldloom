package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/reeper316099/worldloom/internal/jsonstore"
)

func backupList(e *testEnv) []map[string]any {
	var out []map[string]any
	for _, v := range e.do("GET", A+"/backups", nil).Map()["backups"].([]any) {
		out = append(out, asMap(v))
	}
	return out
}

func TestRestoreAndCleanBackups(t *testing.T) {
	const slug = "the-ashen-ascent"
	data := t.TempDir()
	e := device(t, data, RepoOptions{NoDebounce: true}, 0)
	defer e.close()
	if r := e.do("POST", A+"/starter-worlds/"+slug+"/install", nil); r.Code != 201 {
		t.Fatalf("install: %d %s", r.Code, r.Body)
	}
	name := card(t, e, slug)["name"].(string)
	pages := card(t, e, slug)["pageCount"]
	if r := e.do("DELETE", A+"/worlds/"+slug+"?confirm=yes", nil); r.Code != 204 {
		t.Fatalf("delete: %d %s", r.Code, r.Body)
	}
	list := backupList(e)
	if len(list) != 1 {
		t.Fatalf("backups after delete: %v", list)
	}
	id := list[0]["id"].(string)
	w := asMap(list[0]["worlds"].([]any)[0])
	if w["name"] != name || w["exists"] != false || list[0]["reason"] != "pre-world-delete" {
		t.Fatalf("entry: %v", list[0])
	}

	// a deleted world comes back under its own slug, and a second restore makes a copy without touching it
	restore := func(id, world string) string {
		r := e.do("POST", A+"/backups/restore", map[string]any{"id": id, "world": world})
		if r.Code != 201 {
			t.Fatalf("restore: %d %s", r.Code, r.Body)
		}
		return r.Map()["slug"].(string)
	}
	if got := restore(id, slug); got != slug {
		t.Fatalf("restored as %q", got)
	}
	if c := card(t, e, slug); c["name"] != name || c["pageCount"] != pages {
		t.Fatalf("restored card: %v", c)
	}
	if got := restore(id, slug); got != slug+"-restored" {
		t.Fatalf("copy restored as %q", got)
	}
	if c := card(t, e, slug+"-restored"); c["name"] != name+" (restored)" || c["pageCount"] != pages {
		t.Fatalf("copy card: %v", c)
	}
	if card(t, e, slug)["name"] != name {
		t.Fatal("restoring a copy changed the original")
	}

	// the whole-library zip made at launch restores one world out of it
	launch := filepath.Join(data, "backups", "launch")
	if _, err := jsonstore.ZipBackup(filepath.Join(data, "worlds"), launch, jsonstore.ZipOptions{Reason: "launch"}); err != nil {
		t.Fatal(err)
	}
	var lib map[string]any
	for _, b := range backupList(e) {
		if b["library"] == true {
			lib = b
		}
	}
	if lib == nil || len(lib["worlds"].([]any)) != 2 {
		t.Fatalf("library backup: %v", lib)
	}
	if got := restore(lib["id"].(string), slug); got != slug+"-restored-2" {
		t.Fatalf("from library: %q", got)
	}

	// only listed zips can be touched
	for _, bad := range []string{"../config/settings.json", "launch/../../config/settings.json", "nope"} {
		if r := e.do("POST", A+"/backups/delete", map[string]any{"id": bad}); r.Code != 404 {
			t.Errorf("delete %q: %d", bad, r.Code)
		}
	}

	// cleaning keeps the newest of each folder, and refuses to keep none
	if _, err := jsonstore.ZipBackup(filepath.Join(data, "worlds", slug), filepath.Join(data, "backups", slug), jsonstore.ZipOptions{Reason: "manual"}); err != nil {
		t.Fatal(err)
	}
	if r := e.do("POST", A+"/backups/prune", map[string]any{"keep": 0}); r.Code != 400 {
		t.Errorf("keep 0: %d", r.Code)
	}
	if r := e.do("POST", A+"/backups/prune", map[string]any{"keep": 1}); r.Code != 200 || r.Map()["removed"].(float64) != 1 {
		t.Fatalf("prune: %d %s", r.Code, r.Body)
	}
	if n := len(backupList(e)); n != 2 {
		t.Fatalf("left %d backups", n)
	}
	if _, err := os.Stat(filepath.Join(data, "backups", filepath.FromSlash(id))); !os.IsNotExist(err) {
		t.Errorf("the older world backup should be gone: %v", err)
	}
}

func TestChooseLookAndEmblem(t *testing.T) {
	const slug = "the-ashen-ascent"
	e := device(t, t.TempDir(), RepoOptions{NoDebounce: true}, 0)
	defer e.close()
	if r := e.do("POST", A+"/starter-worlds/"+slug+"/install", nil); r.Code != 201 {
		t.Fatalf("install: %d %s", r.Code, r.Body)
	}
	set := func(body map[string]any) int { return e.do("PATCH", A+"/worlds/"+slug, body).Code }
	if code := set(map[string]any{"skin": "paper", "emblemShape": "hex", "emblemGlyph": "leaf"}); code != 200 {
		t.Fatalf("choose: %d", code)
	}
	if c := card(t, e, slug); c["skin"] != "paper" || c["emblemShape"] != "hex" || c["emblemGlyph"] != "leaf" {
		t.Fatalf("card: %v", c)
	}
	if code := set(map[string]any{"skin": "neon"}); code != 400 {
		t.Errorf("unknown skin: %d", code)
	}
	if code := set(map[string]any{"skin": "", "emblemShape": "", "emblemGlyph": ""}); code != 200 {
		t.Fatalf("back to automatic: %d", code)
	}
	if c := card(t, e, slug); c["skin"] != nil || c["emblemShape"] != nil {
		t.Fatalf("automatic card: %v", c)
	}
}

func TestRestoreEncryptedWorld(t *testing.T) {
	const slug, pass = "the-ashen-ascent", "correct horse battery"
	e := device(t, t.TempDir(), RepoOptions{NoDebounce: true}, 0)
	defer e.close()
	if r := e.do("POST", A+"/starter-worlds/"+slug+"/install", nil); r.Code != 201 {
		t.Fatalf("install: %d %s", r.Code, r.Body)
	}
	pages := card(t, e, slug)["pageCount"]
	if _, err := e.m.EnableEncryption(slug, pass, "Sealed demo", true); err != nil {
		t.Fatal(err)
	}
	if err := e.m.Remove(slug); err != nil {
		t.Fatal(err)
	}
	list, err := e.m.Backups()
	if err != nil || len(list.Backups) != 1 {
		t.Fatalf("backups: %v %v", list, err)
	}
	b := list.Backups[0]
	if w := b.Worlds[0]; !w.Encrypted || w.Name != "Sealed demo" {
		t.Fatalf("entry shows %+v", w)
	}
	if _, err := e.m.RestoreBackup(b.ID, slug); err != nil {
		t.Fatal(err)
	}
	if c := card(t, e, slug); c["locked"] != true {
		t.Fatalf("restored world should still be locked: %v", c)
	}
	if _, err := e.m.RestoreBackup(b.ID, slug); err == nil {
		t.Fatal("a second copy of an encrypted world should be refused")
	}
	if _, err := e.m.Unlock(slug, pass); err != nil {
		t.Fatal(err)
	}
	if c := card(t, e, slug); c["pageCount"] != pages {
		t.Fatalf("unlocked card: %v", c)
	}
}
