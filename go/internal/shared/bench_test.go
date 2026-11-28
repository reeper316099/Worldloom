package shared

import "testing"

// Same inputs as go/bench/phase1.bench.ts so the numbers are comparable.
func BenchmarkSlugify(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Slugify("Héllo, the Ashen Ascent: Crown of Ash (Arc 5)!")
	}
}

func BenchmarkIsVisibleCheckpoint(b *testing.B) {
	c := ctx(Progress{Sources: map[string]float64{"wn": 60, "an": 3}, ArcCheckpoint: "a1"})
	g := []*Reveal{{SourceID: "wn", At: 50}, {ArcID: "a2"}}
	for i := 0; i < b.N; i++ {
		_ = IsVisible(g, c, "")
	}
}

func BenchmarkCoerceFields(b *testing.B) {
	mx := 100.0
	tr := true
	defs := []FieldDef{{Key: "n", Type: "number", Max: &mx}, {Key: "b", Type: "boolean"}, {Key: "s", Type: "select", Options: []string{"x", "y"}}, {Key: "r", Type: "relation", Multiple: &tr}, {Key: "t", Type: "text"}}
	in := map[string]any{"n": "7", "b": "yes", "s": "x", "r": []any{"A", " B ", "C"}, "t": "hello"}
	for i := 0; i < b.N; i++ {
		_, _ = CoerceFields(defs, in)
	}
}

func BenchmarkDecodeWorld(b *testing.B) {
	js := []byte(`{"schemaVersion":1,"name":"The Ashen Ascent","slug":"the-ashen-ascent","createdAt":"2026-01-01T00:00:00.000Z","continuities":[{"id":"wn","name":"Web Novel","isPrimary":true},{"id":"adapt","name":"Adaptation"}],"sources":[{"id":"wn","name":"Web Novel","kind":"web_novel","continuityId":"wn","units":{"label":"Chapter","count":300}},{"id":"adapt","name":"Adaptation","kind":"anime","continuityId":"adapt","units":{"label":"Episode","count":24}}],"arcs":[{"id":"a1","name":"One","order":1,"ranges":{"wn":{"from":1,"to":40}}},{"id":"a2","name":"Two","order":2,"ranges":{"wn":{"from":41,"to":95}}}],"progress":{"sources":{"wn":60}}}`)
	for i := 0; i < b.N; i++ {
		if _, err := Decode[World](js); err != nil {
			b.Fatal(err)
		}
	}
}
