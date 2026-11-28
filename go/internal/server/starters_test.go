package server

import (
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestStarterWorlds(t *testing.T) {
	e := newEnv(t)
	list := e.do("GET", A+"/starter-worlds", nil).List()
	var ids []string
	for _, s := range list {
		ids = append(ids, asMap(s)["id"].(string))
	}
	sort.Strings(ids)
	if strings.Join(ids, ",") != "gloamreach-campaign,the-ashen-ascent" {
		t.Fatalf("starters: %v", ids)
	}
	for _, id := range ids {
		if r := e.do("POST", A+"/starter-worlds/"+id+"/install", map[string]any{}); r.Code != 201 {
			t.Fatalf("install %s: %d", id, r.Code)
		}
	}
	if e.do("POST", A+"/starter-worlds/the-ashen-ascent/install", map[string]any{}).Map()["slug"] != "the-ashen-ascent-2" {
		t.Error("second install slug")
	}
	health := func(slug string) map[string]any {
		return e.do("GET", A+"/worlds/"+slug+"/health-report?mode=author", nil).Map()
	}
	for _, slug := range ids {
		if len(asSlice(health(slug)["fileErrors"])) != 0 {
			t.Errorf("%s file errors: %v", slug, health(slug)["fileErrors"])
		}
	}
	h := health("the-ashen-ascent")
	if h["total"].(float64) < 40 || len(asSlice(h["stubs"])) <= 3 || len(asSlice(h["unsourcedClaims"])) == 0 {
		t.Errorf("series health: total %v", h["total"])
	}
	var red []string
	for _, r := range asSlice(h["redLinks"]) {
		red = append(red, asMap(r)["name"].(string))
	}
	if strings.Join(red, ",") != "Third Lantern" {
		t.Errorf("red links: %v", red)
	}
	wn := e.do("GET", A+"/worlds/the-ashen-ascent/pages/kael-marrow?mode=author&cont=wn", nil).Map()["html"].(string)
	ad := e.do("GET", A+"/worlds/the-ashen-ascent/pages/kael-marrow?mode=author&cont=adapt", nil).Map()["html"].(string)
	if !strings.Contains(wn, "Cinder</a> realm by chapter 100") || strings.Contains(wn, "still only") || !strings.Contains(ad, "still only") {
		t.Error("continuity text")
	}

	for _, def := range loadLeakDefs(t) {
		slug := def.Slug
		W := A + "/worlds/" + slug
		zero := map[string]any{}
		for _, s := range def.World.Sources {
			zero[s] = 0
		}
		for _, progress := range []map[string]any{{"sources": zero}, nil} {
			if progress != nil {
				e.do("PUT", W+"/progress", progress)
			}
			listing := e.do("GET", W+"/pages?mode=reader&player=1&limit=1000", nil)
			bodies := []string{listing.Body}
			for _, it := range asSlice(listing.Map()["items"]) {
				p := asMap(it)
				bodies = append(bodies, e.do("GET", W+"/pages/"+url.PathEscape(p["slug"].(string))+"?mode=reader&player=1", nil).Body, e.do("GET", W+"/backlinks/"+p["id"].(string)+"?mode=reader&player=1", nil).Body)
			}
			qs := []string{"the", "flame", "core", "sister", "vault", "key", "ledger", "furnace", "syndicate", "orrin", "sable"}
			for _, s := range def.Secrets {
				for _, w := range strings.Split(s, " ") {
					if len(w) > 5 {
						qs = append(qs, w)
					}
				}
			}
			for _, q := range qs {
				bodies = append(bodies, e.do("GET", W+"/search?mode=reader&player=1&q="+url.QueryEscape(q), nil).Body, e.do("GET", W+"/suggest?mode=reader&player=1&q="+url.QueryEscape(q), nil).Body)
			}
			bodies = append(bodies, e.do("GET", W+"/categories?mode=reader&player=1", nil).Body)
			all := strings.Join(bodies, "\n")
			for _, s := range def.Secrets {
				if strings.Contains(all, s) {
					t.Errorf("%s leaked: %s", slug, s)
				}
			}
		}
		// control: showAll exposes every secret, so the check above can fail
		e.do("PUT", W+"/progress", map[string]any{"showAll": true})
		var all strings.Builder
		for _, it := range asSlice(e.do("GET", W+"/pages?mode=reader&limit=1000", nil).Map()["items"]) {
			all.WriteString(e.do("GET", W+"/pages/"+url.PathEscape(asMap(it)["slug"].(string))+"?mode=reader", nil).Body)
		}
		decoded := html.UnescapeString(all.String())
		for _, s := range def.Secrets {
			if !strings.Contains(decoded, s) {
				t.Errorf("%s: secret never rendered: %s", slug, s)
			}
		}
		e.do("PUT", W+"/progress", map[string]any{"showAll": false})
		if q := strings.Join(strings.Split(def.Secrets[0], " ")[:3], " "); len(e.do("GET", W+"/search?mode=author&q="+url.QueryEscape(q), nil).Body) <= 5 {
			t.Errorf("%s: author search found nothing for %q", slug, q)
		}
	}

	// type packs
	exp := e.do("GET", A+"/worlds/gloamreach-campaign/type-pack/export", nil).Map()
	if len(asSlice(exp["types"])) != len(BuiltinPacks["ttrpg-campaign"].Types) {
		t.Error("type pack export")
	}
	slug := e.do("POST", A+"/worlds", map[string]any{"name": "Blank One", "pack": "series-lore"}).Map()["slug"].(string)
	var typeSlugs []string
	for _, x := range e.do("GET", A+"/worlds/"+slug+"/entity-types", nil).List() {
		typeSlugs = append(typeSlugs, asMap(x)["slug"].(string))
	}
	if !contains(typeSlugs, "character") {
		t.Error("pack types")
	}
	r := e.do("POST", A+"/worlds/"+slug+"/type-pack/import", map[string]any{"pack": exp, "mode": "add"}).Map()
	if !contains(toStrings(r["added"]), "npc") || !contains(toStrings(r["skipped"]), "location") {
		t.Errorf("type pack import: %v", r)
	}
	if e.do("POST", A+"/worlds/gloamreach-campaign/type-pack/import", map[string]any{"pack": map[string]any{"name": "x", "types": []any{asSlice(exp["types"])[0]}}, "mode": "replace"}).Code != 400 {
		t.Error("replace removed used types")
	}
	if e.do("POST", A+"/worlds/"+slug+"/type-pack/import", map[string]any{"pack": map[string]any{"name": "bad", "types": []any{}}, "mode": "add"}).Code != 400 {
		t.Error("empty pack accepted")
	}

	// markup sanity: no stray directive fences
	fence := regexp.MustCompile(`(^|>)\s*:{3,}`)
	for _, slug := range []string{"the-ashen-ascent", "gloamreach-campaign"} {
		for _, it := range asSlice(e.do("GET", A+"/worlds/"+slug+"/pages?mode=author&limit=1000", nil).Map()["items"]) {
			p := asMap(it)["slug"].(string)
			if h := e.do("GET", A+"/worlds/"+slug+"/pages/"+url.PathEscape(p)+"?mode=author", nil).Map()["html"].(string); fence.MatchString(h) {
				t.Errorf("%s/%s has a stray fence", slug, p)
			}
		}
	}
}
