package server

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reeper316099/worldloom/internal/jsonstore"
)

const (
	migWorld = "the-ashen-ascent"
	migPass  = "a long passphrase"
	migAPI   = A + "/worlds/" + migWorld
)

func migEnv(t *testing.T) (*testEnv, string) {
	t.Helper()
	data := filepath.Join(t.TempDir(), "data")
	e := device(t, data, RepoOptions{NoDebounce: true}, 0)
	if r := e.do("POST", A+"/starter-worlds/"+migWorld+"/install", nil); r.Code != 201 {
		t.Fatalf("install: %d %s", r.Code, r.Body)
	}
	e.close()
	return device(t, data, RepoOptions{NoDebounce: true}, 0), filepath.Join(data, "worlds", migWorld)
}

// snapshot is every file under the world, with its contents decrypted when a codec is given.
func snapshot(t *testing.T, dir string, codec jsonstore.Codec) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".lock" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if codec != nil && jsonstore.IsEncrypted(b) {
			if b, err = codec.Decode(b); err != nil {
				t.Fatal(err)
			}
		}
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	return out
}

func holds(files map[string]string, marker string) (names []string) {
	for n, body := range files {
		if strings.Contains(body, marker) {
			names = append(names, n)
		}
	}
	return names
}

func writePage(t *testing.T, world, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(world, "pages", "character", name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// a second file with the same page id, as sync tools and Finder copies make
func copyOfKael(t *testing.T, world string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(world, "pages", "character", "kael-marrow.md"))
	if err != nil {
		t.Fatal(err)
	}
	writePage(t, world, "kael-marrow 2.md", string(raw)+"\nONLY-IN-THE-COPY\n")
}

const broken = "---\ntitle: Written by hand\ntype: character\n---\n\nONLY-IN-THE-BROKEN-FILE\n"

// Encrypting is refused, with the file names and without touching anything, while a page file has a problem.
func TestEncryptRefusesProblemFiles(t *testing.T) {
	for name, setup := range map[string]struct {
		add  func(*testing.T, string)
		file string
	}{
		"unreadable": {func(t *testing.T, w string) { writePage(t, w, "by-hand.md", broken) }, "by-hand.md"},
		"same id":    {copyOfKael, "kael-marrow 2.md"},
	} {
		t.Run(name, func(t *testing.T) {
			e, world := migEnv(t)
			setup.add(t, world)
			before := snapshot(t, world, nil)
			r := e.do("POST", migAPI+"/encryption/enable", map[string]any{"passphrase": migPass})
			if r.Code != 400 || !strings.Contains(r.Body, setup.file) {
				t.Errorf("enable: %d %s", r.Code, r.Body)
			}
			after := snapshot(t, world, nil)
			if len(after) != len(before) {
				t.Errorf("files changed: %d before, %d after", len(before), len(after))
			}
			for n, body := range before {
				if after[n] != body {
					t.Errorf("%s was changed or removed", n)
				}
			}
		})
	}
}

// A world left half-encrypted (by the old behaviour or a crash) can always be unlocked, losing nothing.
func TestInterruptedEncryptionAlwaysFinishes(t *testing.T) {
	e, world := migEnv(t)
	if r := e.do("POST", migAPI+"/encryption/enable", map[string]any{"passphrase": migPass}); r.Code != 200 {
		t.Fatalf("enable: %d %s", r.Code, r.Body)
	}
	meta, _ := readCryptoMeta(world)
	key, _ := unwrapKey(meta, migPass)
	codec, _ := jsonstore.NewAESCodec(key)
	e.do("POST", migAPI+"/lock", nil)

	// plaintext left behind: a file that cannot be parsed, and two files claiming one page id
	writePage(t, world, "by-hand.md", broken)
	writePage(t, world, "one.md", "---\nid: twin\nslug: one\ntitle: One\ntype: character\ncreatedAt: 2026-01-01T00:00:00.000Z\nupdatedAt: 2026-01-01T00:00:00.000Z\n---\n\nFIRST-TWIN\n")
	writePage(t, world, "two.md", "---\nid: twin\nslug: two\ntitle: Two\ntype: character\ncreatedAt: 2026-01-01T00:00:00.000Z\nupdatedAt: 2026-01-01T00:00:00.000Z\n---\n\nSECOND-TWIN\n")
	// and a crash between writing the new file and removing the old one
	same := "---\nid: done\nslug: half\ntitle: Half\ntype: character\ncreatedAt: 2026-01-01T00:00:00.000Z\nupdatedAt: 2026-01-01T00:00:00.000Z\n---\n\nWRITTEN-TWICE\n"
	writePage(t, world, "half.md", same)
	sealed, _ := codec.Encode([]byte(same))
	writePage(t, world, "done.md", string(sealed))
	meta.State = "encrypting"
	if err := writeCryptoMeta(world, *meta); err != nil {
		t.Fatal(err)
	}

	if r := e.do("POST", migAPI+"/unlock", map[string]any{"passphrase": migPass}); r.Code != 200 {
		t.Fatalf("unlock: %d %s", r.Code, r.Body)
	}
	raw := snapshot(t, world, nil)
	plain := snapshot(t, world, codec)
	for _, marker := range []string{"ONLY-IN-THE-BROKEN-FILE", "FIRST-TWIN", "SECOND-TWIN", "WRITTEN-TWICE"} {
		if left := holds(raw, marker); len(left) != 0 {
			t.Errorf("%s still in plain text: %v", marker, left)
		}
		if found := holds(plain, marker); len(found) != 1 {
			t.Errorf("%s should be in exactly one file, found %v", marker, found)
		}
	}

	// turning encryption off keeps every one of them too
	if r := e.do("POST", migAPI+"/encryption/disable", map[string]any{"passphrase": migPass}); r.Code != 200 {
		t.Fatalf("disable: %d %s", r.Code, r.Body)
	}
	back := snapshot(t, world, nil)
	for _, marker := range []string{"ONLY-IN-THE-BROKEN-FILE", "FIRST-TWIN", "SECOND-TWIN", "WRITTEN-TWICE"} {
		if found := holds(back, marker); len(found) != 1 {
			t.Errorf("after decrypting, %s found in %v", marker, found)
		}
	}
}

// A file whose name differs from its page's only by letter case must survive (macOS and Windows disks ignore case).
func TestEncryptionRoundTripKeepsOddlyCasedFile(t *testing.T) {
	e, world := migEnv(t)
	writePage(t, world, "Odd-Case.md", "---\nid: odd-case\nslug: odd-case\ntitle: Odd\ntype: character\ncreatedAt: 2026-01-01T00:00:00.000Z\nupdatedAt: 2026-01-01T00:00:00.000Z\n---\n\nODD-CASE-BODY\n")
	for _, step := range []string{"enable", "disable"} {
		if r := e.do("POST", migAPI+"/encryption/"+step, map[string]any{"passphrase": migPass}); r.Code != 200 {
			t.Fatalf("%s: %d %s", step, r.Code, r.Body)
		}
		meta, _ := readCryptoMeta(world)
		var codec jsonstore.Codec
		if meta != nil {
			key, _ := unwrapKey(meta, migPass)
			codec, _ = jsonstore.NewAESCodec(key)
		}
		if found := holds(snapshot(t, world, codec), "ODD-CASE-BODY"); len(found) != 1 {
			t.Fatalf("after %s the page is in %v", step, found)
		}
	}
}
