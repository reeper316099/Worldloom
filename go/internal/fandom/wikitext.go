package fandom

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// Param is one infobox row.
type Param struct{ Name, Value string }

// Article is one converted page.
type Article struct {
	Title      string
	Kind       string // infobox kind such as "Character", or "" without an infobox
	Infobox    []Param
	Body       string
	Categories []string
	Aliases    []string
	Dropped    map[string]int // templates that had no conversion
}

const maxNesting = 40

type converter struct {
	title   string
	art     *Article
	inInfo  bool
	catSeen map[string]bool
}

var (
	commentRe  = regexp.MustCompile(`(?s)<!--.*?-->`)
	refRe      = regexp.MustCompile(`(?is)<ref[^>]*/>|<ref[^>]*>.*?</ref>`)
	blockRe    = regexp.MustCompile(`(?is)<gallery[^>]*>.*?</gallery>|<references\s*/?>|</references>|<(script|style|math|timeline)[^>]*>.*?</(script|style|math|timeline)>`)
	brRe       = regexp.MustCompile(`(?i)<\s*br\s*/?\s*>`)
	tagRe      = regexp.MustCompile(`(?i)</?(small|big|font|center|span|div|nowiki|sup|sub|u|s|b|i|em|strong|p|poem|blockquote|noinclude|includeonly|onlyinclude|tabber|abbr|code|tt|table|tr|td|th|ul|ol|li|hr)\b[^>]*>`)
	tabberRe   = regexp.MustCompile(`(?is)<tabber>(.*?)</tabber>`)
	tabSplitRe = regexp.MustCompile(`\|-\|`)
	levelRe    = regexp.MustCompile(`(?m)^(={2,6})[^=\n].*?={2,6}[ \t]*$`)
	magicRe    = regexp.MustCompile(`__[A-Z]+__`)
	headingRe  = regexp.MustCompile(`^(={1,6})\s*(.*?)\s*={1,6}\s*$`)
	listRe     = regexp.MustCompile(`^([*#:;]+)\s*(.*)$`)
	boldItalRe = regexp.MustCompile(`'''''(.+?)'''''`)
	boldRe     = regexp.MustCompile(`'''(.+?)'''`)
	italRe     = regexp.MustCompile(`''(.+?)''`)
	extRe      = regexp.MustCompile(`\[(https?://[^\s\]]+)(?:\s+([^\]]*))?\]`)
	blankRe    = regexp.MustCompile(`\n{3,}`)
	spacesRe   = regexp.MustCompile(`[ \t]{2,}`)
	langRe     = regexp.MustCompile(`^[a-z]{2,3}(-[a-z]+)?:`)
	semiRe     = regexp.MustCompile(`(\s*;)+\s*`)
	emptyParen = regexp.MustCompile(`\s*\(\s*[,;]?\s*\)`)
)

// Convert turns one article's wikitext into Markdown plus its infobox and categories.
func Convert(title, text string) Article {
	a := Article{Title: title, Categories: []string{}, Aliases: []string{}, Infobox: []Param{}, Dropped: map[string]int{}}
	c := &converter{title: title, art: &a, catSeen: map[string]bool{}}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = commentRe.ReplaceAllString(text, "")
	text = refRe.ReplaceAllString(text, "")
	text = blockRe.ReplaceAllString(text, "")
	text = magicRe.ReplaceAllString(text, "")
	text = tabbers(text)
	text = c.templates(text, 0)
	text = c.tables(text)
	text = c.links(text, 0)
	a.Body = c.blocks(text)
	return a
}

// tabbers turns <tabber>Name=text|-|Other=text</tabber> into one heading per tab,
// a level below the section it sits in. Inside a template, headings would break the
// value, so each tab becomes a "Name: text" line instead.
func tabbers(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range tabberRe.FindAllStringSubmatchIndex(s, -1) {
		before := s[:m[0]]
		b.WriteString(s[last:m[0]])
		last = m[1]
		inTemplate := strings.Count(before, "{{") > strings.Count(before, "}}")
		level := 2
		if all := levelRe.FindAllStringSubmatch(before, -1); all != nil {
			level = min(len(all[len(all)-1][1])+1, 6)
		}
		marks := strings.Repeat("=", level)
		for _, part := range tabSplitRe.Split(s[m[2]:m[3]], -1) {
			name, body, ok := strings.Cut(part, "=")
			if !ok {
				name, body = "", part
			}
			name, body = strings.TrimSpace(name), strings.TrimSpace(body)
			switch {
			case body == "":
			case name == "":
				b.WriteString("\n" + body + "\n")
			case inTemplate:
				b.WriteString("\n" + name + ": " + body)
			default:
				b.WriteString("\n" + marks + " " + name + " " + marks + "\n" + body + "\n")
			}
		}
	}
	b.WriteString(s[last:])
	return b.String()
}

// ---------------------------------------------------------------- templates

// closing returns the index just past the delimiter that closes the one opening at i, or -1.
func closing(s string, i int, open, end string) int {
	depth := 0
	for j := i; j < len(s); {
		switch {
		case strings.HasPrefix(s[j:], open):
			depth++
			j += len(open)
		case strings.HasPrefix(s[j:], end):
			depth--
			j += len(end)
			if depth == 0 {
				return j
			}
		default:
			j++
		}
	}
	return -1
}

// splitArgs splits on pipes that are not inside a nested template or link.
func splitArgs(s string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "{{"), strings.HasPrefix(s[i:], "[["):
			depth++
			i++
		case (strings.HasPrefix(s[i:], "}}") || strings.HasPrefix(s[i:], "]]")) && depth > 0:
			depth--
			i++
		case s[i] == '|' && depth == 0:
			out = append(out, s[last:i])
			last = i + 1
		}
	}
	return append(out, s[last:])
}

var paramNameRe = regexp.MustCompile(`^[\p{L}\p{N} _.\-]{1,60}$`)

type call struct {
	name  string
	pos   []string
	named []Param
}

func parseCall(inner string) call {
	parts := splitArgs(inner)
	name := strings.TrimSpace(parts[0])
	if len(name) > 9 && strings.EqualFold(name[:9], "template:") {
		name = strings.TrimSpace(name[9:])
	}
	out := call{name: name}
	for _, p := range parts[1:] {
		if k, v, ok := strings.Cut(p, "="); ok && paramNameRe.MatchString(strings.TrimSpace(k)) {
			out.named = append(out.named, Param{strings.TrimSpace(k), strings.TrimSpace(v)})
		} else {
			out.pos = append(out.pos, strings.TrimSpace(p))
		}
	}
	return out
}

func (t call) get(name string) string {
	for _, p := range t.named {
		if strings.EqualFold(p.Name, name) {
			return p.Value
		}
	}
	return ""
}

func (t call) arg(i int) string {
	if i < len(t.pos) {
		return t.pos[i]
	}
	return ""
}

// isInfobox: a template with a name or image and several named rows.
func (t call) isInfobox() bool {
	return len(t.named) >= 4 && (t.get("name") != "" || t.get("image") != "" || strings.Contains(strings.ToLower(t.name), "infobox"))
}

var kindNoiseRe = regexp.MustCompile(`(?i)\([^)]*\)|\binfobox\b|\btemplates?\b`)

// kindOf turns "Some Wiki:Character Template (North)" or "Infobox character" into "Character".
func kindOf(name string) string {
	if i := strings.LastIndex(name, ":"); i >= 0 {
		name = name[i+1:]
	}
	k := strings.Join(strings.Fields(kindNoiseRe.ReplaceAllString(strings.ReplaceAll(name, "_", " "), " ")), " ")
	if k == "" {
		return "Infobox"
	}
	r := []rune(k)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

func (c *converter) templates(s string, depth int) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "{{")
		if i < 0 {
			break
		}
		end := closing(s, i, "{{", "}}")
		if end < 0 { // unbalanced: drop the braces and keep going
			b.WriteString(s[:i])
			s = s[i+2:]
			continue
		}
		b.WriteString(s[:i])
		if depth < maxNesting {
			b.WriteString(c.expand(parseCall(s[i+2:end-2]), depth))
		}
		s = s[end:]
	}
	b.WriteString(s)
	return b.String()
}

func (c *converter) expand(t call, depth int) string {
	inner := func(s string) string { return strings.TrimSpace(c.templates(s, depth+1)) }
	low := strings.ToLower(t.name)
	if !c.inInfo && c.art.Kind == "" && t.isInfobox() {
		c.inInfo = true
		c.art.Kind = kindOf(t.name)
		for _, p := range t.named {
			v := c.cell(c.links(inner(p.Value), 0))
			if v != "" && !strings.EqualFold(p.Name, "image") && !strings.EqualFold(p.Name, "name") {
				c.art.Infobox = append(c.art.Infobox, Param{p.Name, v})
			}
		}
		c.inInfo = false
		return ""
	}
	// later infoboxes (one per tab, usually) repeat the first
	if c.art.Kind != "" && t.isInfobox() {
		return ""
	}
	switch {
	case low == "succession box":
		title := c.cell(c.links(inner(t.get("title")), 0))
		if title == "" {
			return ""
		}
		row := "\n* " + title
		if v := c.cell(c.links(inner(t.get("years")), 0)); v != "" {
			row += " (" + v + ")"
		}
		if v := c.cell(c.links(inner(t.get("before")), 0)); v != "" {
			row += ". Before: " + v
		}
		if v := c.cell(c.links(inner(t.get("after")), 0)); v != "" {
			row += ". After: " + v
		}
		return row
	case low == "pagename" || low == "basepagename":
		return c.title
	case low == "translation" || low == "nihongo":
		var rest []string
		for i := 1; i < len(t.pos); i++ {
			if v := inner(t.pos[i]); v != "" {
				rest = append(rest, v)
			}
		}
		if len(rest) == 0 {
			return inner(t.arg(0))
		}
		return inner(t.arg(0)) + " (" + strings.Join(rest, ", ") + ")"
	case low == "ruby":
		if r := inner(t.arg(1)); r != "" {
			return inner(t.arg(0)) + " (" + r + ")"
		}
		return inner(t.arg(0))
	case low == "w" || low == "wp":
		if len(t.pos) > 1 {
			return inner(t.arg(1))
		}
		return inner(t.arg(0))
	case low == "color" || low == "colour" || low == "hidden" || low == "font color":
		return c.templates(t.arg(1), depth+1)
	case strings.HasPrefix(low, "scroll"):
		if v := t.get("content"); v != "" {
			return c.templates(v, depth+1)
		}
		return c.templates(t.arg(0), depth+1)
	case low == "quote" || low == "quotes" || low == "cquote":
		q, who := t.arg(0), t.arg(1)
		if len(t.pos) > 2 { // {{Quotes|id|text|speaker}}
			q, who = t.arg(1), t.arg(2)
		}
		q = inner(q)
		if q == "" {
			return ""
		}
		out := "\n\n> " + strings.ReplaceAll(q, "\n", "\n> ")
		if who = strings.NewReplacer("'''", "", "''", "").Replace(inner(who)); who != "" {
			out += "\n\n— " + strings.ReplaceAll(who, "\n", " ") // outside the quote, so both stay editable
		}
		return out + "\n\n"
	case low == "main" || low == "see also":
		var links []string
		for _, p := range t.pos {
			if p = inner(p); p != "" {
				links = append(links, "[["+p+"]]")
			}
		}
		if len(links) == 0 {
			return ""
		}
		return "\n''See also: " + strings.Join(links, ", ") + "''\n"
	case low == "!":
		return "|"
	// citations, layout and navigation boxes carry no page content
	case low == "qref" || low == "ref" || low == "clear" || low == "stub" || low == "-" || low == "toc" || low == "reflist" ||
		low == "gradient" || low == "radius" || low == "start box" || low == "end box" || low == "foot" ||
		strings.HasPrefix(low, "defaultsort") || strings.HasSuffix(low, "content") || strings.HasSuffix(low, "nav") ||
		strings.Contains(low, "tab template") || strings.HasSuffix(low, "appearances"):
		return ""
	}
	if t.name != "" {
		c.art.Dropped[t.name]++
	}
	return ""
}

// ---------------------------------------------------------------- links

func (c *converter) links(s string, depth int) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "[[")
		if i < 0 {
			break
		}
		end := closing(s, i, "[[", "]]")
		if end < 0 {
			b.WriteString(s[:i])
			s = s[i+2:]
			continue
		}
		b.WriteString(s[:i])
		if depth < maxNesting {
			b.WriteString(c.link(s[i+2:end-2], depth))
		}
		s = s[end:]
	}
	b.WriteString(s)
	return b.String()
}

func (c *converter) link(inner string, depth int) string {
	parts := splitArgs(inner)
	target := strings.TrimSpace(strings.ReplaceAll(parts[0], "_", " "))
	label := ""
	if len(parts) > 1 {
		label = strings.TrimSpace(c.links(parts[len(parts)-1], depth+1))
	}
	low := strings.ToLower(target)
	switch {
	case strings.HasPrefix(low, "category:"):
		name := strings.TrimSpace(target[len("category:"):])
		if name != "" && !c.catSeen[name] {
			c.catSeen[name] = true
			c.art.Categories = append(c.art.Categories, name)
		}
		return ""
	case strings.HasPrefix(low, "file:"), strings.HasPrefix(low, "image:"):
		return "" // exports carry no image files
	case strings.HasPrefix(low, "wikipedia:"), strings.HasPrefix(low, "w:"), strings.HasPrefix(target, ":"), langRe.MatchString(target):
		if label == "" {
			if langRe.MatchString(target) { // interlanguage link
				return ""
			}
			return target[strings.LastIndex(target, ":")+1:]
		}
		return label
	}
	page, section, _ := strings.Cut(target, "#")
	page = strings.TrimSpace(page)
	if page == "" { // a link to a section of this page
		if label != "" {
			return label
		}
		return section
	}
	// "Name/Anime Continuity" tabs are merged into "Name"
	if base, _, ok := strings.Cut(page, "/"); ok && base != "" {
		page = base
		section = ""
	}
	out := page
	if section != "" {
		out += "#" + section
	}
	if label != "" && label != out {
		out += "|" + strings.NewReplacer("[", "(", "]", ")", "|", "/").Replace(label)
	}
	return "[[" + out + "]]"
}

// ---------------------------------------------------------------- tables

// cell flattens a value to one line.
func (c *converter) cell(s string) string {
	s = brRe.ReplaceAllString(s, "; ")
	s = tagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.NewReplacer("'''", "", "''", "").Replace(s)
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "*#:;")); l != "" {
			lines = append(lines, l)
		}
	}
	s = spacesRe.ReplaceAllString(semiRe.ReplaceAllString(strings.Join(lines, "; "), "; "), " ")
	return strings.Trim(strings.TrimSpace(s), ";, ")
}

// tables turns {| … |} into Markdown tables, innermost first.
func (c *converter) tables(s string) string {
	for n := 0; n < 500; n++ {
		i := strings.LastIndex(s, "{|")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i:], "\n|}")
		if j < 0 {
			return s[:i] + s[i+2:]
		}
		s = s[:i] + c.table(s[i+2:i+j]) + s[i+j+3:]
	}
	return s
}

// cellText drops a leading "style=… |" attribute part.
func cellText(s string) string {
	if parts := splitArgs(s); len(parts) > 1 && strings.Contains(parts[0], "=") {
		return strings.Join(parts[1:], "|")
	}
	return s
}

func (c *converter) table(src string) string {
	var rows [][]string
	var row []string
	flush := func() {
		if len(row) > 0 {
			rows = append(rows, row)
			row = nil
		}
	}
	for i, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case i == 0: // table attributes
		case strings.HasPrefix(t, "|-"):
			flush()
		case strings.HasPrefix(t, "|+"):
		case strings.HasPrefix(t, "|"), strings.HasPrefix(t, "!"):
			sep := string(t[0]) + string(t[0])
			for _, p := range strings.Split(t[1:], sep) {
				row = append(row, cellText(p))
			}
		case len(row) > 0 && t != "":
			row[len(row)-1] += "\n" + t
		}
	}
	flush()
	width := 0
	var clean [][]string
	for _, r := range rows {
		any := false
		for k := range r {
			r[k] = strings.ReplaceAll(c.cell(c.links(r[k], 0)), "|", `\|`)
			any = any || r[k] != ""
		}
		if any {
			clean = append(clean, r)
			width = max(width, len(r))
		}
	}
	if width == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n")
	for i, r := range clean {
		for len(r) < width {
			r = append(r, "")
		}
		b.WriteString("| " + strings.Join(r, " | ") + " |\n")
		if i == 0 {
			b.WriteString("|" + strings.Repeat(" --- |", width) + "\n")
		}
	}
	b.WriteString("\n")
	return b.String()
}

// ---------------------------------------------------------------- blocks

func (c *converter) inline(s string) string {
	s = extRe.ReplaceAllStringFunc(s, func(m string) string {
		g := extRe.FindStringSubmatch(m)
		if strings.TrimSpace(g[2]) == "" {
			return "<" + g[1] + ">"
		}
		return "[" + strings.TrimSpace(g[2]) + "](" + g[1] + ")"
	})
	wrap := func(re *regexp.Regexp, mark string) {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			body := re.FindStringSubmatch(m)[1]
			t := strings.TrimSpace(body)
			if t == "" {
				return body
			}
			// Markdown emphasis cannot begin or end with a space
			lead := body[:len(body)-len(strings.TrimLeft(body, " "))]
			tail := body[len(strings.TrimRight(body, " ")):]
			return lead + mark + t + mark + tail
		})
	}
	wrap(boldItalRe, "***")
	wrap(boldRe, "**")
	wrap(italRe, "*")
	s = emptyParen.ReplaceAllString(s, "")
	return s
}

// blocks converts headings, lists and paragraphs line by line and removes sections left empty.
func (c *converter) blocks(s string) string {
	s = brRe.ReplaceAllString(s, "\n")
	s = tagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	type line struct {
		text  string
		level int // heading level, 0 for content
	}
	var lines []line
	prevList := false
	var widths, counts []int // marker width and item number at each open list level
	var kinds []byte         // "*" or "#" at each level
	add := func(l line) { lines = append(lines, l) }
	for _, raw := range strings.Split(s, "\n") {
		t := strings.TrimSpace(spacesRe.ReplaceAllString(raw, " "))
		isList := false
		switch {
		case t == "" || t == "----":
			add(line{})
		case headingRe.MatchString(t):
			m := headingRe.FindStringSubmatch(t)
			level := max(len(m[1]), 2)
			title := strings.NewReplacer("**", "", "*", "").Replace(c.inline(m[2]))
			add(line{})
			add(line{strings.Repeat("#", level) + " " + title, level})
			add(line{})
		case listRe.MatchString(t):
			m := listRe.FindStringSubmatch(t)
			marks, rest := m[1], c.inline(m[2])
			if rest == "" {
				continue
			}
			last := marks[len(marks)-1]
			switch last {
			case ';':
				add(line{})
				add(line{text: "**" + strings.Trim(rest, "*") + "**"})
				add(line{})
			case ':':
				add(line{text: rest})
				add(line{})
			default:
				isList = true
				if !prevList {
					add(line{})
					widths, counts, kinds = nil, nil, nil
				}
				// an item can sit at most one level below the one before it (wikitext allows jumps)
				level := min(len(marks)-1, len(widths))
				n := 1
				if level < len(counts) && kinds[level] == last {
					n = counts[level] + 1
				}
				bullet := "- "
				if last == '#' {
					bullet = strconv.Itoa(n) + ". "
				}
				indent := 0
				for _, w := range widths[:level] {
					indent += w
				}
				if level == 0 && len(kinds) > 0 && kinds[0] != last {
					add(line{}) // a different kind of list starts
				}
				widths, counts, kinds = append(widths[:level], len(bullet)), append(counts[:level], n), append(kinds[:level], last)
				add(line{text: strings.Repeat(" ", indent) + bullet + rest})
			}
		default:
			v := c.inline(t)
			if v == "" {
				continue
			}
			if prevList {
				add(line{})
			}
			// each wikitext line is its own paragraph unless it continues a quote or table
			if n := len(lines); n > 0 && lines[n-1].text != "" && !(strings.HasPrefix(v, ">") || strings.HasPrefix(v, "|")) {
				add(line{})
			}
			add(line{text: v})
		}
		prevList = isList
	}
	// a heading with nothing before the next heading of the same or higher level is dropped
	keep := make([]bool, len(lines))
	has := map[int]bool{}
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		switch {
		case l.level > 0:
			keep[i] = has[l.level]
			for lv := l.level; lv <= 6; lv++ {
				has[lv] = false
			}
			if keep[i] {
				for lv := 1; lv < l.level; lv++ {
					has[lv] = true
				}
			}
		default:
			keep[i] = true
			if l.text != "" {
				for lv := 1; lv <= 6; lv++ {
					has[lv] = true
				}
			}
		}
	}
	var b strings.Builder
	for i, l := range lines {
		if keep[i] {
			b.WriteString(l.text + "\n")
		}
	}
	out := strings.TrimSpace(blankRe.ReplaceAllString(b.String(), "\n\n"))
	if out != "" {
		out += "\n"
	}
	return out
}
