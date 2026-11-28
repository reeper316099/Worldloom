package shared

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Slugify returns a lowercase, ascii-ish, hyphenated slug (max 120 chars), or "untitled".
// Same rules as the TypeScript version: NFKD, drop combining marks, [a-z0-9] runs joined by "-".
func Slugify(input string) string {
	if !isASCII(input) {
		input = norm.NFKD.String(input)
	}
	b := make([]byte, 0, len(input))
	dash := false
	for i := 0; i < len(input); {
		r, size := utf8.DecodeRuneInString(input[i:])
		i += size
		if r >= 0x300 && r <= 0x36f {
			continue // combining diacritics
		}
		r = unicode.ToLower(r)
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && len(b) > 0 {
				b = append(b, '-')
			}
			dash = false
			b = append(b, byte(r))
		} else {
			dash = true
		}
	}
	if len(b) > 120 {
		b = b[:120]
	}
	s := strings.TrimRight(string(b), "-")
	if s == "" {
		return "untitled"
	}
	return s
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// TitleKey normalises a title or alias for case/space-insensitive lookup.
func TitleKey(input string) string {
	var b strings.Builder
	b.Grow(len(input))
	space := false
	for _, r := range strings.TrimFunc(input, unicode.IsSpace) {
		if unicode.IsSpace(r) || r == '_' {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
