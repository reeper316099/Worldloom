package server

import (
	"encoding/json"
	"fmt"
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
	body := text[m[1]:]
	body = strings.TrimPrefix(strings.TrimPrefix(body, "\r\n"), "\n")
	p.Body = body
	return p, nil
}

var keyOrder = []string{"id", "type", "title", "slug", "aliases", "redirectsTo", "status", "tags", "categories", "appliesTo", "reveal", "dmOnly", "fields", "createdAt", "updatedAt"}

func goToYAML(v any) *yaml.Node {
	switch x := v.(type) {
	case map[string]any:
		n := &yaml.Node{Kind: yaml.MappingNode}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, goToYAML(x[k]))
		}
		return n
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode}
		for _, e := range x {
			n.Content = append(n.Content, goToYAML(e))
		}
		return n
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(x)}
	case float64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: jsNumber(x)}
	case json.Number:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: x.String()}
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
		doc.Content = append(doc.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, goToYAML(v))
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
