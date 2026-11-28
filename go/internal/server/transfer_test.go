package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipFilesOf(t *testing.T, raw []byte) map[string]string {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(b)
	}
	return out
}

func TestTransfer(t *testing.T) {
	e := newEnv(t, "the-ashen-ascent")
	W := A + "/worlds/the-ashen-ascent"
	w := func(m, u string, b any) res { return e.do(m, W+u, b) }
	w("PUT", "/progress", map[string]any{"sources": map[string]any{"wn": 0, "adapt": 0, "recap": 0}, "showAll": false})
	secrets := loadLeakDefs(t)[0].Secrets

	// spoilers excluded by default
	for fmt, text := range map[string]string{
		"json": w("GET", "/export/json", nil).Body, "markdown": unzipText(t, w("GET", "/export/markdown", nil).Raw),
		"site": unzipText(t, w("GET", "/export/site", nil).Raw), "html": w("GET", "/export/html", nil).Body,
	} {
		for _, s := range secrets {
			if strings.Contains(text, s) {
				t.Errorf("%s leaked %q", fmt, s)
			}
		}
	}
	for fmt, text := range map[string]string{"json": w("GET", "/export/json?spoilers=1", nil).Body, "markdown": unzipText(t, w("GET", "/export/markdown?spoilers=1", nil).Raw)} {
		for _, s := range secrets[:4] {
			if !strings.Contains(text, s) && !strings.Contains(text, strings.ReplaceAll(s, "’", `’`)) {
				t.Errorf("%s should include %q", fmt, s)
			}
		}
	}

	// gated pages are omitted and never named
	j := w("GET", "/export/json", nil)
	titles := titlesOf(j.Map()["pages"])
	if !contains(titles, "Kael Marrow") || contains(titles, "Sable") || strings.Contains(j.Body, "Hollow Flame") || strings.Contains(j.Body, `"reveal"`) || j.Map()["includesSpoilers"] != false {
		t.Errorf("json export visibility")
	}

	// csv
	w("PUT", "/progress", map[string]any{"sources": map[string]any{"wn": 60}})
	csv := w("GET", "/export/csv?type=character", nil).Body
	if !strings.Contains(strings.Split(csv, "\r\n")[0], "title,aliases,tags,status,species") || !strings.Contains(csv, "Kael Marrow") || strings.Contains(csv, "Sable") {
		t.Errorf("csv: %.300s", csv)
	}
	if w("GET", "/export/csv", nil).Code != 400 {
		t.Error("csv without type")
	}

	// html
	page := w("GET", "/export/html?page=kael-marrow", nil).Body
	if !strings.Contains(page, "default-src 'none'") || strings.Contains(strings.ToLower(page), "<script") {
		t.Error("html page not sandboxed")
	}
	site := zipFilesOf(t, w("GET", "/export/site", nil).Raw)
	for _, f := range []string{"index.html", "style.css", "kael-marrow.html"} {
		if _, ok := site[f]; !ok {
			t.Errorf("site missing %s", f)
		}
	}
	if !strings.Contains(site["kael-marrow.html"], `href="ashmere.html"`) {
		t.Error("site pages do not link to each other")
	}
	w("PUT", "/progress", map[string]any{"sources": map[string]any{"wn": 0}})

	// markdown import: preview, commit, undo
	files := []map[string]any{
		{"path": "Character/Zed Rowan.md", "text": "---\ntitle: Zed Rowan\naliases: [Zed, The Quiet]\ntags: [new, \"#cast\"]\nspecies: elf\nmood: grumpy\nstatus: complete\n---\nZed knows [[Kael Marrow|Kael]] and ![[map.png]].\n"},
		{"path": "Faction/Ink Circle.md", "text": "No frontmatter, just text about [[Zed Rowan]]."},
		{"path": "loose/Mystery.md", "text": "Nothing to place this."},
		{"path": ".obsidian/app.md", "text": "ignored"},
		{"path": "Character/Kael Marrow.md", "text": "---\nspecies: robot\n---\nOverwritten body."},
	}
	total := func() any { return w("GET", "/pages?mode=author&limit=1000", nil).Map()["total"] }
	before := total()
	prev := w("POST", "/import/preview", map[string]any{"format": "markdown", "files": files, "mode": "skip"}).Map()
	if c := asMap(prev["counts"]); c["create"] != float64(2) || c["overwrite"] != float64(0) || c["rename"] != float64(0) || c["skip"] != float64(2) {
		t.Errorf("preview counts: %v", c)
	}
	for _, it := range asSlice(prev["items"]) {
		if asMap(it)["title"] == "Zed Rowan" && !strings.Contains(asSlice(asMap(it)["warnings"])[0].(string), "ignored properties: mood") {
			t.Errorf("warnings: %v", it)
		}
	}
	if total() != before {
		t.Fatal("preview wrote")
	}
	res := w("POST", "/import/commit", map[string]any{"format": "markdown", "files": files, "mode": "overwrite", "type": "concept"}).Map()
	if res["created"] != float64(3) || res["updated"] != float64(1) || res["skipped"] != float64(0) {
		t.Fatalf("commit: %v", res)
	}
	zed := w("GET", "/pages/zed-rowan/raw?mode=author", nil).Map()
	if zed["type"] != "character" || zed["status"] != "complete" || strings.Join(toStrings(zed["aliases"]), "|") != "Zed|The Quiet" || strings.Join(toStrings(zed["tags"]), "|") != "new|cast" || asMap(zed["fields"])["species"] != "elf" {
		t.Errorf("zed: %v", zed)
	}
	if !strings.Contains(w("GET", "/pages/kael-marrow/raw?mode=author", nil).Map()["body"].(string), "Overwritten body") {
		t.Error("overwrite")
	}
	if !strings.Contains(w("GET", "/pages/zed-rowan?mode=author", nil).Map()["html"].(string), "/p/kael-marrow") {
		t.Error("imported link")
	}
	bk, _ := os.ReadDir(filepath.Join(e.m.DataDir, "backups", "the-ashen-ascent"))
	pre := false
	for _, f := range bk {
		pre = pre || strings.Contains(f.Name(), "pre-import")
	}
	if !pre {
		t.Error("no pre-import backup")
	}
	if w("POST", "/tx/"+res["txId"].(string)+"/undo", nil).Code != 200 || w("GET", "/pages/zed-rowan?mode=author", nil).Code != 404 || strings.Contains(w("GET", "/pages/kael-marrow/raw?mode=author", nil).Map()["body"].(string), "Overwritten body") || total() != before {
		t.Error("undo import")
	}

	// rename mode
	rr := w("POST", "/import/commit", map[string]any{"format": "markdown", "mode": "rename", "files": []any{files[4]}}).Map()
	if rr["created"] != float64(1) || w("GET", "/pages/kael-marrow-2?mode=author", nil).Map()["title"] != "Kael Marrow (2)" {
		t.Errorf("rename import: %v", rr)
	}
	w("POST", "/tx/"+rr["txId"].(string)+"/undo", nil)

	// csv import
	csvIn := "title,aliases,tags,status,species,body\r\n\"Rho, the Tall\",\"Rho;Tall\",a|b,draft,\"Giant\",\"Line one\nLine \"\"two\"\"\"\r\n,x,,,,\r\n"
	cf := []any{map[string]any{"path": "c.csv", "text": csvIn}}
	cp := asMap(w("POST", "/import/preview", map[string]any{"format": "csv", "type": "character", "files": cf}).Map()["counts"])
	if cp["create"] != float64(1) || cp["skip"] != float64(1) {
		t.Errorf("csv preview: %v", cp)
	}
	if w("POST", "/import/commit", map[string]any{"format": "csv", "type": "character", "files": cf}).Map()["created"] != float64(1) {
		t.Error("csv commit")
	}
	rho := w("GET", "/pages/rho-the-tall/raw?mode=author", nil).Map()
	if rho["title"] != "Rho, the Tall" || strings.Join(toStrings(rho["aliases"]), "|") != "Rho|Tall" || strings.Join(toStrings(rho["tags"]), "|") != "a|b" || rho["body"] != "Line one\nLine \"two\"" {
		t.Errorf("rho: %v", rho)
	}
	if w("POST", "/import/preview", map[string]any{"format": "csv", "type": "nope", "files": cf}).Code != 400 || w("POST", "/import/preview", map[string]any{"format": "csv", "type": "character", "files": []any{map[string]any{"path": "c.csv", "text": "name\nx"}}}).Code != 400 {
		t.Error("bad csv accepted")
	}

	// backup round trip
	w("PUT", "/progress", map[string]any{"showAll": true})
	var backup map[string]any
	_ = json.Unmarshal(w("GET", "/export/json?spoilers=1", nil).Raw, &backup)
	w("PUT", "/progress", map[string]any{"showAll": false})
	ib := e.do("POST", A+"/import/backup", map[string]any{"backup": backup, "name": "Restored"})
	if ib.Code != 201 {
		t.Fatalf("import backup: %d %s", ib.Code, ib.Body)
	}
	slug := ib.Map()["slug"].(string)
	if e.do("GET", A+"/worlds/"+slug+"/pages?mode=author&limit=1000", nil).Map()["total"] != float64(len(asSlice(backup["pages"]))) {
		t.Error("restored page count")
	}
	if !strings.Contains(e.do("GET", A+"/worlds/"+slug+"/pages/kael-marrow?mode=author", nil).Map()["html"].(string), "splinter of the Cold Furnace") {
		t.Error("restored content")
	}
	if len(asSlice(e.do("GET", A+"/worlds/"+slug+"/timeline?mode=author", nil).Map()["events"])) != len(asSlice(backup["timeline"])) {
		t.Error("restored timeline")
	}
	if e.do("POST", A+"/import/backup", map[string]any{"backup": map[string]any{"format": "nope"}}).Code != 400 {
		t.Error("junk backup accepted")
	}
}
