package jsonstore

import (
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkStableStringify(b *testing.B) {
	v := map[string]any{"name": "World", "slug": "w", "arcs": []any{}, "sources": []any{map[string]any{"id": "wn", "name": "Web Novel", "units": map[string]any{"label": "Chapter"}}}, "progress": map[string]any{"sources": map[string]any{"wn": 60}, "revealed": []any{"a", "b"}}}
	for i := 0; i < b.N; i++ {
		_, _ = StableStringify(v)
	}
}

func BenchmarkAESRoundTrip64K(b *testing.B) {
	c, _ := NewAESCodec(make([]byte, 32))
	data := []byte(strings.Repeat("lorem ipsum ", 5462))
	for i := 0; i < b.N; i++ {
		enc, _ := c.Encode(data)
		_, _ = c.Decode(enc)
	}
}

func BenchmarkAtomicWrite4K(b *testing.B) {
	dir := b.TempDir()
	data := []byte(strings.Repeat("x", 4096))
	for i := 0; i < b.N; i++ {
		_ = AtomicWrite(filepath.Join(dir, "f.json"), data, nil)
	}
}
