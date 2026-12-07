package server

import (
	"github.com/reeper316099/worldloom/internal/shared"
	"strings"
	"testing"
)

func TestWorldHomeSettings(t *testing.T) {
	e := newEnv(t)
	rp, err := e.m.Create(CreateWorldInput{Name: "Home check"})
	if err != nil {
		t.Fatal(err)
	}
	w := rp.World()
	w.Featured = make([]string, shared.MaxFeatured+1)
	if err := w.Validate(); err == nil {
		t.Error("too many pinned pages should be rejected")
	}
}

func TestWorldCategoriesAndTags(t *testing.T) {
	e := newEnv(t)
	r := e.do("POST", A+"/worlds", map[string]any{"name": "Show", "category": " TV show ", "icon": "📺", "tags": []string{"sci-fi", " #Rewatch ", "SCI-FI", ""}})
	if r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	sum := func() map[string]any { return asMap(e.do("GET", A+"/worlds", nil).List()[0]) }
	s := sum()
	if s["category"] != "TV show" || s["icon"] != "📺" || strings.Join(toStrings(s["tags"]), "|") != "sci-fi|Rewatch" {
		t.Fatalf("summary: %v", s)
	}
	if r := e.do("PATCH", A+"/worlds/show", map[string]any{"category": "Game", "tags": []string{"rpg"}}); r.Code != 200 {
		t.Fatalf("patch: %d %s", r.Code, r.Body)
	}
	if s := sum(); s["category"] != "Game" || s["icon"] != "📺" || strings.Join(toStrings(s["tags"]), "|") != "rpg" {
		t.Fatalf("patched: %v", s)
	}
	many := make([]string, 30)
	for i := range many {
		many[i] = "t" + itoa(i)
	}
	for name, body := range map[string]map[string]any{
		"long category": {"category": strings.Repeat("x", 41)},
		"too many tags": {"tags": many},
		"long tag":      {"tags": []string{strings.Repeat("x", 31)}},
		"long icon":     {"icon": strings.Repeat("x", 17)},
	} {
		if r := e.do("PATCH", A+"/worlds/show", body); r.Code != 400 {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	// backups carry the library fields into the new world
	backup := e.do("GET", A+"/worlds/show/export/json?spoilers=1", nil).JSON()
	if r := e.do("POST", A+"/import/backup", map[string]any{"backup": backup, "name": "Copy"}); r.Code != 201 || r.Map()["category"] != "Game" {
		t.Fatalf("import: %d %s", r.Code, r.Body)
	}
}
