//go:build !windows

// Command wlparity runs the TypeScript and Go servers side by side on identical copies of the starter
// worlds and compares every read endpoint (all pages, all viewer modes) plus a scripted edit session.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	repoDir  = flag.String("repo", "..", "repository root")
	tsBundle = flag.String("tsbundle", "bin/ts-server.mjs", "bundled TypeScript server")
	goBin    = flag.String("bin", "bin/worldloom-server", "Go server binary")
	outFile  = flag.String("out", "", "write the JSON report here")
	verbose  = flag.Int("show", 15, "print this many diffs")
)

const token = "parity-token"

var dupRe = regexp.MustCompile(` \d+(\.[A-Za-z0-9]+)?$`)

func copyTree(src, dst string) {
	_ = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		if dupRe.MatchString(d.Name()) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(t, b, 0o644)
	})
}

type server struct {
	name string
	base string
	cmd  *exec.Cmd
}

func start(name string, cmd *exec.Cmd, port int) *server {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = io.Discard, os.Stderr
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	s := &server{name: name, base: fmt.Sprintf("http://127.0.0.1:%d", port), cmd: cmd}
	for i := 0; i < 300; i++ {
		if res, err := http.Get(s.base + "/healthz"); err == nil && res.StatusCode == 200 {
			return s
		}
		time.Sleep(50 * time.Millisecond)
	}
	panic(name + " did not start")
}

func (s *server) stop() { _ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGTERM) }

type resp struct {
	Status int
	Body   any
	Raw    string
}

func (s *server) do(method, path string, body any) resp {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, s.base+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return resp{Status: -1, Raw: err.Error()}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var v any
	if json.Unmarshal(raw, &v) != nil {
		v = nil
	}
	return resp{Status: res.StatusCode, Body: v, Raw: string(raw)}
}

// ---------------------------------------------------------------- normalization

var (
	tsRe  = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d[:-]\d\d[:-]\d\d(\.\d+)?Z`)
	pidRe = regexp.MustCompile(`p_[0-9a-f]{14}`)
	txRe  = regexp.MustCompile(`tx_[0-9a-f]{10}`)
)

type normalizer struct{ ids map[string]string }

func (n *normalizer) str(s string) string {
	s = tsRe.ReplaceAllString(s, "<ts>")
	for _, re := range []*regexp.Regexp{pidRe, txRe} {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			if v, ok := n.ids[m]; ok {
				return v
			}
			v := fmt.Sprintf("<%s%d>", m[:2], len(n.ids))
			n.ids[m] = v
			return v
		})
	}
	return s
}

func (n *normalizer) walk(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			if k == "requestId" || k == "exportedAt" || k == "deviceId" {
				continue
			}
			if sv, ok := val.(string); ok && k == "html" {
				out[k] = n.str(normHTML(sv))
				continue
			}
			out[n.str(k)] = n.walk(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = n.walk(e)
		}
		return out
	case string:
		return n.str(x)
	case float64:
		// round to 9 significant digits so BM25 float noise is not a diff
		s := strconv.FormatFloat(x, 'g', 9, 64)
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	return v
}

func canon(v any) string { b, _ := json.Marshal(v); return string(b) } // Go sorts map keys

// sortedDeep sorts every array by canonical form (to classify order-only differences).
func sortedDeep(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			out[k] = sortedDeep(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = sortedDeep(e)
		}
		sort.Slice(out, func(i, j int) bool { return canon(out[i]) < canon(out[j]) })
		return out
	}
	return v
}

func firstDiff(a, b any, path string) string {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			return path
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		ks := make([]string, 0, len(keys))
		for k := range keys {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for _, k := range ks {
			if d := firstDiff(x[k], y[k], path+"."+k); d != "" {
				return d
			}
		}
		return ""
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return fmt.Sprintf("%s (len %d vs %d)", path, len(x), lenOf(b))
		}
		for i := range x {
			if d := firstDiff(x[i], y[i], fmt.Sprintf("%s[%d]", path, i)); d != "" {
				return d
			}
		}
		return ""
	}
	if canon(a) != canon(b) {
		sa, sb := canon(a), canon(b)
		if len(sa) > 120 {
			sa = sa[:120] + "…"
		}
		if len(sb) > 120 {
			sb = sb[:120] + "…"
		}
		return fmt.Sprintf("%s: ts=%s go=%s", path, sa, sb)
	}
	return ""
}

func lenOf(v any) int {
	if a, ok := v.([]any); ok {
		return len(a)
	}
	return -1
}

// ---------------------------------------------------------------- comparison

type result struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"` // equal | order | status | diff
	Detail string `json:"detail,omitempty"`
}

type cmp struct {
	ts, gs   *server
	nTS, nGo *normalizer
	results  []result
}

func (c *cmp) check(method, path string, body any) (resp, resp) {
	a := c.ts.do(method, path, body)
	b := c.gs.do(method, path, body)
	r := result{Path: method + " " + path}
	switch {
	case a.Status != b.Status:
		r.Kind, r.Detail = "status", fmt.Sprintf("ts=%d go=%d go-body=%.200s ts-body=%.200s", a.Status, b.Status, b.Raw, a.Raw)
	case a.Body == nil || b.Body == nil:
		na, nb := c.nTS.str(normHTML(a.Raw)), c.nGo.str(normHTML(b.Raw))
		if na == nb {
			r.Kind = "equal"
		} else {
			r.Kind, r.Detail = "diff", fmt.Sprintf("raw bodies differ (%d vs %d bytes)", len(na), len(nb))
		}
	default:
		na, nb := c.nTS.walk(a.Body), c.nGo.walk(b.Body)
		switch {
		case canon(na) == canon(nb):
			r.Kind = "equal"
		case canon(sortedDeep(na)) == canon(sortedDeep(nb)):
			r.Kind, r.Detail = "order", firstDiff(na, nb, "$")
		default:
			r.Kind, r.Detail = "diff", firstDiff(na, nb, "$")
		}
	}
	c.results = append(c.results, r)
	return a, b
}

func q(path string, kv ...string) string {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	if len(v) == 0 {
		return path
	}
	return path + "?" + v.Encode()
}

func asList(v any) []any { l, _ := v.([]any); return l }
func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func main() {
	flag.Parse()
	root, _ := filepath.Abs(*repoDir)
	tmp, _ := os.MkdirTemp("", "wlparity-")
	defer os.RemoveAll(tmp)
	base := filepath.Join(tmp, "base", "worlds")
	for _, s := range []string{"the-ashen-ascent", "gloamreach-campaign"} {
		copyTree(filepath.Join(root, "starter-worlds", s), filepath.Join(base, s))
	}
	copyTree(filepath.Join(tmp, "base"), filepath.Join(tmp, "ts"))
	copyTree(filepath.Join(tmp, "base"), filepath.Join(tmp, "go"))
	bundle, _ := filepath.Abs(*tsBundle)
	tsCmd := exec.Command("node", bundle)
	tsCmd.Env = append(os.Environ(), "WORLDLOOM_DATA_DIR="+filepath.Join(tmp, "ts"), "WORLDLOOM_DEV_TOKEN="+token, "WORLDLOOM_DEV_PORT=47901")
	ts := start("ts", tsCmd, 47901)
	defer ts.stop()
	gs := start("go", exec.Command(*goBin, "-data", filepath.Join(tmp, "go"), "-port", "47902", "-token", token, "-starters", filepath.Join(root, "starter-worlds")), 47902)
	defer gs.stop()
	c := &cmp{ts: ts, gs: gs, nTS: &normalizer{ids: map[string]string{}}, nGo: &normalizer{ids: map[string]string{}}}

	c.check("GET", "/api/v1/worlds", nil)
	c.check("GET", "/api/v1/settings", nil)
	c.check("GET", "/api/v1/type-packs", nil)
	c.check("GET", "/api/v1/type-packs/series-lore", nil)
	c.check("GET", "/api/v1/worlds/nope", nil)
	c.check("GET", "/api/v1/nope", nil)
	modes := [][]string{{"mode", "reader"}, {"mode", "author"}, {"mode", "reader", "player", "1"}}
	for _, w := range []string{"the-ashen-ascent", "gloamreach-campaign"} {
		W := "/api/v1/worlds/" + w
		author, _ := c.check("GET", q(W, "mode", "author"), nil)
		var conts []string
		for _, x := range asList(asMap(author.Body)["continuities"]) {
			conts = append(conts, asMap(x)["id"].(string))
		}
		var tierIDs []string
		for _, x := range asList(asMap(author.Body)["tierSystems"]) {
			tierIDs = append(tierIDs, asMap(x)["id"].(string))
		}
		var arcIDs []string
		for _, x := range asList(asMap(author.Body)["arcs"]) {
			arcIDs = append(arcIDs, asMap(x)["id"].(string))
		}
		listing, _ := c.check("GET", q(W+"/pages", "mode", "author", "limit", "1000"), nil)
		var ids, titles []string
		for _, it := range asList(asMap(listing.Body)["items"]) {
			ids = append(ids, asMap(it)["id"].(string))
			titles = append(titles, asMap(it)["title"].(string))
		}
		types, _ := c.check("GET", W+"/entity-types", nil)
		for _, m := range modes {
			c.check("GET", q(W, m...), nil)
			for _, ep := range []string{"/continuities", "/sources", "/arcs", "/categories", "/relations", "/graph", "/timeline", "/tiers", "/boards"} {
				c.check("GET", q(W+ep, m...), nil)
			}
			for _, sort := range []string{"title", "updated"} {
				c.check("GET", q(W+"/pages", append(m, "limit", "1000", "sort", sort)...), nil)
			}
			for _, qs := range []string{"ember", "the", "ash core", "type:character", "zzzz", "keld", "tag:demo"} {
				c.check("GET", q(W+"/search", append(m, "q", qs)...), nil)
			}
			for _, qs := range []string{"a", "em", "Kael"} {
				c.check("GET", q(W+"/suggest", append(m, "q", qs)...), nil)
			}
			for _, t := range tierIDs {
				c.check("GET", q(W+"/tiers/"+t+"/ladder", m...), nil)
				for _, arc := range arcIDs {
					c.check("GET", q(W+"/tiers/"+t+"/ladder", append(m, "arc", arc)...), nil)
				}
			}
			for _, arc := range arcIDs {
				c.check("GET", q(W+"/graph", append(m, "arc", arc)...), nil)
				c.check("GET", q(W+"/timeline", append(m, "arc", arc)...), nil)
			}
			c.check("GET", q(W+"/tree", append(m, "field", "region")...), nil)
			for _, k := range []string{"member_of", "master_student", "ally"} {
				c.check("GET", q(W+"/tree", append(m, "kind", k)...), nil)
			}
			if len(ids) >= 3 {
				c.check("GET", q(W+"/compare", append(m, "ids", strings.Join(ids[:3], ","))...), nil)
			}
			for i, id := range ids {
				c.check("GET", q(W+"/pages/"+id, m...), nil)
				for _, cont := range conts {
					c.check("GET", q(W+"/pages/"+id, append(m, "cont", cont)...), nil)
				}
				c.check("GET", q(W+"/card/"+id, m...), nil)
				c.check("GET", q(W+"/backlinks/"+id, m...), nil)
				if i < 10 {
					c.check("GET", q(W+"/graph", append(m, "focus", id)...), nil)
					c.check("GET", q(W+"/timeline", append(m, "page", id)...), nil)
				}
				if len(conts) >= 2 {
					c.check("GET", q(W+"/pages/"+id+"/compare", append(m, "a", conts[0], "b", conts[1])...), nil)
				}
			}
			for _, t := range titles[:min(5, len(titles))] {
				c.check("GET", q(W+"/pages/"+url.PathEscape(t), m...), nil)
			}
		}
		c.check("GET", q(W+"/health-report", "mode", "author"), nil)
		c.check("GET", q(W+"/health-report", "mode", "reader"), nil)
		c.check("GET", q(W+"/relations/explicit", "mode", "author"), nil)
		c.check("GET", q(W+"/timeline/events", "mode", "author"), nil)
		for _, id := range ids {
			c.check("GET", q(W+"/pages/"+id+"/raw", "mode", "author"), nil)
			c.check("GET", q(W+"/pages/"+id+"/raw", "mode", "reader"), nil)
		}
		for _, sp := range []string{"0", "1"} {
			c.check("GET", q(W+"/export/json", "spoilers", sp), nil)
			c.check("GET", q(W+"/export/html", "spoilers", sp), nil)
			for _, t := range asList(types.Body) {
				c.check("GET", q(W+"/export/csv", "spoilers", sp, "type", asMap(t)["slug"].(string)), nil)
			}
			for _, id := range ids[:min(8, len(ids))] {
				c.check("GET", q(W+"/export/html", "spoilers", sp, "page", id), nil)
			}
		}
	}

	// ----- scripted edit session (identical on both) -----
	W := "/api/v1/worlds/the-ashen-ascent"
	c.check("POST", W+"/render?mode=author", map[string]any{"body": "# Hi\n\nSee [[Kael Varn]] and [[Nowhere]]. {{src: Web Novel ch 3}}\n\n:::spoiler{arc=\"keld-pass\"}\nsecret\n:::\n"})
	c.check("POST", W+"/pages", map[string]any{"type": "character", "title": "Parity Person", "fields": map[string]any{"species": "Human", "allies": []string{"Kael Varn"}}, "body": "Friend of [[Kael Varn]]."})
	c.check("POST", W+"/pages", map[string]any{"type": "character", "title": "Parity Person"})
	c.check("POST", W+"/pages", map[string]any{"type": "nope", "title": "X"})
	c.check("POST", W+"/pages", map[string]any{"title": "X"})
	c.check("POST", W+"/pages?template=1", map[string]any{"type": "location", "title": "Parity Place", "tags": []string{"demo"}})
	c.check("PATCH", W+"/pages/parity-person", map[string]any{"status": "draft", "tags": []string{"x"}, "body": "Edited. [[Parity Place]]"})
	c.check("PATCH", W+"/pages/parity-person", map[string]any{"title": "Other"})
	c.check("PATCH", W+"/pages/parity-person", map[string]any{"fields": map[string]any{"status": "bogus"}})
	c.check("GET", W+"/backlinks/parity-place?mode=author", nil)
	c.check("POST", W+"/pages/parity-place/rename", map[string]any{"title": "Parity Plaza"})
	c.check("GET", W+"/pages/parity-person?mode=author", nil)
	c.check("GET", W+"/history/parity-person?mode=author", nil)
	c.check("PUT", W+"/progress", map[string]any{"showAll": false, "sources": map[string]any{}})
	c.check("POST", W+"/progress/reveal", map[string]any{"key": "page:p_x"})
	c.check("POST", W+"/progress/reveal", map[string]any{"key": "page:p_x", "undo": true})
	c.check("POST", W+"/progress/reveal", map[string]any{})
	c.check("PUT", W+"/arcs", []any{})
	c.check("GET", W+"/search?q=parity&mode=author", nil)
	c.check("GET", W+"/search?q=parity&mode=reader", nil)
	c.check("GET", W+"/health-report?mode=author", nil)
	c.check("DELETE", W+"/pages/parity-person", nil)
	c.check("DELETE", W+"/pages/parity-person", nil)
	c.check("PUT", "/api/v1/settings", map[string]any{"hideTitles": true})
	c.check("GET", W+"/pages?mode=reader&limit=1000", nil)
	c.check("PUT", "/api/v1/settings", map[string]any{"hideTitles": false, "theme": "bogus"})
	c.check("GET", "/api/v1/integrations/lorekeeper", nil)
	c.check("PUT", "/api/v1/integrations/lorekeeper", map[string]any{"enabled": false, "baseUrl": "http://example.com"})

	// ----- report -----
	counts := map[string]int{}
	for _, r := range c.results {
		counts[r.Kind]++
	}
	fmt.Printf("parity: %d requests — equal %d, order-only %d, diff %d, status %d\n", len(c.results), counts["equal"], counts["order"], counts["diff"], counts["status"])
	shown := 0
	for _, r := range c.results {
		if r.Kind != "equal" && shown < *verbose {
			fmt.Printf("  [%s] %s\n      %s\n", r.Kind, r.Path, r.Detail)
			shown++
		}
	}
	if *outFile != "" {
		b, _ := json.MarshalIndent(map[string]any{"counts": counts, "total": len(c.results), "results": c.results}, "", " ")
		_ = os.WriteFile(*outFile, b, 0o644)
	}
}

var (
	betweenTags = regexp.MustCompile(`>\s+<`)
	spaceRun    = regexp.MustCompile(`\s+`)
)

// normHTML compares markup semantically: entities decoded, whitespace between tags dropped, runs collapsed.
func normHTML(s string) string {
	s = html.UnescapeString(s)
	s = betweenTags.ReplaceAllString(s, "><")
	return strings.TrimSpace(spaceRun.ReplaceAllString(s, " "))
}
