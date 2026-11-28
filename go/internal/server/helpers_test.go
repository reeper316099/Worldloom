package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

const testToken = "t"

type testEnv struct {
	t   *testing.T
	dir string
	m   *WorldManager
	app *App
}

func newEnv(t *testing.T, starters ...string) *testEnv {
	return newEnvOpts(t, RepoOptions{NoDebounce: true}, starters...)
}

func newEnvOpts(t *testing.T, opts RepoOptions, starters ...string) *testEnv {
	t.Helper()
	dir := t.TempDir()
	starterDir, _ := filepath.Abs("../../../starter-worlds")
	m := NewWorldManager(filepath.Join(dir, "data"), opts, starterDir)
	if err := m.Init(false); err != nil {
		t.Fatal(err)
	}
	app := NewApp(AppOptions{Token: testToken, Manager: m})
	e := &testEnv{t: t, dir: dir, m: m, app: app}
	t.Cleanup(func() { app.Close(); _ = m.Close() })
	for _, s := range starters {
		if r := e.do("POST", "/api/v1/starter-worlds/"+s+"/install", nil); r.Code != 201 {
			t.Fatalf("install %s: %d %s", s, r.Code, r.Body)
		}
	}
	return e
}

type res struct {
	Code int
	Body string
	Raw  []byte
	Hdr  http.Header
}

func (r res) JSON() any {
	var v any
	_ = json.Unmarshal(r.Raw, &v)
	return v
}

func (r res) Map() map[string]any { m, _ := r.JSON().(map[string]any); return m }
func (r res) List() []any         { l, _ := r.JSON().([]any); return l }

func (e *testEnv) do(method, url string, body any) res {
	return e.doH(method, url, body, map[string]string{"Authorization": "Bearer " + testToken})
}

func (e *testEnv) doH(method, url string, body any, hdr map[string]string) res {
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	case string:
		rd = bytes.NewReader([]byte(b))
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	req := httptest.NewRequest(method, url, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	e.app.ServeHTTP(w, req)
	raw := w.Body.Bytes()
	return res{Code: w.Code, Body: string(raw), Raw: raw, Hdr: w.Header()}
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asSlice(v any) []any        { l, _ := v.([]any); return l }

func waitFor(t *testing.T, fn func() bool) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if fn() {
			return
		}
		time.Sleep(60 * time.Millisecond)
	}
	t.Fatal("timeout waiting for condition")
}

func titlesOf(v any) []string {
	var out []string
	for _, x := range asSlice(v) {
		if s, ok := asMap(x)["title"].(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// device builds a manager+app on an explicit data dir (several "machines" in one test).
func device(t *testing.T, data string, opts RepoOptions, autoLock time.Duration) *testEnv {
	t.Helper()
	starterDir, _ := filepath.Abs("../../../starter-worlds")
	m := NewWorldManager(data, opts, starterDir)
	if autoLock > 0 {
		m.SetAutoLockForTests(autoLock)
	}
	if err := m.Init(false); err != nil {
		t.Fatal(err)
	}
	app := NewApp(AppOptions{Token: testToken, Manager: m})
	e := &testEnv{t: t, dir: data, m: m, app: app}
	t.Cleanup(e.close)
	return e
}

func (e *testEnv) close() {
	e.app.Close()
	_ = e.m.Close()
}

func jsonUnmarshalString(s string, v any) error { return json.Unmarshal([]byte(s), v) }
