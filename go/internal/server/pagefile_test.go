package server

import (
	"strings"
	"testing"

	"github.com/reeper316099/worldloom/internal/shared"
)

func TestPageFileRoundTripAndCRLF(t *testing.T) {
	p := shared.Page{PageMeta: shared.PageMeta{ID: "p1", Type: "character", Title: "A", Slug: "a", Aliases: []string{}, Status: "draft", Tags: []string{}, Categories: []string{},
		Fields: map[string]any{}, AppliesTo: shared.AllContinuities(), CreatedAt: "x", UpdatedAt: "y"}, Body: "{{infobox}}\n\nFirst paragraph.\n\nSecond.\n"}
	got, err := ParsePageFile(SerializePage(p))
	if err != nil || got.Body != p.Body {
		t.Fatalf("round trip: %v %q", err, got.Body)
	}
	crlf, err := ParsePageFile(strings.ReplaceAll(SerializePage(p), "\n", "\r\n"))
	if err != nil || crlf.Body != p.Body || crlf.Title != "A" {
		t.Fatalf("crlf: %v %q %q", err, crlf.Body, crlf.Title)
	}
}
