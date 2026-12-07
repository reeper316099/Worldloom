package server

import (
	"testing"

	"github.com/reeper316099/worldloom/internal/shared"
)

func TestCleanFolder(t *testing.T) {
	for in, want := range map[string]string{"": "", " / ": "", "Keep": "Keep", " Keep //  Lower levels/ ": "Keep/Lower levels"} {
		if got := shared.CleanFolder(in); got != want {
			t.Errorf("CleanFolder(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPageFolderValidation(t *testing.T) {
	m := shared.PageMeta{Folder: "a/b/c/d/e/f/g/h/i"}
	m.Normalize()
	if err := m.Validate(); err == nil {
		t.Fatal("nine levels should be rejected")
	}
}
