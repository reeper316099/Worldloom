package server

import (
	"strings"
	"testing"
)

func TestDiffLines(t *testing.T) {
	cases := [][2]string{{"", ""}, {"a\nb\nc\n", "a\nx\nc\n"}, {"", "a\n"}, {"a\n", ""}, {"a\nb", "a\nb\nc"}, {"1\n2\n3\n4\n", "0\n1\n3\n4\n5\n"}}
	for _, c := range cases {
		parts := diffLines(c[0], c[1])
		var a, b strings.Builder
		for _, p := range parts {
			if p.Op != "add" {
				a.WriteString(p.Text)
			}
			if p.Op != "del" {
				b.WriteString(p.Text)
			}
		}
		if a.String() != c[0] || b.String() != c[1] {
			t.Fatalf("%q -> %q: %+v", c[0], c[1], parts)
		}
	}
	got := diffLines("a\nb\nc\n", "a\nx\nc\n")
	if len(got) != 4 || got[1].Op != "del" || got[2].Op != "add" {
		t.Fatalf("%+v", got)
	}
}
