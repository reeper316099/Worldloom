package jsonstore

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type doc struct {
	SchemaVersion float64 `json:"schemaVersion"`
	N             float64 `json:"n"`
	Name          string  `json:"name"`
}

func decodeDoc(b []byte) (doc, error) {
	var d doc
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return d, err
	}
	if _, ok := raw["n"].(float64); !ok {
		return d, errors.New("n: expected number")
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return d, err
	}
	if d.Name == "" {
		d.Name = "x"
	}
	if d.SchemaVersion == 0 {
		d.SchemaVersion = 1
	}
	return d, nil
}

func opts() Options[doc] {
	return Options[doc]{Decode: decodeDoc, Version: 1, Defaults: func() doc { return doc{1, 0, "x"} }}
}

func TestStableStringify(t *testing.T) {
	b, _ := StableStringify(map[string]any{"b": 1, "a": map[string]any{"d": 1, "c": 2}, "h": "<&>", "z": nil})
	want := "{\n  \"a\": {\n    \"c\": 2,\n    \"d\": 1\n  },\n  \"b\": 1,\n  \"h\": \"<&>\"\n}\n"
	if string(b) != want {
		t.Errorf("%q", b)
	}
}

func TestAtomicWriteNoTmp(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.json")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); _ = AtomicWrite(f, []byte(strconv.Itoa(i)), nil) }(i)
	}
	wg.Wait()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Error("leftover tmp", e.Name())
		}
	}
}

func TestConcurrentUpdates(t *testing.T) {
	jf := NewJSONFile(filepath.Join(t.TempDir(), "c.json"), opts())
	if _, err := jf.Load(); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = jf.Update(func(d *doc) error { d.N++; return nil }) }()
	}
	wg.Wait()
	d, _ := jf.Load()
	if d.N != 50 {
		t.Fatal(d.N)
	}
}

func TestRejectInvalidSave(t *testing.T) {
	f := filepath.Join(t.TempDir(), "v.json")
	o := opts()
	o.Validate = func(d doc) error {
		if d.N < 0 {
			return errors.New("negative")
		}
		return nil
	}
	jf := NewJSONFile(f, o)
	_, _ = jf.Load()
	if err := jf.Save(doc{1, -1, "x"}); err == nil {
		t.Fatal("invalid save accepted")
	}
	b, _ := os.ReadFile(f)
	if !strings.Contains(string(b), `"n": 0`) {
		t.Error(string(b))
	}
}

func TestCorruptRestoredFromBackup(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "r.json")
	o := opts()
	o.BackupDir = filepath.Join(dir, "bk")
	jf := NewJSONFile(f, o)
	_, _ = jf.Load()
	_ = jf.Save(doc{1, 7, "x"})
	_ = jf.Save(doc{1, 8, "x"}) // backup now holds n:7
	_ = os.WriteFile(f, []byte("{ not json"), 0o644)
	d, err := NewJSONFile(f, o).Load()
	if err != nil || d.N != 7 {
		t.Fatal(d, err)
	}
	entries, _ := os.ReadDir(dir)
	found := false
	for _, e := range entries {
		found = found || strings.Contains(e.Name(), ".corrupt-")
	}
	if !found {
		t.Error("no quarantine copy")
	}
}

func TestParseErrorLine(t *testing.T) {
	jf := NewJSONFile(filepath.Join(t.TempDir(), "p.json"), opts())
	_, err := jf.Parse([]byte("{\n\"n\": 1,\n oops }"))
	var se *StoreError
	if !errors.As(err, &se) || se.Line != 3 || !strings.HasSuffix(se.File, "p.json") {
		t.Fatal(err)
	}
}

func TestMigrations(t *testing.T) {
	f := filepath.Join(t.TempDir(), "m.json")
	_ = os.WriteFile(f, []byte(`{"schemaVersion":1,"old":5}`), 0o644)
	o := opts()
	o.Version = 3
	o.Migrations = map[int]Migration{
		1: func(d map[string]any) map[string]any { d["mid"] = d["old"]; return d },
		2: func(d map[string]any) map[string]any { return map[string]any{"n": d["mid"].(float64) * 2} },
	}
	d, err := NewJSONFile(f, o).Load()
	if err != nil || d.N != 10 {
		t.Fatal(d, err)
	}
	_ = os.WriteFile(f, []byte(`{"schemaVersion":9,"n":1}`), 0o644)
	o.Defaults = nil
	if _, err := NewJSONFile(f, o).Load(); err == nil {
		t.Error("newer schema accepted")
	}
}

func TestCodec(t *testing.T) {
	key := make([]byte, 32)
	c, _ := NewAESCodec(key)
	enc, _ := c.Encode([]byte("secret text"))
	if !IsEncrypted(enc) || strings.Contains(string(enc), "secret") {
		t.Fatal("not encrypted")
	}
	dec, err := c.Decode(enc)
	if err != nil || string(dec) != "secret text" {
		t.Fatal(err)
	}
	if p, _ := c.Decode([]byte("plain")); string(p) != "plain" {
		t.Error("plaintext passthrough")
	}
	enc[len(enc)-1] ^= 1
	if _, err := c.Decode(enc); !errors.Is(err, ErrDecrypt) {
		t.Error("tamper not detected")
	}
	// JSONFile with a codec stores ciphertext and reads it back
	f := filepath.Join(t.TempDir(), "e.json")
	o := opts()
	o.Codec = c
	jf := NewJSONFile(f, o)
	_ = func() error { _, err := jf.Load(); return err }()
	_ = jf.Save(doc{1, 42, "hidden-name"})
	raw, _ := os.ReadFile(f)
	if strings.Contains(string(raw), "hidden-name") {
		t.Error("plaintext on disk")
	}
	d, err := NewJSONFile(f, o).Load()
	if err != nil || d.N != 42 {
		t.Fatal(d, err)
	}
}

// TestCodecCompatibleWithTypeScript decrypts a file written by the TypeScript codec
// (packages/jsonstore/src/codec.ts) with an all-zero key, so either version can open the other's worlds.
func TestCodecCompatibleWithTypeScript(t *testing.T) {
	// produced with: createAesCodec(Buffer.alloc(32)).encode(Buffer.from('hello from ts'))
	b, err := os.ReadFile(filepath.Join("testdata", "ts-encrypted.bin"))
	if err != nil {
		t.Skip("fixture not generated")
	}
	c, _ := NewAESCodec(make([]byte, 32))
	p, err := c.Decode(b)
	if err != nil || string(p) != "hello from ts" {
		t.Fatal(string(p), err)
	}
}

func TestZipBackup(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	_ = AtomicWrite(filepath.Join(src, "x", "y.md"), []byte("hello"), nil)
	bk := filepath.Join(dir, "backups")
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 4; i++ {
		ts := base.Add(time.Duration(i) * time.Second)
		if _, err := ZipBackup(src, bk, ZipOptions{Keep: 3, Reason: fmt.Sprintf("t%d", i), Now: func() time.Time { return ts }}); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(listSorted(bk, func(string) bool { return true })); n != 3 {
		t.Fatal("rotation", n)
	}
	if out, _ := ZipBackup(src, bk, ZipOptions{MinAge: time.Minute}); out != "" {
		t.Error("should skip when recent")
	}
	all := listSorted(bk, func(n string) bool { return strings.HasSuffix(n, ".zip") })
	dest := filepath.Join(dir, "restored")
	if err := RestoreZip(filepath.Join(bk, all[len(all)-1]), dest, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "x", "y.md")); string(b) != "hello" {
		t.Error(string(b))
	}
	// a zip with a traversal entry is refused
	evil := filepath.Join(dir, "evil.zip")
	fh, _ := os.Create(evil)
	zw := zip.NewWriter(fh)
	w, _ := zw.Create("../escape.txt")
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	_ = fh.Close()
	if err := RestoreZip(evil, dest, ""); err == nil {
		t.Error("traversal accepted")
	}
}

func TestWatcher(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "w.md")
	_ = os.WriteFile(f, []byte("a"), 0o644)
	got := make(chan WatchEvent, 10)
	w, err := WatchDir(dir, func(e WatchEvent) { got <- e })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	_ = os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	time.Sleep(50 * time.Millisecond)
	_ = os.WriteFile(f, []byte("b"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "sub", "new.md"), []byte("n"), 0o644)
	_ = AtomicWrite(filepath.Join(dir, "atomic.md"), []byte("x"), nil)
	seen := map[string]string{}
	deadline := time.After(5 * time.Second)
	for len(seen) < 3 {
		select {
		case e := <-got:
			seen[filepath.Base(e.File)] = e.Kind
		case <-deadline:
			t.Fatalf("timeout, saw %v", seen)
		}
	}
	if seen["w.md"] != "change" || seen["new.md"] != "add" || seen["atomic.md"] != "add" {
		t.Errorf("%v", seen)
	}
}

func TestInstanceLock(t *testing.T) {
	dir := t.TempDir()
	rel, err := AcquireInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, ".lock"), []byte(strconv.Itoa(os.Getppid())), 0o644) // a live parent "holds" it
	if _, err := AcquireInstanceLock(dir); err == nil || !strings.Contains(err.Error(), "another instance") {
		t.Error("lock not enforced", err)
	}
	_ = rel()
	_ = os.WriteFile(filepath.Join(dir, ".lock"), []byte("999999"), 0o644) // stale pid
	if _, err := AcquireInstanceLock(dir); err != nil {
		t.Error("stale lock not taken over", err)
	}
}
