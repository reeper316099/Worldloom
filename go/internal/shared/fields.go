package shared

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// FieldError is a user-facing coercion failure.
type FieldError struct{ Msg string }

func (e *FieldError) Error() string { return e.Msg }

var (
	trueRe  = regexp.MustCompile(`(?i)^(true|yes|1)$`)
	falseRe = regexp.MustCompile(`(?i)^(false|no|0)$`)
)

// IsWrapped reports whether v is a wrapped field value ({value, reveal, byContinuity, ...}).
func IsWrapped(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	_, a := m["value"]
	_, b := m["byContinuity"]
	return a || b
}

func jsString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e21 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return "null"
	default:
		return fmt.Sprint(x)
	}
}

// CoerceField converts a raw value to the field's type; (nil, nil) means "drop this field".
func CoerceField(def FieldDef, value any) (any, error) {
	if value == nil || value == "" {
		return nil, nil
	}
	if IsWrapped(value) {
		w := value.(map[string]any)
		out := map[string]any{}
		for k, v := range w {
			out[k] = v
		}
		if v, ok := w["value"]; ok {
			c, err := CoerceField(def, v)
			if err != nil {
				return nil, err
			}
			out["value"] = c
		}
		if bc, ok := w["byContinuity"].(map[string]any); ok {
			nb := map[string]any{}
			for k, x := range bc {
				c, err := CoerceField(def, x)
				if err != nil {
					return nil, err
				}
				nb[k] = c
			}
			out["byContinuity"] = nb
		}
		return out, nil
	}
	many := def.Type == "multiselect" || (def.Type == "relation" && def.IsMultiple())
	if many {
		var arr []any
		switch x := value.(type) {
		case []any:
			arr = x
		case []string:
			for _, s := range x {
				arr = append(arr, s)
			}
		case string:
			for _, s := range strings.Split(x, ",") {
				arr = append(arr, s)
			}
		default:
			arr = []any{x}
		}
		items := []any{}
		for _, a := range arr {
			s := strings.TrimSpace(jsString(a))
			if s == "" {
				continue
			}
			if def.Type == "multiselect" && def.Options != nil && !contains(def.Options, s) {
				return nil, &FieldError{fmt.Sprintf("%s: %q is not an allowed option", def.Key, s)}
			}
			items = append(items, s)
		}
		return items, nil
	}
	switch def.Type {
	case "number", "stat":
		var n float64
		switch x := value.(type) {
		case float64:
			n = x
		default:
			s := strings.TrimSpace(jsString(x))
			f, err := strconv.ParseFloat(s, 64)
			if s == "" {
				f, err = 0, nil
			}
			if err != nil {
				return nil, &FieldError{def.Key + ": expected a number"}
			}
			n = f
		}
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, &FieldError{def.Key + ": expected a number"}
		}
		if def.Max != nil && n > *def.Max {
			return nil, &FieldError{fmt.Sprintf("%s: exceeds max %s", def.Key, jsString(*def.Max))}
		}
		return n, nil
	case "boolean":
		if b, ok := value.(bool); ok {
			return b, nil
		}
		s := jsString(value)
		if trueRe.MatchString(s) {
			return true, nil
		}
		if falseRe.MatchString(s) {
			return false, nil
		}
		return nil, &FieldError{def.Key + ": expected a boolean"}
	case "select":
		s := jsString(value)
		if def.Options != nil && !contains(def.Options, s) {
			return nil, &FieldError{fmt.Sprintf("%s: %q is not an allowed option", def.Key, s)}
		}
		return s, nil
	default:
		switch x := value.(type) {
		case []any:
			out := make([]any, len(x))
			for i, v := range x {
				out[i] = jsString(v)
			}
			return out, nil
		case map[string]any:
			return x, nil
		}
		return jsString(value), nil
	}
}

// CoerceFields coerces every known field; unknown keys pass through untouched.
func CoerceFields(defs []FieldDef, fields map[string]any) (map[string]any, error) {
	byKey := map[string]FieldDef{}
	for _, d := range defs {
		byKey[d.Key] = d
	}
	out := map[string]any{}
	for k, v := range fields {
		var c any = v
		if d, ok := byKey[k]; ok {
			var err error
			if c, err = CoerceField(d, v); err != nil {
				return nil, err
			}
		}
		if c != nil {
			out[k] = c
		}
	}
	return out, nil
}
