package wikisyntax

import (
	"encoding/json"
	"html"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/reeper316099/worldloom/internal/shared"
)

type fixture struct {
	File       string    `json:"file"`
	Continuity string    `json:"continuity"`
	HideDm     bool      `json:"hideDm"`
	Body       string    `json:"body"`
	HTML       string    `json:"html"`
	Headings   []Heading `json:"headings"`
	Links      []string  `json:"links"`
	Claims     []Claim   `json:"claims"`
	Hidden     []string  `json:"hidden"`
	Redacted   string    `json:"redacted"`
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

func visibleText(h string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(h, " "))), " ")
}

// TestParityWithTypeScript renders every starter-world page (twice: all continuities, and WN + player view)
// and compares the visible text, headings, links, claims, withheld blocks and redaction with the TypeScript output.
func TestParityWithTypeScript(t *testing.T) {
	raw, err := os.ReadFile("testdata/ts-render.json")
	if err != nil {
		t.Skip("run go/bench/gen-wikisyntax-fixture.ts to generate the fixture")
	}
	var fx []fixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	revealed := func(r shared.Reveal, _ string) bool {
		if r.IsArc() {
			return r.ArcID == "a1" || r.ArcID == "a2" || r.ArcID == "act1"
		}
		return r.At <= 100
	}
	for _, f := range fx {
		r := Render(f.Body, RenderOptions{
			Continuity: f.Continuity, HideDm: f.HideDm, IsRevealed: revealed,
			ResolveLink: func(l WikiLink) LinkResolution { return LinkResolution{Href: "#/" + l.Name, Exists: true} },
		})
		id := f.File + " cont=" + f.Continuity
		if a, b := visibleText(r.HTML), visibleText(f.HTML); a != b {
			t.Errorf("%s: text differs\n go: %s\n ts: %s", id, a, b)
		}
		gj, _ := json.Marshal(r.Headings)
		tj, _ := json.Marshal(f.Headings)
		if string(gj) != string(tj) {
			t.Errorf("%s: headings\n go: %s\n ts: %s", id, gj, tj)
		}
		if strings.Join(names(r.Links), "|") != strings.Join(f.Links, "|") {
			t.Errorf("%s: links go=%v ts=%v", id, names(r.Links), f.Links)
		}
		cj, _ := json.Marshal(r.Claims)
		tc, _ := json.Marshal(f.Claims)
		if string(cj) != string(tc) {
			t.Errorf("%s: claims\n go: %s\n ts: %s", id, cj, tc)
		}
		var keys []string
		for _, h := range r.HiddenBlocks {
			keys = append(keys, h.Key)
		}
		if strings.Join(keys, ",") != strings.Join(f.Hidden, ",") {
			t.Errorf("%s: hidden go=%v ts=%v", id, keys, f.Hidden)
		}
		red := Redact(f.Body, RedactOptions{Continuity: f.Continuity, HideDm: f.HideDm, IsRevealed: revealed})
		if strings.TrimSpace(red) != strings.TrimSpace(f.Redacted) {
			t.Errorf("%s: redact\n go: %q\n ts: %q", id, red, f.Redacted)
		}
	}
	t.Logf("compared %d renders", len(fx))
}
