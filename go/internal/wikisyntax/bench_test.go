package wikisyntax

import (
	"os"
	"strings"
	"testing"

	"github.com/reeper316099/worldloom/internal/shared"
)

// Inputs shared with go/bench/phase2.bench.ts.
func kaelBody(b *testing.B) string {
	raw, err := os.ReadFile("../../../starter-worlds/the-ashen-ascent/pages/character/kael-marrow.md")
	if err != nil {
		b.Skip(err)
	}
	s := string(raw)
	return s[strings.Index(s[4:], "\n---")+9:]
}

var perfBody = "ember text about cinder ledger. See [[ember warden 5]] and [[lantern vale 11]].\n\n## History\n\n" + strings.Repeat("Lorem ipsum dolor sit amet ", 30) + "\n\n:::spoiler{src=\"s\" at=7}\nhidden 7\n:::\n"

func benchOpts() RenderOptions {
	return RenderOptions{
		ResolveLink: func(l WikiLink) LinkResolution {
			return LinkResolution{Href: "#/" + l.Name, Exists: true, Title: l.Name}
		},
		IsRevealed: func(r shared.Reveal, _ string) bool { return r.At <= 100 },
	}
}

func BenchmarkRenderRichPage(b *testing.B) {
	body := kaelBody(b)
	o := benchOpts()
	for i := 0; i < b.N; i++ {
		_ = Render(body, o)
	}
}

func BenchmarkRenderPerfPage(b *testing.B) {
	o := benchOpts()
	for i := 0; i < b.N; i++ {
		_ = Render(perfBody, o)
	}
}

func BenchmarkRedact(b *testing.B) {
	o := RedactOptions{IsRevealed: func(r shared.Reveal, _ string) bool { return false }}
	for i := 0; i < b.N; i++ {
		_ = Redact(perfBody, o)
	}
}

func BenchmarkExtractLinks(b *testing.B) {
	body := kaelBody(b)
	for i := 0; i < b.N; i++ {
		_ = ExtractLinks(body)
	}
}

func BenchmarkRewriteLinks(b *testing.B) {
	body := kaelBody(b)
	to := "Renamed Page"
	for i := 0; i < b.N; i++ {
		_, _ = RewriteLinks(body, func(l WikiLink) *LinkChange {
			if l.Name == "Ashmere" {
				return &LinkChange{Name: &to}
			}
			return nil
		})
	}
}
