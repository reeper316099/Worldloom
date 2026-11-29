package server

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every starter page must survive parse -> serialize byte for byte, so saving a page that was not
// edited never rewrites its file (key order, number format and unquoted dates included).
func TestStarterPagesSerializeIdentically(t *testing.T) {
	dup := regexp.MustCompile(` \d+\.md$`)
	n := 0
	_ = filepath.WalkDir("../../../starter-worlds", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") || !strings.Contains(filepath.ToSlash(p), "/pages/") || dup.MatchString(p) {
			return nil
		}
		b, _ := os.ReadFile(p)
		page, err := ParsePageFile(string(b))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		if got := SerializePage(page); got != string(b) {
			t.Errorf("%s differs after a round trip:\n--- file\n%s\n--- serialized\n%s", p, b, got)
		}
		n++
		return nil
	})
	if n < 60 {
		t.Fatalf("only %d pages checked", n)
	}
}
