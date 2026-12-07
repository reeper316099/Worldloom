package server

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/reeper316099/worldloom/internal/shared"
	"gopkg.in/yaml.v3"
)

var fmRe = regexp.MustCompile(`^---\r?\n([\s\S]*?)\r?\n---[ \t]*(?:\r?\n|$)`)

// PageFileError is a parse failure with an optional 1-based line.
type PageFileError struct {
	Msg  string
	Line int
}

func (e *PageFileError) Error() string { return e.Msg }

// yamlToGo converts a YAML node to plain Go values. Timestamps stay strings (exactly as written).
func yamlToGo(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return yamlToGo(n.Content[0])
	case yaml.MappingNode:
		m := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			v, err := yamlToGo(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			m[n.Content[i].Value] = v
		}
		return m, nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := yamlToGo(c)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.AliasNode:
		return yamlToGo(n.Alias)
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!null":
			return nil, nil
		case "!!bool":
			return strings.EqualFold(n.Value, "true"), nil
		case "!!int", "!!float":
			if f, err := strconv.ParseFloat(strings.ReplaceAll(n.Value, "_", ""), 64); err == nil {
				return f, nil
			}
			return n.Value, nil
		default:
			return n.Value, nil
		}
	}
	return nil, nil
}

var yamlLineRe = regexp.MustCompile(`line (\d+)`)

// ParsePageFile parses a page .md file (YAML frontmatter + Markdown body).
func ParsePageFile(text string) (shared.Page, error) {
	var p shared.Page
	text = strings.ReplaceAll(text, "\r\n", "\n") // CRLF checkouts (Windows autocrlf) behave like LF
	m := fmRe.FindStringSubmatchIndex(text)
	if m == nil {
		return p, &PageFileError{Msg: "missing frontmatter", Line: 1}
	}
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(text[m[2]:m[3]]), &node); err != nil {
		line := 0
		if mm := yamlLineRe.FindStringSubmatch(err.Error()); mm != nil {
			n, _ := strconv.Atoi(mm[1])
			line = n + 1
		}
		msg := strings.SplitN(err.Error(), "\n", 2)[0]
		return p, &PageFileError{Msg: "invalid YAML: " + strings.TrimPrefix(msg, "yaml: "), Line: line}
	}
	raw, err := yamlToGo(&node)
	if err != nil {
		return p, &PageFileError{Msg: "invalid YAML: " + err.Error()}
	}
	js, _ := json.Marshal(raw)
	meta, err := shared.Decode[shared.PageMeta](js)
	if err != nil {
		path := ""
		if ve, ok := err.(*shared.ValidationError); ok {
			path = ve.Path
		}
		if path == "" {
			path = "(root)"
		}
		return p, &PageFileError{Msg: fmt.Sprintf("invalid frontmatter at %s: %s", path, strings.TrimPrefix(err.Error(), path+": "))}
	}
	p.PageMeta = meta
	p.KeyOrder = map[string][]string{}
	if len(node.Content) > 0 {
		root := node.Content[0]
		for i := 0; i+1 < len(root.Content); i += 2 {
			if root.Content[i].Value == "fields" {
				collectOrder(root.Content[i+1], "fields", p.KeyOrder)
			}
		}
	}
	body := text[m[1]:]
	body = strings.TrimPrefix(strings.TrimPrefix(body, "\r\n"), "\n")
	p.Body = body
	return p, nil
}

func collectOrder(n *yaml.Node, path string, out map[string][]string) {
	switch n.Kind {
	case yaml.MappingNode:
		var keys []string
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i].Value
			keys = append(keys, k)
			collectOrder(n.Content[i+1], path+"."+k, out)
		}
		out[path] = keys
	case yaml.SequenceNode:
		for _, c := range n.Content {
			collectOrder(c, path+"[]", out)
		}
	}
}

// canonical key order for maps the file did not specify (matches the TypeScript schemas' order)
var canonicalOrder = []string{"value", "sourceId", "at", "arcId", "reveal", "byContinuity", "cite", "history"}

func orderedKeys(m map[string]any, hint []string) []string {
	out := make([]string, 0, len(m))
	seen := map[string]bool{}
	for _, k := range hint {
		if _, ok := m[k]; ok && !seen[k] {
			out = append(out, k)
			seen[k] = true
		}
	}
	var rest []string
	for k := range m {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	rank := func(k string) int {
		for i, c := range canonicalOrder {
			if c == k {
				return i
			}
		}
		return len(canonicalOrder)
	}
	sort.Slice(rest, func(i, j int) bool {
		if ri, rj := rank(rest[i]), rank(rest[j]); ri != rj {
			return ri < rj
		}
		return rest[i] < rest[j]
	})
	return append(out, rest...)
}

var tsLike = regexp.MustCompile(`^\d{4}-\d\d?-\d\d?([Tt ]|$)`)

var keyOrder = []string{"id", "type", "title", "slug", "icon", "cover", "folder", "aliases", "redirectsTo", "status", "tags", "categories", "appliesTo", "reveal", "dmOnly", "fields", "createdAt", "updatedAt"}

func goToYAML(v any, path string, order map[string][]string) *yaml.Node {
	switch x := v.(type) {
	case map[string]any:
		n := &yaml.Node{Kind: yaml.MappingNode}
		for _, k := range orderedKeys(x, order[path]) {
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, goToYAML(x[k], path+"."+k, order))
		}
		return n
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode}
		for _, e := range x {
			n.Content = append(n.Content, goToYAML(e, path+"[]", order))
		}
		return n
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(x)}
	case float64:
		tag := "!!float" // whole numbers are written as plain ints (otherwise yaml.v3 prints "!!float 100")
		if x == math.Trunc(x) && math.Abs(x) < 1e21 {
			tag = "!!int"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: jsNumber(x)}
	case string:
		if tsLike.MatchString(x) { // dates stay unquoted, like the TypeScript writer; they are read back as strings
			if probe := (&yaml.Node{}); probe.Encode(x) == nil && probe.Style == yaml.DoubleQuotedStyle {
				return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: x}
			}
		}
		n := &yaml.Node{}
		_ = n.Encode(x)
		if n.Style == yaml.SingleQuotedStyle { // the TypeScript writer (and most YAML tools) use double quotes
			n.Style = yaml.DoubleQuotedStyle
		}
		return n
	default:
		n := &yaml.Node{}
		_ = n.Encode(fmt.Sprint(x))
		return n
	}
}

// SerializePage renders a page as YAML frontmatter + Markdown, in the same key order as the TS version.
func SerializePage(p shared.Page) string {
	raw, _ := json.Marshal(p.PageMeta)
	var meta map[string]any
	_ = json.Unmarshal(raw, &meta)
	doc := &yaml.Node{Kind: yaml.MappingNode}
	for _, k := range keyOrder {
		v, ok := meta[k]
		if !ok || v == nil {
			continue
		}
		if arr, isArr := v.([]any); isArr && len(arr) == 0 && k != "aliases" {
			continue
		}
		if k == "dmOnly" && v == false {
			continue
		}
		doc.Content = append(doc.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, goToYAML(v, k, p.KeyOrder))
	}
	var sb strings.Builder
	enc := yaml.NewEncoder(&sb)
	enc.SetIndent(2)
	_ = enc.Encode(doc)
	_ = enc.Close()
	body := strings.TrimLeft(p.Body, "\n")
	out := "---\n" + strings.TrimRight(sb.String(), "\n") + "\n---\n\n" + body
	if body != "" && !strings.HasSuffix(body, "\n") {
		out += "\n"
	}
	return out
}
