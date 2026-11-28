package server

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/reeper316099/worldloom/internal/shared"
	"github.com/reeper316099/worldloom/internal/wikisyntax"
)

type InfoboxRow struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Type      string `json:"type"`
	Value     any    `json:"value"`
	Hidden    bool   `json:"hidden,omitempty"`
	RevealKey string `json:"revealKey,omitempty"`
}

type Infobox struct {
	Title string       `json:"title"`
	Type  string       `json:"type"`
	Image string       `json:"image,omitempty"`
	Rows  []InfoboxRow `json:"rows"`
}

func wrappedOf(v any) (map[string]any, bool) {
	if !shared.IsWrapped(v) {
		return nil, false
	}
	return v.(map[string]any), true
}

func revealFrom(v any) *shared.Reveal {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	var r shared.Reveal
	if json.Unmarshal(b, &r) != nil {
		return nil
	}
	return &r
}

// resolveField picks a stored field value for a continuity, honouring per-field reveal gates.
func resolveField(raw any, continuity string, v Viewer, key string) (value any, hidden bool) {
	value = raw
	var reveal *shared.Reveal
	if w, ok := wrappedOf(raw); ok {
		reveal = revealFrom(w["reveal"])
		value = w["value"]
		if bc, ok := w["byContinuity"].(map[string]any); ok {
			pick, has := bc[continuity]
			if continuity == "" || !has {
				pick = w["value"]
			}
			if pw, ok := wrappedOf(pick); ok {
				if r := revealFrom(pw["reveal"]); r != nil {
					reveal = r
				}
				value = pw["value"]
			} else {
				value = pick
			}
		}
	}
	if !revealOk(v, reveal, "field:"+key) {
		return nil, true
	}
	return value, false
}

func empty(v any) bool { return v == nil || v == "" }

func buildInfobox(p *shared.Page, t *shared.EntityType, v Viewer, continuity string) Infobox {
	var defs []shared.FieldDef
	if t != nil {
		defs = append(defs, t.Fields...)
	}
	known := map[string]bool{}
	for _, d := range defs {
		known[d.Key] = true
	}
	var extra []string
	for k := range p.Fields {
		if !known[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		defs = append(defs, shared.FieldDef{Key: k, Label: k, Type: "text"})
	}
	rows := []InfoboxRow{}
	for _, d := range defs {
		raw, ok := p.Fields[d.Key]
		if !ok || empty(raw) {
			continue
		}
		val, hidden := resolveField(raw, continuity, v, p.ID+"."+d.Key)
		if hidden {
			rows = append(rows, InfoboxRow{Key: d.Key, Label: d.Label, Type: d.Type, Value: "???", Hidden: true, RevealKey: "field:" + p.ID + "." + d.Key})
		} else if !empty(val) {
			rows = append(rows, InfoboxRow{Key: d.Key, Label: d.Label, Type: d.Type, Value: val})
		}
	}
	img, _ := p.Fields["image"].(string)
	return Infobox{Title: p.Title, Type: p.Type, Image: img, Rows: rows}
}

func jsNumber(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e21 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// jsString mimics JavaScript's String(x) for JSON values.
func jsString(x any) string {
	switch v := x.(type) {
	case string:
		return v
	case float64:
		return jsNumber(v)
	case bool:
		return strconv.FormatBool(v)
	case nil:
		return "null"
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = jsString(e)
		}
		return strings.Join(parts, ",")
	case map[string]any:
		return "[object Object]"
	}
	return fmt.Sprint(x)
}

func fmtValue(x any) string {
	switch v := x.(type) {
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = fmtValue(e)
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		b, _ := json.Marshal(v)
		return string(b)
	}
	return jsString(x)
}

// infoboxHTML is trusted HTML for an infobox; link turns a relation value into an <a> (or "", false).
func infoboxHTML(box Infobox, link func(title string) (string, bool)) string {
	var b strings.Builder
	b.WriteString(`<aside class="infobox"><div class="infobox-title">` + wikisyntax.EscapeHTML(box.Title) + `</div>`)
	for _, r := range box.Rows {
		cell := ""
		if r.Type == "relation" && !r.Hidden {
			vals, ok := r.Value.([]any)
			if !ok {
				vals = []any{r.Value}
			}
			parts := make([]string, len(vals))
			for i, x := range vals {
				if h, ok := link(jsString(x)); ok {
					parts[i] = h
				} else {
					parts[i] = wikisyntax.EscapeHTML(jsString(x))
				}
			}
			cell = strings.Join(parts, ", ")
		} else {
			cell = wikisyntax.EscapeHTML(fmtValue(r.Value))
		}
		gated := ""
		if r.Hidden {
			gated = " gated"
		}
		b.WriteString(`<div class="infobox-row` + gated + `"><span class="k">` + wikisyntax.EscapeHTML(r.Label) + `</span><span class="v">` + cell + `</span></div>`)
	}
	b.WriteString(`</aside>`)
	return b.String()
}
