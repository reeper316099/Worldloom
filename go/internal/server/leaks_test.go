package server

// Spoiler leak suite (see docs/SPOILERS.md): installs the demo worlds with zero progress and walks EVERY
// registered GET route as a reader, asserting no gated string appears in any response. Adding a route
// without classifying it below fails the build.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"html"
	"io"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/unicode/norm"
)

const A = "/api/v1"

var classify = map[string]string{
	A + "/settings": "safe", A + "/info": "safe", A + "/worlds": "safe", A + "/starter-worlds": "safe",
	A + "/type-packs": "safe", A + "/type-packs/{id}": "safe", A + "/events": "skip", A + "/events/poll": "skip",
	A + "/worlds/{w}": "filtered", A + "/worlds/{w}/entity-types": "safe", A + "/worlds/{w}/continuities": "filtered",
	A + "/worlds/{w}/sources": "filtered", A + "/worlds/{w}/arcs": "filtered", A + "/worlds/{w}/progress": "safe",
	A + "/worlds/{w}/type-pack/export": "safe", A + "/worlds/{w}/pages": "filtered", A + "/worlds/{w}/pages/{ref}": "filtered",
	A + "/worlds/{w}/pages/{ref}/compare": "filtered", A + "/worlds/{w}/pages/{ref}/raw": "author-only",
	A + "/worlds/{w}/search": "filtered", A + "/worlds/{w}/suggest": "filtered", A + "/worlds/{w}/backlinks/{ref}": "filtered",
	A + "/worlds/{w}/relations": "filtered", A + "/worlds/{w}/relations/explicit": "author-only", A + "/worlds/{w}/card/{ref}": "filtered",
	A + "/worlds/{w}/graph": "filtered", A + "/worlds/{w}/tree": "filtered", A + "/worlds/{w}/timeline": "filtered",
	A + "/worlds/{w}/timeline/events": "author-only", A + "/worlds/{w}/tiers": "filtered", A + "/worlds/{w}/tiers/{sid}/ladder": "filtered",
	A + "/worlds/{w}/compare": "filtered", A + "/worlds/{w}/boards": "filtered", A + "/worlds/{w}/boards/{bid}": "filtered",
	A + "/worlds/{w}/export/{format}": "filtered", A + "/worlds/{w}/encryption": "safe",
	A + "/integrations/lorekeeper": "safe", A + "/integrations/lorekeeper/search": "safe", A + "/sync/folder-files": "safe",
	A + "/worlds/{w}/categories": "filtered", A + "/worlds/{w}/health-report": "author-only",
	A + "/worlds/{w}/history/{ref}": "author-only", A + "/worlds/{w}/history/{ref}/diff": "author-only",
	A + "/worlds/{w}/assets/{name}": "skip", // content-addressed binary images; no text
	A + "/folders":                  "safe", // the user's own folder names; no world content
	A + "/backups":                  "safe", // world names, zip sizes and dates; no page content
}

type leakDef struct {
	Slug  string `json:"slug"`
	World struct {
		Sources, Arcs, TierSystems, Continuities []string
	} `json:"world"`
	Pages []struct {
		Type, Title   string
		Gated, DmOnly bool
	} `json:"pages"`
	SpoilerSecrets []string `json:"spoilerSecrets"`
	Secrets        []string `json:"secrets"`
	EventSecrets   []string `json:"eventSecrets"`
}

func loadLeakDefs(t *testing.T) []leakDef {
	b, err := os.ReadFile("testdata/leak-fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var d []leakDef
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func pageIDOf(typ, title string) string {
	s := nonAlnum.ReplaceAllString(norm.NFKD.String(strings.ToLower(title)), "-")
	return "st_" + typ + "_" + strings.Trim(s, "-")
}

func routeSet(a *App, get bool) []string {
	var out []string
	for _, r := range a.Routes {
		method, path, _ := strings.Cut(r, " ")
		if (method == "GET") == get {
			if get {
				out = append(out, path)
			} else {
				out = append(out, r)
			}
		}
	}
	return out
}

func TestRouteClassification(t *testing.T) {
	e := newEnv(t)
	gets := routeSet(e.app, true)
	var missing, stale []string
	for _, g := range gets {
		if _, ok := classify[g]; !ok {
			missing = append(missing, g)
		}
	}
	for k := range classify {
		found := false
		for _, g := range gets {
			found = found || g == k
		}
		if !found {
			stale = append(stale, k)
		}
	}
	if len(missing) > 0 || len(stale) > 0 {
		t.Fatalf("unclassified GET routes: %v\nstale classifications: %v", missing, stale)
	}
	// read-like POSTs must be explicit author actions
	var readLike []string
	for _, w := range routeSet(e.app, false) {
		if regexp.MustCompile(`render|compare|diff|sync/(export|preview)`).MatchString(w) {
			readLike = append(readLike, w)
		}
	}
	sort.Strings(readLike)
	want := []string{"POST " + A + "/worlds/{w}/render", "POST " + A + "/worlds/{w}/sync/export", "POST " + A + "/worlds/{w}/sync/preview"}
	if strings.Join(readLike, ",") != strings.Join(want, ",") {
		t.Fatalf("read-like writes: %v", readLike)
	}
}

func unzipText(t *testing.T, raw []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("bad zip: %v", err)
	}
	var b strings.Builder
	for _, f := range zr.File {
		rc, _ := f.Open()
		d, _ := io.ReadAll(rc)
		rc.Close()
		b.WriteString(f.Name + "\n" + html.UnescapeString(string(d)) + "\n")
	}
	return b.String()
}

func TestLeaks(t *testing.T) {
	if testing.Short() {
		t.Skip("leak suite walks thousands of requests")
	}
	e := newEnv(t, "the-ashen-ascent", "gloamreach-campaign")
	for _, def := range loadLeakDefs(t) {
		def := def
		t.Run(def.Slug, func(t *testing.T) {
			W := A + "/worlds/" + def.Slug
			src := map[string]float64{}
			for _, s := range def.World.Sources {
				src[s] = 0
			}
			e.do("PUT", W+"/progress", map[string]any{"sources": src, "showAll": false})
			s := e.m.CurrentSettings()
			s.HideTitles = true
			_ = e.m.Settings.Save(s)
			defer func() { s.HideTitles = false; _ = e.m.Settings.Save(s) }()

			var pages []map[string]any
			for _, it := range asSlice(e.do("GET", W+"/pages?mode=author&limit=1000", nil).Map()["items"]) {
				pages = append(pages, asMap(it))
			}
			var gatedTitles, hiddenIDs []string
			for _, p := range def.Pages {
				if p.Gated || p.DmOnly {
					gatedTitles = append(gatedTitles, p.Title)
					hiddenIDs = append(hiddenIDs, pageIDOf(p.Type, p.Title))
				}
			}
			var ids []string
			for _, p := range pages[:6] {
				ids = append(ids, p["id"].(string))
			}
			ids = append(ids, hiddenIDs...)
			put := e.do("PUT", W+"/boards/leak-board?mode=author", map[string]any{"name": "Leak board",
				"tiers":      []any{map[string]any{"id": "s", "label": "S", "color": "#f00"}, map[string]any{"id": "a", "label": "A", "color": "#0f0"}},
				"placements": map[string]any{"s": ids[:4], "a": ids[4:8]}, "pool": ids[8:]})
			if put.Code != 200 {
				t.Fatalf("board: %d %s", put.Code, put.Body)
			}
			nonDmGated := []string{}
			for _, title := range gatedTitles {
				dm := false
				for _, p := range def.Pages {
					dm = dm || p.DmOnly && p.Title == title
				}
				if !dm {
					nonDmGated = append(nonDmGated, title)
				}
			}
			passes := []struct {
				name, qs        string
				secrets, titles []string
			}{
				{"default mode (reader)", "", def.SpoilerSecrets, nonDmGated},
				{"reader + player view", "mode=reader&player=1", def.Secrets, gatedTitles},
			}
			types := map[string]bool{}
			for _, p := range def.Pages {
				types[p.Type] = true
			}
			for _, pass := range passes {
				t.Run(pass.name, func(t *testing.T) {
					var urls []string
					someIDs := ids[:5]
					for pattern, kind := range classify {
						if kind != "filtered" || !strings.Contains(pattern, "/worlds/{w}") {
							continue
						}
						base := strings.Replace(pattern, "{w}", def.Slug, 1)
						switch {
						case strings.Contains(base, "{ref}"):
							for _, p := range pages {
								for _, ref := range []string{p["slug"].(string), p["id"].(string)} {
									urls = append(urls, strings.Replace(base, "{ref}", url.PathEscape(ref), 1))
								}
							}
						case strings.Contains(base, "{format}"):
							for _, f := range []string{"json", "markdown", "html", "site"} {
								urls = append(urls, strings.Replace(base, "{format}", f, 1))
							}
							for ty := range types {
								urls = append(urls, strings.Replace(base, "{format}", "csv", 1)+"?type="+ty)
							}
							for _, p := range pages {
								urls = append(urls, strings.Replace(base, "{format}", "html", 1)+"?page="+url.QueryEscape(p["slug"].(string)))
							}
						case strings.Contains(base, "{sid}"):
							for _, ts := range def.World.TierSystems {
								urls = append(urls, strings.Replace(base, "{sid}", ts, 1))
								for _, a := range def.World.Arcs {
									urls = append(urls, strings.Replace(base, "{sid}", ts, 1)+"?arc="+a)
								}
							}
						case strings.Contains(base, "{bid}"):
							urls = append(urls, strings.Replace(base, "{bid}", "leak-board", 1))
						case strings.HasSuffix(base, "/tree"):
							urls = append(urls, base+"?field=region&type=location", base+"?kind=master_student", base+"?field=leaders&type=faction")
						case strings.HasSuffix(base, "/compare"):
							urls = append(urls, base+"?ids="+strings.Join(someIDs, ","))
							for _, h := range hiddenIDs {
								urls = append(urls, base+"?ids="+h+","+someIDs[0])
							}
						case strings.HasSuffix(base, "/graph"):
							urls = append(urls, base)
							for _, p := range pages {
								urls = append(urls, base+"?focus="+url.QueryEscape(p["slug"].(string))+"&hops=3")
							}
						case strings.HasSuffix(base, "/timeline"):
							urls = append(urls, base)
							for _, p := range pages {
								urls = append(urls, base+"?page="+url.QueryEscape(p["slug"].(string)))
							}
						default:
							urls = append(urls, base)
						}
					}
					extra := []string{"flame", "core", "sister", "vault", "key", "ledger", "furnace", "syndicate", "orrin", "sable", "quench", "crown", "bell", "lighthouse"}
					for _, s := range pass.secrets {
						for _, w := range strings.Split(s, " ") {
							if len(w) > 5 {
								extra = append(extra, w)
							}
						}
					}
					extra = append(extra, pass.titles...)
					q := func(x string) string {
						parts := []string{}
						for _, p := range []string{pass.qs, x} {
							if p != "" {
								parts = append(parts, p)
							}
						}
						return strings.Join(parts, "&")
					}
					var all strings.Builder
					type labelled struct{ u, txt string }
					var lab []labelled
					first, last := def.World.Continuities[0], def.World.Continuities[len(def.World.Continuities)-1]
					for _, u := range urls {
						qs := q("")
						if regexp.MustCompile(`/pages/[^/]+/compare$`).MatchString(u) {
							qs = q("a=" + first + "&b=" + last)
						}
						if strings.HasSuffix(u, "/search") || strings.HasSuffix(u, "/suggest") {
							for _, term := range extra {
								all.WriteString(html.UnescapeString(e.do("GET", u+"?"+q("q="+url.QueryEscape(term)), nil).Body) + "\n")
							}
							continue
						}
						full := u
						if qs != "" {
							if strings.Contains(u, "?") {
								full += "&" + qs
							} else {
								full += "?" + qs
							}
						}
						r := e.do("GET", full, nil)
						if r.Code >= 500 {
							t.Fatalf("%s: %d %s", full, r.Code, r.Body)
						}
						txt := html.UnescapeString(r.Body)
						if regexp.MustCompile(`/export/(markdown|site)`).MatchString(u) {
							txt = unzipText(t, r.Raw)
						}
						all.WriteString(txt + "\n")
						lab = append(lab, labelled{u, txt})
					}
					text := all.String()
					t.Logf("walked %d urls (+%d search/suggest terms), %d KB of responses", len(urls), len(extra), len(text)/1024)
					// control: the secrets really exist in the author's full export, so not finding them above means something
					control := e.do("GET", W+"/export/json?spoilers=1", nil).Body + unzipText(t, e.do("GET", W+"/export/markdown?spoilers=1", nil).Raw)
					for _, s := range pass.secrets {
						if !strings.Contains(html.UnescapeString(control), s) {
							t.Errorf("control: secret %q is not in the author export (fixture out of date?)", s)
						}
					}
					for _, s := range append(append([]string{}, pass.secrets...), def.EventSecrets...) {
						if strings.Contains(text, s) {
							t.Errorf("LEAK (text): %s", s)
						}
					}
					for _, title := range pass.titles {
						if strings.Contains(text, title) {
							var where []string
							for _, l := range lab {
								if strings.Contains(l.txt, title) && len(where) < 3 {
									where = append(where, l.u)
								}
							}
							t.Errorf("LEAK (title with hideTitles): %s in %v", title, where)
						}
					}
				})
			}

			t.Run("author-only routes refuse readers", func(t *testing.T) {
				for pattern, kind := range classify {
					if kind != "author-only" {
						continue
					}
					u := strings.NewReplacer("{w}", def.Slug, "{ref}", pages[0]["slug"].(string), "{sid}", "x").Replace(pattern)
					for _, qs := range []string{"?from=x", "?mode=reader&from=x", "?mode=reader&player=1&from=x&to=current"} {
						if r := e.do("GET", u+qs, nil); r.Code != 403 {
							t.Errorf("%s%s: %d", u, qs, r.Code)
						}
					}
				}
			})

			t.Run("events carry only ids, never titles or content", func(t *testing.T) {
				var seen []map[string]any
				ch := make(chan map[string]any, 16)
				unsub := e.m.Subscribe(func(ev map[string]any) { ch <- ev })
				var target map[string]any
				for _, p := range pages {
					gated := false
					for _, g := range gatedTitles {
						gated = gated || g == p["title"]
					}
					if !gated {
						target = p
						break
					}
				}
				rp, _ := e.m.Get(def.Slug)
				tags := []string{"leak-test"}
				if _, err := rp.Patch(target["id"].(string), PageInput{Tags: &tags}, ""); err != nil {
					t.Fatal(err)
				}
				timeout := time.After(time.Second)
			loop:
				for {
					select {
					case ev := <-ch:
						seen = append(seen, ev)
					case <-timeout:
						break loop
					}
					if len(seen) > 0 {
						time.Sleep(50 * time.Millisecond)
						for len(ch) > 0 {
							seen = append(seen, <-ch)
						}
						break
					}
				}
				unsub()
				if len(seen) == 0 {
					t.Fatal("no events")
				}
				for _, ev := range seen {
					if ev["type"] == nil || ev["world"] == nil {
						t.Errorf("event shape: %v", ev)
					}
				}
				b, _ := json.Marshal(seen)
				if strings.Contains(string(b), target["title"].(string)) {
					t.Errorf("event leaked the title: %s", b)
				}
			})
		})
	}
}

func TestRelationsAndCards(t *testing.T) {
	e := newEnv(t, "the-ashen-ascent")
	W := A + "/worlds/the-ashen-ascent"
	set := func(wn float64) {
		e.do("PUT", W+"/progress", map[string]any{"sources": map[string]any{"wn": wn, "adapt": 0, "recap": 0}, "showAll": false})
	}
	edges := func(qs string) map[string]any { return e.do("GET", W+"/relations?mode=reader"+qs, nil).Map() }
	titles := func(r map[string]any) []string {
		var out []string
		for _, n := range asSlice(r["nodes"]) {
			out = append(out, asMap(n)["title"].(string))
		}
		return out
	}
	has := func(l []string, s string) bool {
		for _, x := range l {
			if x == s {
				return true
			}
		}
		return false
	}
	edge := func(r map[string]any, from, to, kind, label string) bool {
		for _, x := range asSlice(r["edges"]) {
			m := asMap(x)
			if m["from"] == from && m["to"] == to && (kind == "" || m["kind"] == kind) && (label == "" || m["label"] == label) {
				return true
			}
		}
		return false
	}
	sable, kael, mira := pageIDOf("character", "Sable"), pageIDOf("character", "Kael Marrow"), pageIDOf("character", "Mira Ashgrove")

	set(60)
	r := edges("")
	b, _ := json.Marshal(r)
	if has(titles(r), "Sable") || strings.Contains(string(b), sable) {
		t.Fatal("Sable visible at wn 60")
	}
	set(200)
	r = edges("")
	if !has(titles(r), "Sable") {
		t.Fatal("Sable hidden at wn 200")
	}
	if edge(r, sable, kael, "", "bound") {
		t.Fatal("bound edge visible before wn 210")
	}
	set(215)
	if !edge(edges(""), sable, kael, "", "bound") {
		t.Fatal("bound edge hidden at wn 215")
	}

	set(60)
	if !edge(edges("&cont=wn"), kael, mira, "family", "") {
		t.Fatal("family edge missing in wn")
	}
	if edge(edges("&cont=adapt"), kael, mira, "family", "") {
		t.Fatal("family edge leaked into adapt")
	}

	set(0)
	hidden := e.do("GET", W+"/card/hollow-flame?mode=reader", nil)
	if hidden.Map()["hidden"] != true || strings.Contains(hidden.Body, "Secret flame") {
		t.Fatalf("hidden card: %s", hidden.Body)
	}
	k := e.do("GET", W+"/card/kael-marrow?mode=reader", nil)
	if !strings.Contains(k.Map()["excerpt"].(string), "protagonist") || strings.Contains(k.Body, "splinter of the Cold Furnace") {
		t.Fatalf("kael card: %s", k.Body)
	}
	for _, row := range asSlice(k.Map()["rows"]) {
		if asMap(row)["key"] == "tier" && asMap(row)["value"] == "Cinder" {
			t.Fatal("gated tier shown")
		}
	}

	set(10)
	arcs := e.do("GET", W+"/arcs?mode=reader", nil).List()
	if asMap(arcs[0])["name"] != "Spark in Ashmere" {
		t.Fatalf("first arc: %v", arcs[0])
	}
	for _, a := range arcs[2:] {
		if asMap(a)["name"] != "???" {
			t.Fatalf("arc not masked: %v", a)
		}
	}
	if strings.Contains(e.do("GET", W+"?mode=reader", nil).Body, "Crown of Ash") {
		t.Fatal("world view leaked an arc name")
	}
	if !strings.Contains(e.do("GET", W+"/arcs?mode=author", nil).Body, "Crown of Ash") {
		t.Fatal("author should see arc names")
	}
}
