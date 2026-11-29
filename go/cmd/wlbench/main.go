//go:build !windows

// Command wlbench drives a Worldloom server (the TypeScript one or the Go one) over HTTP with the
// same synthetic workload, so both implementations are measured the same way.
//
//	go run ./cmd/wlbench -target ts -out ../docs/go-port/data/ts.json
//	go run ./cmd/wlbench -target go -bin ./bin/worldloom-server -out ../docs/go-port/data/go.json
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var words = []string{"ember", "cinder", "ledger", "furnace", "lantern", "warden", "oath", "quench", "forge", "ashen", "marrow", "crown", "vale", "keld", "thorne", "valdrin"}

const token = "bench-token"

func title(i, n int) string {
	return fmt.Sprintf("%s %s %d", words[i%len(words)], words[(i*7)%len(words)], i)
}

func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// generate writes the same synthetic world as packages/server/test/perf.test.ts:
// N character pages, 4 relation-field edges + 2 body links each, a heading and a spoiler block per page.
func generate(dataDir string, n int) error {
	w := filepath.Join(dataDir, "worlds", "big")
	if err := os.MkdirAll(filepath.Join(w, "pages", "character"), 0o755); err != nil {
		return err
	}
	world := map[string]any{
		"schemaVersion": 1, "name": "Big", "slug": "big", "description": "", "accent": "#7c5cff",
		"theme": map[string]any{"readingFont": "sans"}, "createdAt": "2026-01-01T00:00:00.000Z",
		"continuities": []any{map[string]any{"id": "c", "name": "C", "color": "#888888", "order": 0, "isPrimary": true}},
		"sources":      []any{map[string]any{"id": "s", "name": "S", "kind": "other", "continuityId": "c", "units": map[string]any{"label": "Chapter"}, "notes": ""}},
		"arcs":         []any{}, "tierSystems": []any{},
		"progress": map[string]any{"sources": map[string]any{"s": 25}, "showAll": false, "revealed": []any{}, "impliedFloor": "conservative"},
	}
	js, _ := json.MarshalIndent(world, "", "  ")
	if err := os.WriteFile(filepath.Join(w, "world.json"), js, 0o644); err != nil {
		return err
	}
	lorem := strings.Repeat("Lorem ipsum dolor sit amet ", 30)
	for i := 0; i < n; i++ {
		var allies []string
		for k := 0; k < 4; k++ {
			allies = append(allies, title((i*31+k*977+1)%n, n))
		}
		t := title(i, n)
		var fm strings.Builder
		fmt.Fprintf(&fm, "---\nid: p_%d\ntype: character\ntitle: %s\nslug: %s\n", i, t, slugify(t))
		if i%10 == 0 {
			fmt.Fprintf(&fm, "aliases:\n  - alias %d\n", i)
		} else {
			fm.WriteString("aliases: []\n")
		}
		fm.WriteString("status: draft\nfields:\n  species: human\n  allies:\n")
		for _, a := range allies {
			fmt.Fprintf(&fm, "    - %s\n", a)
		}
		fm.WriteString("createdAt: 2026-01-01T00:00:00.000Z\nupdatedAt: 2026-01-01T00:00:00.000Z\n---\n\n")
		next := strings.Join(strings.Fields(title((i+1)%n, n))[:2], " ")
		fmt.Fprintf(&fm, "%s text about %s. See [[%s]] and [[%s]].\n\n## History\n\n%s\n\n:::spoiler{src=\"s\" at=%d}\nhidden %d\n:::\n",
			words[i%16], next, title((i+5)%n, n), title((i+11)%n, n), lorem, i%50, i)
		if err := os.WriteFile(filepath.Join(w, "pages", "character", slugify(t)+".md"), []byte(fm.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func freePort() int {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

type timing struct {
	Name          string  `json:"name"`
	N             int     `json:"n"`
	P50, P95, Max float64 `json:"-"`
	P50ms         float64 `json:"p50ms"`
	P95ms         float64 `json:"p95ms"`
	MaxMs         float64 `json:"maxMs"`
}

type result struct {
	Target        string   `json:"target"`
	Pages         int      `json:"pages"`
	StartupMs     float64  `json:"startupMs"`
	FirstOpenMs   float64  `json:"firstWorldOpenMs"`
	FirstReaderMs float64  `json:"firstReaderSearchMs"`
	RSSIdleMB     float64  `json:"rssIdleMB"`
	RSSLoadedMB   float64  `json:"rssLoadedMB"`
	Timings       []timing `json:"timings"`
	When          string   `json:"when"`
}

type client struct{ base string }

func (c client) do(method, path string, body any) (time.Duration, int, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	t := time.Now()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, 0, err
	}
	_, _ = io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return time.Since(t), res.StatusCode, nil
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// rssMB sums the resident memory of pid and all its descendants (npx/tsx spawn child node processes).
func rssMB(pid int) float64 {
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,rss=").Output()
	if err != nil {
		return 0
	}
	type p struct{ ppid, rss int }
	procs := map[int]p{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		a, _ := strconv.Atoi(f[0])
		b, _ := strconv.Atoi(f[1])
		r, _ := strconv.Atoi(f[2])
		procs[a] = p{b, r}
	}
	total := 0
	var walk func(int)
	walk = func(id int) {
		total += procs[id].rss
		for c, v := range procs {
			if v.ppid == id {
				walk(c)
			}
		}
	}
	walk(pid)
	return float64(total) / 1024
}

func measure(c client, name string, n int, f func(i int) (string, string, any)) timing {
	var ds []float64
	for i := 0; i < n; i++ {
		m, p, b := f(i)
		d, code, err := c.do(m, p, b)
		if err != nil || code >= 400 {
			fmt.Fprintf(os.Stderr, "%s: %s %s -> %d %v\n", name, m, p, code, err)
			os.Exit(1)
		}
		ds = append(ds, ms(d))
	}
	sort.Float64s(ds)
	t := timing{Name: name, N: n, P50ms: ds[len(ds)/2], P95ms: ds[int(float64(len(ds))*0.95)], MaxMs: ds[len(ds)-1]}
	return t
}

func main() {
	target := flag.String("target", "ts", "ts or go")
	bin := flag.String("bin", "", "path to the Go server binary (target=go)")
	repo := flag.String("repo", "..", "repository root (for target=ts)")
	tsBundle := flag.String("tsbundle", "", "run this esbuild bundle of packages/server/src/dev.ts with plain node instead of npx tsx (closer to the shipped Electron runtime)")
	pages := flag.Int("pages", 5000, "synthetic pages")
	out := flag.String("out", "", "write JSON results here")
	flag.Parse()

	dataDir, _ := os.MkdirTemp("", "wlbench-")
	defer os.RemoveAll(dataDir)
	if err := generate(dataDir, *pages); err != nil {
		panic(err)
	}
	port := freePort()
	var cmd *exec.Cmd
	if *target == "ts" {
		if *tsBundle != "" {
			abs, _ := filepath.Abs(*tsBundle)
			cmd = exec.Command("node", abs)
		} else {
			cmd = exec.Command("npx", "tsx", "packages/server/src/dev.ts")
		}
		cmd.Dir = *repo
		cmd.Env = append(os.Environ(), "WORLDLOOM_DATA_DIR="+dataDir, "WORLDLOOM_DEV_TOKEN="+token, "WORLDLOOM_DEV_PORT="+strconv.Itoa(port))
	} else {
		cmd = exec.Command(*bin, "-data", dataDir, "-port", strconv.Itoa(port), "-token", token)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = io.Discard, os.Stderr
	start := time.Now()
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	defer func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }()
	c := client{base: fmt.Sprintf("http://127.0.0.1:%d", port)}
	for {
		res, err := http.Get(c.base + "/healthz")
		if err == nil && res.StatusCode == 200 {
			res.Body.Close()
			break
		}
		if time.Since(start) > 60*time.Second {
			panic("server did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	r := result{Target: *target, Pages: *pages, StartupMs: ms(time.Since(start)), When: time.Now().Format(time.RFC3339)}
	time.Sleep(300 * time.Millisecond)
	r.RSSIdleMB = rssMB(cmd.Process.Pid)

	d, _, _ := c.do("GET", "/api/v1/worlds/big/pages?mode=author&limit=1", nil)
	r.FirstOpenMs = ms(d)
	d, _, _ = c.do("GET", "/api/v1/worlds/big/search?mode=reader&q=ember", nil)
	r.FirstReaderMs = ms(d)

	queries := []string{"ember", "cinder warden", "forge 42", "lantern", "type:character vale", "alias 100"}
	q := func(mode string) func(int) (string, string, any) {
		return func(i int) (string, string, any) {
			return "GET", "/api/v1/worlds/big/search?mode=" + mode + "&q=" + strings.ReplaceAll(queries[i%len(queries)], " ", "%20"), nil
		}
	}
	r.Timings = append(r.Timings,
		measure(c, "search (author)", 60, q("author")),
		measure(c, "search (reader)", 60, q("reader")),
		measure(c, "page view (reader)", 60, func(i int) (string, string, any) {
			return "GET", fmt.Sprintf("/api/v1/worlds/big/pages/p_%d?mode=reader", (i*97)%*pages), nil
		}),
		measure(c, "list pages (100)", 30, func(i int) (string, string, any) {
			return "GET", fmt.Sprintf("/api/v1/worlds/big/pages?mode=reader&limit=100&offset=%d", i*100), nil
		}),
		measure(c, "backlinks", 30, func(i int) (string, string, any) {
			return "GET", fmt.Sprintf("/api/v1/worlds/big/backlinks/p_%d?mode=reader", (i*131)%*pages), nil
		}),
		measure(c, "graph (all)", 5, func(int) (string, string, any) { return "GET", "/api/v1/worlds/big/graph?mode=author", nil }),
		measure(c, "health report", 5, func(int) (string, string, any) {
			return "GET", "/api/v1/worlds/big/health-report?mode=author", nil
		}),
		measure(c, "save page (PATCH)", 30, func(i int) (string, string, any) {
			return "PATCH", fmt.Sprintf("/api/v1/worlds/big/pages/p_%d", (i*53)%*pages), map[string]any{"tags": []string{fmt.Sprintf("t%d", i)}}
		}),
	)
	r.RSSLoadedMB = rssMB(cmd.Process.Pid)

	js, _ := json.MarshalIndent(r, "", "  ")
	fmt.Println(string(js))
	if *out != "" {
		_ = os.MkdirAll(filepath.Dir(*out), 0o755)
		_ = os.WriteFile(*out, js, 0o644)
	}
}
