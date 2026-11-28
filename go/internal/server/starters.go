package server

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
)

func countPages(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".md") && !iCloudDupRe.MatchString(d.Name()) {
			n++
		}
		return nil
	})
	return n
}

type starterInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Accent      string `json:"accent"`
	Pages       int    `json:"pages"`
}

func listStarters(starterDir string) []starterInfo {
	out := []starterInfo{}
	ents, _ := os.ReadDir(starterDir)
	for _, e := range ents {
		if !e.IsDir() || e.Name() == "src" || e.Name() == "type-packs" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(starterDir, e.Name(), "world.json"))
		if err != nil {
			continue
		}
		w, err := shared.Decode[shared.World](b)
		if err != nil {
			continue
		}
		out = append(out, starterInfo{e.Name(), w.Name, w.Description, w.Accent, countPages(filepath.Join(starterDir, e.Name(), "pages"))})
	}
	return out
}

var starterIDRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// isICloudDuplicate skips "name 2.md"-style copies that iCloud Drive leaves behind.
var iCloudDupRe = regexp.MustCompile(` \d+(\.[A-Za-z0-9]+)?$`)

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() || iCloudDupRe.MatchString(d.Name()) {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

// installStarter copies a starter world into worldsDir under a unique slug.
func installStarter(starterDir, id, worldsDir string, taken map[string]bool) (string, error) {
	if !starterIDRe.MatchString(id) {
		return "", notFound("starter world")
	}
	src := filepath.Join(starterDir, id)
	if _, err := os.Stat(filepath.Join(src, "world.json")); err != nil {
		return "", notFound("starter world")
	}
	slug := id
	for i := 2; taken[slug]; i++ {
		slug = id + "-" + itoa(i)
	}
	dest := filepath.Join(worldsDir, slug)
	if err := copyDir(src, dest); err != nil {
		return "", err
	}
	wf := filepath.Join(dest, "world.json")
	b, err := os.ReadFile(wf)
	if err != nil {
		return "", err
	}
	w, err := shared.Decode[shared.World](b)
	if err != nil {
		return "", err
	}
	w.Slug, w.CreatedAt = slug, nowISO()
	return slug, jsonstore.AtomicWrite(wf, []byte(jsonIndent(w, "  ")+"\n"), nil)
}
