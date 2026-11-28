// Package wikisyntax is Worldloom's Markdown dialect (Go port of packages/wikisyntax): wiki links,
// citations, claims, directive blocks (spoiler/continuity/dm/diff/callout), toc/infobox/embed,
// a sanitized renderer, spoiler redaction, and link extraction/rewriting.
package wikisyntax

import (
	"regexp"
	"strings"
)

// WikiLink is one [[...]] link. Start/End are byte offsets into the original source.
type WikiLink struct {
	Raw     string `json:"raw"`
	Name    string `json:"name"`
	Type    string `json:"type,omitempty"`
	Section string `json:"section,omitempty"`
	Label   string `json:"label,omitempty"`
	HasLbl  bool   `json:"-"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

// ParseLinkInner parses the text between [[ and ]]. ok=false for an empty link.
func ParseLinkInner(inner string) (WikiLink, bool) {
	var l WikiLink
	target := inner
	if i := strings.IndexByte(inner, '|'); i >= 0 {
		target = inner[:i]
		l.Label = strings.TrimSpace(inner[i+1:])
		l.HasLbl = l.Label != ""
	}
	target = strings.TrimSpace(target)
	if h := strings.IndexByte(target, '#'); h >= 0 {
		l.Section = strings.TrimSpace(target[h+1:])
		target = strings.TrimSpace(target[:h])
	}
	if len(target) > 5 && strings.EqualFold(target[:5], "type:") {
		if slash := strings.IndexByte(target[5:], '/'); slash > 0 && 5+slash+1 < len(target) {
			l.Type = strings.TrimSpace(target[5 : 5+slash])
			target = strings.TrimSpace(target[5+slash+1:])
		}
	}
	l.Name = target
	if l.Name == "" && l.Section == "" {
		return l, false
	}
	return l, true
}

// FormatLink renders a link back to [[...]] syntax.
func FormatLink(l WikiLink) string {
	var b strings.Builder
	b.WriteString("[[")
	if l.Type != "" {
		b.WriteString("type:" + l.Type + "/")
	}
	b.WriteString(l.Name)
	if l.Section != "" {
		b.WriteString("#" + l.Section)
	}
	if l.HasLbl {
		b.WriteString("|" + l.Label)
	}
	b.WriteString("]]")
	return b.String()
}

// MaskCode replaces fenced code blocks and inline code spans with spaces (offsets stay valid).
func MaskCode(src string) string {
	if strings.IndexByte(src, '`') < 0 && strings.IndexByte(src, '~') < 0 {
		return src // nothing that can start code: no copy needed
	}
	b := []byte(src)
	blank := func(from, to int) {
		for i := from; i < to && i < len(b); i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
	// fenced blocks: a line of 0-3 spaces + ``` or ~~~ (3+), closed by a line starting with the same fence
	pos := 0
	inFence := ""
	fenceStart := 0
	for _, ln := range splitLinesKeep(src) {
		trimmed := strings.TrimLeft(ln, " ")
		indent := len(ln) - len(trimmed)
		if inFence == "" {
			if indent <= 3 {
				if f := fenceOf(trimmed); f != "" {
					inFence, fenceStart = f, pos
				}
			}
		} else if indent <= 3 && strings.HasPrefix(trimmed, inFence) && strings.Trim(strings.TrimRight(trimmed, "\r\n"), inFence[:1]+" \t") == "" {
			blank(fenceStart, pos+len(strings.TrimRight(ln, "\n")))
			inFence = ""
		}
		pos += len(ln)
	}
	if inFence != "" {
		blank(fenceStart, len(b))
	}
	// inline code spans on what is left: a run of N backticks closed by the next run of exactly N
	for i := 0; i < len(b); {
		if b[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(b) && b[j] == '`' {
			j++
		}
		n := j - i
		closed := -1
		for k := j; k < len(b); {
			if b[k] != '`' {
				k++
				continue
			}
			e := k
			for e < len(b) && b[e] == '`' {
				e++
			}
			if e-k == n && k > j {
				closed = e
				break
			}
			k = e
		}
		if closed < 0 {
			i = j
			continue
		}
		blank(i, closed)
		i = closed
	}
	return string(b)
}

func fenceOf(trimmed string) string {
	for _, c := range []string{"`", "~"} {
		n := 0
		for n < len(trimmed) && trimmed[n] == c[0] {
			n++
		}
		if n >= 3 {
			return strings.Repeat(c, n)
		}
	}
	return ""
}

func splitLinesKeep(s string) []string {
	var out []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

// ExtractLinks returns every wiki link outside code, with offsets into the original source.
func ExtractLinks(source string) []WikiLink {
	masked := MaskCode(source)
	var out []WikiLink
	for i := 0; i+4 < len(masked); {
		j := strings.Index(masked[i:], "[[")
		if j < 0 {
			break
		}
		start := i + j
		k := start + 2
		for k < len(masked) && masked[k] != ']' && masked[k] != '[' && masked[k] != '\n' {
			k++
		}
		if k+1 < len(masked) && masked[k] == ']' && masked[k+1] == ']' && k > start+2 {
			if l, ok := ParseLinkInner(masked[start+2 : k]); ok {
				l.Start, l.End, l.Raw = start, k+2, source[start:k+2]
				out = append(out, l)
			}
			i = k + 2
			continue
		}
		i = start + 1
	}
	return out
}

// LinkChange is what RewriteLinks may change on a link (nil = keep).
type LinkChange struct {
	Name    *string
	Type    *string
	Section *string
	Label   *string
}

// RewriteLinks rewrites links (never inside code). fn returns nil to leave a link alone.
func RewriteLinks(source string, fn func(WikiLink) *LinkChange) (string, int) {
	var b strings.Builder
	pos, changed := 0, 0
	for _, l := range ExtractLinks(source) {
		c := fn(l)
		if c == nil {
			continue
		}
		nl := l
		if c.Name != nil {
			nl.Name = *c.Name
		}
		if c.Type != nil {
			nl.Type = *c.Type
		}
		if c.Section != nil {
			nl.Section = *c.Section
		}
		if c.Label != nil {
			nl.Label, nl.HasLbl = *c.Label, true
		}
		next := FormatLink(nl)
		if next == l.Raw {
			continue
		}
		b.WriteString(source[pos:l.Start])
		b.WriteString(next)
		pos = l.End
		changed++
	}
	b.WriteString(source[pos:])
	return b.String(), changed
}

var headingRe = regexp.MustCompile(`(?m)^(#{1,6})[ \t]+(.+?)[ \t#]*$`)

// ExtractSection returns the Markdown under a heading (up to the next heading of the same or higher level).
func ExtractSection(source, title string) (string, bool) {
	masked := MaskCode(source)
	hs := headingRe.FindAllStringSubmatchIndex(masked, -1)
	want := strings.ToLower(strings.TrimSpace(title))
	for i, h := range hs {
		if strings.ToLower(strings.TrimSpace(masked[h[4]:h[5]])) != want {
			continue
		}
		level := h[3] - h[2]
		end := len(source)
		for _, n := range hs[i+1:] {
			if n[3]-n[2] <= level {
				end = n[0]
				break
			}
		}
		return strings.TrimSpace(source[h[1]:end]), true
	}
	return "", false
}

var (
	claimRe     = regexp.MustCompile(`(?is)\{\{\s*claim\s*:\s*(confirmed|inferred|theory|retconned)\s*\}\}(.*?)\{\{\s*/claim\s*\}\}`)
	macroRe     = regexp.MustCompile(`\{\{[^}]*\}\}`)
	linkTextRe  = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	srcMarkerRe = regexp.MustCompile(`\{\{\s*src\s*:`)
	wsRe        = regexp.MustCompile(`\s+`)
)

// ClaimInfo is a claim found by the cheap scanner (health reports).
type ClaimInfo struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Cited bool   `json:"cited"`
}

// ExtractClaims scans claims without a Markdown parse.
func ExtractClaims(source string) []ClaimInfo {
	var out []ClaimInfo
	masked := MaskCode(source)
	for _, m := range claimRe.FindAllStringSubmatchIndex(masked, -1) {
		inner := source[m[4]:m[5]]
		text := macroRe.ReplaceAllString(inner, "")
		text = linkTextRe.ReplaceAllStringFunc(text, func(s string) string {
			p := linkTextRe.FindStringSubmatch(s)
			if p[2] != "" {
				return p[2]
			}
			return p[1]
		})
		out = append(out, ClaimInfo{Kind: strings.ToLower(masked[m[2]:m[3]]), Text: strings.TrimSpace(wsRe.ReplaceAllString(text, " ")), Cited: srcMarkerRe.MatchString(inner)})
	}
	return out
}
