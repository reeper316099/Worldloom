package server

// Performance budget: 5,000 pages / 20,000 edges. Search <50 ms, page open <150 ms, startup <3 s.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
)

var perfWords = []string{"ember", "cinder", "ledger", "furnace", "lantern", "warden", "oath", "quench", "forge", "ashen", "marrow", "crown", "vale", "keld", "thorne", "valdrin"}

func perfTitle(i int) string {
	return fmt.Sprintf("%s %s %d", perfWords[i%16], perfWords[(i*7)%16], i)
}

func medianDur(xs []time.Duration) time.Duration {
	s := append([]time.Duration(nil), xs...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[len(s)/2]
}

func TestPerformanceBudget(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("generates 5,000 pages; timing budgets are meaningless under -race")
	}
	k := time.Duration(1)
	if os.Getenv("CI") != "" {
		k = 3 // shared CI runners are slower and noisier
	}
	const N = 5000
	w := buildPerfWorld(t, N)
	start := time.Now()

	repo, err := OpenRepo(w, RepoOptions{NoDebounce: true})
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	startup := time.Since(start)
	t.Logf("open %d pages: %v", repo.PageCount(), startup)
	if repo.PageCount() != N || startup > 3*time.Second*k {
		t.Errorf("startup %v (%d pages)", startup, repo.PageCount())
	}

	v := func(mode string) Viewer { return repo.Viewer(ViewerQuery{Mode: mode}) }
	repo.SearchPages("ember", v("reader"), 0) // builds the reader index
	for _, mode := range []string{"author", "reader"} {
		var times []time.Duration
		for _, q := range []string{"ember", "cinder warden", "forge 42", "lantern", "type:character vale", "alias 100"} {
			s := time.Now()
			repo.SearchPages(q, v(mode), 0)
			times = append(times, time.Since(s))
		}
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
		t.Logf("search %s median %v, max %v", mode, medianDur(times), times[len(times)-1])
		if medianDur(times) > 50*time.Millisecond*k || times[len(times)-1] > 120*time.Millisecond*k {
			t.Errorf("search %s too slow", mode)
		}
	}
	var views []time.Duration
	for i := 0; i < 40; i++ {
		s := time.Now()
		if _, err := repo.View(fmt.Sprintf("p_%d", i*97), v("reader"), "", false); err != nil {
			t.Fatal(err)
		}
		views = append(views, time.Since(s))
	}
	t.Logf("page view median %v", medianDur(views))
	if medianDur(views) > 150*time.Millisecond*k {
		t.Error("page view too slow")
	}
	s := time.Now()
	if _, err := repo.Backlinks("p_100", v("author")); err != nil {
		t.Fatal(err)
	}
	bl := time.Since(s)
	s = time.Now()
	g := repo.Graph(v("author"), GraphOpts{})
	gt := time.Since(s)
	t.Logf("backlinks %v; graph %d nodes / %d edges in %v", bl, len(g["nodes"].([]graphNode)), len(g["edges"].([]Edge)), gt)
	if len(g["edges"].([]Edge)) <= 15000 || gt > 1500*time.Millisecond*k {
		t.Error("graph")
	}
	s = time.Now()
	repo.Health()
	h := time.Since(s)
	tags := []string{"x"}
	s = time.Now()
	if _, err := repo.Patch("p_7", PageInput{Tags: &tags}, ""); err != nil {
		t.Fatal(err)
	}
	pt := time.Since(s)
	t.Logf("health %v; patch %v", h, pt)
	if pt > 300*time.Millisecond*k {
		t.Error("patch too slow")
	}
}

func jsonRoundTrip(v any) any {
	var out any
	_ = jsonUnmarshalString(jsonCompact(v), &out)
	return out
}

func buildPerfWorld(t testing.TB, N int) string {
	w := filepath.Join(t.TempDir(), "worlds", "big")
	_ = os.MkdirAll(filepath.Join(w, "pages", "character"), 0o755)
	_ = os.MkdirAll(filepath.Join(w, "schema"), 0o755)
	world, _ := shared.Decode[shared.World]([]byte(`{"name":"Big","slug":"big","createdAt":"2026-01-01T00:00:00.000Z","continuities":[{"id":"c","name":"C","isPrimary":true}],"sources":[{"id":"s","name":"S","kind":"other","continuityId":"c","units":{"label":"Chapter"}}]}`))
	wb, _ := jsonstore.StableStringify(jsonRoundTrip(world))
	_ = os.WriteFile(filepath.Join(w, "world.json"), wb, 0o644)
	tb, _ := jsonstore.StableStringify(jsonRoundTrip(shared.EntityTypesFile{SchemaVersion: 1, Types: DefaultEntityTypes()}))
	_ = os.WriteFile(filepath.Join(w, "schema", "entity-types.json"), tb, 0o644)
	now := nowISO()
	for i := 0; i < N; i++ {
		allies := []any{}
		for j := 0; j < 4; j++ {
			allies = append(allies, perfTitle((i*31+j*977+1)%N))
		}
		next := strings.Join(strings.Split(perfTitle((i+1)%N), " ")[:2], " ")
		body := fmt.Sprintf("%s text about %s. See [[%s]] and [[%s]].\n\n## History\n\n%s\n\n:::spoiler{src=\"s\" at=%d}\nhidden %d\n:::\n",
			perfWords[i%16], next, perfTitle((i+5)%N), perfTitle((i+11)%N), strings.Repeat("Lorem ipsum dolor sit amet ", 30), i%50, i)
		aliases := []string{}
		if i%10 == 0 {
			aliases = []string{fmt.Sprintf("alias %d", i)}
		}
		p := shared.Page{PageMeta: shared.PageMeta{ID: fmt.Sprintf("p_%d", i), Type: "character", Title: perfTitle(i), Slug: shared.Slugify(perfTitle(i)), Aliases: aliases, Status: "draft",
			Tags: []string{}, Categories: []string{}, Fields: map[string]any{"species": "human", "allies": allies}, AppliesTo: shared.AllContinuities(), CreatedAt: now, UpdatedAt: now}, Body: body}
		_ = os.WriteFile(filepath.Join(w, "pages", "character", p.Slug+".md"), []byte(SerializePage(p)), 0o644)
	}
	return w
}

func BenchmarkBigWorld(b *testing.B) {
	repo, err := OpenRepo(buildPerfWorld(b, 5000), RepoOptions{NoDebounce: true})
	if err != nil {
		b.Fatal(err)
	}
	defer repo.Close()
	v := repo.Viewer(ViewerQuery{Mode: "reader"})
	b.Run("list100", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			repo.List(v, ListFilter{Limit: 100})
		}
	})
	b.Run("graph", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = jsonCompact(repo.Graph(v, GraphOpts{}))
		}
	})
}
