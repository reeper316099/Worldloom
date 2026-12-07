package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageIconCoverAndToggle(t *testing.T) {
	e := apiEnv(t)
	body := ":::toggle{title=\"Family <tree>\"}\nHidden until opened, with [[Nobody]].\n:::\n"
	r := e.page("Styled", map[string]any{"icon": "🔥", "cover": "c3", "body": body})
	if r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	v := e.do("GET", A+"/worlds/tw/pages/styled?mode=author", nil).Map()
	html := v["html"].(string)
	if v["icon"] != "🔥" || v["cover"] != "c3" || !strings.Contains(html, `<details class="toggle"><summary>Family &lt;tree&gt;</summary>`) || !strings.Contains(html, "Hidden until opened") {
		t.Fatalf("view: %v", v)
	}
	file := filepath.Join(e.m.DataDir, "worlds", "tw", "pages", "character", "styled.md")
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "slug: styled\nicon: ") || !strings.Contains(string(b), "cover: c3\n") {
		t.Fatalf("file:\n%s", b)
	}
	if r := e.do("PATCH", A+"/worlds/tw/pages/styled", map[string]any{"icon": "", "cover": ""}); r.Code != 200 || r.Map()["icon"] != nil || r.Map()["cover"] != nil {
		t.Fatalf("clear: %d %s", r.Code, r.Body)
	}
	for name, b := range map[string]map[string]any{"bad cover": {"cover": "javascript:x"}, "long icon": {"icon": strings.Repeat("a", 20)}} {
		if r := e.do("PATCH", A+"/worlds/tw/pages/styled", b); r.Code != 400 {
			t.Errorf("%s: %d", name, r.Code)
		}
	}
}
