package server

// World cards without opening the world.
//
// Opening a world reads and indexes every page, so the library must not do it just to draw cards. A card for a
// closed world comes from its world.json plus a look at the page files (names and times only, no contents).
// "% complete" needs the page contents, so it is remembered in config/summaries.json from the last time the
// world was open. That file is only a cache: deleting it is safe.

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
)

// pageStamp says whether the page files changed since the numbers were remembered.
type pageStamp struct {
	Files  int   `json:"files"`
	Newest int64 `json:"newest"`
}

type cachedSummary struct {
	pageStamp
	PageCount    int    `json:"pageCount"`
	Completeness int    `json:"completeness"`
	LastEdited   string `json:"lastEdited"`
}

func stampPages(dir string) pageStamp {
	var s pageStamp
	_ = filepath.WalkDir(filepath.Join(dir, "pages"), func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		s.Files++
		if info, err := d.Info(); err == nil && info.ModTime().UnixNano() > s.Newest {
			s.Newest = info.ModTime().UnixNano()
		}
		return nil
	})
	return s
}

// dirSize adds up the sizes of the files under dir (names and sizes only, nothing is read). Missing folders count as 0.
func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			n += info.Size()
		}
		return nil
	})
	return n
}

// measure fills in how much disk a world takes: its own folder, and the backup copies kept for it. The launch
// backups zip every world together, so they belong to no single world and are not counted.
func (m *WorldManager) measure(s *WorldSummary) {
	s.SizeBytes = dirSize(filepath.Join(m.worldsDir(), s.Slug))
	backups := filepath.Join(m.DataDir, "backups")
	s.BackupBytes = dirSize(filepath.Join(backups, s.Slug)) + dirSize(filepath.Join(backups, "files", s.Slug))
}

func (m *WorldManager) summaryCacheFile() string {
	return filepath.Join(m.DataDir, "config", "summaries.json")
}

func (m *WorldManager) readSummaryCache() map[string]cachedSummary {
	out := map[string]cachedSummary{}
	if b, err := os.ReadFile(m.summaryCacheFile()); err == nil && json.Unmarshal(b, &out) != nil {
		return map[string]cachedSummary{}
	}
	return out
}

// writeSummaryCache saves the cache if it changed. A failure only means slower-to-fill cards, so it is ignored.
func (m *WorldManager) writeSummaryCache(cache map[string]cachedSummary) {
	b, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return
	}
	b = append(b, '\n')
	if old, err := os.ReadFile(m.summaryCacheFile()); err == nil && string(old) == string(b) {
		return
	}
	_ = jsonstore.AtomicWrite(m.summaryCacheFile(), b, nil)
}

func (m *WorldManager) openRepo(slug string) *WorldRepo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.repos[slug]
}

func remember(dir string, s WorldSummary) cachedSummary {
	return cachedSummary{pageStamp: stampPages(dir), PageCount: s.PageCount, Completeness: *s.Completeness, LastEdited: s.LastEdited}
}

// closedSummary builds a card without opening the world. ok is false when world.json needs the full loader
// (unreadable, damaged or from a newer version), so its usual recovery and errors still apply.
func (m *WorldManager) closedSummary(slug, folder string, cache map[string]cachedSummary) (WorldSummary, bool) {
	dir := filepath.Join(m.worldsDir(), slug)
	b, err := os.ReadFile(filepath.Join(dir, "world.json"))
	if err != nil {
		return WorldSummary{}, false
	}
	w, err := shared.Decode[shared.World](b)
	if err != nil || w.SchemaVersion != shared.WorldSchemaVersion {
		return WorldSummary{}, false
	}
	now := stampPages(dir)
	out := WorldSummary{Slug: slug, Name: w.Name, Description: w.Description, Accent: w.Accent, Cover: w.Cover, Icon: w.Icon, Skin: w.Skin, EmblemShape: w.EmblemShape, EmblemGlyph: w.EmblemGlyph,
		Category: w.Category, Tags: nonNil(w.Tags), PageCount: now.Files, CreatedAt: w.CreatedAt, LastEdited: w.CreatedAt, Folder: folder}
	if now.Newest > 0 {
		if t := time.Unix(0, now.Newest).UTC().Format("2006-01-02T15:04:05.000Z"); t > out.LastEdited {
			out.LastEdited = t
		}
	}
	if c, ok := cache[slug]; ok {
		done := c.Completeness
		out.Completeness = &done
		if c.pageStamp == now { // nothing changed on disk, so the remembered numbers are exact
			out.PageCount, out.LastEdited = c.PageCount, c.LastEdited
		}
	}
	return out, true
}

// rememberOpenWorlds records the numbers of every open, unencrypted world (called on shutdown).
func (m *WorldManager) rememberOpenWorlds(repos map[string]*WorldRepo) {
	if len(repos) == 0 {
		return
	}
	cache := m.readSummaryCache()
	for slug, r := range repos {
		dir := filepath.Join(m.worldsDir(), slug)
		if cm, err := readCryptoMeta(dir); cm != nil || err != nil {
			delete(cache, slug)
			continue
		}
		cache[slug] = remember(dir, r.summary(slug, false, ""))
	}
	m.writeSummaryCache(cache)
}
