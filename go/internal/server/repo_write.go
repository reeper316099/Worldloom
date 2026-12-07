package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
	"github.com/reeper316099/worldloom/internal/wikisyntax"
)

// jsonCompact is JSON.stringify: no HTML escaping, no trailing newline.
func jsonCompact(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}

func jsonIndent(v any, ind string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", ind)
	_ = enc.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}

func jsLen(s string) int { return len(utf16.Encode([]rune(s))) }

func jsSlice(s string, n int) string {
	u := utf16.Encode([]rune(s))
	if len(u) <= n {
		return s
	}
	return string(utf16.Decode(u[:n]))
}

// PageInput is the body of create/patch. Pointer fields distinguish "absent" from "empty".
type PageInput struct {
	Type        *string           `json:"type"`
	Title       *string           `json:"title"`
	Slug        *string           `json:"slug"`
	Icon        *string           `json:"icon"`
	Cover       *string           `json:"cover"`
	Folder      *string           `json:"folder"`
	Aliases     *[]string         `json:"aliases"`
	Status      *string           `json:"status"`
	Tags        *[]string         `json:"tags"`
	Categories  *[]string         `json:"categories"`
	Fields      map[string]any    `json:"fields"`
	AppliesTo   *shared.AppliesTo `json:"appliesTo"`
	Reveal      json.RawMessage   `json:"reveal"` // absent | null (clear) | object
	DmOnly      *bool             `json:"dmOnly"`
	RedirectsTo *string           `json:"redirectsTo"`
	Body        *string           `json:"body"`
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func validateMeta(m *shared.PageMeta) error {
	m.Normalize()
	return m.Validate()
}

// ImportItem is one page parsed from an import source.
type ImportItem struct {
	Type     string         `json:"type"`
	Title    string         `json:"title"`
	Aliases  []string       `json:"aliases"`
	Tags     []string       `json:"tags"`
	Status   string         `json:"status"`
	Fields   map[string]any `json:"fields"`
	Body     string         `json:"body"`
	Source   string         `json:"source"`
	Warnings []string       `json:"warnings"`
	Action   string         `json:"action,omitempty"`
	// set by the wiki importer
	Categories []string `json:"categories,omitempty"`
	Folder     string   `json:"folder,omitempty"`
}

// ---------------------------------------------------------------- helpers

func (r *WorldRepo) pageFile(typ, slug, id string) string {
	name := slug
	if r.opts.Codec != nil && id != "" {
		name = id // encrypted worlds use ids so file names don't reveal titles
	}
	return r.p("pages", typ, name+".md")
}

func (r *WorldRepo) uniqueSlug(typ, base, exceptID string) string {
	s := base
	for i := 2; ; i++ {
		taken := false
		for _, p := range r.pages {
			if p.Type == typ && p.Slug == s && p.ID != exceptID {
				taken = true
				break
			}
		}
		if !taken {
			return s
		}
		s = fmt.Sprintf("%s-%d", base, i)
	}
}

func (r *WorldRepo) titleTaken(typ, title, exceptID string) bool {
	k := shared.TitleKey(title)
	for _, p := range r.pages {
		if p.Type == typ && p.ID != exceptID && shared.TitleKey(p.Title) == k {
			return true
		}
	}
	return false
}

func (r *WorldRepo) assertTitleFree(typ, title, exceptID string) error {
	if r.titleTaken(typ, title, exceptID) {
		return conflict("a %s page titled %q already exists", typ, title)
	}
	return nil
}

func (r *WorldRepo) coerce(typ string, fields map[string]any) (map[string]any, error) {
	t := r.typeBySlug(typ)
	if t == nil {
		return nil, badRequest("unknown entity type %q", typ)
	}
	out, err := shared.CoerceFields(t.Fields, fields)
	if err != nil {
		var fe *shared.FieldError
		if errors.As(err, &fe) {
			return nil, badRequest("%s", fe.Msg)
		}
		return nil, err
	}
	return out, nil
}

func (r *WorldRepo) persist(page *shared.Page, tx *Tx, recordRevision bool, summary string) error {
	file := r.pageFile(page.Type, page.Slug, page.ID)
	prevFile, hadPrev := r.fileOf[page.ID]
	moved := hadPrev && prevFile != file
	err := jsonstore.Lock("world:"+r.Dir, func() error {
		if tx != nil {
			r.recordBefore(tx, file)
			if moved {
				r.recordBefore(tx, prevFile)
			}
		}
		text := SerializePage(*page)
		if err := r.wr(file, text); err != nil {
			return err
		}
		if moved {
			_ = os.Remove(prevFile)
			delete(r.hashOf, prevFile)
			delete(r.idOf, prevFile)
		}
		r.hashOf[file] = sha(text)
		r.idOf[file] = page.ID
		r.fileOf[page.ID] = file
		delete(r.fileErrors, file)
		r.putMemory(page)
		return nil
	})
	if err != nil {
		return err
	}
	if recordRevision {
		if err := r.writeRevision(page, summary, ""); err != nil {
			return err
		}
	}
	r.emit(map[string]any{"type": "page-changed", "id": page.ID})
	return nil
}

func (r *WorldRepo) recordBefore(tx *Tx, file string) {
	for _, f := range tx.Files {
		if f.File == file {
			return
		}
	}
	var before *string
	if text, err := r.rd(file); err == nil {
		before = &text
	}
	tx.Files = append(tx.Files, TxFile{File: file, Before: before})
}

func (r *WorldRepo) beginTx(label string) *Tx {
	return &Tx{ID: "tx_" + randHex(5), Label: label, Files: []TxFile{}}
}

func (r *WorldRepo) commitTx(tx *Tx) (string, error) {
	r.txs = append(r.txs, *tx)
	if len(r.txs) > 20 {
		r.txs = r.txs[1:]
	}
	if err := r.wr(r.p("history", "_tx", tx.ID+".json"), jsonCompact(tx)); err != nil {
		return "", err
	}
	return tx.ID, nil
}

var txIDRe = regexp.MustCompile(`^tx_[a-f0-9]+$`)

func (r *WorldRepo) UndoTx(id string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var tx *Tx
	for i := range r.txs {
		if r.txs[i].ID == id {
			t := r.txs[i]
			tx = &t
		}
	}
	if tx == nil {
		if !txIDRe.MatchString(id) {
			return 0, notFound("transaction")
		}
		text, err := r.rd(r.p("history", "_tx", id+".json"))
		if err != nil {
			return 0, notFound("transaction")
		}
		tx = &Tx{}
		if json.Unmarshal([]byte(text), tx) != nil {
			return 0, notFound("transaction")
		}
	}
	err := jsonstore.Lock("world:"+r.Dir, func() error {
		for i := len(tx.Files) - 1; i >= 0; i-- {
			f := tx.Files[i]
			if !strings.HasPrefix(filepath.Clean(f.File), filepath.Clean(r.Dir)+string(filepath.Separator)) {
				continue // never touch files outside the world
			}
			if f.Before == nil {
				_ = os.Remove(f.File)
			} else if err := r.wr(f.File, *f.Before); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, f := range tx.Files {
		r.ingestFile(f.File, false)
	}
	_ = os.Remove(r.p("history", "_tx", id+".json"))
	kept := r.txs[:0]
	for _, t := range r.txs {
		if t.ID != id {
			kept = append(kept, t)
		}
	}
	r.txs = kept
	return len(tx.Files), nil
}

// ---------------------------------------------------------------- create / patch / delete

func (r *WorldRepo) Create(in PageInput, template bool) (*shared.Page, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	typ, title := str(in.Type), str(in.Title)
	if typ == "" || title == "" {
		return nil, badRequest("type and title are required")
	}
	t := r.typeBySlug(typ)
	if t == nil {
		return nil, badRequest("unknown entity type %q", typ)
	}
	if err := r.assertTitleFree(typ, title, ""); err != nil {
		return nil, err
	}
	fields := in.Fields
	if fields == nil {
		fields = map[string]any{}
	}
	coerced, err := r.coerce(typ, fields)
	if err != nil {
		return nil, err
	}
	now := nowISO()
	slug := shared.Slugify(title)
	if in.Slug != nil {
		slug = *in.Slug
	}
	m := shared.PageMeta{ID: newID(), Type: typ, Title: strings.TrimSpace(title), Slug: r.uniqueSlug(typ, slug, ""),
		Status: "stub", Fields: coerced, AppliesTo: shared.AllContinuities(), CreatedAt: now, UpdatedAt: now}
	if in.Aliases != nil {
		m.Aliases = *in.Aliases
	}
	if in.Status != nil {
		m.Status = *in.Status
	}
	if in.Tags != nil {
		m.Tags = *in.Tags
	}
	if in.Categories != nil {
		m.Categories = *in.Categories
	}
	if in.AppliesTo != nil {
		m.AppliesTo = *in.AppliesTo
	}
	if len(in.Reveal) > 0 && string(in.Reveal) != "null" {
		var rv shared.Reveal
		if err := json.Unmarshal(in.Reveal, &rv); err != nil {
			return nil, &shared.ValidationError{Path: "reveal", Message: err.Error()}
		}
		m.Reveal = &rv
	}
	if in.DmOnly != nil {
		m.DmOnly = *in.DmOnly
	}
	m.RedirectsTo = str(in.RedirectsTo)
	m.Icon, m.Cover = strings.TrimSpace(str(in.Icon)), str(in.Cover)
	m.Folder = shared.CleanFolder(str(in.Folder))
	if err := validateMeta(&m); err != nil {
		return nil, err
	}
	page := &shared.Page{PageMeta: m}
	page.Body = str(in.Body)
	if page.Body == "" && template {
		page.Body = t.BodyTemplate
	}
	if err := r.persist(page, nil, true, "created"); err != nil {
		return nil, err
	}
	return page, nil
}

func (r *WorldRepo) Patch(id string, in PageInput, summary string) (*shared.Page, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur := r.pages[id]
	if cur == nil {
		return nil, notFound("page")
	}
	if in.Type != nil && *in.Type != "" && *in.Type != cur.Type {
		return nil, badRequest("use move to change type")
	}
	if in.Title != nil && *in.Title != "" && *in.Title != cur.Title {
		return nil, badRequest("use rename to change title")
	}
	if summary == "" {
		summary = "edited"
	}
	next := *cur
	m := &next.PageMeta
	if in.Icon != nil {
		m.Icon = strings.TrimSpace(*in.Icon)
	}
	if in.Folder != nil {
		m.Folder = shared.CleanFolder(*in.Folder)
	}
	if in.Cover != nil {
		m.Cover = *in.Cover
	}
	if in.Aliases != nil {
		m.Aliases = *in.Aliases
	}
	if in.Status != nil {
		m.Status = *in.Status
	}
	if in.Tags != nil {
		m.Tags = *in.Tags
	}
	if in.Categories != nil {
		m.Categories = *in.Categories
	}
	if in.AppliesTo != nil {
		m.AppliesTo = *in.AppliesTo
	}
	if in.DmOnly != nil {
		m.DmOnly = *in.DmOnly
	}
	if in.RedirectsTo != nil {
		m.RedirectsTo = *in.RedirectsTo
	}
	switch {
	case len(in.Reveal) == 0:
	case string(in.Reveal) == "null":
		m.Reveal = nil
	default:
		var rv shared.Reveal
		if err := json.Unmarshal(in.Reveal, &rv); err != nil {
			return nil, &shared.ValidationError{Path: "reveal", Message: err.Error()}
		}
		m.Reveal = &rv
	}
	if in.Fields != nil {
		f, err := r.coerce(cur.Type, in.Fields)
		if err != nil {
			return nil, err
		}
		m.Fields = f
	}
	m.UpdatedAt = nowISO()
	if err := validateMeta(m); err != nil {
		return nil, err
	}
	if in.Body != nil {
		next.Body = *in.Body
	}
	if err := r.persist(&next, nil, true, summary); err != nil {
		return nil, err
	}
	return &next, nil
}

func (r *WorldRepo) remove(id string, tx *Tx) error {
	if r.pages[id] == nil {
		return notFound("page")
	}
	file := r.fileOf[id]
	if err := jsonstore.Lock("world:"+r.Dir, func() error {
		if tx != nil {
			r.recordBefore(tx, file)
		}
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	r.removeFile(file)
	return nil
}

func (r *WorldRepo) Remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.remove(id, nil)
}

func (r *WorldRepo) BulkDelete(ids []string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(ids) >= 2 {
		r.backup("pre-bulk-delete")
	}
	tx := r.beginTx(fmt.Sprintf("delete %d pages", len(ids)))
	for _, id := range ids {
		if err := r.remove(id, tx); err != nil {
			return "", err
		}
	}
	return r.commitTx(tx)
}

func (r *WorldRepo) backup(reason string) string {
	out, _ := jsonstore.ZipBackup(r.Dir, r.p("..", "..", "backups", r.world.Slug), jsonstore.ZipOptions{Reason: reason, Exclude: []string{"history"}})
	return out
}

// Backup takes a zip backup of the world folder (history excluded).
func (r *WorldRepo) Backup(reason string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.backup(reason)
}

// ---------------------------------------------------------------- rename

func (r *WorldRepo) Rename(id, newTitle, links string) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	page := r.pages[id]
	if page == nil {
		return nil, notFound("page")
	}
	title := strings.TrimSpace(newTitle)
	if title == "" {
		return nil, badRequest("title required")
	}
	if shared.TitleKey(title) == shared.TitleKey(page.Title) && title == page.Title {
		return map[string]any{"changed": []string{}}, nil
	}
	if err := r.assertTitleFree(page.Type, title, id); err != nil {
		return nil, err
	}
	if links == "" {
		links = "rewrite"
	}
	oldKey := shared.TitleKey(page.Title)
	tx := r.beginTx("rename " + page.Title + " → " + title)
	changed := []string{}
	selfBody, selfFields := page.Body, page.Fields
	if links == "rewrite" {
		for _, other := range r.sortedPages() {
			body, fields, touched := other.Body, other.Fields, false
			src, n := wikisyntax.RewriteLinks(body, func(l wikisyntax.WikiLink) *wikisyntax.LinkChange {
				if shared.TitleKey(l.Name) == oldKey {
					if t := r.resolve(l.Name, l.Type); t != nil && t.ID == id {
						return &wikisyntax.LinkChange{Name: &title}
					}
				}
				return nil
			})
			if n > 0 {
				body, touched = src, true
			}
			if ot := r.typeOf(other); ot != nil {
				for _, d := range ot.Fields {
					if d.Type != "relation" {
						continue
					}
					raw := fields[d.Key]
					swap := func(x any) any {
						if s, ok := x.(string); ok && shared.TitleKey(s) == oldKey {
							if t := r.resolve(s, d.RelationTo); t != nil && t.ID == id {
								return title
							}
						}
						return x
					}
					var nv any = raw
					switch x := raw.(type) {
					case []any:
						arr := make([]any, len(x))
						for i, e := range x {
							arr[i] = swap(e)
						}
						nv = arr
					case string:
						nv = swap(x)
					}
					if jsonCompact(nv) != jsonCompact(raw) {
						nf := map[string]any{}
						for k, v := range fields {
							nf[k] = v
						}
						nf[d.Key] = nv
						fields, touched = nf, true
					}
				}
			}
			if touched && other.ID != id {
				cp := *other
				cp.Body, cp.Fields, cp.UpdatedAt = body, fields, nowISO()
				if err := r.persist(&cp, tx, true, "link update: "+page.Title+" → "+title); err != nil {
					return nil, err
				}
				changed = append(changed, other.ID)
			} else if touched {
				selfBody, selfFields = body, fields
			}
		}
	}
	cur := r.pages[id]
	aliases := cur.Aliases
	if links == "redirect" {
		has := false
		for _, a := range cur.Aliases {
			has = has || shared.TitleKey(a) == oldKey
		}
		if !has {
			aliases = append(append([]string{}, cur.Aliases...), cur.Title)
		}
	}
	renamed := *cur
	renamed.Body, renamed.Fields, renamed.Title, renamed.Aliases = selfBody, selfFields, title, aliases
	renamed.Slug = r.uniqueSlug(cur.Type, shared.Slugify(title), id)
	renamed.UpdatedAt = nowISO()
	if err := r.persist(&renamed, tx, true, "renamed from "+cur.Title); err != nil {
		return nil, err
	}
	changed = append(changed, id)
	txID, err := r.commitTx(tx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"txId": txID, "changed": changed}, nil
}

// ---------------------------------------------------------------- world config

func (r *WorldRepo) updateWorld(fn func(*shared.World) error) (shared.World, error) {
	w, err := r.worldFile.Update(fn)
	if err != nil {
		return r.world, err
	}
	r.world = w
	r.progressVer++
	r.emit(map[string]any{"type": "world-changed"})
	return w, nil
}

func (r *WorldRepo) UpdateWorld(fn func(*shared.World) error) (shared.World, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.updateWorld(fn)
}

// references lists page titles still referencing a continuity, source or arc id.
func (r *WorldRepo) references(kind, id string) []string {
	esc := regexp.QuoteMeta(id)
	var bodyRe *regexp.Regexp
	switch kind {
	case "continuity":
		bodyRe = regexp.MustCompile(`ids="(?:[^"]*,)?\s*` + esc + `\s*(?:,[^"]*)?"`)
	case "source":
		bodyRe = regexp.MustCompile(`src="` + esc + `"`)
	default:
		bodyRe = regexp.MustCompile(`arc="` + esc + `"`)
	}
	keyRe := `"` + id + `":`
	if kind == "source" {
		keyRe = `"sourceId":"` + id + `"`
	} else if kind == "arc" {
		keyRe = `"arcId":"` + id + `"`
	}
	out := []string{}
	for _, p := range r.sortedPages() {
		hit := kind == "continuity" && !p.AppliesTo.All && shared.Contains(p.AppliesTo.IDs, id) || bodyRe.MatchString(p.Body)
		if !hit && kind != "continuity" {
			hit = strings.Contains(jsonCompact([]any{p.Reveal, p.Fields}), keyRe)
		}
		if !hit && kind == "continuity" {
			f := jsonCompact(p.Fields)
			hit = strings.Contains(f, `"byContinuity":{`) && strings.Contains(f, keyRe)
		}
		if hit {
			out = append(out, p.Title)
		}
	}
	return out
}

// SetCanon replaces continuities, sources or arcs with integrity checks (no dangling references).
func (r *WorldRepo) SetCanon(key string, raw json.RawMessage) (shared.World, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := r.world
	// copies: unmarshalling into a slice that shares the live world's backing array would overwrite it
	conts := append([]shared.Continuity(nil), w.Continuities...)
	sources := append([]shared.Source(nil), w.Sources...)
	arcs := append([]shared.Arc(nil), w.Arcs...)
	var oldIDs, newIDs []string
	switch key {
	case "continuities":
		conts = nil
		if err := json.Unmarshal(raw, &conts); err != nil {
			return w, &shared.ValidationError{Path: key, Message: err.Error()}
		}
		for _, c := range w.Continuities {
			oldIDs = append(oldIDs, c.ID)
		}
		for i := range conts {
			conts[i].Normalize()
			if err := conts[i].Validate(); err != nil {
				return w, err
			}
			newIDs = append(newIDs, conts[i].ID)
		}
	case "sources":
		sources = nil
		if err := json.Unmarshal(raw, &sources); err != nil {
			return w, &shared.ValidationError{Path: key, Message: err.Error()}
		}
		for _, s := range w.Sources {
			oldIDs = append(oldIDs, s.ID)
		}
		for i := range sources {
			sources[i].Normalize()
			if err := sources[i].Validate(); err != nil {
				return w, err
			}
			newIDs = append(newIDs, sources[i].ID)
		}
	case "arcs":
		arcs = nil
		if err := json.Unmarshal(raw, &arcs); err != nil {
			return w, &shared.ValidationError{Path: key, Message: err.Error()}
		}
		for _, a := range w.Arcs {
			oldIDs = append(oldIDs, a.ID)
		}
		for i := range arcs {
			arcs[i].Normalize()
			if err := arcs[i].Validate(); err != nil {
				return w, err
			}
			newIDs = append(newIDs, arcs[i].ID)
		}
	default:
		return w, notFound("route")
	}
	if len(conts) == 0 {
		return w, badRequest("at least one continuity is required")
	}
	primaries := 0
	for _, c := range conts {
		if c.IsPrimary {
			primaries++
		}
	}
	if primaries > 1 {
		return w, badRequest("only one continuity can be primary")
	}
	if primaries == 0 {
		conts = append([]shared.Continuity{}, conts...)
		for i := range conts {
			conts[i].IsPrimary = i == 0
		}
	}
	cIDs := map[string]bool{}
	for _, c := range conts {
		cIDs[c.ID] = true
	}
	for _, s := range sources {
		if !cIDs[s.ContinuityID] {
			if key == "continuities" {
				return w, conflict("continuity %q still has sources (e.g. %q)", s.ContinuityID, s.Name)
			}
			return w, badRequest("source %q uses unknown continuity %q", s.Name, s.ContinuityID)
		}
	}
	sIDs := map[string]bool{}
	for _, s := range sources {
		sIDs[s.ID] = true
	}
	arcs = append([]shared.Arc{}, arcs...)
	for ai := range arcs {
		a := &arcs[ai]
		nr := map[string]shared.Range{}
		for sid, rg := range a.Ranges {
			if !sIDs[sid] {
				if key == "sources" {
					continue // cascade: a removed source drops its arc ranges
				}
				return w, badRequest("arc %q has a range for unknown source %q", a.Name, sid)
			} else if rg.From > rg.To {
				return w, badRequest("arc %q: range start is after its end", a.Name)
			}
			nr[sid] = rg
		}
		a.Ranges = nr
	}
	var removed []string
	for _, id := range oldIDs {
		if !shared.Contains(newIDs, id) {
			removed = append(removed, id)
		}
	}
	kind := map[string]string{"continuities": "continuity", "sources": "source", "arcs": "arc"}[key]
	for _, id := range removed {
		refs := r.references(kind, id)
		if key == "continuities" {
			for _, s := range w.Sources {
				if s.ContinuityID == id {
					return w, conflict("continuity %q still has sources", id)
				}
			}
		}
		if key == "arcs" {
			for _, t := range w.TierSystems {
				if t.Reveal != nil && strings.Contains(jsonCompact(t.Reveal), `"`+id+`"`) {
					return w, conflict("arc %q gates a tier system", id)
				}
			}
		}
		if len(refs) > 0 {
			shown := refs
			more := ""
			if len(shown) > 5 {
				shown, more = shown[:5], "…"
			}
			return w, conflict("%q is still referenced by %d page(s): %s%s", id, len(refs), strings.Join(shown, ", "), more)
		}
	}
	return r.updateWorld(func(x *shared.World) error {
		x.Continuities, x.Sources, x.Arcs = conts, sources, arcs
		for _, id := range removed {
			if key == "sources" {
				delete(x.Progress.Sources, id)
			}
			if key == "arcs" && x.Progress.ArcCheckpoint == id {
				x.Progress.ArcCheckpoint = ""
			}
		}
		return nil
	})
}

// Compare shows one page in two continuities with an infobox diff.
func (r *WorldRepo) Compare(ref string, v Viewer, a, b string) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	va, err := r.view(ref, v, a, true)
	if err != nil {
		return nil, err
	}
	vb, _ := r.view(ref, v, b, true)
	rows := []map[string]any{}
	if va["hidden"] == true || vb["hidden"] == true {
		return map[string]any{"a": va, "b": vb, "infobox": rows}, nil
	}
	ba, bb := va["infobox"].(Infobox), vb["infobox"].(Infobox)
	var keys []string
	for _, rw := range append(append([]InfoboxRow{}, ba.Rows...), bb.Rows...) {
		if !shared.Contains(keys, rw.Key) {
			keys = append(keys, rw.Key)
		}
	}
	find := func(box Infobox, k string) *InfoboxRow {
		for i := range box.Rows {
			if box.Rows[i].Key == k {
				return &box.Rows[i]
			}
		}
		return nil
	}
	for _, k := range keys {
		ra, rb := find(ba, k), find(bb, k)
		label := ""
		row := map[string]any{"key": k}
		if ra != nil {
			label = ra.Label
			row["a"] = ra.Value
		} else {
			label = rb.Label
		}
		if rb != nil {
			row["b"] = rb.Value
		}
		var av, bv any
		if ra != nil {
			av = ra.Value
		}
		if rb != nil {
			bv = rb.Value
		}
		row["label"] = label
		row["differs"] = (ra == nil) != (rb == nil) || jsonCompact(av) != jsonCompact(bv)
		rows = append(rows, row)
	}
	return map[string]any{"a": va, "b": vb, "infobox": rows}, nil
}

func (r *WorldRepo) SetTypes(types []shared.EntityType) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := shared.EntityTypesFile{SchemaVersion: 1, Types: types}
	f.Normalize()
	if err := f.Validate(); err != nil {
		return err
	}
	if err := r.typesFile.Save(f); err != nil {
		return err
	}
	r.types = f.Types
	r.namesDirty = true // type names take part in [[type:Name]] resolution
	r.emit(map[string]any{"type": "types-changed"})
	return nil
}

// ---------------------------------------------------------------- revisions

func (r *WorldRepo) revDir(id string) string { return r.p("history", id) }

func listJSON(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".json") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

func (r *WorldRepo) readRevision(file string) (shared.Revision, error) {
	text, err := r.rd(file)
	if err != nil {
		return shared.Revision{}, err
	}
	return shared.Decode[shared.Revision]([]byte(text))
}

func (r *WorldRepo) writeRevision(page *shared.Page, summary, name string) error {
	dir := r.revDir(page.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	existing, _ := listJSON(dir)
	debounce := r.opts.RevisionDebounce
	if debounce == 0 && !r.opts.NoDebounce {
		debounce = 60 * time.Second
	}
	if r.opts.NoDebounce {
		debounce = 0
	}
	if len(existing) > 0 && name == "" && debounce > 0 {
		last := filepath.Join(dir, existing[len(existing)-1])
		if prev, err := r.readRevision(last); err == nil && prev.Name == "" {
			if ts, err := time.Parse(time.RFC3339Nano, prev.TS); err == nil && time.Since(ts) < debounce {
				_ = os.Remove(last)
			}
		}
	}
	ts := nowISO()
	rev := shared.Revision{PageID: page.ID, TS: ts, Summary: summary, Name: name, Snapshot: *page}
	if err := r.wr(filepath.Join(dir, tsName(ts)+".json"), jsonCompact(rev)); err != nil {
		return err
	}
	return r.compactRevisions(dir)
}

// compactRevisions keeps the newest 30, then one per day up to 100; named snapshots are never dropped.
func (r *WorldRepo) compactRevisions(dir string) error {
	files, _ := listJSON(dir)
	if len(files) <= 30 {
		return nil
	}
	days := map[string]bool{}
	kept := 0
	for i := len(files) - 1; i >= 0; i-- {
		idx := len(files) - 1 - i
		if idx < 30 {
			kept++
			continue
		}
		f := filepath.Join(dir, files[i])
		rev, err := r.readRevision(f)
		if err != nil {
			continue
		}
		day := rev.TS
		if len(day) > 10 {
			day = day[:10]
		}
		if rev.Name != "" || !days[day] && kept < 100 {
			days[day] = true
			kept++
		} else {
			_ = os.Remove(f)
		}
	}
	return nil
}

type historyEntry struct {
	TS      string `json:"ts"`
	Summary string `json:"summary"`
	Name    string `json:"name,omitempty"`
	Title   string `json:"title"`
	Size    int    `json:"size"`
}

func (r *WorldRepo) History(id string) ([]historyEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []historyEntry{}
	files, err := listJSON(r.revDir(id))
	if err != nil {
		return out, nil
	}
	for i := len(files) - 1; i >= 0; i-- {
		rev, err := r.readRevision(filepath.Join(r.revDir(id), files[i]))
		if err != nil {
			return nil, err
		}
		out = append(out, historyEntry{rev.TS, rev.Summary, rev.Name, rev.Snapshot.Title, jsLen(rev.Snapshot.Body)})
	}
	return out, nil
}

func (r *WorldRepo) revision(id, ts string) (shared.Revision, error) {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil || !shared.IsSlug(strings.ToLower(strings.ReplaceAll(id, "_", "-"))) && !strings.HasPrefix(id, "p_") {
		return shared.Revision{}, notFound("revision")
	}
	name := tsName(t.UTC().Format("2006-01-02T15:04:05.000Z"))
	rev, err := r.readRevision(filepath.Join(r.revDir(filepath.Base(id)), name+".json"))
	if err != nil {
		return shared.Revision{}, notFound("revision")
	}
	return rev, nil
}

func (r *WorldRepo) Revision(id, ts string) (shared.Revision, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.revision(id, ts)
}

func (r *WorldRepo) Snapshot(id, name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.pages[id]
	if p == nil {
		return notFound("page")
	}
	return r.writeRevision(p, "named snapshot", name)
}

func (r *WorldRepo) Restore(id, ts string) (*shared.Page, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rev, err := r.revision(id, ts)
	if err != nil {
		return nil, err
	}
	cur := r.pages[id]
	if cur == nil {
		return nil, notFound("page")
	}
	restored := rev.Snapshot
	restored.ID, restored.Slug, restored.Title, restored.UpdatedAt = id, cur.Slug, cur.Title, nowISO()
	if err := r.persist(&restored, nil, true, "restored "+rev.TS); err != nil {
		return nil, err
	}
	return &restored, nil
}

func (r *WorldRepo) Diff(id, from, to string) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, err := r.revision(id, from)
	if err != nil {
		return nil, err
	}
	var b shared.Page
	if to == "current" {
		p := r.pages[id]
		if p == nil {
			return nil, notFound("page")
		}
		b = *p
	} else {
		rb, err := r.revision(id, to)
		if err != nil {
			return nil, err
		}
		b = rb.Snapshot
	}
	meta := []DiffPart{}
	for _, d := range diffLines(jsonIndent(a.Snapshot.PageMeta, " "), jsonIndent(b.PageMeta, " ")) {
		if d.Op != "eq" {
			meta = append(meta, d)
		}
	}
	return map[string]any{"body": diffLines(a.Snapshot.Body, b.Body), "meta": meta}, nil
}

// ---------------------------------------------------------------- boards

var boardIDRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func (r *WorldRepo) boardFile(id string) (string, error) {
	if !boardIDRe.MatchString(id) {
		return "", notFound("board")
	}
	return r.p("boards", id+".json"), nil
}

func (r *WorldRepo) readBoard(id string) (shared.Board, error) {
	f, err := r.boardFile(id)
	if err != nil {
		return shared.Board{}, err
	}
	text, err := r.rd(f)
	if err != nil {
		return shared.Board{}, notFound("board")
	}
	b, err := shared.Decode[shared.Board]([]byte(text))
	if err != nil {
		return shared.Board{}, notFound("board")
	}
	return b, nil
}

func (r *WorldRepo) ReadBoard(id string) (shared.Board, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.readBoard(id)
}

// BoardView filters placements of pages the viewer cannot see; items carries display data.
func (r *WorldRepo) boardView(b shared.Board, v Viewer) map[string]any {
	vis := func(id string) *shared.Page {
		if p := r.pages[id]; p != nil && pageVisible(v, p) {
			return p
		}
		return nil
	}
	placements := map[string][]string{}
	items := map[string]any{}
	add := func(id string) {
		p := vis(id)
		items[id] = map[string]any{"title": p.Title, "slug": p.Slug, "type": p.Type}
	}
	for t, ids := range b.Placements {
		keep := []string{}
		for _, id := range ids {
			if vis(id) != nil {
				keep = append(keep, id)
				add(id)
			}
		}
		placements[t] = keep
	}
	pool := []string{}
	for _, id := range b.Pool {
		if vis(id) != nil {
			pool = append(pool, id)
			add(id)
		}
	}
	return map[string]any{"id": b.ID, "name": b.Name, "tiers": b.Tiers, "placements": placements, "pool": pool, "context": b.Context,
		"createdAt": b.CreatedAt, "updatedAt": b.UpdatedAt, "items": items}
}

func (r *WorldRepo) BoardView(b shared.Board, v Viewer) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.boardView(b, v)
}

func (r *WorldRepo) ListBoards(v Viewer) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []map[string]any{}
	files, err := listJSON(r.p("boards"))
	if err != nil {
		return out
	}
	for _, f := range files {
		text, err := r.rd(r.p("boards", f))
		if err != nil {
			continue
		}
		b, err := shared.Decode[shared.Board]([]byte(text))
		if err != nil {
			continue
		}
		vis := r.boardView(b, v)
		n := len(vis["pool"].([]string))
		for _, ids := range vis["placements"].(map[string][]string) {
			n += len(ids)
		}
		out = append(out, map[string]any{"id": b.ID, "name": b.Name, "items": n, "updatedAt": b.UpdatedAt, "context": b.Context})
	}
	sort.SliceStable(out, func(i, j int) bool { return localeLess(out[j]["updatedAt"].(string), out[i]["updatedAt"].(string)) })
	return out
}

func (r *WorldRepo) SaveBoard(in shared.Board, v Viewer) (shared.Board, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	prev, perr := r.readBoard(in.ID)
	now := nowISO()
	board := in
	board.CreatedAt, board.UpdatedAt = now, now
	if perr == nil {
		board.CreatedAt = prev.CreatedAt
	}
	board.Normalize()
	if err := board.Validate(); err != nil {
		return board, err
	}
	check := func(id string) error {
		if p := r.pages[id]; p == nil || !pageVisible(v, p) {
			return badRequest("board references an unknown or unavailable page")
		}
		return nil
	}
	for _, ids := range board.Placements {
		for _, id := range ids {
			if err := check(id); err != nil {
				return board, err
			}
		}
	}
	for _, id := range board.Pool {
		if err := check(id); err != nil {
			return board, err
		}
	}
	if perr == nil { // keep placements the viewer cannot see (they were filtered out of what the client received)
		hidden := func(id string) bool { p := r.pages[id]; return p != nil && !pageVisible(v, p) }
		for t, ids := range prev.Placements {
			var keep []string
			for _, id := range ids {
				if hidden(id) {
					keep = append(keep, id)
				}
			}
			has := false
			for _, x := range board.Tiers {
				has = has || x.ID == t
			}
			if len(keep) > 0 && has {
				board.Placements[t] = append(board.Placements[t], keep...)
			}
		}
		for _, id := range prev.Pool {
			if hidden(id) {
				board.Pool = append(board.Pool, id)
			}
		}
	}
	f, err := r.boardFile(board.ID)
	if err != nil {
		return board, err
	}
	return board, r.wr(f, jsonIndent(board, "  ")+"\n")
}

func (r *WorldRepo) DeleteBoard(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.readBoard(id); err != nil {
		return err
	}
	f, _ := r.boardFile(id)
	return os.Remove(f)
}

// ---------------------------------------------------------------- sync / import / restore

// SyncWrite writes a page received through sync (id preserved, slug made unique locally).
func (r *WorldRepo) SyncWrite(p shared.Page, tx *Tx, isCopy bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.syncWrite(p, tx, isCopy)
}

func (r *WorldRepo) syncWrite(p shared.Page, tx *Tx, isCopy bool) error {
	if err := validateMeta(&p.PageMeta); err != nil {
		return err
	}
	if ex := r.pages[p.ID]; ex != nil {
		p.Slug = ex.Slug
	} else {
		base := p.Slug
		if base == "" {
			base = shared.Slugify(p.Title)
		}
		p.Slug = r.uniqueSlug(p.Type, base, p.ID)
	}
	summary := "synced"
	if isCopy {
		summary = "sync conflict copy"
	}
	return r.persist(&p, tx, true, summary)
}

// BeginTx / CommitTx expose transactions to sync.
func (r *WorldRepo) BeginTx(label string) *Tx { return r.beginTx(label) }
func (r *WorldRepo) CommitTx(tx *Tx) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.commitTx(tx)
}

func (r *WorldRepo) clash(typ, title string) *shared.Page {
	k := shared.TitleKey(title)
	for _, p := range r.sortedPages() {
		if p.Type == typ && shared.TitleKey(p.Title) == k {
			return p
		}
	}
	return nil
}

func (r *WorldRepo) planImport(items []ImportItem, mode string) []ImportItem {
	out := make([]ImportItem, len(items))
	for i, it := range items {
		out[i] = it
		if it.Action == "skip" || it.Type == "" || r.typeBySlug(it.Type) == nil {
			out[i].Action = "skip"
		} else if r.clash(it.Type, it.Title) != nil {
			out[i].Action = mode
		} else {
			out[i].Action = "create"
		}
	}
	return out
}

func (r *WorldRepo) PlanImport(items []ImportItem, mode string) []ImportItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.planImport(items, mode)
}

// CommitImport applies an import as one undoable transaction (a zip backup is taken first).
func (r *WorldRepo) CommitImport(items []ImportItem, mode string) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	plan := r.planImport(items, mode)
	for _, it := range plan {
		if it.Action != "skip" {
			r.backup("pre-import")
			break
		}
	}
	tx := r.beginTx(fmt.Sprintf("import %d pages", len(plan)))
	created, updated, skipped := 0, 0, 0
	errs := []string{}
	for _, it := range plan {
		if it.Action == "skip" {
			skipped++
			continue
		}
		err := func() error {
			f := it.Fields
			if f == nil {
				f = map[string]any{}
			}
			fields, err := r.coerce(it.Type, f)
			if err != nil {
				return err
			}
			now := nowISO()
			if it.Action == "overwrite" {
				cur := *r.clash(it.Type, it.Title)
				cur.Aliases, cur.Tags, cur.Status, cur.Fields, cur.Body, cur.UpdatedAt = it.Aliases, it.Tags, it.Status, fields, it.Body, now
				if it.Categories != nil {
					cur.Categories = it.Categories
				}
				if it.Folder != "" {
					cur.Folder = it.Folder
				}
				if err := validateMeta(&cur.PageMeta); err != nil {
					return err
				}
				if err := r.persist(&cur, tx, true, "import (overwrite)"); err != nil {
					return err
				}
				updated++
				return nil
			}
			title := it.Title
			if it.Action == "rename" {
				for n := 2; r.titleTaken(it.Type, title, ""); n++ {
					title = fmt.Sprintf("%s (%d)", it.Title, n)
				}
			}
			m := shared.PageMeta{ID: newID(), Type: it.Type, Title: title, Slug: r.uniqueSlug(it.Type, shared.Slugify(title), ""), Aliases: it.Aliases,
				Status: it.Status, Tags: it.Tags, Categories: nonNil(it.Categories), Folder: it.Folder, Fields: fields, AppliesTo: shared.AllContinuities(), CreatedAt: now, UpdatedAt: now}
			if err := validateMeta(&m); err != nil {
				return err
			}
			if err := r.persist(&shared.Page{PageMeta: m, Body: it.Body}, tx, true, "imported"); err != nil {
				return err
			}
			created++
			return nil
		}()
		if err != nil {
			errs = append(errs, it.Title+": "+err.Error())
		}
	}
	txID, err := r.commitTx(tx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"created": created, "updated": updated, "skipped": skipped, "errors": errs, "txId": txID}, nil
}

// RestorePages restores pages from a JSON backup verbatim (ids preserved).
func (r *WorldRepo) RestorePages(pages []shared.Page) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range pages {
		if err := validateMeta(&p.PageMeta); err != nil {
			return err
		}
		p.Slug = r.uniqueSlug(p.Type, p.Slug, p.ID)
		if err := r.persist(&p, nil, false, ""); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- health

type redLink struct {
	Name  string   `json:"name"`
	Count int      `json:"count"`
	From  []string `json:"from"`
}

func (r *WorldRepo) Health() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	pages := r.sortedPages()
	inbound := r.inbound()
	red := map[string]*redLink{}
	var redOrder []string
	out := map[string]int{}
	for _, from := range pages {
		for _, l := range r.linkNames[from.ID] {
			if r.resolve(l.name, l.typ) != nil {
				out[from.ID]++
				continue
			}
			k := shared.TitleKey(l.name)
			e := red[k]
			if e == nil {
				e = &redLink{Name: l.name, From: []string{}}
				red[k] = e
				redOrder = append(redOrder, k)
			}
			e.Count++
			if !shared.Contains(e.From, from.ID) {
				e.From = append(e.From, from.ID)
			}
		}
	}
	unsourced := []map[string]any{}
	for _, p := range pages {
		stamp := sha(p.Body)
		c, ok := r.claimCache[p.ID]
		if !ok || c.stamp != stamp {
			c = claimEntry{stamp: stamp, claims: wikisyntax.ExtractClaims(p.Body)}
			r.claimCache[p.ID] = c
		}
		for _, cl := range c.claims {
			if !cl.Cited || cl.Kind == "theory" {
				unsourced = append(unsourced, map[string]any{"id": p.ID, "title": p.Title, "slug": p.Slug, "kind": cl.Kind, "text": jsSlice(cl.Text, 120)})
			}
		}
	}
	var real []*shared.Page
	for _, p := range pages {
		if p.RedirectsTo == "" {
			real = append(real, p)
		}
	}
	pick := func(keep func(*shared.Page) bool) []crumb {
		o := []crumb{}
		for _, p := range real {
			if keep(p) {
				o = append(o, brief(p))
			}
		}
		return o
	}
	complete := 0
	for _, p := range real {
		if p.Status == "complete" {
			complete++
		}
	}
	completeness := 0
	if len(real) > 0 {
		completeness = int(float64(complete)/float64(len(real))*100 + 0.5)
	}
	reds := []redLink{}
	for _, k := range redOrder {
		reds = append(reds, *red[k])
	}
	sort.SliceStable(reds, func(i, j int) bool { return reds[i].Count > reds[j].Count })
	fileErrs := []map[string]any{}
	var errFiles []string
	for f := range r.fileErrors {
		errFiles = append(errFiles, f)
	}
	sort.Strings(errFiles)
	for _, f := range errFiles {
		e := r.fileErrors[f]
		m := map[string]any{"file": r.relPath(f), "message": e.Message}
		if e.Line > 0 {
			m["line"] = e.Line
		}
		fileErrs = append(fileErrs, m)
	}
	return map[string]any{
		"total": len(real), "completeness": completeness,
		"orphans":         pick(func(p *shared.Page) bool { return len(inbound[p.ID]) == 0 }),
		"deadEnds":        pick(func(p *shared.Page) bool { return out[p.ID] == 0 }),
		"stubs":           pick(func(p *shared.Page) bool { return p.Status == "stub" }),
		"needsReview":     pick(func(p *shared.Page) bool { return p.Status == "draft" }),
		"redLinks":        reds,
		"unsourcedClaims": unsourced,
		"fileErrors":      fileErrs,
	}
}

// DeleteWithTx removes one page as an undoable transaction.
func (r *WorldRepo) DeleteWithTx(id string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tx := r.beginTx("delete page")
	if err := r.remove(id, tx); err != nil {
		return "", err
	}
	return r.commitTx(tx)
}
