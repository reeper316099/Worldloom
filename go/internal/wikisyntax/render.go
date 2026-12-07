package wikisyntax

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/reeper316099/worldloom/internal/shared"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var claimKinds = map[string]bool{"confirmed": true, "inferred": true, "theory": true, "retconned": true}

// LinkResolution is how the host app resolves a wiki link.
type LinkResolution struct {
	Href   string
	Exists bool
	Title  string // display text when the link has no label
	Hidden bool   // target is spoiler-gated: render greyed, no target data
}

// RenderOptions plug in the host app's knowledge (pages, sources, spoiler state).
type RenderOptions struct {
	ResolveLink     func(WikiLink) LinkResolution
	ResolveCitation func(text string) (label, sourceID string, ok bool)
	HideDm          bool
	Continuity      string
	IsRevealed      func(r shared.Reveal, key string) bool
	Infobox         func() (string, bool) // trusted HTML
	Embed           func(WikiLink) (string, bool)
}

type Heading struct {
	Depth int    `json:"depth"`
	Text  string `json:"text"`
	ID    string `json:"id"`
}

type Claim struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Cited bool   `json:"cited"`
}

type HiddenBlock struct {
	Key    string        `json:"key"`
	Reveal shared.Reveal `json:"reveal"`
}

type RenderResult struct {
	HTML         string        `json:"html"`
	Headings     []Heading     `json:"headings"`
	Links        []WikiLink    `json:"links"`
	Citations    []string      `json:"citations"`
	Claims       []Claim       `json:"claims"`
	HiddenBlocks []HiddenBlock `json:"hiddenBlocks"`
}

// EscapeHTML escapes the five HTML-significant characters (same set as the TypeScript escapeHtml).
func EscapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace(s)
}

func jsNum(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e21 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func revealFromAttrs(a map[string]string) *shared.Reveal {
	if a["arc"] != "" {
		return &shared.Reveal{ArcID: a["arc"]}
	}
	at, err := strconv.ParseFloat(a["at"], 64)
	if a["src"] != "" && err == nil && !math.IsInf(at, 0) {
		return &shared.Reveal{SourceID: a["src"], At: at}
	}
	return nil
}

type state struct {
	o        RenderOptions
	r        *RenderResult
	ph       map[string]string
	nPH      int
	nSpoiler int
	seenIDs  map[string]int
}

func (s *state) placeholder(htmlStr string) string {
	id := fmt.Sprintf("p%d", s.nPH)
	s.nPH++
	s.ph[id] = htmlStr
	return id
}

// ---------------------------------------------------------------- AST transform (per Markdown chunk)

type transformer struct{ s *state }

func plainText(n ast.Node, src []byte, s *state) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		switch x := n.(type) {
		case *ast.Text:
			b.Write(x.Segment.Value(src))
			if x.SoftLineBreak() || x.HardLineBreak() {
				b.WriteByte('\n')
			}
			return
		case *ast.String:
			b.Write(x.Value)
			return
		case *WikiLinkNode:
			b.WriteString(shownText(x.Link, s))
			return
		case *MacroNode:
			if x.Name == "src" {
				label := x.Arg
				if s.o.ResolveCitation != nil {
					if l, _, ok := s.o.ResolveCitation(x.Arg); ok {
						label = l
					}
				}
				b.WriteString(label)
			}
			return
		case *ast.CodeSpan:
			for c := x.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					b.Write(t.Segment.Value(src))
				}
			}
			return
		}
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func (t transformer) resolve(l WikiLink) LinkResolution {
	if t.s.o.ResolveLink == nil {
		return LinkResolution{Href: "#", Exists: true}
	}
	return t.s.o.ResolveLink(l)
}

func shownText(l WikiLink, s *state) string {
	res := LinkResolution{Href: "#", Exists: true}
	if s.o.ResolveLink != nil {
		res = s.o.ResolveLink(l)
	}
	if res.Hidden {
		if res.Title != "" {
			return res.Title
		}
		return "???"
	}
	if l.HasLbl {
		return l.Label
	}
	if res.Title != "" {
		return res.Title
	}
	if l.Name != "" {
		return l.Name
	}
	return l.Section
}

func (t transformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	s := t.s
	// 1. paragraphs that are only {{toc}} / {{infobox}} / {{embed: X}} become placeholders
	var paras []*ast.Paragraph
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if p, ok := n.(*ast.Paragraph); ok && entering {
			paras = append(paras, p)
		}
		return ast.WalkContinue, nil
	})
	for _, p := range paras {
		var macro *MacroNode
		only := true
		for c := p.FirstChild(); c != nil; c = c.NextSibling() {
			if m, ok := c.(*MacroNode); ok && macro == nil && (m.Name == "toc" || m.Name == "infobox" || m.Name == "embed") {
				macro = m
				continue
			}
			if tx, ok := c.(*ast.Text); ok && strings.TrimSpace(string(tx.Segment.Value(src))) == "" {
				continue
			}
			only = false
		}
		if macro == nil || !only {
			continue
		}
		var htmlStr string
		switch macro.Name {
		case "toc":
			htmlStr = "\x00toc"
		case "infobox":
			if s.o.Infobox != nil {
				htmlStr, _ = s.o.Infobox()
			}
		case "embed":
			l, ok := ParseLinkInner(macro.Arg)
			got := ""
			found := false
			if ok && s.o.Embed != nil {
				l.Raw = macro.Raw
				got, found = s.o.Embed(l)
			}
			if found {
				s.r.Links = append(s.r.Links, l)
				htmlStr = got
			} else {
				htmlStr = `<div class="embed-missing">Embed unavailable: ` + EscapeHTML(macro.Arg) + `</div>`
			}
		}
		ph := &PlaceholderNode{ID: s.placeholder(htmlStr)}
		p.Parent().ReplaceChild(p.Parent(), p, ph)
	}
	// 2. wrap claim markers (per parent, like the TypeScript version); drop unbalanced markers
	var parents []ast.Node
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && n.HasChildren() {
			parents = append(parents, n)
		}
		return ast.WalkContinue, nil
	})
	for _, parent := range parents {
		var open *MacroNode
		var collected []ast.Node
		for c := parent.FirstChild(); c != nil; {
			next := c.NextSibling()
			m, isMacro := c.(*MacroNode)
			switch {
			case isMacro && m.Name == "claim" && open == nil:
				if claimKinds[m.Arg] {
					open, collected = m, nil
				} else { // unknown kind: literal text
					parent.ReplaceChild(parent, c, ast.NewString([]byte(m.Raw)))
				}
			case isMacro && m.Name == "claim":
				parent.RemoveChild(parent, c) // nested opener: ignored
			case isMacro && m.Name == "endclaim":
				if open != nil {
					cl := &ClaimNode{ClaimKind: open.Arg}
					cited := false
					for _, n := range collected {
						if mm, ok := n.(*MacroNode); ok && mm.Name == "src" {
							cited = true
						}
					}
					parent.InsertBefore(parent, open, cl)
					parent.RemoveChild(parent, open)
					for _, n := range collected {
						parent.RemoveChild(parent, n)
						cl.AppendChild(cl, n)
					}
					s.r.Claims = append(s.r.Claims, Claim{Kind: cl.ClaimKind, Text: plainText(cl, src, s), Cited: cited})
					open, collected = nil, nil
				}
				parent.RemoveChild(parent, c)
			case open != nil:
				collected = append(collected, c)
			}
			c = next
		}
		if open != nil {
			parent.RemoveChild(parent, open)
		}
	}
	// 3. drop raw HTML entirely; heading ids (h-<slug>, de-duplicated across the whole page)
	var drop []ast.Node
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *ast.HTMLBlock, *ast.RawHTML:
			drop = append(drop, n)
			return ast.WalkSkipChildren, nil
		case *ast.Heading:
			txt := plainText(x, src, s)
			id := "h-" + shared.Slugify(txt)
			c := s.seenIDs[id]
			s.seenIDs[id] = c + 1
			if c > 0 {
				id += "-" + strconv.Itoa(c+1)
			}
			x.SetAttributeString("id", []byte(id))
			s.r.Headings = append(s.r.Headings, Heading{Depth: x.Level, Text: txt, ID: id})
		}
		return ast.WalkContinue, nil
	})
	for _, n := range drop {
		if p := n.Parent(); p != nil {
			p.RemoveChild(p, n)
		}
	}
}

// ---------------------------------------------------------------- renderers

type nodeRenderer struct{ s *state }

func (r nodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindWikiLink, r.wikiLink)
	reg.Register(KindMacro, r.macro)
	reg.Register(KindClaim, r.claim)
	reg.Register(KindPlaceholder, r.placeholder)
	reg.Register(ast.KindRawHTML, skip)
	reg.Register(ast.KindHTMLBlock, skip)
}

func skip(util.BufWriter, []byte, ast.Node, bool) (ast.WalkStatus, error) {
	return ast.WalkSkipChildren, nil
}

func (r nodeRenderer) wikiLink(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	l := n.(*WikiLinkNode).Link
	res := LinkResolution{Href: "#", Exists: true}
	if r.s.o.ResolveLink != nil {
		res = r.s.o.ResolveLink(l)
	}
	if !res.Hidden {
		r.s.r.Links = append(r.s.r.Links, l)
	}
	cls := "wikilink"
	if !res.Exists {
		cls += " redlink"
	}
	if res.Hidden {
		cls += " gated"
	}
	target := l.Name
	if res.Hidden {
		target = ""
	}
	fmt.Fprintf(w, `<a href="%s" class="%s" data-target="%s">%s</a>`, EscapeHTML(res.Href), cls, EscapeHTML(target), EscapeHTML(shownText(l, r.s)))
	return ast.WalkSkipChildren, nil
}

func (r nodeRenderer) macro(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	m := n.(*MacroNode)
	switch m.Name {
	case "src":
		label, sid := m.Arg, ""
		if r.s.o.ResolveCitation != nil {
			if l, id, ok := r.s.o.ResolveCitation(m.Arg); ok {
				label, sid = l, id
			}
		}
		r.s.r.Citations = append(r.s.r.Citations, m.Arg)
		fmt.Fprintf(w, `<span class="cite" data-source="%s" title="%s">%s</span>`, EscapeHTML(sid), EscapeHTML(m.Arg), EscapeHTML(label))
	case "claim", "endclaim":
		// unbalanced markers render nothing
	default: // toc/infobox/embed used inline: literal text
		_, _ = w.WriteString(EscapeHTML(m.Raw))
	}
	return ast.WalkSkipChildren, nil
}

func (r nodeRenderer) claim(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	k := n.(*ClaimNode).ClaimKind
	if entering {
		fmt.Fprintf(w, `<mark class="claim claim-%s" data-claim="%s" title="%s">`, k, k, k)
	} else {
		_, _ = w.WriteString("</mark>")
	}
	return ast.WalkContinue, nil
}

func (r nodeRenderer) placeholder(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		fmt.Fprintf(w, `<div data-wl="%s"></div>`, n.(*PlaceholderNode).ID)
	}
	return ast.WalkSkipChildren, nil
}

// ---------------------------------------------------------------- driver

func newMarkdown(s *state) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Footnote),
		goldmark.WithParserOptions(
			parser.WithInlineParsers(
				util.Prioritized(wikiLinkParser{}, 150),
				util.Prioritized(macroParser{}, 150),
			),
			parser.WithASTTransformers(util.Prioritized(transformer{s}, 100)),
		),
		goldmark.WithRendererOptions(
			ghtml.WithXHTML(),
			renderer.WithNodeRenderers(util.Prioritized(nodeRenderer{s}, 100)),
		),
	)
}

var policy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowElements("nav", "aside", "section", "mark", "div", "span", "sup", "sub", "del", "input", "details", "summary")
	p.AllowAttrs("class", "id", "title").Globally()
	p.AllowDataAttributes()
	p.AllowAttrs("type", "checked", "disabled").OnElements("input")
	p.RequireNoFollowOnLinks(false)
	p.AllowRelativeURLs(true)
	p.AllowURLSchemes("http", "https", "mailto")
	return p
}()

var placeholderRe = regexp.MustCompile(`<div data-wl="(p\d+)"></div>`)

// Render converts wiki Markdown to sanitized HTML. Withheld spoiler/continuity/dm blocks are removed, not hidden.
func Render(source string, o RenderOptions) RenderResult {
	r := RenderResult{Headings: []Heading{}, Links: []WikiLink{}, Citations: []string{}, Claims: []Claim{}, HiddenBlocks: []HiddenBlock{}}
	s := &state{o: o, r: &r, ph: map[string]string{}, seenIDs: map[string]int{}}
	md := newMarkdown(s)
	var out bytes.Buffer
	renderBlocks(&out, parseBlocks(source), source, s, md)
	clean := policy.Sanitize(out.String())
	// bluemonday drops href="#" (it parses to an empty URL); wikilinks we emitted always carry an href first,
	// so one that starts with class= lost exactly that "#".
	clean = strings.ReplaceAll(clean, `<a class="wikilink`, `<a href="#" class="wikilink`)
	r.HTML = placeholderRe.ReplaceAllStringFunc(clean, func(m string) string {
		id := placeholderRe.FindStringSubmatch(m)[1]
		if h := s.ph[id]; h == "\x00toc" {
			return tocHTML(r.Headings)
		} else {
			return h
		}
	})
	return r
}

func renderBlocks(out *bytes.Buffer, blocks []block, source string, s *state, md goldmark.Markdown) {
	for _, b := range blocks {
		if !b.isContainer() {
			if strings.TrimSpace(b.text) != "" {
				_ = md.Convert([]byte(b.text), out)
			}
			continue
		}
		switch b.name {
		case "spoiler":
			rv := revealFromAttrs(b.attrs)
			key := "spoiler:" + strconv.Itoa(s.nSpoiler)
			s.nSpoiler++
			if rv != nil && s.o.IsRevealed != nil && !s.o.IsRevealed(*rv, key) {
				s.r.HiddenBlocks = append(s.r.HiddenBlocks, HiddenBlock{Key: key, Reveal: *rv})
				what := rv.SourceID + " " + jsNum(rv.At)
				if rv.IsArc() {
					what = "arc " + rv.ArcID
				}
				fmt.Fprintf(out, `<div class="spoiler-hidden" data-key="%s"><p>Spoiler for %s · Click to reveal</p></div>`, key, EscapeHTML(what))
				continue
			}
			fmt.Fprintf(out, `<div class="spoiler" data-key="%s">`, key)
			renderBlocks(out, b.children, source, s, md)
			out.WriteString("</div>")
		case "continuity":
			ids := splitIDs(b.attrs["ids"])
			if s.o.Continuity != "" && len(ids) > 0 && !shared.Contains(ids, s.o.Continuity) {
				continue
			}
			fmt.Fprintf(out, `<div class="continuity" data-ids="%s">`, EscapeHTML(strings.Join(ids, ",")))
			renderBlocks(out, b.children, source, s, md)
			out.WriteString("</div>")
		case "dm":
			if s.o.HideDm {
				continue
			}
			out.WriteString(`<div class="dm-only">`)
			renderBlocks(out, b.children, source, s, md)
			out.WriteString("</div>")
		case "diff":
			out.WriteString(`<div class="diff">`)
			renderBlocks(out, b.children, source, s, md)
			out.WriteString("</div>")
		case "toggle": // a collapsible section; the title is plain text
			title := strings.TrimSpace(b.attrs["title"])
			if title == "" {
				title = "Details"
			}
			fmt.Fprintf(out, `<details class="toggle"><summary>%s</summary>`, EscapeHTML(title))
			renderBlocks(out, b.children, source, s, md)
			out.WriteString("</details>")
		case "callout":
			typ := b.attrs["type"]
			if typ == "" {
				typ = "note"
			}
			fmt.Fprintf(out, `<aside class="callout callout-%s">`, EscapeHTML(typ))
			renderBlocks(out, b.children, source, s, md)
			out.WriteString("</aside>")
		default: // unknown directive: keep its source text literally
			out.WriteString(`<p>` + EscapeHTML(source[b.start:b.end]) + `</p>`)
		}
	}
}

func splitIDs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func tocHTML(hs []Heading) string {
	if len(hs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<nav class="toc"><ol>`)
	for _, h := range hs {
		fmt.Fprintf(&b, `<li class="d%d"><a href="#%s">%s</a></li>`, h.Depth, h.ID, EscapeHTML(h.Text))
	}
	b.WriteString(`</ol></nav>`)
	return b.String()
}

// RedactOptions decide which blocks to withhold (same rules as Render).
type RedactOptions struct {
	Continuity string
	HideDm     bool
	IsRevealed func(r shared.Reveal, key string) bool
}

// Redact returns the source with withheld blocks removed, for indexing in reader mode.
func Redact(source string, o RedactOptions) string {
	if !strings.Contains(source, ":::") {
		return source
	}
	var ranges [][2]int
	n := 0
	var walk func([]block)
	walk = func(bs []block) {
		for _, b := range bs {
			if !b.isContainer() {
				continue
			}
			hide := false
			switch b.name {
			case "spoiler":
				rv := revealFromAttrs(b.attrs)
				key := "spoiler:" + strconv.Itoa(n)
				n++
				hide = rv != nil && o.IsRevealed != nil && !o.IsRevealed(*rv, key)
			case "dm":
				hide = o.HideDm
			case "continuity":
				ids := splitIDs(b.attrs["ids"])
				hide = o.Continuity != "" && len(ids) > 0 && !shared.Contains(ids, o.Continuity)
			}
			if hide {
				ranges = append(ranges, [2]int{b.start, b.end})
				continue
			}
			walk(b.children)
		}
	}
	walk(parseBlocks(source))
	var out strings.Builder
	pos := 0
	for _, r := range ranges {
		out.WriteString(source[pos:r[0]])
		pos = r[1]
	}
	out.WriteString(source[pos:])
	return out.String()
}
