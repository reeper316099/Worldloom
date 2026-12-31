package jsonstore

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func listSorted(dir string, keep func(string) bool) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if keep(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// SnapshotFile keeps small rolling raw-byte copies of a file (used for corruption recovery).
// An encrypted file is backed up as ciphertext.
func SnapshotFile(file, dir string, keep int) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	base := filepath.Base(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := AtomicWrite(filepath.Join(dir, fmt.Sprintf("%s.%d.bak", base, time.Now().UnixMilli())), raw, nil); err != nil {
		return err
	}
	all := listSorted(dir, func(n string) bool { return strings.HasPrefix(n, base+".") && strings.HasSuffix(n, ".bak") })
	for i := 0; i < len(all)-keep; i++ {
		_ = os.Remove(filepath.Join(dir, all[i]))
	}
	return nil
}

// RestoreLatest returns the newest snapshot of base that decodes and parses as JSON.
func RestoreLatest(dir, base string, codec Codec) ([]byte, bool) {
	files := listSorted(dir, func(n string) bool { return strings.HasPrefix(n, base+".") && strings.HasSuffix(n, ".bak") })
	for i := len(files) - 1; i >= 0; i-- {
		raw, err := ReadDecoded(filepath.Join(dir, files[i]), codec)
		if err != nil {
			continue
		}
		var x any
		if json.Unmarshal(raw, &x) == nil {
			return raw, true
		}
	}
	return nil, false
}

// ZipOptions control ZipBackup.
type ZipOptions struct {
	Keep    int
	MinAge  time.Duration
	Reason  string
	Exclude []string // top-level directory names to skip
	Now     func() time.Time
}

// ZipBackup zips srcDir into backupsDir; returns "" when skipped because the newest backup is recent.
func ZipBackup(srcDir, backupsDir string, o ZipOptions) (string, error) {
	if o.Reason == "" {
		o.Reason = "manual"
	}
	if o.Keep == 0 {
		o.Keep = 20
	}
	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	if err := os.MkdirAll(backupsDir, 0o755); err != nil {
		return "", err
	}
	existing := listSorted(backupsDir, func(n string) bool { return strings.HasSuffix(n, ".zip") })
	if o.MinAge > 0 && len(existing) > 0 {
		if st, err := os.Stat(filepath.Join(backupsDir, existing[len(existing)-1])); err == nil && now().Sub(st.ModTime()) < o.MinAge {
			return "", nil
		}
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(d.Name(), ".tmp") {
			return err
		}
		rel, _ := filepath.Rel(srcDir, p)
		rel = filepath.ToSlash(rel)
		for _, ex := range o.Exclude {
			if strings.SplitN(rel, "/", 2)[0] == ex {
				return nil
			}
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		w, err := zw.Create(rel)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		return "", err
	}
	if w, err := zw.Create(".backup-reason"); err == nil {
		_, _ = w.Write([]byte(o.Reason))
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	name := strings.NewReplacer(":", "-", ".", "-").Replace(now().UTC().Format("2006-01-02T15:04:05.000Z")) + "-" + o.Reason + ".zip"
	out := filepath.Join(backupsDir, name)
	if err := AtomicWrite(out, buf.Bytes(), nil); err != nil {
		return "", err
	}
	all := listSorted(backupsDir, func(n string) bool { return strings.HasSuffix(n, ".zip") })
	for i := 0; i < len(all)-o.Keep; i++ {
		_ = os.Remove(filepath.Join(backupsDir, all[i]))
	}
	return out, nil
}

// RestoreZip extracts a backup into destDir, refusing entries that escape it. With a prefix ("<slug>/"), only
// that folder of the zip is extracted, without the prefix.
func RestoreZip(zipFile, destDir, prefix string) error {
	zr, err := zip.OpenReader(zipFile)
	if err != nil {
		return err
	}
	defer zr.Close()
	root, _ := filepath.Abs(destDir)
	for _, f := range zr.File {
		if f.Name == ".backup-reason" || f.FileInfo().IsDir() || !strings.HasPrefix(f.Name, prefix) {
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(f.Name, prefix)))
		if !strings.HasPrefix(target, root+string(filepath.Separator)) {
			return fmt.Errorf("unsafe path in backup: %s", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if err := AtomicWrite(target, data, nil); err != nil {
			return err
		}
	}
	return nil
}
