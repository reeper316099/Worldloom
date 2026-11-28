package shared

import (
	"encoding/json"
	"testing"
	"testing/quick"
)

var arcs = []Arc{
	{ID: "a1", Name: "One", Order: 1, Ranges: map[string]Range{"wn": {1, 50}, "an": {1, 5}}},
	{ID: "a2", Name: "Two", Order: 2, Ranges: map[string]Range{"wn": {51, 100}, "an": {6, 10}}},
}

func ctx(p Progress) RevealContext {
	p.Normalize()
	return RevealContext{Progress: p, Arcs: arcs, PrimarySourceIDs: []string{"wn"}}
}
func src(id string, at float64) *Reveal { return &Reveal{SourceID: id, At: at} }

func TestAppName(t *testing.T) {
	if AppName != "Worldloom" {
		t.Fatal(AppName)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Héllo, World!": "hello-world", "***": "untitled", "  A  B  ": "a-b", "Kael's other half?": "kael-s-other-half"} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q)=%q want %q", in, got, want)
		}
	}
	if TitleKey("  Great_Sage  ") != "great sage" {
		t.Error(TitleKey("  Great_Sage  "))
	}
}

func TestReveal(t *testing.T) {
	if IsVisible([]*Reveal{src("wn", 1)}, ctx(Progress{}), "") {
		t.Error("unknown progress must hide")
	}
	if !IsVisible(nil, ctx(Progress{}), "") {
		t.Error("no gates = visible")
	}
	c10 := ctx(Progress{Sources: map[string]float64{"wn": 10}})
	if !IsVisible([]*Reveal{src("wn", 10)}, c10, "") || IsVisible([]*Reveal{src("wn", 11)}, c10, "") {
		t.Error("inclusive gate")
	}
	if IsVisible([]*Reveal{src("wn", 5), src("wn", 20)}, c10, "") {
		t.Error("all ancestors must pass")
	}
	g := []*Reveal{src("wn", 99)}
	if !IsVisible(g, ctx(Progress{ShowAll: true}), "") || !IsVisible(g, ctx(Progress{Revealed: []string{"k"}}), "k") || IsVisible(g, ctx(Progress{Revealed: []string{"k"}}), "z") {
		t.Error("showAll / overrides")
	}
	cp := ctx(Progress{ArcCheckpoint: "a1"})
	checks := []struct {
		r    *Reveal
		want bool
	}{{src("wn", 50), true}, {src("an", 5), false}, {src("an", 1), true}, {&Reveal{ArcID: "a1"}, true}, {&Reveal{ArcID: "a2"}, false}}
	for _, c := range checks {
		if IsVisible([]*Reveal{c.r}, cp, "") != c.want {
			t.Errorf("checkpoint %+v want %v", c.r, c.want)
		}
	}
}

func TestRevealMonotonic(t *testing.T) {
	f := func(at, p, extra uint8) bool {
		g := []*Reveal{src("wn", float64(at))}
		lo := IsVisible(g, ctx(Progress{Sources: map[string]float64{"wn": float64(p)}}), "")
		hi := IsVisible(g, ctx(Progress{Sources: map[string]float64{"wn": float64(p) + float64(extra)}}), "")
		return !lo || hi
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 2000}); err != nil {
		t.Error(err)
	}
}

func TestRevealJSON(t *testing.T) {
	var r Reveal
	if err := json.Unmarshal([]byte(`{"sourceId":"wn","at":120}`), &r); err != nil || r.SourceID != "wn" || r.At != 120 {
		t.Fatal(r, err)
	}
	b, _ := json.Marshal(r)
	if string(b) != `{"at":120,"sourceId":"wn"}` {
		t.Error(string(b))
	}
	if err := json.Unmarshal([]byte(`{"x":1}`), &r); err == nil {
		t.Error("invalid reveal accepted")
	}
}

func TestPageDefaultsAndValidation(t *testing.T) {
	p, err := Decode[PageMeta]([]byte(`{"id":"p1","type":"character","title":"A","slug":"a","createdAt":"x","updatedAt":"y"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !p.AppliesTo.All || p.Status != "stub" || p.Aliases == nil || p.Fields == nil {
		t.Errorf("defaults not applied: %+v", p)
	}
	if _, err := Decode[PageMeta]([]byte(`{"id":"p1","type":"c","title":"A","slug":"Bad Slug","createdAt":"x","updatedAt":"y"}`)); err == nil {
		t.Error("bad slug accepted")
	}
	w, err := Decode[World]([]byte(`{"name":"W","slug":"w","createdAt":"now"}`))
	if err != nil || w.Accent != "#7c5cff" || w.Progress.ImpliedFloor != "conservative" || w.Theme.ReadingFont != "sans" {
		t.Errorf("world defaults: %+v %v", w, err)
	}
	a, err := Decode[PageMeta]([]byte(`{"id":"p","type":"c","title":"A","slug":"a","appliesTo":["wn"],"createdAt":"x","updatedAt":"y"}`))
	if err != nil || a.AppliesTo.All || !a.AppliesTo.Includes("wn") || a.AppliesTo.Includes("ln") {
		t.Error("appliesTo list", a.AppliesTo, err)
	}
}

func TestCoerce(t *testing.T) {
	mx := 10.0
	tr := true
	defs := []FieldDef{
		{Key: "n", Type: "number", Max: &mx}, {Key: "b", Type: "boolean"}, {Key: "s", Type: "select", Options: []string{"x", "y"}},
		{Key: "m", Type: "multiselect", Options: []string{"a", "b"}}, {Key: "r", Type: "relation", Multiple: &tr}, {Key: "t", Type: "text"},
	}
	out, err := CoerceFields(defs, map[string]any{"n": "7", "b": "yes", "s": "x", "m": "a, b", "r": []any{"A", " B "}, "t": 5.0, "u": "keep", "empty": ""})
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(out)
	if string(js) != `{"b":true,"empty":"","m":["a","b"],"n":7,"r":["A","B"],"s":"x","t":"5","u":"keep"}` {
		t.Error(string(js))
	}
	for _, bad := range []map[string]any{{"n": "abc"}, {"n": 11.0}, {"b": "maybe"}, {"s": "z"}, {"m": "c"}} {
		if _, err := CoerceFields(defs, bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	w, err := CoerceField(defs[0], map[string]any{"value": "3", "byContinuity": map[string]any{"ln": "4"}, "reveal": map[string]any{"sourceId": "wn", "at": 1.0}})
	if err != nil {
		t.Fatal(err)
	}
	wm := w.(map[string]any)
	if wm["value"] != 3.0 || wm["byContinuity"].(map[string]any)["ln"] != 4.0 || wm["reveal"] == nil {
		t.Error("wrapped coercion", wm)
	}
}
