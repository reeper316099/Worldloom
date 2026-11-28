package wikisyntax

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var (
	KindWikiLink    = ast.NewNodeKind("WikiLink")
	KindMacro       = ast.NewNodeKind("Macro")
	KindClaim       = ast.NewNodeKind("Claim")
	KindPlaceholder = ast.NewNodeKind("Placeholder")
)

// WikiLinkNode is an inline [[...]] link.
type WikiLinkNode struct {
	ast.BaseInline
	Link WikiLink
}

func (n *WikiLinkNode) Kind() ast.NodeKind            { return KindWikiLink }
func (n *WikiLinkNode) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// MacroNode is {{src: ...}}, {{claim: kind}}, {{/claim}}, {{toc}}, {{infobox}} or {{embed: X}}.
type MacroNode struct {
	ast.BaseInline
	Name string // src | claim | endclaim | toc | infobox | embed
	Arg  string
	Raw  string
}

func (n *MacroNode) Kind() ast.NodeKind            { return KindMacro }
func (n *MacroNode) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// ClaimNode wraps the inline content between {{claim: kind}} and {{/claim}}.
type ClaimNode struct {
	ast.BaseInline
	ClaimKind string
}

func (n *ClaimNode) Kind() ast.NodeKind            { return KindClaim }
func (n *ClaimNode) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// PlaceholderNode is a block replaced after sanitizing by trusted HTML (toc, infobox, embed).
type PlaceholderNode struct {
	ast.BaseBlock
	ID string
}

func (n *PlaceholderNode) Kind() ast.NodeKind            { return KindPlaceholder }
func (n *PlaceholderNode) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// --- inline parsers

type wikiLinkParser struct{}

func (wikiLinkParser) Trigger() []byte { return []byte{'['} }

func (wikiLinkParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 5 || line[1] != '[' {
		return nil
	}
	end := -1
	for i := 2; i+1 < len(line); i++ {
		c := line[i]
		if c == '\n' || c == '[' {
			return nil
		}
		if c == ']' {
			if line[i+1] == ']' && i > 2 {
				end = i
			}
			break
		}
	}
	if end < 0 {
		return nil
	}
	inner := string(line[2:end])
	l, ok := ParseLinkInner(inner)
	if !ok {
		return nil
	}
	l.Raw = string(line[:end+2])
	block.Advance(end + 2)
	return &WikiLinkNode{Link: l}
}

var macroInlineRe = regexp.MustCompile(`^\{\{\s*(?:(src|claim)\s*:\s*([^{}\n<>]*?)\s*|(/claim)\s*|(toc|infobox)\s*|embed\s*:\s*([^{}\n<>]+?)\s*)\}\}`)

type macroParser struct{}

func (macroParser) Trigger() []byte { return []byte{'{'} }

func (macroParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 4 || line[1] != '{' {
		return nil
	}
	m := macroInlineRe.FindSubmatch(line)
	if m == nil {
		return nil
	}
	n := &MacroNode{Raw: string(m[0])}
	switch {
	case len(m[1]) > 0 && string(m[1]) == "src":
		n.Name, n.Arg = "src", string(m[2])
	case len(m[1]) > 0:
		n.Name, n.Arg = "claim", strings.ToLower(strings.TrimSpace(string(m[2])))
	case len(m[3]) > 0:
		n.Name = "endclaim"
	case len(m[4]) > 0:
		n.Name = strings.ToLower(string(m[4]))
	default:
		n.Name, n.Arg = "embed", string(m[5])
	}
	block.Advance(len(m[0]))
	return n
}
