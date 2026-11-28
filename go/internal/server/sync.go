package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
)

// Bundle is a portable sync file (worldloom-bundle v1).
type Bundle struct {
	Format           string                 `json:"format"`
	Version          int                    `json:"version"`
	Origin           BundleOrigin           `json:"origin"`
	IncludesSpoilers bool                   `json:"includesSpoilers"`
	ExportedAt       string                 `json:"exportedAt,omitempty"`
	World            map[string]any         `json:"world"`
	Types            []shared.EntityType    `json:"types"`
	Pages            []shared.Page          `json:"pages"`
	Relations        []shared.Relation      `json:"relations"`
	Timeline         []shared.TimelineEvent `json:"timeline"`
}

type BundleOrigin struct {
	WorldID    string `json:"worldId"`
	DeviceID   string `json:"deviceId"`
	WorldName  string `json:"worldName"`
	ExportedAt string `json:"exportedAt"`
}

type PlanItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Type   string `json:"type"`
	Action string `json:"action"` // add | update | keep-local | conflict | unchanged | skip
	Note   string `json:"note,omitempty"`
}

type Plan struct {
	Items  []PlanItem     `json:"items"`
	Counts map[string]int `json:"counts"`
	Extras map[string]any `json:"extras"`
}

// pageHash is a content hash of what a user edits (ignores ids, slugs and timestamps).
func pageHash(p shared.Page) string {
	var m map[string]any
	_ = json.Unmarshal([]byte(jsonCompact(p)), &m)
	for _, k := range []string{"id", "slug", "createdAt", "updatedAt"} {
		delete(m, k)
	}
	b, _ := jsonstore.StableStringify(m)
	return sha(string(b))
}

func (r *WorldRepo) ensureSyncID() (string, error) {
	if r.world.SyncID != "" {
		return r.world.SyncID, nil
	}
	id := randHex(10)
	_, err := r.updateWorld(func(w *shared.World) error { w.SyncID = id; return nil })
	return id, err
}

func (r *WorldRepo) makeBundle(deviceID string, spoilers bool) (Bundle, error) {
	worldID, err := r.ensureSyncID() // before exporting, so the bundle's world config carries the id
	if err != nil {
		return Bundle{}, err
	}
	base := r.exportJSON(ExportOpts{Spoilers: spoilers})
	var world map[string]any
	_ = json.Unmarshal([]byte(jsonCompact(base["world"])), &world)
	delete(world, "progress") // reading progress is personal: never synced
	return Bundle{Format: "worldloom-bundle", Version: 1, ExportedAt: base["exportedAt"].(string),
		Origin:           BundleOrigin{WorldID: worldID, DeviceID: deviceID, WorldName: r.world.Name, ExportedAt: nowISO()},
		IncludesSpoilers: spoilers, World: world, Types: base["types"].([]shared.EntityType), Pages: base["pages"].([]shared.Page),
		Relations: base["relations"].([]shared.Relation), Timeline: base["timeline"].([]shared.TimelineEvent)}, nil
}

// MakeBundle builds a sync bundle of this world.
func (r *WorldRepo) MakeBundle(deviceID string, spoilers bool) (Bundle, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.makeBundle(deviceID, spoilers)
}

// EncodeBundle serializes a bundle; sealed (AES-GCM, scrypt) when a passphrase is given.
func EncodeBundle(b Bundle, passphrase string) (string, error) {
	text := jsonCompact(b)
	if passphrase == "" {
		return text, nil
	}
	return sealWithPassphrase([]byte(text), passphrase)
}

func DecodeBundle(raw []byte, passphrase string) (Bundle, error) {
	var probe map[string]any
	if json.Unmarshal(raw, &probe) != nil {
		return Bundle{}, badRequest("That is not a Worldloom bundle (not valid JSON).")
	}
	if probe["format"] == "worldloom-sealed" {
		if passphrase == "" {
			return Bundle{}, &APIError{Status: 401, Code: "bundle_passphrase_required", Message: "This bundle is passphrase-protected."}
		}
		plain, err := openSealed(raw, passphrase)
		if err != nil {
			return Bundle{}, &APIError{Status: 401, Code: "bad_passphrase", Message: err.Error()}
		}
		raw = plain
	}
	bad := badRequest("That is not a Worldloom sync bundle (or it is from a newer version).")
	var b Bundle
	var shape struct {
		Pages  json.RawMessage `json:"pages"`
		Origin *struct {
			WorldID string `json:"worldId"`
		} `json:"origin"`
	}
	if json.Unmarshal(raw, &shape) != nil || len(shape.Pages) == 0 || shape.Pages[0] != '[' || shape.Origin == nil || shape.Origin.WorldID == "" {
		return Bundle{}, bad
	}
	var pages []json.RawMessage
	_ = json.Unmarshal(shape.Pages, &pages)
	for _, pr := range pages {
		if _, err := shared.Decode[shared.PageMeta](pr); err != nil {
			return Bundle{}, badRequest("bundle contains an invalid page: %s", err.Error())
		}
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		return Bundle{}, badRequest("bundle contains an invalid page: %s", err.Error())
	}
	if b.Format != "worldloom-bundle" || b.Version != 1 {
		return Bundle{}, bad
	}
	for i := range b.Pages {
		b.Pages[i].Normalize()
	}
	return b, nil
}

// ---------------------------------------------------------------- per-channel base snapshots

type syncState struct {
	Peers map[string]struct {
		LastSyncAt string            `json:"lastSyncAt"`
		Base       map[string]string `json:"base"`
	} `json:"peers"`
}

func (r *WorldRepo) stateFile() string { return r.p("sync-state.json") }

func (r *WorldRepo) readState() syncState {
	st := syncState{}
	if text, err := r.rd(r.stateFile()); err == nil {
		_ = json.Unmarshal([]byte(text), &st)
	}
	if st.Peers == nil {
		st.Peers = map[string]struct {
			LastSyncAt string            `json:"lastSyncAt"`
			Base       map[string]string `json:"base"`
		}{}
	}
	return st
}

func (r *WorldRepo) writeState(channel string, pages []shared.Page) error {
	st := r.readState()
	base := map[string]string{}
	for _, p := range pages {
		base[p.ID] = pageHash(p)
	}
	e := st.Peers[channel]
	e.LastSyncAt, e.Base = nowISO(), base
	st.Peers[channel] = e
	var v any
	_ = json.Unmarshal([]byte(jsonCompact(st)), &v)
	b, err := jsonstore.StableStringify(v)
	if err != nil {
		return err
	}
	return jsonstore.AtomicWrite(r.stateFile(), b, r.opts.Codec)
}

func (r *WorldRepo) allPages() []shared.Page {
	out := make([]shared.Page, 0, len(r.pages))
	for _, p := range r.sortedPages() {
		out = append(out, *p)
	}
	return out
}

// MarkSynced records the current pages as the shared base for a channel.
func (r *WorldRepo) MarkSynced(channel string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.writeState(channel, r.allPages())
}

// ---------------------------------------------------------------- merge

// Merge is a computed plan plus the closure that applies it.
type Merge struct {
	Plan  Plan
	apply func() (string, error)
	repo  *WorldRepo
}

// Apply runs the merge as one transaction (a zip backup is taken first).
func (m *Merge) Apply() (string, error) {
	m.repo.mu.Lock()
	defer m.repo.mu.Unlock()
	return m.apply()
}

func (r *WorldRepo) PlanMerge(b Bundle, channel, resolution string) *Merge {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.planMerge(b, channel, resolution)
}

func (r *WorldRepo) planMerge(b Bundle, channel, resolution string) *Merge {
	base := r.readState().Peers[channel].Base
	addOnly := !b.IncludesSpoilers // a spoiler-filtered bundle must never overwrite fuller local content
	items := []PlanItem{}
	var ops []func(tx *Tx) error
	local := map[string]shared.Page{}
	usedTitles := map[string]bool{}
	for _, p := range r.sortedPages() {
		local[p.ID] = *p
		usedTitles[p.Type+"\x00"+shared.TitleKey(p.Title)] = true
	}
	typeSlugs := map[string]bool{}
	for _, t := range r.types {
		typeSlugs[t.Slug] = true
	}
	remoteIDs := map[string]bool{}
	for _, p := range b.Pages {
		remoteIDs[p.ID] = true
	}
	stamp := nowISO()[:10]
	freeTitle := func(typ, title, suffix string) string {
		t := title + " (" + suffix + ")"
		for n := 2; usedTitles[typ+"\x00"+shared.TitleKey(t)]; n++ {
			t = title + " (" + suffix + " " + itoa(n) + ")"
		}
		usedTitles[typ+"\x00"+shared.TitleKey(t)] = true
		return t
	}
	addPage := func(p shared.Page, title, slug string) {
		p.Title = title
		if slug != "" {
			p.Slug = slug
		}
		ops = append(ops, func(tx *Tx) error { return r.syncWrite(p, tx, false) })
	}
	conflictCopy := func(p shared.Page) {
		p.ID = p.ID + "-conflict-" + randHex(3)
		p.Title = freeTitle(p.Type, p.Title, "conflict "+stamp)
		p.Slug += "-conflict"
		p.Status = "draft"
		p.Tags = append(append([]string{}, p.Tags...), "sync-conflict")
		p.RedirectsTo = ""
		ops = append(ops, func(tx *Tx) error { return r.syncWrite(p, tx, true) })
	}
	for _, rp := range b.Pages {
		l, has := local[rp.ID]
		baseHash := base[rp.ID]
		if !typeSlugs[rp.Type] {
			items = append(items, PlanItem{rp.ID, rp.Title, rp.Type, "skip", `unknown page type "` + rp.Type + `"`})
			continue
		}
		if !has {
			if baseHash != "" {
				items = append(items, PlanItem{rp.ID, rp.Title, rp.Type, "skip", "deleted here since the last sync; not restored"})
				continue
			}
			key := rp.Type + "\x00" + shared.TitleKey(rp.Title)
			title, note := rp.Title, ""
			if usedTitles[key] {
				title = freeTitle(rp.Type, rp.Title, "from sync")
				note = `a different page already has this title; added as "` + title + `"`
			} else {
				usedTitles[key] = true
			}
			items = append(items, PlanItem{rp.ID, rp.Title, rp.Type, "add", note})
			addPage(rp, title, "")
			continue
		}
		hL, hR := pageHash(l), pageHash(rp)
		switch {
		case hL == hR:
			items = append(items, PlanItem{rp.ID, l.Title, l.Type, "unchanged", ""})
		case addOnly:
			items = append(items, PlanItem{rp.ID, l.Title, l.Type, "keep-local", "bundle has spoilers removed; existing pages are not overwritten"})
		case baseHash == hL:
			items = append(items, PlanItem{rp.ID, l.Title, l.Type, "update", "changed on the other side"})
			addPage(rp, rp.Title, l.Slug)
		case baseHash == hR:
			items = append(items, PlanItem{rp.ID, l.Title, l.Type, "keep-local", "changed only here"})
		default: // both changed since the last sync (or no shared history): a real conflict
			tr, e1 := time.Parse(time.RFC3339Nano, rp.UpdatedAt)
			tl, e2 := time.Parse(time.RFC3339Nano, l.UpdatedAt)
			remoteNewer := e1 == nil && e2 == nil && tr.After(tl)
			takeRemote := resolution == "remote" || resolution == "newer" && remoteNewer
			keepBoth := resolution == "both" || resolution == "newer"
			note := "edited on both sides; "
			if takeRemote {
				note += "the other side was kept"
			} else {
				note += "your version was kept"
			}
			if keepBoth {
				note += ` and the other version saved as a "sync-conflict" page`
			}
			items = append(items, PlanItem{rp.ID, l.Title, l.Type, "conflict", note})
			if takeRemote {
				addPage(rp, rp.Title, l.Slug)
				if keepBoth {
					conflictCopy(l)
				}
			} else if keepBoth {
				conflictCopy(rp)
			}
		}
	}
	if !addOnly {
		for _, p := range r.sortedPages() {
			if !remoteIDs[p.ID] && base[p.ID] != "" {
				items = append(items, PlanItem{p.ID, p.Title, p.Type, "keep-local", "deleted on the other side; kept here"})
			}
		}
	}
	// relations / timeline / types / config: union, never overwrite
	merged := func(id string) bool {
		if _, ok := local[id]; ok {
			return true
		}
		for _, p := range b.Pages {
			if p.ID == id && typeSlugs[p.Type] {
				return true
			}
		}
		return false
	}
	haveRel := map[string]bool{}
	for _, rel := range r.relations() {
		haveRel[rel.ID] = true
	}
	var newRels []shared.Relation
	for _, rel := range b.Relations {
		if !haveRel[rel.ID] && merged(rel.FromID) && merged(rel.ToID) {
			newRels = append(newRels, rel)
		}
	}
	haveEv := map[string]bool{}
	for _, e := range r.events() {
		haveEv[e.ID] = true
	}
	var newEvents []shared.TimelineEvent
	for _, e := range b.Timeline {
		all := true
		for _, id := range e.PageIDs {
			all = all && merged(id)
		}
		if !haveEv[e.ID] && all {
			newEvents = append(newEvents, e)
		}
	}
	var newTypes []shared.EntityType
	for _, t := range b.Types {
		if !typeSlugs[t.Slug] {
			newTypes = append(newTypes, t)
		}
	}
	configAdded, configDiffers := []string{}, []string{}
	var mineWorld map[string]any
	_ = json.Unmarshal([]byte(jsonCompact(r.world)), &mineWorld)
	addCfg := map[string][]any{}
	for _, key := range []string{"continuities", "sources", "arcs", "tierSystems"} {
		mine, _ := mineWorld[key].([]any)
		theirs, _ := b.World[key].([]any)
		idOf := func(x any) string { m, _ := x.(map[string]any); s, _ := m["id"].(string); return s }
		for _, t := range theirs {
			var found any
			for _, m := range mine {
				if idOf(m) == idOf(t) {
					found = m
				}
			}
			if found == nil {
				addCfg[key] = append(addCfg[key], t)
				configAdded = append(configAdded, key+":"+idOf(t))
				continue
			}
			a, _ := jsonstore.StableStringify(found)
			bb, _ := jsonstore.StableStringify(t)
			if string(a) != string(bb) {
				configDiffers = append(configDiffers, key+":"+idOf(t))
			}
		}
	}
	counts := map[string]int{}
	for _, i := range items {
		counts[i.Action]++
	}
	plan := Plan{Items: items, Counts: counts, Extras: map[string]any{"relations": len(newRels), "events": len(newEvents), "types": len(newTypes), "configAdded": configAdded, "configDiffers": configDiffers}}
	apply := func() (string, error) {
		r.backup("pre-sync")
		if len(addCfg) > 0 { // config first so referenced ids exist
			if _, err := r.updateWorld(func(w *shared.World) error {
				var wm map[string]any
				_ = json.Unmarshal([]byte(jsonCompact(*w)), &wm)
				for k, add := range addCfg {
					cur, _ := wm[k].([]any)
					wm[k] = append(cur, add...)
				}
				nw, err := shared.Decode[shared.World]([]byte(jsonCompact(wm)))
				if err != nil {
					return badRequest("bundle config is invalid: %s", err.Error())
				}
				*w = nw
				return nil
			}); err != nil {
				return "", err
			}
		}
		if len(newTypes) > 0 {
			f := shared.EntityTypesFile{SchemaVersion: 1, Types: append(append([]shared.EntityType{}, r.types...), newTypes...)}
			f.Normalize()
			if err := f.Validate(); err != nil {
				return "", err
			}
			if err := r.typesFile.Save(f); err != nil {
				return "", err
			}
			r.types = f.Types
			r.namesDirty = true
			r.emit(map[string]any{"type": "types-changed"})
		}
		tx := r.beginTx("sync from " + b.Origin.WorldName)
		for _, op := range ops {
			if err := op(tx); err != nil {
				return "", err
			}
		}
		if len(newRels) > 0 {
			all := append(append([]shared.Relation{}, r.relations()...), newRels...)
			if err := r.relationsFile.Save(shared.RelationsFile{SchemaVersion: 1, Relations: all}); err != nil {
				return "", err
			}
			r.version++
		}
		if len(newEvents) > 0 {
			if _, err := r.setTimeline(append(append([]shared.TimelineEvent{}, r.events()...), newEvents...)); err != nil {
				return "", err
			}
		}
		txID, err := r.commitTx(tx)
		if err != nil {
			return "", err
		}
		// base = what the other side had (so an unchanged remote later reads as "changed only here")
		return txID, r.writeState(channel, b.Pages)
	}
	return &Merge{Plan: plan, apply: apply, repo: r}
}

// ---------------------------------------------------------------- folder sync

const syncExt = ".worldloom-sync"

func assertFolder(p string) (string, error) {
	if !filepath.IsAbs(p) {
		return "", badRequest("Choose an absolute folder path.")
	}
	st, err := os.Stat(p)
	if err != nil || !st.IsDir() {
		return "", badRequest("That folder does not exist.")
	}
	return filepath.Clean(p), nil
}

func ListSyncFiles(folder string) ([]map[string]any, error) {
	dir, err := assertFolder(folder)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), syncExt) {
			continue
		}
		st, err := os.Stat(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		item := map[string]any{"file": e.Name(), "size": st.Size(), "modified": st.ModTime().UTC().Format("2006-01-02T15:04:05.000Z"), "sealed": false}
		if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
			var j struct {
				Format string `json:"format"`
				Origin *struct {
					WorldName string `json:"worldName"`
				} `json:"origin"`
			}
			if json.Unmarshal(b, &j) == nil {
				item["sealed"] = j.Format == "worldloom-sealed"
				if j.Origin != nil {
					item["name"] = j.Origin.WorldName
				}
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func ReadSyncFile(folder, file, passphrase string) (Bundle, error) {
	dir, err := assertFolder(folder)
	if err != nil {
		return Bundle{}, err
	}
	if !strings.HasSuffix(file, syncExt) || file != filepath.Base(file) {
		return Bundle{}, badRequest("invalid sync file name")
	}
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return Bundle{}, err
	}
	return DecodeBundle(b, passphrase)
}

type FolderSyncOpts struct {
	Folder, Passphrase, Resolution string
	Apply, Encrypted               bool
}

func readOrNil(file string) *string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	s := string(b)
	return &s
}

// FolderSync merges from the shared file (if any) and writes the merged state back. Aborts if the file changes meanwhile.
func (r *WorldRepo) FolderSync(deviceID string, o FolderSyncOpts) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if o.Encrypted && o.Passphrase == "" {
		return nil, badRequest("This world is encrypted: sync files must be sealed with a passphrase.")
	}
	dir, err := assertFolder(o.Folder)
	if err != nil {
		return nil, err
	}
	syncID, err := r.ensureSyncID()
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, syncID+syncExt)
	channel := "folder:" + dir
	before := readOrNil(file)
	out := map[string]any{}
	if before != nil {
		remote, err := DecodeBundle([]byte(*before), o.Passphrase)
		if err != nil {
			return nil, err
		}
		if remote.Origin.WorldID != syncID {
			return nil, conflict("That sync file belongs to a different world.")
		}
		m := r.planMerge(remote, channel, o.Resolution)
		out["plan"] = m.Plan
		if o.Apply {
			txID, err := m.apply()
			if err != nil {
				return nil, err
			}
			out["txId"] = txID
		}
	}
	if !o.Apply {
		out["wrote"] = false
		return out, nil
	}
	bundle, err := r.makeBundle(deviceID, true)
	if err != nil {
		return nil, err
	}
	now := readOrNil(file)
	if (now == nil) != (before == nil) || now != nil && *now != *before {
		return nil, conflict("The sync file changed while syncing (another device wrote it). Run the sync again.")
	}
	text, err := EncodeBundle(bundle, o.Passphrase)
	if err != nil {
		return nil, err
	}
	if err := jsonstore.AtomicWrite(file, []byte(text), nil); err != nil {
		return nil, err
	}
	if err := r.writeState(channel, r.allPages()); err != nil {
		return nil, err
	}
	out["wrote"], out["file"] = true, filepath.Base(file)
	return out, nil
}
