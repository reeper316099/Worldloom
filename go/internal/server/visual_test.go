package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/worldloom/internal/shared"
)

func TestVisualTools(t *testing.T) {
	e := newEnv(t, "the-ashen-ascent")
	W := A + "/worlds/the-ashen-ascent"
	w := func(m, u string, b any) res { return e.do(m, W+u, b) }
	progress := func(wn float64, showAll bool) {
		w("PUT", "/progress", map[string]any{"sources": map[string]any{"wn": wn, "adapt": 0, "recap": 0}, "showAll": showAll})
	}
	pid := pageIDOf

	// graph
	progress(60, false)
	g := w("GET", "/graph?mode=reader", nil).Map()
	kinds := toStrings(g["kinds"])
	if len(asSlice(g["nodes"])) <= 10 || !contains(kinds, "ally") || !contains(kinds, "enemy") || !contains(kinds, "master_student") {
		t.Errorf("graph: %d nodes, kinds %v", len(asSlice(g["nodes"])), kinds)
	}
	for _, n := range asSlice(w("GET", "/graph?mode=reader&types=character", nil).Map()["nodes"]) {
		if asMap(n)["type"] != "character" {
			t.Error("type filter")
		}
	}
	for _, ed := range asSlice(w("GET", "/graph?mode=reader&kinds=rival", nil).Map()["edges"]) {
		if asMap(ed)["kind"] != "rival" {
			t.Error("kind filter")
		}
	}
	one := asSlice(w("GET", "/graph?mode=reader&focus=ilex-thorne&hops=1", nil).Map()["nodes"])
	two := asSlice(w("GET", "/graph?mode=reader&focus=ilex-thorne&hops=2", nil).Map()["nodes"])
	var oneIDs []string
	for _, n := range one {
		oneIDs = append(oneIDs, asMap(n)["id"].(string))
	}
	if len(one) >= len(two) || !contains(oneIDs, pid("character", "Ilex Thorne")) {
		t.Errorf("focus hops: %d vs %d", len(one), len(two))
	}

	// time-bounded edges
	progress(0, true)
	has := func(arc string) bool {
		for _, ed := range asSlice(w("GET", "/graph?mode=reader&arc="+arc, nil).Map()["edges"]) {
			m := asMap(ed)
			if m["origin"] == "explicit" && m["from"] == pid("character", "Dovan Reth") && m["to"] == pid("character", "Lady Corvane") {
				return true
			}
		}
		return false
	}
	if !has("a2") || !has("a4") || has("a5") {
		t.Error("time-bounded edge")
	}
	progress(0, false)

	// a few hundred extra nodes
	rp, _ := e.m.Get("the-ashen-ascent")
	var ids []string
	for i := 0; i < 300; i++ {
		f := map[string]any{}
		if i > 0 {
			f["allies"] = []any{fmt.Sprintf("Perf %d", i/2), fmt.Sprintf("Perf %d", (i*7)%i)}
		}
		title, status, typ := fmt.Sprintf("Perf %d", i), "draft", "character"
		p, err := rp.Create(PageInput{Type: &typ, Title: &title, Status: &status, Fields: f}, false)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	start := time.Now()
	if n := len(asSlice(w("GET", "/graph?mode=author", nil).Map()["nodes"])); n < 300 {
		t.Errorf("graph nodes: %d", n)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Errorf("graph took %v", d)
	}
	if _, err := rp.BulkDelete(ids); err != nil {
		t.Fatal(err)
	}

	// tree & breadcrumbs
	progress(60, false)
	tr := w("GET", "/tree?mode=reader&field=region&type=location", nil).Map()
	var verrow map[string]any
	for _, r := range asSlice(tr["roots"]) {
		if asMap(r)["title"] == "Verrow" {
			verrow = asMap(r)
		}
	}
	kids := titlesOf(verrow["children"])
	if !contains(kids, "Ashmere") || !contains(kids, "Keld Pass") {
		t.Errorf("verrow children: %v", kids)
	}
	ms := asSlice(w("GET", "/tree?mode=reader&kind=master_student", nil).Map()["roots"])
	if asMap(ms[0])["title"] != "Orrin Vale" || asMap(asSlice(asMap(ms[0])["children"])[0])["title"] != "Kael Marrow" {
		t.Errorf("master/student tree: %v", ms[0])
	}
	if w("GET", "/tree?mode=reader", nil).Code != 400 {
		t.Error("tree without field/kind")
	}
	if bc := titlesOf(w("GET", "/pages/the-sunken-forge?mode=reader", nil).Map()["breadcrumbs"]); strings.Join(bc, ">") != "Verrow>Ashmere" {
		t.Errorf("breadcrumbs: %v", bc)
	}

	// timeline
	progress(130, false)
	tl := w("GET", "/timeline?mode=reader", nil).Map()
	var tracks []string
	for _, x := range asSlice(tl["tracks"]) {
		tracks = append(tracks, asMap(x)["id"].(string))
	}
	evTitles := func(m map[string]any) []string { return titlesOf(m["events"]) }
	var arcIDs []string
	for _, a := range asSlice(tl["arcs"]) {
		arcIDs = append(arcIDs, asMap(a)["id"].(string))
	}
	if strings.Join(tracks, ",") != "wn,adapt" || !contains(evTitles(tl), "Orrin retires to Ashmere") || contains(evTitles(tl), "Orrin Vale falls at Keld Pass") || !contains(arcIDs, "a3") {
		t.Errorf("timeline at 130: %v %v %v", tracks, evTitles(tl), arcIDs)
	}
	progress(145, false)
	tl = w("GET", "/timeline?mode=reader&cont=wn", nil).Map()
	if !contains(evTitles(tl), "Orrin Vale falls at Keld Pass") || contains(evTitles(tl), "Orrin retires to Ashmere") {
		t.Errorf("timeline wn at 145: %v", evTitles(tl))
	}
	if len(evTitles(w("GET", "/timeline?mode=reader&page=sable", nil).Map())) != 0 {
		t.Error("hidden page focus")
	}
	if got := evTitles(w("GET", "/timeline?mode=reader&arc=a2", nil).Map()); strings.Join(got, "|") != "Kael enters the guild trials|Kael faces Ilex in Lantern Hall" {
		t.Errorf("arc a2 events: %v", got)
	}
	progress(0, false)
	events := append(rp.TimelineEvents(), shared.TimelineEvent{ID: "ev-x", Title: "Plain title", PageIDs: []string{pid("item", "Crown of Ash")}, Order: 1})
	if _, err := rp.SetTimeline(events); err != nil {
		t.Fatal(err)
	}
	idsOf := func(m map[string]any) []string {
		var out []string
		for _, x := range asSlice(m["events"]) {
			out = append(out, asMap(x)["id"].(string))
		}
		return out
	}
	if contains(idsOf(w("GET", "/timeline?mode=reader", nil).Map()), "ev-x") || !contains(idsOf(w("GET", "/timeline?mode=author", nil).Map()), "ev-x") {
		t.Error("event mentioning a hidden page")
	}
	if w("PUT", "/timeline/events", []any{map[string]any{"id": "a", "title": "x", "order": 1, "pageIds": []string{"nope"}}}).Code != 400 {
		t.Error("bad event accepted")
	}

	// tier ladders
	where := func(l map[string]any, id string) any {
		for _, tier := range asSlice(l["tiers"]) {
			for _, en := range asSlice(asMap(tier)["entries"]) {
				if asMap(en)["id"] == id {
					return asMap(tier)["name"]
				}
			}
		}
		return nil
	}
	tierNames := func(l map[string]any) []string {
		var out []string
		for _, x := range asSlice(l["tiers"]) {
			out = append(out, asMap(x)["name"].(string))
		}
		return out
	}
	progress(60, false)
	lad := w("GET", "/tiers/tempering/ladder?mode=reader", nil).Map()
	if contains(tierNames(lad), "Zenith") || where(lad, pid("character", "Orrin Vale")) != "Pyre" || where(lad, pid("character", "Kael Marrow")) != nil {
		t.Errorf("ladder: %v", tierNames(lad))
	}
	progress(0, true)
	var hist []any
	for _, arc := range []string{"a1", "a2", "a3"} {
		hist = append(hist, where(w("GET", "/tiers/tempering/ladder?mode=reader&arc="+arc, nil).Map(), pid("character", "Kael Marrow")))
	}
	if fmt.Sprint(hist) != "[Spark Ember Cinder]" {
		t.Errorf("history: %v", hist)
	}
	adapt := w("GET", "/tiers/tempering/ladder?mode=reader&cont=adapt", nil).Map()
	if where(adapt, pid("character", "Kael Marrow")) != "Ember" || !contains(tierNames(adapt), "Zenith") {
		t.Error("adapt ladder")
	}
	if w("GET", "/tiers/nope/ladder", nil).Code != 404 {
		t.Error("unknown tier system")
	}

	// multi compare
	c := w("GET", "/compare?mode=reader&ids="+pid("character", "Kael Marrow")+","+pid("character", "Ilex Thorne")+","+pid("character", "Orrin Vale"), nil).Map()
	if len(asSlice(c["pages"])) != 3 || findKey(asSlice(c["rows"]), "species")["differs"] != false || !contains(toStrings(asMap(asMap(c["byField"])["abilities"])["shared"]), "Ember Step") || asMap(asMap(asSlice(c["tiers"])[0])["placements"])[pid("character", "Orrin Vale")] != "Pyre" {
		t.Errorf("compare: %v", c)
	}
	progress(0, false)
	hidden := w("GET", "/compare?mode=reader&ids="+pid("character", "Sable")+","+pid("character", "Kael Marrow"), nil)
	sableHidden := false
	for _, p := range asSlice(hidden.Map()["pages"]) {
		sableHidden = sableHidden || asMap(p)["id"] == pid("character", "Sable") && asMap(p)["hidden"] == true
	}
	if !sableHidden || strings.Contains(hidden.Body, "Hollow Flame") {
		t.Error("compare leak")
	}

	// boards
	board := map[string]any{"name": "Strongest", "tiers": []any{map[string]any{"id": "s", "label": "S", "color": "#f00"}, map[string]any{"id": "a", "label": "A", "color": "#0f0"}},
		"placements": map[string]any{"s": []string{pid("character", "Orrin Vale")}, "a": []string{}}, "pool": []string{pid("character", "Mira Ashgrove")},
		"context": map[string]any{"arcId": "a3", "note": "end of arc 3"}}
	if r := w("PUT", "/boards/strongest?mode=reader", board); r.Code != 200 {
		t.Fatalf("board put: %d %s", r.Code, r.Body)
	}
	if asMap(asMap(w("GET", "/boards/strongest?mode=reader", nil).Map()["items"])[pid("character", "Orrin Vale")])["title"] != "Orrin Vale" {
		t.Error("board items")
	}
	if first := asMap(w("GET", "/boards?mode=reader", nil).List()[0]); first["id"] != "strongest" || first["items"] != float64(2) {
		t.Errorf("board list: %v", first)
	}
	bad := map[string]any{}
	for k, v := range board {
		bad[k] = v
	}
	bad["pool"] = []string{"nope"}
	if w("PUT", "/boards/bad?mode=reader", bad).Code != 400 || w("GET", "/boards/..%2Fx", nil).Code != 404 {
		t.Error("board validation")
	}
	hiddenID := pid("character", "Sable")
	mixed := map[string]any{}
	for k, v := range board {
		mixed[k] = v
	}
	mixed["name"], mixed["placements"], mixed["pool"] = "Mixed", map[string]any{"s": []string{pid("character", "Orrin Vale"), hiddenID}, "a": []string{}}, []string{}
	w("PUT", "/boards/mixed?mode=author", mixed)
	asReader := w("GET", "/boards/mixed?mode=reader", nil).Map()
	if s := toStrings(asMap(asReader["placements"])["s"]); strings.Join(s, ",") != pid("character", "Orrin Vale") {
		t.Fatalf("reader board: %v", s)
	}
	asReader["placements"] = map[string]any{"s": []string{}, "a": asMap(asReader["placements"])["s"]}
	w("PUT", "/boards/mixed?mode=reader", asReader)
	author := asMap(w("GET", "/boards/mixed?mode=author", nil).Map()["placements"])
	if strings.Join(toStrings(author["a"]), ",") != pid("character", "Orrin Vale") || strings.Join(toStrings(author["s"]), ",") != hiddenID {
		t.Errorf("hidden placement dropped: %v", author)
	}
	if w("DELETE", "/boards/mixed", nil).Code != 204 {
		t.Error("delete board")
	}
}
