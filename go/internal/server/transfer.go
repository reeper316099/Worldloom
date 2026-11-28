package server

import (
	"archive/zip"
	"bytes"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/reeper316099/worldloom/internal/shared"
	"github.com/reeper316099/worldloom/internal/wikisyntax"
)

// ExportOpts select what an export may contain.
type ExportOpts struct {
	Spoilers, Player bool
}

// exportViewer: exports always mask gated titles.
func (r *WorldRepo) exportViewer(o ExportOpts) Viewer {
	mode := "reader"
	if o.Spoilers {
		mode = "author"
	}
	player := ""
	if o.Player {
		player = "1"
	}
	return r.viewer(ViewerQuery{Mode: mode, Player: player, HideTitles: true})
}

var embedMacroRe = regexp.MustCompile(`(?i)\{\{\s*embed\s*:\s*([^}]+?)\s*\}\}`)

// flattenHidden replaces links to pages the viewer cannot see with plain text so gated titles never leave the app.
func (r *WorldRepo) flattenHidden(body string, v Viewer) string {
	var b strings.Builder
	pos := 0
	for _, l := range wikisyntax.ExtractLinks(body) {
		if l.Name == "" {
			continue
		}
		t := r.resolve(l.Name, l.Type)
		if t == nil || pageVisible(v, t) {
			continue
		}
		b.WriteString(body[pos:l.Start])
		if l.HasLbl {
			b.WriteString(l.Label)
		} else {
			b.WriteString("???")
		}
		pos = l.End
	}
	b.WriteString(body[pos:])
	return embedMacroRe.ReplaceAllStringFunc(b.String(), func(m string) string {
		inner := embedMacroRe.FindStringSubmatch(m)[1]
		if p, ok := wikisyntax.ParseLinkInner(inner); ok && p.Name != "" {
			if t := r.resolve(p.Name, p.Type); t != nil && !pageVisible(v, t) {
				return ""
			}
		}
		return m
	})
}

// exportablePage is the page as it may be exported for this viewer (nil when the viewer may not see it).
func (r *WorldRepo) exportablePage(p *shared.Page, v Viewer) *shared.Page {
	if !pageVisible(v, p) {
		return nil
	}
	if v.Author() {
		return p
	}
	t := r.typeOf(p)
	fields := map[string]any{}
	for k, raw := range p.Fields {
		w, wrapped := wrappedOf(raw)
		if wrapped && !revealOk(v, revealFrom(w["reveal"]), "field:"+p.ID+"."+k) {
			continue
		}
		var def *shared.FieldDef
		if t != nil {
			for i := range t.Fields {
				if t.Fields[i].Key == k {
					def = &t.Fields[i]
				}
			}
		}
		filt := func(x any) any { return x }
		if def != nil && def.Type == "relation" {
			keep := func(x any) bool { tp := r.resolve(jsString(x), def.RelationTo); return tp == nil || pageVisible(v, tp) }
			filt = func(x any) any {
				if a, ok := x.([]any); ok {
					out := []any{}
					for _, e := range a {
						if keep(e) {
							out = append(out, e)
						}
					}
					return out
				}
				if x == nil || !keep(x) {
					return nil
				}
				return x
			}
		}
		var val any
		if wrapped {
			o := map[string]any{}
			if fv := filt(w["value"]); fv != nil {
				o["value"] = fv
			}
			if bc, ok := w["byContinuity"].(map[string]any); ok {
				nb := map[string]any{}
				for c, x := range bc {
					if fx := filt(x); fx != nil {
						nb[c] = fx
					}
				}
				o["byContinuity"] = nb
			}
			val = o
		} else {
			val = filt(raw)
		}
		if val != nil {
			fields[k] = val
		}
	}
	red := wikisyntax.Redact(p.Body, wikisyntax.RedactOptions{HideDm: v.Player, IsRevealed: func(rv shared.Reveal, key string) bool { return revealOk(v, &rv, p.ID+":"+key) }})
	out := *p
	out.Fields, out.Body, out.Reveal, out.DmOnly = fields, r.flattenHidden(red, v), nil, false
	return &out
}

func (r *WorldRepo) exportPages(v Viewer) []shared.Page {
	out := []shared.Page{}
	for _, p := range r.sortedPages() {
		if e := r.exportablePage(p, v); e != nil {
			out = append(out, *e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return localeLess(out[i].Title, out[j].Title) })
	return out
}

func (r *WorldRepo) ExportJSON(o ExportOpts) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exportJSON(o)
}

func (r *WorldRepo) exportJSON(o ExportOpts) map[string]any {
	v := r.exportViewer(o)
	pages := r.exportPages(v)
	ids := map[string]bool{}
	for _, p := range pages {
		ids[p.ID] = true
	}
	author := v.Author()
	world := r.worldView(v)
	if !author {
		world.Progress = shared.Progress{Sources: map[string]float64{}, Revealed: []string{}, ImpliedFloor: "conservative"}
	}
	rels := []shared.Relation{}
	for _, rel := range r.relations() {
		if ids[rel.FromID] && ids[rel.ToID] && revealOk(v, rel.Reveal, "relation:"+rel.ID) {
			if !author {
				rel.Reveal = nil
			}
			rels = append(rels, rel)
		}
	}
	events := []shared.TimelineEvent{}
	for _, e := range r.events() {
		all := true
		for _, id := range e.PageIDs {
			all = all && ids[id]
		}
		if all && revealOk(v, e.Reveal, "event:"+e.ID) {
			if !author {
				e.Reveal = nil
			}
			events = append(events, e)
		}
	}
	return map[string]any{"format": "worldloom-backup", "version": 1, "exportedAt": nowISO(), "includesSpoilers": author,
		"world": world, "types": r.types, "pages": pages, "relations": rels, "timeline": events}
}

type zipFile struct {
	name string
	data []byte
}

func zipFiles(files []zipFile) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Deflate})
		_, _ = w.Write(f.data)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func (r *WorldRepo) ExportMarkdownZip(o ExportOpts) []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.exportViewer(o)
	note := " (spoilers excluded)"
	if v.Author() {
		note = " (includes spoilers)"
	}
	files := []zipFile{{"README.md", []byte("# " + r.world.Name + "\n\nExported from Worldloom" + note + ". Open this folder as an Obsidian vault or import it into another Worldloom world.\n")}}
	for _, p := range r.exportPages(v) {
		files = append(files, zipFile{p.Type + "/" + p.Slug + ".md", []byte(SerializePage(p))})
	}
	return zipFiles(files)
}

var csvNeedsQuote = regexp.MustCompile(`[",\n\r]`)

func csvCell(x any) string {
	s := ""
	switch v := x.(type) {
	case nil:
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = jsString(e)
		}
		s = strings.Join(parts, "; ")
	case []string:
		s = strings.Join(v, "; ")
	case map[string]any:
		if v["value"] != nil {
			s = jsString(v["value"])
		}
	default:
		s = jsString(v)
	}
	if csvNeedsQuote.MatchString(s) {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func (r *WorldRepo) ExportCSV(o ExportOpts, typeSlug string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.typeBySlug(typeSlug)
	if t == nil {
		return "", badRequest("unknown type %q", typeSlug)
	}
	v := r.exportViewer(o)
	head := []string{"title", "aliases", "tags", "status"}
	for _, f := range t.Fields {
		head = append(head, f.Key)
	}
	head = append(head, "body")
	lines := []string{strings.Join(head, ",")}
	for _, p := range r.exportPages(v) {
		if p.Type != typeSlug {
			continue
		}
		cells := []string{csvCell(p.Title), csvCell(strings.Join(p.Aliases, "; ")), csvCell(strings.Join(p.Tags, "; ")), csvCell(p.Status)}
		for _, f := range t.Fields {
			cells = append(cells, csvCell(p.Fields[f.Key]))
		}
		cells = append(cells, csvCell(p.Body))
		lines = append(lines, strings.Join(cells, ","))
	}
	return strings.Join(lines, "\r\n") + "\r\n", nil
}

// ---------------------------------------------------------------- HTML

const exportCSS = `body{font:16px/1.6 system-ui,sans-serif;margin:0;background:#fafafa;color:#1a1c2b}main{max-width:860px;margin:0 auto;padding:24px}nav.top{padding:12px 24px;background:#1a1c2b}nav.top a{color:#fff;margin-right:16px}a{color:#5b3df5}.wikilink.redlink{color:#c0334d}.wikilink.gated{color:#777;font-style:italic}.cite{font-size:.72rem;padding:1px 7px;border-radius:99px;background:#e0f2fe;color:#075985}mark.claim{background:none;border-bottom:2px solid #5b3df5}.spoiler-hidden{padding:12px;border:1px dashed #999;color:#666;text-align:center}.infobox{float:right;width:260px;margin:0 0 16px 16px;border:1px solid #d8dbea;border-radius:10px;overflow:hidden;background:#fff}.infobox-title{background:#5b3df5;color:#fff;padding:8px 12px;font-weight:700}.infobox-row{display:grid;grid-template-columns:40% 1fr;gap:8px;padding:6px 12px;border-top:1px solid #eee;font-size:.9rem}.k{color:#666}.callout{padding:8px 12px;background:#eef0f8;border-left:3px solid #5b3df5}.continuity{border-left:3px solid #38bdf8;padding-left:12px}.dm-only{border-left:3px solid #c0334d;padding-left:12px}h2{border-bottom:1px solid #ddd}.toc ol{list-style:none;padding:8px 12px;background:#eef0f8;display:inline-block}`

const exportCSP = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:">`

func htmlShell(title, inner, css string) string {
	if css == "" {
		css = "<style>" + exportCSS + "</style>"
	}
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` + exportCSP + `<title>` + wikisyntax.EscapeHTML(title) + `</title>` + css + `</head><body>` + inner + `</body></html>`
}

var (
	newLinkRe  = regexp.MustCompile(`href="#/w/[^"/]+/new\?[^"]*"`)
	pageLinkRe = regexp.MustCompile(`href="#/w/[^"/]+/p/([^"#]+)(#[^"]*)?"`)
)

func (r *WorldRepo) pageBody(p *shared.Page, v Viewer, href func(slug string) string) (string, bool) {
	view, err := r.view(p.ID, v, "", false)
	if err != nil || view["hidden"] == true {
		return "", false
	}
	box := view["infobox"].(Infobox)
	var rows strings.Builder
	for _, rw := range box.Rows {
		val := jsString(rw.Value)
		if a, ok := rw.Value.([]any); ok {
			parts := make([]string, len(a))
			for i, e := range a {
				parts[i] = jsString(e)
			}
			val = strings.Join(parts, ", ")
		}
		rows.WriteString(`<div class="infobox-row"><span class="k">` + wikisyntax.EscapeHTML(rw.Label) + `</span><span class="v">` + wikisyntax.EscapeHTML(val) + `</span></div>`)
	}
	html := newLinkRe.ReplaceAllString(view["html"].(string), `href="#"`)
	html = pageLinkRe.ReplaceAllStringFunc(html, func(m string) string {
		sm := pageLinkRe.FindStringSubmatch(m)
		slug, err := url.PathUnescape(sm[1])
		if err != nil {
			slug = sm[1]
		}
		return `href="` + href(slug) + sm[2] + `"`
	})
	title := view["title"].(string)
	aliases := view["aliases"].([]string)
	aka := ""
	if len(aliases) > 0 {
		aka = `<p><em>Also known as ` + wikisyntax.EscapeHTML(strings.Join(aliases, ", ")) + `</em></p>`
	}
	return `<h1 id="p-` + wikisyntax.EscapeHTML(p.Slug) + `">` + wikisyntax.EscapeHTML(title) + `</h1>` + aka +
		`<aside class="infobox"><div class="infobox-title">` + wikisyntax.EscapeHTML(title) + `</div>` + rows.String() + `</aside>` + html, true
}

func (r *WorldRepo) ExportHTMLPage(o ExportOpts, ref string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.exportViewer(o)
	p := r.findPage(ref)
	if p == nil {
		return "", badRequest("page not found")
	}
	inner, ok := r.pageBody(p, v, func(s string) string { return "#p-" + s })
	if !ok {
		return "", badRequest("page not available")
	}
	return htmlShell(p.Title, "<main>"+inner+"</main>", ""), nil
}

func (r *WorldRepo) ExportHTMLWorld(o ExportOpts) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.exportViewer(o)
	pages := r.exportPages(v)
	var sections, toc []string
	for _, p := range pages {
		inner, _ := r.pageBody(r.pages[p.ID], v, func(s string) string { return "#p-" + s })
		sections = append(sections, "<section>"+inner+"</section>")
		toc = append(toc, `<li><a href="#p-`+wikisyntax.EscapeHTML(p.Slug)+`">`+wikisyntax.EscapeHTML(p.Title)+`</a></li>`)
	}
	w := r.world
	return htmlShell(w.Name, `<main><h1>`+wikisyntax.EscapeHTML(w.Name)+`</h1><p>`+wikisyntax.EscapeHTML(w.Description)+`</p><nav class="toc"><ol>`+strings.Join(toc, "")+`</ol></nav>`+strings.Join(sections, "<hr>")+`</main>`, "")
}

func (r *WorldRepo) ExportSiteZip(o ExportOpts) []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.exportViewer(o)
	pages := r.exportPages(v)
	css := `<link rel="stylesheet" href="style.css">`
	w := r.world
	files := []zipFile{{"style.css", []byte(strings.Replace(exportCSS, "img-src data:", "", 1))}}
	nav := `<nav class="top"><a href="index.html">` + wikisyntax.EscapeHTML(w.Name) + `</a></nav>`
	var typeOrder []string
	byType := map[string][]shared.Page{}
	for _, p := range pages {
		if _, ok := byType[p.Type]; !ok {
			typeOrder = append(typeOrder, p.Type)
		}
		byType[p.Type] = append(byType[p.Type], p)
	}
	var list strings.Builder
	for _, t := range typeOrder {
		name := t
		if et := r.typeBySlug(t); et != nil {
			name = et.Name
		}
		list.WriteString(`<h2>` + wikisyntax.EscapeHTML(name) + `</h2><ul>`)
		for _, p := range byType[t] {
			list.WriteString(`<li><a href="` + wikisyntax.EscapeHTML(p.Slug) + `.html">` + wikisyntax.EscapeHTML(p.Title) + `</a></li>`)
		}
		list.WriteString(`</ul>`)
	}
	files = append(files, zipFile{"index.html", []byte(htmlShell(w.Name, nav+`<main><h1>`+wikisyntax.EscapeHTML(w.Name)+`</h1><p>`+wikisyntax.EscapeHTML(w.Description)+`</p>`+list.String()+`</main>`, css))})
	for _, p := range pages {
		if inner, ok := r.pageBody(r.pages[p.ID], v, func(s string) string { return s + ".html" }); ok {
			files = append(files, zipFile{p.Slug + ".html", []byte(htmlShell(p.Title, nav+"<main>"+inner+"</main>", css))})
		}
	}
	return zipFiles(files)
}

// ---------------------------------------------------------------- import

var (
	listSplitRe  = regexp.MustCompile(`[;,|]`)
	importSkipRe = regexp.MustCompile(`(?i)(^|/)(\.obsidian|\.trash|README\.md$)`)
	mdExtRe      = regexp.MustCompile(`(?i)\.md$`)
	frontRe      = regexp.MustCompile(`^---\r?\n((?s:.*?))\r?\n---[ \t]*(?:\r?\n|$)`)
	leadNLRe     = regexp.MustCompile(`^\r?\n`)
)

func listify(x any) []string {
	var raw []string
	switch v := x.(type) {
	case []any:
		for _, e := range v {
			raw = append(raw, jsString(e))
		}
	case string:
		raw = listSplitRe.Split(v, -1)
	}
	out := []string{}
	for _, s := range raw {
		s = strings.TrimPrefix(strings.TrimSpace(s), "#")
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func matchType(types []shared.EntityType, s string) *shared.EntityType {
	if s == "" {
		return nil
	}
	for i := range types {
		if types[i].Slug == shared.Slugify(s) || shared.TitleKey(types[i].Name) == shared.TitleKey(s) {
			return &types[i]
		}
	}
	return nil
}

func validStatus(s string) bool { return s == "stub" || s == "draft" || s == "complete" }

// MDFile is one file of a Markdown import.
type MDFile struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// ParseMarkdownFiles parses a folder of Markdown files (plain or Obsidian vault) into import items. Nothing is written.
func ParseMarkdownFiles(files []MDFile, types []shared.EntityType, defaultType string) []ImportItem {
	out := []ImportItem{}
	known := map[string]bool{"title": true, "type": true, "aliases": true, "alias": true, "tags": true, "tag": true, "status": true, "slug": true, "id": true, "createdAt": true, "updatedAt": true, "categories": true, "cssclasses": true}
	for _, f := range files {
		if !mdExtRe.MatchString(f.Path) || importSkipRe.MatchString(f.Path) {
			continue
		}
		warnings := []string{}
		fm := map[string]any{}
		var keys []string
		body := f.Text
		if m := frontRe.FindStringSubmatchIndex(f.Text); m != nil {
			body = f.Text[m[1]:]
			var node yaml.Node
			if err := yaml.Unmarshal([]byte(f.Text[m[2]:m[3]]), &node); err != nil {
				warnings = append(warnings, "frontmatter is not valid YAML; ignored")
			} else if len(node.Content) > 0 && node.Content[0].Kind == yaml.MappingNode {
				mn := node.Content[0]
				for i := 0; i+1 < len(mn.Content); i += 2 {
					k := mn.Content[i].Value
					if v, err := yamlToGo(mn.Content[i+1]); err == nil {
						if _, dup := fm[k]; !dup {
							keys = append(keys, k)
						}
						fm[k] = v
					}
				}
			}
		}
		body = leadNLRe.ReplaceAllString(body, "")
		segs := strings.Split(f.Path, "/")
		fmType, _ := fm["type"].(string)
		folder := ""
		if len(segs) > 1 {
			folder = segs[0]
		}
		t := matchType(types, fmType)
		if t == nil {
			t = matchType(types, folder)
		}
		if t == nil {
			t = matchType(types, defaultType)
		}
		title := mdExtRe.ReplaceAllString(segs[len(segs)-1], "")
		if v, ok := fm["title"]; ok && v != nil {
			title = jsString(v)
		}
		title = strings.TrimSpace(title)
		if t == nil {
			out = append(out, ImportItem{Title: title, Aliases: []string{}, Tags: []string{}, Status: "draft", Fields: map[string]any{}, Body: body, Source: f.Path,
				Warnings: []string{"no matching type; choose a default type"}, Action: "skip"})
			continue
		}
		fields := map[string]any{}
		var ignored []string
		// nested "fields:" first, then top-level keys (top-level wins)
		var srcKeys []string
		src := map[string]any{}
		if nested, ok := fm["fields"].(map[string]any); ok {
			nk := make([]string, 0, len(nested))
			for k := range nested {
				nk = append(nk, k)
			}
			sort.Strings(nk)
			for _, k := range nk {
				src[k] = nested[k]
				srcKeys = append(srcKeys, k)
			}
		}
		for _, k := range keys {
			if _, ok := src[k]; !ok {
				srcKeys = append(srcKeys, k)
			}
			src[k] = fm[k]
		}
		for _, k := range srcKeys {
			if known[k] || k == "fields" {
				continue
			}
			hit := false
			for _, d := range t.Fields {
				hit = hit || d.Key == k
			}
			if hit {
				fields[k] = src[k]
			} else {
				ignored = append(ignored, k)
			}
		}
		if len(ignored) > 0 {
			warnings = append(warnings, "ignored properties: "+strings.Join(ignored, ", "))
		}
		aliases := fm["aliases"]
		if aliases == nil {
			aliases = fm["alias"]
		}
		tags := fm["tags"]
		if tags == nil {
			tags = fm["tag"]
		}
		status := "draft"
		if s := jsString(fm["status"]); fm["status"] != nil && validStatus(s) {
			status = s
		}
		out = append(out, ImportItem{Type: t.Slug, Title: title, Aliases: listify(aliases), Tags: listify(tags), Status: status, Fields: fields, Body: body, Source: f.Path, Warnings: warnings})
	}
	return out
}

// parseCsv is an RFC 4180-ish parser (quoted cells, "" escapes, CRLF/LF/CR rows); blank rows are dropped.
func parseCsv(text string) [][]string {
	var rows [][]string
	var row []string
	var cell strings.Builder
	q := false
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case q:
			if c == '"' {
				if i+1 < len(text) && text[i+1] == '"' {
					cell.WriteByte('"')
					i++
				} else {
					q = false
				}
			} else {
				cell.WriteByte(c)
			}
		case c == '"':
			q = true
		case c == ',':
			row = append(row, cell.String())
			cell.Reset()
		case c == '\n' || c == '\r':
			if c == '\r' && i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			row = append(row, cell.String())
			rows = append(rows, row)
			row, cell = nil, strings.Builder{}
		default:
			cell.WriteByte(c)
		}
	}
	if cell.Len() > 0 || len(row) > 0 {
		rows = append(rows, append(row, cell.String()))
	}
	out := [][]string{}
	for _, r := range rows {
		for _, x := range r {
			if strings.TrimSpace(x) != "" {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

func ParseCsvImport(text string, types []shared.EntityType, typeSlug string) ([]ImportItem, error) {
	t := matchType(types, typeSlug)
	if t == nil {
		return nil, badRequest("unknown type %q", typeSlug)
	}
	rows := parseCsv(text)
	if len(rows) == 0 {
		return nil, badRequest("empty CSV")
	}
	cols := make([]string, len(rows[0]))
	hasTitle := false
	for i, h := range rows[0] {
		cols[i] = strings.TrimSpace(h)
		hasTitle = hasTitle || strings.ToLower(cols[i]) == "title"
	}
	if !hasTitle {
		return nil, badRequest(`CSV needs a "title" column`)
	}
	reserved := map[string]bool{"title": true, "aliases": true, "tags": true, "status": true, "body": true, "type": true}
	out := []ImportItem{}
	for i, r := range rows[1:] {
		get := func(name string) string {
			for k, c := range cols {
				if strings.ToLower(c) == name {
					if k < len(r) {
						return r[k]
					}
					return ""
				}
			}
			return ""
		}
		fields := map[string]any{}
		warnings := []string{}
		for k, c := range cols {
			if reserved[strings.ToLower(c)] || k >= len(r) || r[k] == "" {
				continue
			}
			var d *shared.FieldDef
			for j := range t.Fields {
				if t.Fields[j].Key == c || shared.TitleKey(t.Fields[j].Label) == shared.TitleKey(c) {
					d = &t.Fields[j]
					break
				}
			}
			if d == nil {
				warnings = append(warnings, `unknown column "`+c+`" ignored`)
			} else if d.Type == "multiselect" || d.IsMultiple() {
				fields[d.Key] = anyList(listify(r[k]))
			} else {
				fields[d.Key] = r[k]
			}
		}
		st := get("status")
		if !validStatus(st) {
			st = "draft"
		}
		title := strings.TrimSpace(get("title"))
		it := ImportItem{Type: t.Slug, Title: title, Aliases: listify(get("aliases")), Tags: listify(get("tags")), Status: st, Fields: fields, Body: get("body"),
			Source: "row " + itoa(i+2), Warnings: warnings}
		if title == "" {
			it.Warnings, it.Action = []string{"missing title"}, "skip"
		}
		out = append(out, it)
	}
	return out, nil
}

func anyList(s []string) []any {
	out := make([]any, len(s))
	for i, x := range s {
		out[i] = x
	}
	return out
}
