// Command syncstarters copies the starter worlds into desktop/starters so the desktop binary can embed them
// (go:embed cannot reach outside the package folder). Build-time only; the copy is gitignored.
package main

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
)

var dup = regexp.MustCompile(` \d+(\.[A-Za-z0-9]+)?$`) // iCloud conflict copies ("name 2.md")

func main() {
	src, dst := "../starter-worlds", "desktop/starters"
	ents, err := os.ReadDir(dst)
	if err != nil {
		log.Fatal(err)
	}
	for _, e := range ents {
		if e.Name() != ".gitkeep" {
			_ = os.RemoveAll(filepath.Join(dst, e.Name()))
		}
	}
	worlds, err := os.ReadDir(src)
	if err != nil {
		log.Fatal(err)
	}
	n := 0
	for _, w := range worlds {
		if !w.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(src, w.Name(), "world.json")); err != nil {
			continue // src/, type-packs/: not worlds
		}
		root := filepath.Join(src, w.Name())
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(src, p)
			target := filepath.Join(dst, rel)
			if d.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			if dup.MatchString(d.Name()) {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			n++
			return os.WriteFile(target, b, 0o644)
		})
		if err != nil {
			log.Fatal(err)
		}
	}
	log.Printf("syncstarters: %d files", n)
}
