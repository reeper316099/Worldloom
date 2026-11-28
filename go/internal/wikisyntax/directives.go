package wikisyntax

import (
	"regexp"
	"strings"
)

// block is either Markdown text or a container directive (:::name{attrs} ... :::).
type block struct {
	text     string // for text blocks
	name     string // for containers
	attrs    map[string]string
	children []block
	start    int // byte offsets of the whole container (opening fence .. end of closing fence)
	end      int
	fence    int
	closed   bool
}

func (b block) isContainer() bool { return b.name != "" }

var (
	openRe  = regexp.MustCompile(`^ {0,3}(:{3,})([A-Za-z][\w-]*)(\[[^\]\n]*\])?(\{[^}\n]*\})?[ \t]*\r?$`)
	closeRe = regexp.MustCompile(`^ {0,3}(:{3,})[ \t]*\r?$`)
	attrRe  = regexp.MustCompile(`([A-Za-z_][\w:-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'}]+))|#([\w-]+)|\.([\w-]+)`)
)

func parseAttrs(s string) map[string]string {
	out := map[string]string{}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "{"), "}")
	for _, m := range attrRe.FindAllStringSubmatch(s, -1) {
		switch {
		case m[5] != "":
			out["id"] = m[5]
		case m[6] != "":
			out["class"] = strings.TrimSpace(out["class"] + " " + m[6])
		default:
			v := m[2]
			if m[3] != "" {
				v = m[3]
			} else if m[4] != "" {
				v = m[4]
			}
			out[m[1]] = v
		}
	}
	return out
}

// parseBlocks splits source into Markdown text and (nested) container directives.
// Fenced code is never scanned for directives. A closing fence closes the innermost open container
// whose opening fence is no longer than it; unclosed containers run to the end of the document.
func parseBlocks(src string) []block {
	type frame struct {
		b    *block
		text strings.Builder
	}
	root := &block{}
	stack := []*frame{{b: root}}
	flush := func(f *frame) {
		if f.text.Len() > 0 {
			f.b.children = append(f.b.children, block{text: f.text.String()})
			f.text.Reset()
		}
	}
	inFence := ""
	pos := 0
	for _, ln := range splitLinesKeep(src) {
		top := stack[len(stack)-1]
		trimmed := strings.TrimLeft(ln, " ")
		indent := len(ln) - len(trimmed)
		line := strings.TrimRight(ln, "\n")
		switch {
		case inFence != "":
			if indent <= 3 && strings.HasPrefix(trimmed, inFence) && strings.Trim(strings.TrimRight(trimmed, "\r\n"), inFence[:1]+" \t") == "" {
				inFence = ""
			}
			top.text.WriteString(ln)
		case indent <= 3 && fenceOf(trimmed) != "":
			inFence = fenceOf(trimmed)
			top.text.WriteString(ln)
		default:
			if m := closeRe.FindStringSubmatch(line); m != nil && len(stack) > 1 {
				n := len(m[1])
				idx := -1
				for i := len(stack) - 1; i >= 1; i-- {
					if stack[i].b.fence <= n {
						idx = i
						break
					}
				}
				if idx > 0 {
					for len(stack) > idx { // close idx and anything nested inside it
						f := stack[len(stack)-1]
						flush(f)
						f.b.end = pos + len(line)
						f.b.closed = len(stack)-1 == idx
						stack = stack[:len(stack)-1]
						parent := stack[len(stack)-1]
						parent.b.children = append(parent.b.children, *f.b)
					}
					pos += len(ln)
					continue
				}
			}
			if m := openRe.FindStringSubmatch(line); m != nil {
				flush(top)
				nb := &block{name: m[2], attrs: parseAttrs(m[4]), start: pos, fence: len(m[1])}
				stack = append(stack, &frame{b: nb})
				pos += len(ln)
				continue
			}
			top.text.WriteString(ln)
		}
		pos += len(ln)
	}
	for len(stack) > 1 { // unclosed containers end at EOF
		f := stack[len(stack)-1]
		flush(f)
		f.b.end = len(src)
		stack = stack[:len(stack)-1]
		parent := stack[len(stack)-1]
		parent.b.children = append(parent.b.children, *f.b)
	}
	flush(stack[0])
	return root.children
}
