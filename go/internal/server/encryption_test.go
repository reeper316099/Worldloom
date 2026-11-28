package server

import (
	"bytes"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/worldloom/internal/jsonstore"
)

const marker = "ZEBRA-SECRET-42"
const pass = "correct horse battery"

func markerOnDisk(root string) string {
	found := ""
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, "crypto.json") || found != "" {
			return nil
		}
		if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(marker)) || strings.Contains(strings.ToLower(p), "zebra") {
			found = p
		}
		return nil
	})
	return found
}

func TestEncryptedWorlds(t *testing.T) {
	if testing.Short() {
		t.Skip("uses real scrypt and throttle delays")
	}
	data := filepath.Join(t.TempDir(), "data")
	e := device(t, data, RepoOptions{NoDebounce: true, Watch: true}, 0)
	V := A + "/worlds/vault"
	vault := filepath.Join(data, "worlds", "vault")
	e.do("POST", A+"/worlds", map[string]any{"name": "Vault", "slug": "vault"})
	pg := e.do("POST", V+"/pages", map[string]any{"type": "character", "title": "Zebra Person", "body": "Secret: " + marker + ". Links [[Other]]."}).Map()
	e.do("POST", V+"/pages", map[string]any{"type": "character", "title": "Other", "body": "plain"})
	e.do("PATCH", V+"/pages/"+pg["id"].(string), map[string]any{"body": "Edited " + marker})
	e.do("PUT", V+"/boards/b1?mode=author", map[string]any{"name": "Board " + marker, "tiers": []any{map[string]any{"id": "s", "label": "S"}}, "placements": map[string]any{"s": []string{pg["id"].(string)}}, "pool": []string{}})
	png, _ := hex.DecodeString("89504e470d0a1a0a0000000d49484452" + hex.EncodeToString([]byte(marker)))
	e.doH("POST", V+"/assets", png, map[string]string{"Authorization": "Bearer t", "Content-Type": "image/png"})
	if rp, err := e.m.Get("vault"); err == nil { // a plaintext backup the enable step must purge
		rp.Backup("test")
	}
	if markerOnDisk(vault) == "" {
		t.Fatal("plaintext marker should exist before encryption")
	}

	// enable
	if r := e.do("POST", V+"/encryption/enable", map[string]any{"passphrase": "short"}); r.Code != 400 {
		t.Fatalf("short passphrase: %d", r.Code)
	}
	if r := e.do("POST", V+"/encryption/enable", map[string]any{"passphrase": pass, "label": "My vault"}); r.Code != 200 {
		t.Fatalf("enable: %d %s", r.Code, r.Body)
	}
	if f := markerOnDisk(vault); f != "" {
		t.Fatalf("plaintext after enable: %s", f)
	}
	if f := markerOnDisk(filepath.Join(data, "backups")); f != "" {
		t.Fatalf("plaintext backup kept: %s", f)
	}
	ents, _ := os.ReadDir(filepath.Join(vault, "pages", "character"))
	for _, en := range ents {
		if !regexp.MustCompile(`^p_[a-f0-9]+\.md$`).MatchString(en.Name()) {
			t.Errorf("file name reveals title: %s", en.Name())
		}
	}
	if !strings.Contains(e.do("GET", V+"/pages/zebra-person?mode=author", nil).Map()["html"].(string), marker) || len(e.do("GET", V+"/search?mode=author&q=zebra", nil).List()) != 1 {
		t.Fatal("unlocked world not usable")
	}
	assets, _ := os.ReadDir(filepath.Join(vault, "assets"))
	if a := e.do("GET", V+"/assets/"+assets[0].Name(), nil); a.Code != 200 || !bytes.Contains(a.Raw, []byte(marker)) {
		t.Fatalf("asset: %d", a.Code)
	}
	e.do("PATCH", V+"/pages/other", map[string]any{"body": "new " + marker})
	if f := markerOnDisk(vault); f != "" {
		t.Fatalf("write after enable is plaintext: %s", f)
	}

	// lock
	if e.do("POST", V+"/lock", nil).Code != 200 || e.do("GET", V+"/pages", nil).Code != 423 {
		t.Fatal("lock")
	}
	if asMap(e.do("GET", V, nil).Map()["error"])["code"] != "locked" {
		t.Fatal("locked error code")
	}
	list := e.do("GET", A+"/worlds", nil)
	var vs map[string]any
	for _, w := range list.List() {
		if asMap(w)["slug"] == "vault" {
			vs = asMap(w)
		}
	}
	if vs["name"] != "My vault" || vs["encrypted"] != true || vs["locked"] != true || strings.Contains(list.Body, "Zebra") {
		t.Fatalf("locked summary: %s", list.Body)
	}

	// wrong passphrase + throttle
	if r := e.do("POST", V+"/unlock", map[string]any{"passphrase": "nope nope nope"}); r.Code != 401 {
		t.Fatalf("wrong pass: %d", r.Code)
	}
	if r := e.do("POST", V+"/unlock", map[string]any{"passphrase": "nope again"}); r.Code != 429 {
		t.Fatalf("throttle: %d", r.Code)
	}
	time.Sleep(900 * time.Millisecond)
	if r := e.do("POST", V+"/unlock", map[string]any{"passphrase": pass}); r.Code != 200 {
		t.Fatalf("unlock: %d %s", r.Code, r.Body)
	}
	if !strings.Contains(e.do("GET", V+"/boards/b1?mode=author", nil).Map()["name"].(string), marker) || len(e.do("GET", V+"/history/zebra-person?mode=author", nil).List()) < 2 {
		t.Fatal("board/history after unlock")
	}

	// restart: locked until unlocked
	e.close()
	e = device(t, data, RepoOptions{NoDebounce: true, Watch: true}, 0)
	if e.do("GET", V+"/pages", nil).Code != 423 {
		t.Fatal("should be locked after restart")
	}
	e.do("POST", V+"/unlock", map[string]any{"passphrase": pass})
	if !strings.Contains(e.do("GET", V+"/pages/other?mode=author", nil).Map()["html"].(string), marker) {
		t.Fatal("data after restart")
	}

	// tampering
	ents, _ = os.ReadDir(filepath.Join(vault, "pages", "character"))
	f := filepath.Join(vault, "pages", "character", ents[0].Name())
	orig, _ := os.ReadFile(f)
	bad := append([]byte(nil), orig...)
	bad[len(bad)-3] ^= 0xff
	_ = os.WriteFile(f, bad, 0o644)
	rp, _ := e.m.Get("vault")
	rp.IngestFile(f)
	h := e.do("GET", V+"/health-report?mode=author", nil).Map()
	fe := asSlice(h["fileErrors"])
	if len(fe) == 0 || !strings.Contains(asMap(fe[0])["message"].(string), "decryption failed") {
		t.Fatalf("tamper not detected: %v", h["fileErrors"])
	}
	if e.do("GET", V+"/pages?mode=author", nil).Map()["total"] != float64(2) {
		t.Fatal("page lost from memory")
	}
	_ = os.WriteFile(f, orig, 0o644)
	rp.IngestFile(f)
	if len(asSlice(e.do("GET", V+"/health-report?mode=author", nil).Map()["fileErrors"])) != 0 {
		t.Fatal("repair not noticed")
	}

	// change passphrase without rewriting files
	st, _ := os.Stat(filepath.Join(vault, "world.json"))
	if r := e.do("POST", V+"/encryption/change", map[string]any{"passphrase": "wrong wrong", "newPassphrase": "a new passphrase"}); r.Code != 401 {
		t.Fatalf("change wrong: %d", r.Code)
	}
	time.Sleep(900 * time.Millisecond)
	if r := e.do("POST", V+"/encryption/change", map[string]any{"passphrase": pass, "newPassphrase": "a new passphrase"}); r.Code != 200 {
		t.Fatalf("change: %d %s", r.Code, r.Body)
	}
	if st2, _ := os.Stat(filepath.Join(vault, "world.json")); !st2.ModTime().Equal(st.ModTime()) {
		t.Fatal("world.json was rewritten")
	}
	e.do("POST", V+"/lock", nil)
	time.Sleep(900 * time.Millisecond)
	if e.do("POST", V+"/unlock", map[string]any{"passphrase": pass}).Code != 401 {
		t.Fatal("old passphrase still works")
	}
	time.Sleep(1500 * time.Millisecond)
	if r := e.do("POST", V+"/unlock", map[string]any{"passphrase": "a new passphrase"}); r.Code != 200 {
		t.Fatalf("new passphrase: %d %s", r.Code, r.Body)
	}

	// interrupted migration: one page back in plaintext, marker says "encrypting"
	meta, _ := readCryptoMeta(vault)
	key, _ := unwrapKey(meta, "a new passphrase")
	codec, _ := jsonstore.NewAESCodec(key)
	ents, _ = os.ReadDir(filepath.Join(vault, "pages", "character"))
	f = filepath.Join(vault, "pages", "character", ents[0].Name())
	raw, _ := os.ReadFile(f)
	plain, err := codec.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(f, plain, 0o644)
	meta.State = "encrypting"
	_ = writeCryptoMeta(vault, *meta)
	e.do("POST", V+"/lock", nil)
	time.Sleep(1500 * time.Millisecond)
	if r := e.do("POST", V+"/unlock", map[string]any{"passphrase": "a new passphrase"}); r.Code != 200 {
		t.Fatalf("unlock after crash: %d %s", r.Code, r.Body)
	}
	if f := markerOnDisk(vault); f != "" {
		t.Fatalf("migration not finished: %s", f)
	}
	if m, _ := readCryptoMeta(vault); m.State != "ready" {
		t.Fatalf("state %s", m.State)
	}

	// auto-lock
	e.close()
	e = device(t, data, RepoOptions{NoDebounce: true}, 2500*time.Millisecond)
	if r := e.do("POST", V+"/unlock", map[string]any{"passphrase": "a new passphrase"}); r.Code != 200 {
		t.Fatalf("unlock: %d %s", r.Code, r.Body)
	}
	if e.do("GET", V+"/pages", nil).Code != 200 {
		t.Fatal("should be unlocked")
	}
	time.Sleep(4500 * time.Millisecond)
	if e.do("GET", V+"/pages", nil).Code != 423 {
		t.Fatal("auto-lock did not lock")
	}

	// disable
	e.close()
	e = device(t, data, RepoOptions{NoDebounce: true, Watch: true}, 0)
	e.do("POST", V+"/unlock", map[string]any{"passphrase": "a new passphrase"})
	if e.do("POST", V+"/encryption/disable", map[string]any{"passphrase": "nope nope nope"}).Code != 401 {
		t.Fatal("disable with wrong passphrase")
	}
	time.Sleep(1500 * time.Millisecond)
	if r := e.do("POST", V+"/encryption/disable", map[string]any{"passphrase": "a new passphrase"}); r.Code != 200 {
		t.Fatalf("disable: %d %s", r.Code, r.Body)
	}
	if _, err := os.Stat(filepath.Join(vault, "crypto.json")); err == nil {
		t.Fatal("crypto.json left behind")
	}
	md, err := os.ReadFile(filepath.Join(vault, "pages", "character", "zebra-person.md"))
	if err != nil || !bytes.Contains(md, []byte(marker)) {
		t.Fatalf("decrypted file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vault, "pages", "character", "other.md")); err != nil {
		t.Fatal(err)
	}
	if e.do("GET", V+"/pages/zebra-person?mode=author", nil).Code != 200 {
		t.Fatal("page after disable")
	}

	// deleting a locked world needs no passphrase
	e.do("POST", V+"/encryption/enable", map[string]any{"passphrase": pass})
	e.do("POST", V+"/lock", nil)
	if r := e.do("DELETE", V+"?confirm=yes", nil); r.Code != 204 {
		t.Fatalf("delete locked: %d %s", r.Code, r.Body)
	}
}
