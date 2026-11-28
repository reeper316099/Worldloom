package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorldFolders(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	e := device(t, data, RepoOptions{NoDebounce: true}, 0)
	for _, n := range []string{"Alpha", "Beta", "Gamma"} {
		if r := e.do("POST", A+"/worlds", map[string]any{"name": n}); r.Code != 201 {
			t.Fatalf("create world: %d %s", r.Code, r.Body)
		}
	}
	mk := func(name, parent string) string {
		b := map[string]any{"name": name}
		if parent != "" {
			b["parentId"] = parent
		}
		r := e.do("POST", A+"/folders", b)
		if r.Code != 201 {
			t.Fatalf("create folder %s: %d %s", name, r.Code, r.Body)
		}
		return r.Map()["id"].(string)
	}
	series := mk("Series", "")
	manhwa := mk("Manhwa", series)
	current := mk("Currently reading", manhwa)
	campaigns := mk("Campaigns", "")

	move := func(slug, folder string) res {
		var id any = folder
		if folder == "" {
			id = nil
		}
		return e.do("PUT", A+"/worlds/"+slug+"/folder", map[string]any{"folderId": id})
	}
	if r := move("alpha", current); r.Code != 200 {
		t.Fatalf("move: %d %s", r.Code, r.Body)
	}
	move("beta", campaigns)
	folderOf := func(slug string) any {
		for _, w := range e.do("GET", A+"/worlds", nil).List() {
			if asMap(w)["slug"] == slug {
				return asMap(w)["folder"]
			}
		}
		return "missing"
	}
	if folderOf("alpha") != current || folderOf("beta") != campaigns || folderOf("gamma") != nil {
		t.Fatalf("summaries: alpha=%v beta=%v gamma=%v", folderOf("alpha"), folderOf("beta"), folderOf("gamma"))
	}
	view := e.do("GET", A+"/folders", nil).Map()
	if len(asSlice(view["folders"])) != 4 || asMap(view["worlds"])["alpha"] != current {
		t.Fatalf("folders view: %v", view)
	}

	// validation
	for name, c := range map[string]struct {
		method, url string
		body        any
		code        int
	}{
		"empty name":      {"POST", A + "/folders", map[string]any{"name": "  "}, 400},
		"unknown parent":  {"POST", A + "/folders", map[string]any{"name": "x", "parentId": "f_nope00"}, 404},
		"cycle":           {"PATCH", A + "/folders/" + series, map[string]any{"parentId": current}, 400},
		"self parent":     {"PATCH", A + "/folders/" + series, map[string]any{"parentId": series}, 400},
		"unknown folder":  {"PUT", A + "/worlds/gamma/folder", map[string]any{"folderId": "f_nope00"}, 404},
		"unknown world":   {"PUT", A + "/worlds/nope/folder", map[string]any{"folderId": series}, 404},
		"traversal world": {"PUT", A + "/worlds/..%2Fx/folder", map[string]any{"folderId": series}, 404},
		"patch missing":   {"PATCH", A + "/folders/f_nope00", map[string]any{"name": "x"}, 404},
	} {
		if r := e.do(c.method, c.url, c.body); r.Code != c.code {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	// depth limit
	parent := current
	var err res
	for i := 0; i < 10; i++ {
		err = e.do("POST", A+"/folders", map[string]any{"name": "deep", "parentId": parent})
		if err.Code != 201 {
			break
		}
		parent = err.Map()["id"].(string)
	}
	if err.Code != 400 || !strings.Contains(err.Body, "deeper than") {
		t.Errorf("depth limit: %d %s", err.Code, err.Body)
	}

	// rename and reparent
	if r := e.do("PATCH", A+"/folders/"+manhwa, map[string]any{"name": "Webtoons", "parentId": ""}); r.Code != 200 || r.Map()["name"] != "Webtoons" || r.Map()["parentId"] != nil {
		t.Fatalf("rename/reparent: %d %s", r.Code, r.Body)
	}

	// deleting a folder moves its contents up and never deletes worlds
	if r := e.do("DELETE", A+"/folders/"+current, nil); r.Code != 204 {
		t.Fatalf("delete folder: %d", r.Code)
	}
	if folderOf("alpha") != manhwa {
		t.Fatalf("alpha should move up to its parent folder, got %v", folderOf("alpha"))
	}
	e.do("DELETE", A+"/folders/"+manhwa, nil)
	if folderOf("alpha") != nil {
		t.Fatalf("alpha should be at the top level, got %v", folderOf("alpha"))
	}
	if n := len(e.do("GET", A+"/worlds", nil).List()); n != 3 {
		t.Fatalf("worlds deleted with folders: %d left", n)
	}
	for _, f := range asSlice(e.do("GET", A+"/folders", nil).Map()["folders"]) {
		if asMap(f)["parentId"] == current || asMap(f)["parentId"] == manhwa {
			t.Errorf("orphaned folder: %v", f)
		}
	}

	// worlds stay flat on disk
	ents, _ := os.ReadDir(filepath.Join(data, "worlds"))
	for _, en := range ents {
		if _, err := os.Stat(filepath.Join(data, "worlds", en.Name(), "world.json")); err != nil {
			t.Errorf("world folder %s moved on disk", en.Name())
		}
	}

	// deleting a world forgets its folder; new worlds can be created straight into a folder
	if r := e.do("DELETE", A+"/worlds/beta?confirm=yes", nil); r.Code != 204 {
		t.Fatalf("delete world: %d", r.Code)
	}
	if _, ok := asMap(e.do("GET", A+"/folders", nil).Map()["worlds"])["beta"]; ok {
		t.Error("deleted world still has a folder")
	}
	if r := e.do("POST", A+"/worlds", map[string]any{"name": "Delta", "folder": campaigns}); r.Code != 201 || folderOf("delta") != campaigns {
		t.Fatalf("create into folder: %d %v", r.Code, folderOf("delta"))
	}

	// persisted across restarts, and locked encrypted worlds keep their folder
	e.do("POST", A+"/worlds/gamma/encryption/enable", map[string]any{"passphrase": "a long passphrase"})
	move("gamma", campaigns)
	e.do("POST", A+"/worlds/gamma/lock", nil)
	e.close()
	e = device(t, data, RepoOptions{NoDebounce: true}, 0)
	if folderOf("delta") != campaigns || folderOf("gamma") != campaigns {
		t.Fatalf("after restart: delta=%v gamma=%v", folderOf("delta"), folderOf("gamma"))
	}
	if b, _ := os.ReadFile(filepath.Join(data, "config", "folders.json")); !strings.Contains(string(b), `"Campaigns"`) {
		t.Fatalf("folders.json: %s", b)
	}
}
