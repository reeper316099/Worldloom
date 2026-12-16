package server

// Update pages that were imported from a wiki earlier, using a newer export of the same wiki. Each page is
// compared three ways: what the last import wrote (remembered as a fingerprint in wiki-imports.json), what the
// page holds now, and what the new export says. Pages you have not touched follow the wiki; pages you edited
// are kept (or, if you choose, take the wiki's version); pages missing from the export are never deleted.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/reeper316099/worldloom/internal/shared"
)

// contentHash fingerprints the part of a page an import writes: type, infobox fields, body and categories.
// Title, aliases, tags, folder, status, icon and spoiler settings are left out because they are yours to change.
func contentHash(typ string, fields map[string]any, body string, categories []string) string {
	if fields == nil {
		fields = map[string]any{}
	}
	if categories == nil {
		categories = []string{}
	}
	b, _ := json.Marshal(struct {
		T string         `json:"t"`
		F map[string]any `json:"f"`
		B string         `json:"b"`
		C []string       `json:"c"`
	}{typ, fields, body, categories})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

func importHash(p *shared.Page) string { return contentHash(p.Type, p.Fields, p.Body, p.Categories) }

func (w *fandomWiki) siteKey() string {
	site := strings.TrimSpace(strings.ReplaceAll(w.export.Site, "/", " "))
	if site == "" {
		site = "Wiki import"
	}
	return site
}

func (r *WorldRepo) wikiSource(site string) shared.WikiSource {
	if f := r.wikiFile.Get(); f != nil {
		if s, ok := f.Sources[site]; ok {
			return s
		}
	}
	return shared.WikiSource{Mapping: map[string]string{}, Pages: map[string]shared.WikiSourcePage{}}
}

// saveWikiSource records the mapping and page fingerprints for one wiki.
func (r *WorldRepo) saveWikiSource(site string, mapping map[string]string, pages map[string]shared.WikiSourcePage) error {
	cur := shared.WikiImportsFile{SchemaVersion: 1, Sources: map[string]shared.WikiSource{}}
	if f := r.wikiFile.Get(); f != nil {
		for k, v := range f.Sources {
			cur.Sources[k] = v
		}
	}
	s := r.wikiSource(site)
	merged := map[string]shared.WikiSourcePage{}
	for k, v := range s.Pages {
		merged[k] = v
	}
	for k, v := range pages {
		merged[k] = v
	}
	m := map[string]string{}
	for k, v := range s.Mapping {
		m[k] = v
	}
	for k, v := range mapping {
		if v != "" {
			m[k] = v
		}
	}
	cur.Sources[site] = shared.WikiSource{UpdatedAt: nowISO(), Mapping: m, Pages: merged}
	return r.wikiFile.Save(cur)
}

// recordWikiImport remembers the pages a normal (non-update) import just wrote, so the next export can update them.
func (r *WorldRepo) recordWikiImport(w *fandomWiki, items []ImportItem, mapping map[string]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pages := map[string]shared.WikiSourcePage{}
	for _, it := range items {
		if it.Action != "create" && it.Action != "overwrite" {
			continue
		}
		if p := r.clash(it.Type, it.Title); p != nil {
			pages[it.Source] = shared.WikiSourcePage{ID: p.ID, Hash: importHash(p)}
		}
	}
	_ = r.saveWikiSource(w.siteKey(), mapping, pages)
}

// updateEntry is one article's outcome in an update.
type updateEntry struct {
	item   ImportItem
	action string // create | update | unchanged | kept | skip
	page   *shared.Page
	fields map[string]any
	note   string
}

type updatePlan struct {
	entries []updateEntry
	missing []string // imported earlier, absent from this export
	gone    []string // imported earlier, deleted here since: not brought back
}

func (r *WorldRepo) planFandomUpdate(w *fandomWiki, items []ImportItem, takeWiki bool) updatePlan {
	src := r.wikiSource(w.siteKey())
	var up updatePlan
	seen := map[string]bool{}
	for _, it := range items {
		seen[it.Source] = true
		e := updateEntry{item: it}
		if it.Type == "" || r.typeBySlug(it.Type) == nil {
			e.action = "skip"
			up.entries = append(up.entries, e)
			continue
		}
		fields, err := r.coerce(it.Type, orEmpty(it.Fields))
		if err != nil {
			e.action, e.note = "skip", err.Error()
			up.entries = append(up.entries, e)
			continue
		}
		e.fields = fields
		newHash := contentHash(it.Type, fields, it.Body, nonNil(it.Categories))
		rec, tracked := src.Pages[it.Source]
		var page *shared.Page
		if tracked {
			page = r.pages[rec.ID]
			if page == nil {
				up.gone = append(up.gone, it.Title)
				e.action = "skip"
				up.entries = append(up.entries, e)
				continue
			}
		} else {
			page = r.clash(it.Type, it.Title) // an earlier import that was not remembered, or a page of the same name
		}
		if page == nil {
			e.action = "create"
			up.entries = append(up.entries, e)
			continue
		}
		e.page = page
		if page.Type != it.Type {
			e.action, e.note = "skip", "its type was changed here"
			up.entries = append(up.entries, e)
			continue
		}
		cur := importHash(page)
		switch {
		case cur == newHash:
			e.action = "unchanged"
		case tracked && cur == rec.Hash:
			e.action = "update" // you have not touched it; the wiki changed
		case tracked && newHash == rec.Hash:
			e.action = "unchanged" // you edited it; the wiki did not change
		case takeWiki:
			e.action = "update"
		default:
			e.action = "kept" // edited in both places
		}
		up.entries = append(up.entries, e)
	}
	for title := range src.Pages {
		if !seen[title] {
			if _, ok := r.pages[src.Pages[title].ID]; ok {
				up.missing = append(up.missing, title)
			}
		}
	}
	sort.Strings(up.missing)
	sort.Strings(up.gone)
	return up
}

func orEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func (up updatePlan) counts() map[string]int {
	c := map[string]int{"create": 0, "update": 0, "unchanged": 0, "kept": 0, "skip": 0}
	for _, e := range up.entries {
		c[e.action]++
	}
	return c
}

// commitFandomUpdate applies an update as one undoable transaction (a backup is taken first).
func (r *WorldRepo) commitFandomUpdate(w *fandomWiki, items []ImportItem, mapping map[string]string, takeWiki bool) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	up := r.planFandomUpdate(w, items, takeWiki)
	changes := 0
	for _, e := range up.entries {
		if e.action == "create" || e.action == "update" {
			changes++
		}
	}
	site := w.siteKey()
	records := map[string]shared.WikiSourcePage{}
	if changes == 0 {
		for _, e := range up.entries {
			if e.action == "unchanged" && e.page != nil {
				if _, ok := r.wikiSource(site).Pages[e.item.Source]; !ok {
					records[e.item.Source] = shared.WikiSourcePage{ID: e.page.ID, Hash: importHash(e.page)}
				}
			}
		}
		_ = r.saveWikiSource(site, mapping, records)
		return map[string]any{"created": 0, "updated": 0, "unchanged": up.counts()["unchanged"], "kept": up.counts()["kept"], "skipped": up.counts()["skip"], "errors": []string{}, "txId": ""}, nil
	}
	r.backup("pre-import")
	tx := r.beginTx(fmt.Sprintf("update %d wiki pages", changes))
	created, updated := 0, 0
	errs := []string{}
	for _, e := range up.entries {
		it := e.item
		switch e.action {
		case "unchanged":
			if e.page != nil {
				if rec, ok := r.wikiSource(site).Pages[it.Source]; !ok || importHash(e.page) == rec.Hash || importHash(e.page) == contentHash(it.Type, e.fields, it.Body, nonNil(it.Categories)) {
					records[it.Source] = shared.WikiSourcePage{ID: e.page.ID, Hash: importHash(e.page)}
				}
			}
		case "update":
			cur := *e.page
			cur.Fields, cur.Body, cur.UpdatedAt = e.fields, it.Body, nowISO()
			if it.Categories != nil {
				cur.Categories = it.Categories
			}
			cur.Aliases = unionStrings(cur.Aliases, it.Aliases)
			if err := validateMeta(&cur.PageMeta); err != nil {
				errs = append(errs, it.Title+": "+err.Error())
				continue
			}
			if err := r.persist(&cur, tx, true, "wiki update"); err != nil {
				errs = append(errs, it.Title+": "+err.Error())
				continue
			}
			records[it.Source] = shared.WikiSourcePage{ID: cur.ID, Hash: importHash(r.pages[cur.ID])}
			updated++
		case "create":
			now := nowISO()
			m := shared.PageMeta{ID: newID(), Type: it.Type, Title: it.Title, Slug: r.uniqueSlug(it.Type, shared.Slugify(it.Title), ""), Aliases: it.Aliases,
				Status: it.Status, Tags: it.Tags, Categories: nonNil(it.Categories), Folder: it.Folder, Fields: e.fields, AppliesTo: shared.AllContinuities(), CreatedAt: now, UpdatedAt: now}
			if err := validateMeta(&m); err != nil {
				errs = append(errs, it.Title+": "+err.Error())
				continue
			}
			if err := r.persist(&shared.Page{PageMeta: m, Body: it.Body}, tx, true, "imported"); err != nil {
				errs = append(errs, it.Title+": "+err.Error())
				continue
			}
			records[it.Source] = shared.WikiSourcePage{ID: m.ID, Hash: importHash(r.pages[m.ID])}
			created++
		}
	}
	txID, err := r.commitTx(tx)
	if err != nil {
		return nil, err
	}
	_ = r.saveWikiSource(site, mapping, records)
	c := up.counts()
	return map[string]any{"created": created, "updated": updated, "unchanged": c["unchanged"], "kept": c["kept"], "skipped": c["skip"], "errors": errs, "txId": txID}, nil
}

func unionStrings(a, b []string) []string {
	out := append([]string{}, a...)
	have := map[string]bool{}
	for _, s := range a {
		have[strings.ToLower(s)] = true
	}
	for _, s := range b {
		if !have[strings.ToLower(s)] {
			have[strings.ToLower(s)] = true
			out = append(out, s)
		}
	}
	return out
}
