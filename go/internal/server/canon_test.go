package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func canonEnv(t *testing.T) *testEnv {
	e := newEnv(t, "the-ashen-ascent")
	// alias the starter as "w" for brevity
	data := e.m.DataDir
	if err := os.Rename(filepath.Join(data, "worlds", "the-ashen-ascent"), filepath.Join(data, "worlds", "w")); err != nil {
		t.Fatal(err)
	}
	wf := filepath.Join(data, "worlds", "w", "world.json")
	var j map[string]any
	b, _ := os.ReadFile(wf)
	_ = json.Unmarshal(b, &j)
	j["slug"] = "w"
	b, _ = json.Marshal(j)
	_ = os.WriteFile(wf, b, 0o644)
	e.m.dropRepo("the-ashen-ascent")
	return e
}

func (e *testEnv) w(method, u string, body any) res { return e.do(method, A+"/worlds/w"+u, body) }

func findKey(rows []any, key string) map[string]any {
	for _, r := range rows {
		if asMap(r)["key"] == key {
			return asMap(r)
		}
	}
	return nil
}

func TestContinuityCompare(t *testing.T) {
	e := canonEnv(t)
	r := e.w("GET", "/pages/kael-marrow/compare?mode=author&a=wn&b=adapt", nil).Map()
	a, b := asMap(r["a"])["html"].(string), asMap(r["b"])["html"].(string)
	if !strings.Contains(a, "Cinder</a> realm by chapter 100") || !strings.Contains(b, "still only") || strings.Contains(a, "still only") {
		t.Errorf("compare html:\n%s\n---\n%s", a, b)
	}
	tier := findKey(asSlice(r["infobox"]), "tier")
	if tier["a"] != "Cinder" || tier["b"] != "Ember" || tier["differs"] != true {
		t.Errorf("tier: %v", tier)
	}
	if findKey(asSlice(r["infobox"]), "species")["differs"] != false {
		t.Error("species should not differ")
	}

	e.w("PUT", "/progress", map[string]any{"sources": map[string]any{"wn": 10}})
	rr := e.w("GET", "/pages/kael-marrow/compare?mode=reader&a=wn&b=adapt", nil)
	if strings.Contains(rr.Body, "his core is a splinter") || findKey(asSlice(rr.Map()["infobox"]), "tier")["a"] != "???" {
		t.Errorf("reader compare leak: %s", rr.Body)
	}

	e.w("PATCH", "/pages/pell-anwick", map[string]any{"appliesTo": []string{"wn"}})
	for qs, want := range map[string]bool{"&cont=adapt": false, "&cont=wn": true, "": true} {
		if got := e.w("GET", "/pages/pell-anwick?mode=author"+qs, nil).Map()["appliesToSelected"]; got != want {
			t.Errorf("appliesToSelected%s = %v", qs, got)
		}
	}

	v := e.w("GET", "/pages/tamsin-quill?mode=author", nil).Map()["html"].(string)
	if !strings.Contains(v, `class="cite"`) || !strings.Contains(v, `title="Web Novel ch 52"`) {
		t.Errorf("citations: %s", v)
	}
	theory := false
	for _, c := range asSlice(e.w("GET", "/pages/sable?mode=author", nil).Map()["claims"]) {
		theory = theory || asMap(c)["kind"] == "theory" && asMap(c)["cited"] == false
	}
	if !theory {
		t.Error("expected an uncited theory claim")
	}
}

func TestCanonIntegrity(t *testing.T) {
	e := canonEnv(t)
	sources := e.w("GET", "/sources?mode=author", nil).List()
	s0 := asMap(sources[0])
	bad := map[string]any{}
	for k, v := range s0 {
		bad[k] = v
	}
	bad["continuityId"] = "nope"
	if r := e.w("PUT", "/sources", []any{bad}); r.Code != 400 {
		t.Errorf("bad source continuity: %d %s", r.Code, r.Body)
	}
	arcs := e.w("GET", "/arcs?mode=author", nil).List()
	withRanges := func(rg map[string]any) []any {
		a := map[string]any{}
		for k, v := range asMap(arcs[0]) {
			a[k] = v
		}
		a["ranges"] = rg
		return []any{a}
	}
	if r := e.w("PUT", "/arcs", withRanges(map[string]any{"wn": map[string]any{"from": 9, "to": 2}})); r.Code != 400 {
		t.Errorf("inverted range: %d", r.Code)
	}
	if r := e.w("PUT", "/arcs", withRanges(map[string]any{"ghost": map[string]any{"from": 1, "to": 2}})); r.Code != 400 {
		t.Errorf("ghost source: %d", r.Code)
	}
	if r := e.w("PUT", "/continuities", []any{}); r.Code != 400 {
		t.Errorf("no continuities: %d", r.Code)
	}

	without := func(list []any, id string) []any {
		var out []any
		for _, x := range list {
			if asMap(x)["id"] != id {
				out = append(out, x)
			}
		}
		return out
	}
	r := e.w("PUT", "/sources", without(sources, "wn"))
	if r.Code != 409 || !regexp.MustCompile(`referenced by \d+ page`).MatchString(asMap(r.Map()["error"])["message"].(string)) {
		t.Errorf("remove used source: %d %s", r.Code, r.Body)
	}
	conts := e.w("GET", "/continuities?mode=author", nil).List()
	if r := e.w("PUT", "/continuities", without(conts, "adapt")); r.Code != 409 {
		t.Errorf("remove used continuity: %d", r.Code)
	}
	if r := e.w("PUT", "/arcs", without(arcs, "a4")); r.Code != 409 {
		t.Errorf("remove used arc: %d %s", r.Code, r.Body)
	}

	// cascade
	e.w("PUT", "/progress", map[string]any{"sources": map[string]any{"recap": 3}})
	if r := e.w("PUT", "/sources", without(sources, "recap")); r.Code != 200 {
		t.Fatalf("remove unused source: %d %s", r.Code, r.Body)
	}
	for _, a := range e.w("GET", "/arcs?mode=author", nil).List() {
		if _, ok := asMap(asMap(a)["ranges"])["recap"]; ok {
			t.Error("arc range not cascaded")
		}
	}
	if _, ok := asMap(e.w("GET", "/progress", nil).Map()["sources"])["recap"]; ok {
		t.Error("progress not cascaded")
	}

	// exactly one primary
	var none []any
	for _, c := range conts {
		m := map[string]any{}
		for k, v := range asMap(c) {
			m[k] = v
		}
		m["isPrimary"] = false
		none = append(none, m)
	}
	rr := e.w("PUT", "/continuities", none)
	n := 0
	for _, c := range rr.List() {
		if asMap(c)["isPrimary"] == true {
			n++
		}
	}
	if n != 1 {
		t.Errorf("primaries: %d %s", n, rr.Body)
	}
	var all []any
	for _, c := range rr.List() {
		m := asMap(c)
		m["isPrimary"] = true
		all = append(all, m)
	}
	if e.w("PUT", "/continuities", all).Code != 400 {
		t.Error("two primaries must be rejected")
	}
}
