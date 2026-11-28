package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticUIServing(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "ui", "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "ui", "index.html"), []byte("<!doctype html><title>x</title>"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "ui", "assets", "a.js"), []byte("console.log(1)"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("top secret"), 0o644)
	m := NewWorldManager(filepath.Join(dir, "data"), RepoOptions{}, "")
	if err := m.Init(false); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	app := NewApp(AppOptions{Token: "t", Manager: m, Static: os.DirFS(filepath.Join(dir, "ui"))})
	defer app.Close()
	e := &testEnv{t: t, m: m, app: app}
	root := e.doH("GET", "/", nil, nil)
	if root.Code != 200 || root.Hdr.Get("Content-Security-Policy") != AppCSP {
		t.Fatalf("root: %d %v", root.Code, root.Hdr)
	}
	if !strings.Contains(AppCSP, "script-src 'self'") || strings.Contains(AppCSP, "unsafe-eval") || !strings.Contains(AppCSP, "object-src 'none'") {
		t.Fatal("CSP too weak")
	}
	if js := e.doH("GET", "/assets/a.js", nil, nil); !strings.Contains(js.Hdr.Get("Content-Type"), "javascript") {
		t.Errorf("js type: %v", js.Hdr)
	}
	for _, evil := range []string{"/..%2Fsecret.txt", "/%2e%2e/secret.txt", "/assets/..%2F..%2Fsecret.txt"} {
		if r := e.doH("GET", evil, nil, nil); strings.Contains(r.Body, "top secret") {
			t.Errorf("traversal via %s", evil)
		}
	}
	if e.doH("GET", "/api/v1/worlds", nil, nil).Code != 401 || e.doH("GET", "/api/v1/worlds", nil, map[string]string{"Authorization": "Bearer t"}).Code != 200 {
		t.Error("API must stay token-protected")
	}
}
