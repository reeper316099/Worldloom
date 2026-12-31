package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func card(t *testing.T, e *testEnv, slug string) map[string]any {
	t.Helper()
	for _, v := range e.do("GET", A+"/worlds", nil).List() {
		if m := asMap(v); m["slug"] == slug {
			return m
		}
	}
	t.Fatalf("no card for %s", slug)
	return nil
}

// The library draws its cards without opening (reading and indexing) any world.
func TestLibraryDoesNotOpenWorlds(t *testing.T) {
	const slug = "the-ashen-ascent"
	data := filepath.Join(t.TempDir(), "data")
	e := device(t, data, RepoOptions{NoDebounce: true}, 0)
	if r := e.do("POST", A+"/starter-worlds/"+slug+"/install", nil); r.Code != 201 {
		t.Fatalf("install: %d %s", r.Code, r.Body)
	}
	open := card(t, e, slug)
	e.close()
	cache := filepath.Join(data, "config", "summaries.json")

	// with nothing remembered: name and page count at once, completeness left out
	if err := os.Remove(cache); err != nil {
		t.Fatal(err)
	}
	e = device(t, data, RepoOptions{NoDebounce: true}, 0)
	c := card(t, e, slug)
	if e.m.openRepo(slug) != nil {
		t.Fatal("listing opened the world")
	}
	if c["name"] != open["name"] || c["accent"] != open["accent"] || c["pageCount"] != open["pageCount"] {
		t.Fatalf("closed card: %v, open card: %v", c, open)
	}
	if _, ok := c["completeness"]; ok {
		t.Fatalf("completeness should be unknown: %v", c)
	}

	// opening it and closing the app remembers the numbers
	if _, err := e.m.Get(slug); err != nil {
		t.Fatal(err)
	}
	e.close()
	e = device(t, data, RepoOptions{NoDebounce: true}, 0)
	c = card(t, e, slug)
	if e.m.openRepo(slug) != nil {
		t.Fatal("listing opened the world")
	}
	for _, k := range []string{"pageCount", "completeness", "lastEdited"} {
		if c[k] != open[k] {
			t.Errorf("%s: remembered %v, open %v", k, c[k], open[k])
		}
	}

	// a page added outside the app shows up in the count without opening anything
	// (a copy of a real page with a new identity, so it is a complete page file)
	pages := filepath.Join(data, "worlds", slug, "pages", "character")
	raw, err := os.ReadFile(filepath.Join(pages, "kael-marrow.md"))
	if err != nil {
		t.Fatal(err)
	}
	copied := strings.NewReplacer("id: st_character_kael-marrow", "id: added_by_hand", "slug: kael-marrow", "slug: added-by-hand", "title: Kael Marrow", "title: Added by hand").Replace(string(raw))
	if err := os.WriteFile(filepath.Join(pages, "added-by-hand.md"), []byte(copied), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := card(t, e, slug)["pageCount"].(float64); got != open["pageCount"].(float64)+1 {
		t.Errorf("page count after adding a file: %v", got)
	}

	// encrypting removes what was remembered about the world
	if r := e.do("POST", A+"/worlds/"+slug+"/encryption/enable", map[string]any{"passphrase": "a long passphrase", "label": "Vault"}); r.Code != 200 {
		t.Fatalf("encrypt: %d %s", r.Code, r.Body)
	}
	card(t, e, slug)
	if b, _ := os.ReadFile(cache); strings.Contains(string(b), slug) {
		t.Errorf("encrypted world still in the cache: %s", b)
	}
}

func TestWorldSizes(t *testing.T) {
	data := t.TempDir()
	e := device(t, data, RepoOptions{NoDebounce: true}, 0)
	defer e.close()
	const slug = "the-ashen-ascent"
	if r := e.do("POST", A+"/starter-worlds/"+slug+"/install", nil); r.Code != 201 {
		t.Fatalf("install: %d %s", r.Code, r.Body)
	}

	before := card(t, e, slug)
	size := before["sizeBytes"].(float64)
	if size <= 0 {
		t.Fatalf("size of an installed world: %v", size)
	}

	// a file added to the world, and a backup of it, each show up by exactly their length
	write := func(dir string, n int) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "size-probe.bin"), make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(data, "worlds", slug, "assets"), 5000)
	write(filepath.Join(data, "backups", slug), 700)
	after := card(t, e, slug)
	if got := after["sizeBytes"].(float64) - size; got != 5000 {
		t.Errorf("world folder grew by %v, want 5000", got)
	}
	if got := after["backupBytes"].(float64) - before["backupBytes"].(float64); got != 700 {
		t.Errorf("backups grew by %v, want 700", got)
	}
}
