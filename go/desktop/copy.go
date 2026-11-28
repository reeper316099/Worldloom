package main

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

var iCloudDup = regexp.MustCompile(` \d+(\.[A-Za-z0-9]+)?$`)

func copyEmbedded(efs embed.FS, root, dest string) error {
	return fs.WalkDir(efs, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if iCloudDup.MatchString(d.Name()) {
			return nil
		}
		b, err := efs.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}
