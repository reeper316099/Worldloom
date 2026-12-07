package fandom

import (
	"strings"
	"testing"
)

func TestTabbersBecomeHeadings(t *testing.T) {
	body := Convert("Ren", "== Boats ==\n<tabber>\nBook=\nOld boat.\n|-|\nShow=New boat, [[Quay|at the quay]].\n|-|\nPictures=\n<gallery>\nA.png\n</gallery>\n</tabber>").Body
	for _, want := range []string{"## Boats", "### Book", "Old boat.", "### Show", "[[Quay|at the quay]]"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	for _, bad := range []string{"|-|", "Book=", "Pictures", "tabber"} {
		if strings.Contains(body, bad) {
			t.Errorf("left over %q in:\n%s", bad, body)
		}
	}
}
