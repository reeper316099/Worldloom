package wikisyntax

import (
	"regexp"
	"strings"
	"testing"
	"testing/quick"

	"github.com/reeper316099/worldloom/internal/shared"
)

func names(ls []WikiLink) []string {
	out := []string{}
	for _, l := range ls {
		out = append(out, l.Name)
	}
	return out
}

func eq(t *testing.T, got, want any) {
	t.Helper()
	if g, w := strings.Join(toStrs(got), "|"), strings.Join(toStrs(want), "|"); g != w {
		t.Errorf("got %q want %q", g, w)
	}
}
func toStrs(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	}
	return []string{}
}

func TestParseAllLinkForms(t *testing.T) {
	ls := ExtractLinks("[[A]] [[A|label]] [[A#Sec]] [[type:Character/Bob#Hist|him]] [[#Local]]")
	want := [][4]string{{"A", "", "", ""}, {"A", "label", "", ""}, {"A", "", "Sec", ""}, {"Bob", "him", "Hist", "Character"}, {"", "", "Local", ""}}
	if len(ls) != len(want) {
		t.Fatal(ls)
	}
	for i, l := range ls {
		if [4]string{l.Name, l.Label, l.Section, l.Type} != want[i] {
			t.Errorf("%d: %+v", i, l)
		}
	}
}

func TestIgnoresCode(t *testing.T) {
	eq(t, names(ExtractLinks("`[[a]]`\n```\n[[b]]\n```\n[[c]]")), []string{"c"})
	eq(t, names(ExtractLinks("``[[x]]`` and `[[y]]` then [[z]]")), []string{"z"})
}

func TestRewrite(t *testing.T) {
	src := "[[Old|x]] [[Old#S]] `[[Old]]` [[Other]]\n```\n[[Old]]\n```"
	newName := "New"
	out, n := RewriteLinks(src, func(l WikiLink) *LinkChange {
		if l.Name == "Old" {
			return &LinkChange{Name: &newName}
		}
		return nil
	})
	if out != "[[New|x]] [[New#S]] `[[Old]]` [[Other]]\n```\n[[Old]]\n```" || n != 2 {
		t.Error(out, n)
	}
}

func TestRewriteProperty(t *testing.T) {
	re := regexp.MustCompile(`^[A-Za-z][A-Za-z ]{0,10}[A-Za-z]$`)
	f := func(a, b, c, to string) bool {
		var parts []string
		for _, n := range []string{a, b, c} {
			if re.MatchString(n) {
				parts = append(parts, "text [["+n+"]] more")
			}
		}
		if !re.MatchString(to) || len(parts) == 0 {
			return true
		}
		out, _ := RewriteLinks(strings.Join(parts, "\n"), func(WikiLink) *LinkChange { return &LinkChange{Name: &to} })
		got := ExtractLinks(out)
		if len(got) != len(parts) {
			return false
		}
		for _, l := range got {
			if l.Name != strings.TrimSpace(to) {
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 300}); err != nil {
		t.Error(err)
	}
	for _, s := range []string{"Kael", "Old Haskel", "x y z"} {
		l, ok := ParseLinkInner(strings.TrimSuffix(strings.TrimPrefix(FormatLink(WikiLink{Name: s, Label: "lbl", HasLbl: true}), "[["), "]]"))
		if !ok || l.Name != s || l.Label != "lbl" {
			t.Error("roundtrip", s, l)
		}
	}
}

func TestExtractSection(t *testing.T) {
	s := "# T\nintro\n## A\nalpha\n### A1\nsub\n## B\nbeta"
	if got, ok := ExtractSection(s, "A"); !ok || got != "alpha\n### A1\nsub" {
		t.Errorf("%q", got)
	}
	if _, ok := ExtractSection(s, "zzz"); ok {
		t.Error("missing section found")
	}
}

var opts = RenderOptions{ResolveLink: func(l WikiLink) LinkResolution {
	return LinkResolution{Href: "#/" + l.Name, Exists: l.Name != "Missing"}
}}

func TestLinksAndRedlinks(t *testing.T) {
	r := Render("See [[Alice]] and [[Missing|nobody]].", opts)
	if !strings.Contains(r.HTML, `<a href="#/Alice" class="wikilink" data-target="Alice">Alice</a>`) || !strings.Contains(r.HTML, "redlink") {
		t.Error(r.HTML)
	}
	eq(t, names(r.Links), []string{"Alice", "Missing"})
}

func TestCitationsAndClaims(t *testing.T) {
	r := Render("{{claim: theory}}He is a fox {{src: WN ch 3}}{{/claim}} and {{claim: confirmed}}ok{{/claim}}", RenderOptions{
		ResolveCitation: func(t string) (string, string, bool) { return "Web Novel · " + t, "wn", true },
	})
	if !strings.Contains(r.HTML, `class="cite"`) || !strings.Contains(r.HTML, "claim-theory") {
		t.Error(r.HTML)
	}
	if len(r.Claims) != 2 || r.Claims[0] != (Claim{"theory", "He is a fox Web Novel · WN ch 3", true}) || r.Claims[1] != (Claim{"confirmed", "ok", false}) {
		t.Errorf("%+v", r.Claims)
	}
	if strings.Contains(Render("a {{claim: theory}} b", RenderOptions{}).HTML, "mark") {
		t.Error("unbalanced opener rendered")
	}
	if !strings.Contains(Render("a {{/claim}} b", RenderOptions{}).HTML, "a") {
		t.Error("closer broke text")
	}
}

func TestTocInfoboxEmbed(t *testing.T) {
	r := Render("{{toc}}\n\n{{infobox}}\n\n{{embed: X#Y}}\n\n# One\n## Two\n## Two", RenderOptions{
		Infobox: func() (string, bool) { return `<aside class="infobox">I</aside>`, true },
		Embed:   func(WikiLink) (string, bool) { return "<p>embedded</p>", true },
	})
	for _, want := range []string{`<nav class="toc">`, `href="#h-one"`, `<aside class="infobox">I</aside>`, "<p>embedded</p>", `id="h-two"`, `id="h-two-2"`} {
		if !strings.Contains(r.HTML, want) {
			t.Errorf("missing %s in %s", want, r.HTML)
		}
	}
}

func TestContinuityBlocks(t *testing.T) {
	src := ":::continuity{ids=\"wn\"}\nWN only\n:::\n\n:::continuity{ids=\"ln\"}\nLN only\n:::"
	wn := Render(src, RenderOptions{Continuity: "wn"}).HTML
	if !strings.Contains(wn, "WN only") || strings.Contains(wn, "LN only") {
		t.Error(wn)
	}
	all := Render(src, RenderOptions{}).HTML
	if !strings.Contains(all, "WN only") || !strings.Contains(all, "LN only") {
		t.Error(all)
	}
}

func TestNestedDirectives(t *testing.T) {
	src := "::::diff\n:::continuity{ids=\"wn\"}\nA\n:::\n:::continuity{ids=\"ln\"}\nB\n:::\n::::\n\nafter"
	h := Render(src, RenderOptions{}).HTML
	if strings.Count(h, `class="continuity"`) != 2 || !strings.Contains(h, `<div class="diff">`) || strings.Contains(h, ":::") || !strings.Contains(h, "after") {
		t.Error(h)
	}
	// equal-length nesting also works (more forgiving than micromark)
	h2 := Render(":::continuity{ids=\"wn\"}\n:::spoiler{src=\"wn\" at=1}\nX\n:::\n:::\n\nend", RenderOptions{}).HTML
	if strings.Contains(h2, ":::") || !strings.Contains(h2, "end") {
		t.Error(h2)
	}
}

func TestSpoilerRemoved(t *testing.T) {
	src := "before\n\n:::spoiler{src=\"wn\" at=120}\nSECRET [[Villain]]\n:::\n\nafter"
	o := opts
	o.IsRevealed = func(shared.Reveal, string) bool { return false }
	r := Render(src, o)
	if strings.Contains(r.HTML, "SECRET") || strings.Contains(r.HTML, "Villain") || !strings.Contains(r.HTML, "Spoiler for wn 120") || len(r.Links) != 0 || len(r.HiddenBlocks) != 1 || r.HiddenBlocks[0].Key != "spoiler:0" {
		t.Errorf("%s %+v", r.HTML, r)
	}
	o.IsRevealed = func(shared.Reveal, string) bool { return true }
	if !strings.Contains(Render(src, o).HTML, "SECRET") {
		t.Error("revealed spoiler missing")
	}
}

func TestRedact(t *testing.T) {
	src := "a [[One]]\n\n:::spoiler{src=\"wn\" at=5}\n[[Two]] SECRET\n:::\n\nb [[Three]]"
	red := Redact(src, RedactOptions{IsRevealed: func(shared.Reveal, string) bool { return false }})
	if strings.Contains(red, "SECRET") {
		t.Error(red)
	}
	eq(t, names(ExtractLinks(red)), []string{"One", "Three"})
	// keys match Render's numbering (nested spoilers inside a hidden one are not counted)
	src2 := ":::spoiler{src=\"wn\" at=5}\n:::spoiler{src=\"wn\" at=1}\nx\n:::\n:::\n\n:::spoiler{src=\"wn\" at=1}\ny\n:::"
	var rk, dk []string
	Render(src2, RenderOptions{IsRevealed: func(r shared.Reveal, k string) bool { rk = append(rk, k); return r.At < 5 }})
	Redact(src2, RedactOptions{IsRevealed: func(r shared.Reveal, k string) bool { dk = append(dk, k); return r.At < 5 }})
	eq(t, rk, []string{"spoiler:0", "spoiler:1"})
	eq(t, dk, rk)
}

func TestXSSInert(t *testing.T) {
	bad := regexp.MustCompile(`(?i)<script|<img|<svg|<iframe|onerror|onload|onclick|javascript:`)
	for _, p := range []string{
		"<script>alert(1)</script>", "<img src=x onerror=alert(1)>", "[x](javascript:alert(1))", `<a href="javascript:alert(1)">x</a>`,
		"[[<script>alert(1)</script>]]", "{{src: <img src=x onerror=alert(1)>}}", "<svg onload=alert(1)>", `<iframe src="http://evil"></iframe>`, `<div onclick="x()">hi</div>`,
		"[x](JaVaScRiPt:alert(1))", ":::callout{type=\"x\\\" onclick=\\\"y\"}\nz\n:::",
	} {
		if h := Render(p, opts).HTML; bad.MatchString(h) {
			t.Errorf("%q -> %s", p, h)
		}
	}
	// a Markdown image with a script URL keeps no URL at all
	if h := Render("![a](javascript:alert(1))", opts).HTML; strings.Contains(strings.ToLower(h), "javascript:") || strings.Contains(h, "src=") {
		t.Error(h)
	}
}

func TestMalformedDoesNotPanic(t *testing.T) {
	for _, s := range []string{"[[", "]]", "{{", "{{claim: }}", ":::spoiler", ":::\n:::", "[[|]]", "[[#]]", "x:::y", "a :foo b", "::::\n:::x\n"} {
		_ = Render(s, RenderOptions{})
	}
	if h := Render("time 10:30 note:foo", RenderOptions{}).HTML; !strings.Contains(h, "10:30 note:foo") {
		t.Error(h)
	}
	f := func(s string) bool { _ = Render(s, opts); _ = Redact(s, RedactOptions{}); return true }
	if err := quick.Check(f, &quick.Config{MaxCount: 400}); err != nil {
		t.Error(err)
	}
}

func TestExtractClaims(t *testing.T) {
	c := ExtractClaims("{{claim: theory}}a [[B|bee]]{{/claim}} `{{claim: confirmed}}x{{/claim}}` {{claim: confirmed}}y {{src: WN 1}}{{/claim}}")
	if len(c) != 2 || c[0] != (ClaimInfo{"theory", "a bee", false}) || c[1] != (ClaimInfo{"confirmed", "y", true}) {
		t.Errorf("%+v", c)
	}
}
