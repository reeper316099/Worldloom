package server

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/shared"
	"github.com/reeper316099/worldloom/internal/wikisyntax"
)

func sha(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newID() string { return "p_" + randHex(7) }

func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func tsName(ts string) string { return strings.ReplaceAll(ts, ":", "-") }

// RepoOptions configure a WorldRepo.
type RepoOptions struct {
	RevisionDebounce time.Duration // default 60s; 0 disables via NoDebounce
	NoDebounce       bool
	Watch            bool
	Codec            jsonstore.Codec // encrypted worlds
}

// TxFile is one file's previous content inside an undo journal (nil = did not exist).
type TxFile struct {
	File   string  `json:"file"`
	Before *string `json:"before"`
}

// Tx is an undoable transaction.
type Tx struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Files []TxFile `json:"files"`
}

type linkName struct{ name, typ string }

type readerIdx struct {
	stamp string
	idx   *SearchIndex
	seq   int
}

type fileErr struct {
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
}

// WorldRepo owns one world folder: its files on disk and the in-memory indexes built from them.
// Every exported method takes the repo lock; lowercase helpers assume it is held.
type WorldRepo struct {
	Dir  string
	opts RepoOptions
	mu   sync.Mutex

	world         shared.World
	types         []shared.EntityType
	pages         map[string]*shared.Page
	ord           map[string]int // insertion order, mirrors JavaScript Map iteration
	nextOrd       int
	orderCache    []string // page ids in insertion order; nil = rebuild
	worldFile     *jsonstore.JSONFile[shared.World]
	typesFile     *jsonstore.JSONFile[shared.EntityTypesFile]
	relationsFile *jsonstore.JSONFile[shared.RelationsFile]
	timelineFile  *jsonstore.JSONFile[shared.TimelineFile]
	wikiFile      *jsonstore.JSONFile[shared.WikiImportsFile]

	fileOf, idOf, hashOf map[string]string
	titleMap, aliasMap   map[string][]string
	namesDirty           bool
	resolveCache         map[string]string // name\x00type -> page id ("" = unresolved); reset with the name maps
	nameSig, visSig      map[string]string
	linkNames            map[string][]linkName
	inboundCache         map[string]map[string]bool
	version, progressVer int
	search               *SearchIndex
	readerIdx            map[string]*readerIdx
	seq                  int
	changeLog            [][2]any // [seq int, id string]
	visVersion           int
	txs                  []Tx
	claimCache           map[string]claimEntry
	watcher              *jsonstore.Watcher
	fileErrors           map[string]fileErr
	OnEvent              func(map[string]any)
}

type claimEntry struct {
	stamp  string
	claims []wikisyntax.ClaimInfo
}

// OpenRepo loads a world folder.
func OpenRepo(dir string, opts RepoOptions) (*WorldRepo, error) {
	r := &WorldRepo{
		Dir: dir, opts: opts, pages: map[string]*shared.Page{}, ord: map[string]int{},
		fileOf: map[string]string{}, idOf: map[string]string{}, hashOf: map[string]string{},
		titleMap: map[string][]string{}, aliasMap: map[string][]string{}, namesDirty: true,
		nameSig: map[string]string{}, visSig: map[string]string{}, linkNames: map[string][]linkName{},
		search: NewSearchIndex(), readerIdx: map[string]*readerIdx{}, claimCache: map[string]claimEntry{},
		fileErrors: map[string]fileErr{},
	}
	backupDir := filepath.Join(dir, "..", "..", "backups", "files", filepath.Base(dir))
	r.worldFile = jsonstore.NewJSONFile(r.p("world.json"), jsonstore.Options[shared.World]{Decode: shared.Decode[shared.World], Version: shared.WorldSchemaVersion, BackupDir: backupDir, Codec: opts.Codec})
	r.typesFile = jsonstore.NewJSONFile(r.p("schema", "entity-types.json"), jsonstore.Options[shared.EntityTypesFile]{Decode: shared.Decode[shared.EntityTypesFile], Version: 1, BackupDir: backupDir, Codec: opts.Codec,
		Defaults: func() shared.EntityTypesFile {
			return shared.EntityTypesFile{SchemaVersion: 1, Types: DefaultEntityTypes()}
		}})
	r.relationsFile = jsonstore.NewJSONFile(r.p("relations.json"), jsonstore.Options[shared.RelationsFile]{Decode: shared.Decode[shared.RelationsFile], Version: 1, BackupDir: backupDir, Codec: opts.Codec,
		Defaults: func() shared.RelationsFile {
			return shared.RelationsFile{SchemaVersion: 1, Relations: []shared.Relation{}}
		}})
	r.timelineFile = jsonstore.NewJSONFile(r.p("timeline.json"), jsonstore.Options[shared.TimelineFile]{Decode: shared.Decode[shared.TimelineFile], Version: 1, BackupDir: backupDir, Codec: opts.Codec,
		Defaults: func() shared.TimelineFile {
			return shared.TimelineFile{SchemaVersion: 1, Events: []shared.TimelineEvent{}}
		}})
	r.wikiFile = jsonstore.NewJSONFile(r.p("wiki-imports.json"), jsonstore.Options[shared.WikiImportsFile]{Decode: shared.Decode[shared.WikiImportsFile], Version: 1, BackupDir: backupDir, Codec: opts.Codec,
		Defaults: func() shared.WikiImportsFile {
			return shared.WikiImportsFile{SchemaVersion: 1, Sources: map[string]shared.WikiSource{}}
		}})
	var err error
	if r.world, err = r.worldFile.Load(); err != nil {
		return nil, err
	}
	tf, err := r.typesFile.Load()
	if err != nil {
		return nil, err
	}
	r.types = tf.Types
	if _, err := r.relationsFile.Load(); err != nil {
		return nil, err
	}
	if _, err := r.timelineFile.Load(); err != nil {
		return nil, err
	}
	if _, err := r.wikiFile.Load(); err != nil {
		return nil, err
	}
	_ = os.MkdirAll(r.p("pages"), 0o755)
	var files []string
	_ = filepath.WalkDir(r.p("pages"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".md") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	r.loadAll(files)
	if opts.Watch {
		r.startWatching()
	}
	return r, nil
}

func (r *WorldRepo) Close() error {
	if r.watcher != nil {
		return r.watcher.Close()
	}
	return nil
}

func (r *WorldRepo) p(parts ...string) string {
	return filepath.Join(append([]string{r.Dir}, parts...)...)
}

func (r *WorldRepo) emit(e map[string]any) {
	if r.OnEvent != nil {
		r.OnEvent(e)
	}
}

func (r *WorldRepo) rd(file string) (string, error) {
	b, err := jsonstore.ReadDecoded(file, r.opts.Codec)
	return string(b), err
}

func (r *WorldRepo) wr(file string, data string) error {
	return jsonstore.AtomicWrite(file, []byte(data), r.opts.Codec)
}

// Codec returns the world's encryption codec (nil when not encrypted).
func (r *WorldRepo) Codec() jsonstore.Codec { return r.opts.Codec }

// Slug, World and Types are snapshots for callers outside the lock.
func (r *WorldRepo) Slug() string { r.mu.Lock(); defer r.mu.Unlock(); return r.world.Slug }
func (r *WorldRepo) World() shared.World {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.world
}
func (r *WorldRepo) Types() []shared.EntityType {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]shared.EntityType(nil), r.types...)
}
func (r *WorldRepo) PageTypes() map[string]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]bool{}
	for _, p := range r.pages {
		out[p.Type] = true
	}
	return out
}
func (r *WorldRepo) PageCount() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.pages) }

func (r *WorldRepo) relations() []shared.Relation {
	if v := r.relationsFile.Get(); v != nil {
		return v.Relations
	}
	return nil
}
func (r *WorldRepo) events() []shared.TimelineEvent {
	if v := r.timelineFile.Get(); v != nil {
		return v.Events
	}
	return nil
}
func (r *WorldRepo) ExplicitRelations() []shared.Relation {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]shared.Relation{}, r.relations()...)
}
func (r *WorldRepo) TimelineEvents() []shared.TimelineEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]shared.TimelineEvent{}, r.events()...)
}

// ---------------------------------------------------------------- watcher

func (r *WorldRepo) startWatching() {
	w, err := jsonstore.WatchDir(r.Dir, func(e jsonstore.WatchEvent) {
		rel, err := filepath.Rel(r.Dir, e.File)
		if err != nil {
			return
		}
		rel = filepath.ToSlash(rel)
		r.mu.Lock()
		defer r.mu.Unlock()
		switch {
		case strings.HasPrefix(rel, "pages/") && strings.HasSuffix(rel, ".md"):
			if e.Kind == "unlink" {
				r.removeFile(e.File)
			} else {
				r.ingestFile(e.File, false)
			}
		case rel == "world.json":
			if text, err := r.rd(r.worldFile.File); err == nil {
				if w, err := r.worldFile.Parse([]byte(text)); err == nil {
					r.world = w
					r.progressVer++
					r.emit(map[string]any{"type": "world-changed"})
				} else {
					r.emit(map[string]any{"type": "file-error", "file": "world.json", "message": err.Error()})
				}
			}
		case rel == "schema/entity-types.json":
			if text, err := r.rd(r.typesFile.File); err == nil {
				if t, err := r.typesFile.Parse([]byte(text)); err == nil {
					r.types = t.Types
					r.namesDirty = true
					r.emit(map[string]any{"type": "types-changed"})
				} else {
					r.emit(map[string]any{"type": "file-error", "file": "schema/entity-types.json", "message": err.Error()})
				}
			}
		}
	})
	if err == nil {
		r.watcher = w
	}
}

// IngestFile reloads one page file (used by the watcher and by undo). Exported for tests.
func (r *WorldRepo) IngestFile(file string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ingestFile(file, false)
}

func (r *WorldRepo) relPath(file string) string {
	rel, _ := filepath.Rel(r.Dir, file)
	return filepath.ToSlash(rel)
}

// loaded is a page file read and parsed off the repo lock (safe to compute in parallel).
type loaded struct {
	text, hash string
	page       shared.Page
	readErr    error
	parseErr   error
}

func (r *WorldRepo) load(file string) loaded {
	text, err := r.rd(file)
	if err != nil {
		return loaded{readErr: err}
	}
	l := loaded{text: text, hash: sha(text)}
	l.page, l.parseErr = ParsePageFile(text)
	return l
}

// ingestFile loads a page file into memory. Invalid files never clobber the in-memory page.
func (r *WorldRepo) ingestFile(file string, initial bool) { r.apply(file, r.load(file), initial) }

func (r *WorldRepo) apply(file string, l loaded, initial bool) {
	if err := l.readErr; err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			r.removeFile(file)
			return
		}
		fe := fileErr{Message: err.Error()}
		r.fileErrors[file] = fe
		r.emit(map[string]any{"type": "file-error", "file": r.relPath(file), "message": fe.Message})
		return
	}
	if r.hashOf[file] == l.hash {
		delete(r.fileErrors, file) // a repaired file clears its earlier error
		return
	}
	if err := l.parseErr; err != nil {
		fe := fileErr{Message: err.Error()}
		var pe *PageFileError
		if errors.As(err, &pe) {
			fe.Line = pe.Line
		}
		r.fileErrors[file] = fe
		ev := map[string]any{"type": "file-error", "file": r.relPath(file), "message": fe.Message}
		if fe.Line > 0 {
			ev["line"] = fe.Line
		}
		r.emit(ev)
		return
	}
	page := l.page
	if clash, ok := r.fileOf[page.ID]; ok && clash != file && r.idOf[clash] == page.ID {
		msg := fmt.Sprintf("duplicate page id %s (also in %s)", page.ID, r.relPath(clash))
		r.fileErrors[file] = fileErr{Message: msg}
		r.emit(map[string]any{"type": "file-error", "file": r.relPath(file), "message": msg})
		return
	}
	delete(r.fileErrors, file)
	r.hashOf[file] = l.hash
	if prev, ok := r.idOf[file]; ok && prev != page.ID {
		r.dropMemory(prev)
	}
	r.idOf[file] = page.ID
	r.fileOf[page.ID] = file
	r.putMemory(&page)
	if !initial {
		r.emit(map[string]any{"type": "page-changed", "id": page.ID})
	}
}

// loadAll reads and parses files with a small worker pool (file opens are slow on some systems,
// and YAML parsing is CPU-bound), then applies them in sorted order so the result is deterministic.
func (r *WorldRepo) loadAll(files []string) {
	out := make([]loaded, len(files))
	workers := min(max(runtime.GOMAXPROCS(0)*2, 4), 32)
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				out[i] = r.load(files[i])
			}
		}()
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()
	for i, f := range files {
		r.apply(f, out[i], true)
	}
}

func (r *WorldRepo) removeFile(file string) {
	id, ok := r.idOf[file]
	delete(r.hashOf, file)
	delete(r.fileErrors, file)
	delete(r.idOf, file)
	if ok && r.fileOf[id] == file {
		delete(r.fileOf, id)
		r.dropMemory(id)
		r.emit(map[string]any{"type": "page-removed", "id": id})
	}
}

func (r *WorldRepo) putMemory(p *shared.Page) {
	r.pages[p.ID] = p
	if _, ok := r.ord[p.ID]; !ok {
		r.nextOrd++
		r.ord[p.ID] = r.nextOrd
		r.orderCache = nil
	}
	sig := strings.Join([]string{p.Type, p.Title, strings.Join(p.Aliases, "\x01"), p.RedirectsTo}, "\x00")
	if r.nameSig[p.ID] != sig {
		r.nameSig[p.ID] = sig
		r.namesDirty = true
	}
	vs, _ := json.Marshal([]any{p.Reveal, p.DmOnly, p.Title, p.Aliases, p.Type, p.AppliesTo, p.RedirectsTo})
	if r.visSig[p.ID] != string(vs) {
		r.visSig[p.ID] = string(vs)
		r.visVersion++
	}
	r.touch(p.ID)
	r.linkNames[p.ID] = r.computeLinkNames(p, p.Body, nil)
	r.search.Upsert(r.searchDoc(p, p.Body))
	r.version++
	r.inboundCache = nil
}

func (r *WorldRepo) touch(id string) {
	r.seq++
	r.changeLog = append(r.changeLog, [2]any{r.seq, id})
	if len(r.changeLog) > 20000 {
		r.changeLog = append([][2]any(nil), r.changeLog[10000:]...)
	}
}

func (r *WorldRepo) dropMemory(id string) {
	delete(r.visSig, id)
	r.visVersion++
	r.touch(id)
	delete(r.pages, id)
	delete(r.ord, id)
	r.orderCache = nil
	delete(r.nameSig, id)
	delete(r.linkNames, id)
	r.search.Remove(id)
	r.namesDirty = true
	r.version++
	r.inboundCache = nil
}

var (
	headingLineRe = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+)$`)
	srcRe         = regexp.MustCompile(`\{\{\s*src\s*:\s*([^{}\n]*?)\s*\}\}`)
)

func (r *WorldRepo) searchDoc(p *shared.Page, body string) SearchDoc {
	var hs, srcs []string
	for _, m := range headingLineRe.FindAllStringSubmatch(body, -1) {
		hs = append(hs, m[1])
	}
	for _, m := range srcRe.FindAllStringSubmatch(body, -1) {
		srcs = append(srcs, m[1])
	}
	return SearchDoc{ID: p.ID, Title: p.Title, Aliases: strings.Join(p.Aliases, " "), Headings: strings.Join(hs, " "), Body: body,
		Tags: strings.Join(p.Tags, " "), Type: p.Type, Status: p.Status, AppliesTo: p.AppliesTo, Sources: strings.Join(srcs, " ")}
}

func (r *WorldRepo) typeOf(p *shared.Page) *shared.EntityType {
	for i := range r.types {
		if r.types[i].Slug == p.Type {
			return &r.types[i]
		}
	}
	return nil
}

func (r *WorldRepo) typeBySlug(slug string) *shared.EntityType {
	for i := range r.types {
		if r.types[i].Slug == slug {
			return &r.types[i]
		}
	}
	return nil
}

func relationValues(raw any) []any {
	v := raw
	if m, ok := raw.(map[string]any); ok {
		v = m["value"]
	}
	switch x := v.(type) {
	case []any:
		return x
	case nil:
		return nil
	case string:
		if x == "" {
			return nil
		}
	case bool:
		if !x {
			return nil
		}
	case float64:
		if x == 0 {
			return nil
		}
	}
	return []any{v}
}

func (r *WorldRepo) computeLinkNames(p *shared.Page, body string, hideField func(key string, raw any) bool) []linkName {
	var out []linkName
	for _, l := range wikisyntax.ExtractLinks(body) {
		if l.Name != "" {
			out = append(out, linkName{l.Name, l.Type})
		}
	}
	if t := r.typeOf(p); t != nil {
		for _, d := range t.Fields {
			if d.Type != "relation" {
				continue
			}
			raw, ok := p.Fields[d.Key]
			if !ok || (hideField != nil && hideField(d.Key, raw)) {
				continue
			}
			for _, n := range relationValues(raw) {
				out = append(out, linkName{jsString(n), d.RelationTo})
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- names / links

func (r *WorldRepo) rebuildNames() {
	r.titleMap = map[string][]string{}
	r.aliasMap = map[string][]string{}
	r.resolveCache = map[string]string{}
	sorted := make([]*shared.Page, 0, len(r.pages))
	for _, p := range r.pages {
		sorted = append(sorted, p)
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Type != sorted[j].Type {
			return sorted[i].Type < sorted[j].Type
		}
		if sorted[i].Title != sorted[j].Title {
			return sorted[i].Title < sorted[j].Title
		}
		return sorted[i].ID < sorted[j].ID
	})
	for _, p := range sorted {
		k := shared.TitleKey(p.Title)
		r.titleMap[k] = append(r.titleMap[k], p.ID)
		for _, a := range p.Aliases {
			ak := shared.TitleKey(a)
			r.aliasMap[ak] = append(r.aliasMap[ak], p.ID)
		}
	}
	r.namesDirty = false
}

// resolve a link name (title > alias), optionally constrained by type slug/name; follows redirects.
func (r *WorldRepo) resolve(name, typ string) *shared.Page {
	if r.namesDirty {
		r.rebuildNames()
	}
	key := name + "\x00" + typ
	if id, ok := r.resolveCache[key]; ok {
		if id == "" {
			return nil
		}
		return r.pages[id]
	}
	p := r.resolveDepth(name, typ, 0)
	id := ""
	if p != nil {
		id = p.ID
	}
	r.resolveCache[key] = id
	return p
}

func (r *WorldRepo) resolveDepth(name, typ string, depth int) *shared.Page {
	if r.namesDirty {
		r.rebuildNames()
	}
	k := shared.TitleKey(name)
	typeOk := func(id string) bool {
		if typ == "" {
			return true
		}
		p := r.pages[id]
		want := shared.TitleKey(typ)
		t := r.typeOf(p)
		tname := ""
		if t != nil {
			tname = t.Name
		}
		return p.Type == want || shared.TitleKey(tname) == want || shared.Slugify(typ) == p.Type
	}
	for _, list := range [][]string{r.titleMap[k], r.aliasMap[k]} {
		for _, id := range list {
			if !typeOk(id) {
				continue
			}
			p := r.pages[id]
			if p.RedirectsTo != "" && depth < 5 {
				if t := r.resolveDepth(p.RedirectsTo, "", depth+1); t != nil {
					return t
				}
			}
			return p
		}
	}
	return nil
}

// findPage looks up by id, then slug (if unambiguous), then title/alias.
func (r *WorldRepo) findPage(ref string) *shared.Page {
	if p, ok := r.pages[ref]; ok {
		return p
	}
	var bySlug *shared.Page
	n := 0
	for _, p := range r.pages {
		if p.Slug == ref {
			bySlug = p
			n++
		}
	}
	if n == 1 {
		return bySlug
	}
	return r.resolve(ref, "")
}

func (r *WorldRepo) inbound() map[string]map[string]bool {
	if r.inboundCache != nil {
		return r.inboundCache
	}
	m := map[string]map[string]bool{}
	for from, links := range r.linkNames {
		for _, l := range links {
			if t := r.resolve(l.name, l.typ); t != nil && t.ID != from {
				if m[t.ID] == nil {
					m[t.ID] = map[string]bool{}
				}
				m[t.ID][from] = true
			}
		}
	}
	r.inboundCache = m
	return m
}

// ---------------------------------------------------------------- viewer

// ViewerQuery is the parsed mode/player part of a request.
type ViewerQuery struct {
	Mode       string
	Player     string
	HideTitles bool
}

func (r *WorldRepo) viewer(q ViewerQuery) Viewer {
	w := r.world
	var primary []string
	for _, s := range w.Sources {
		for _, c := range w.Continuities {
			if c.ID == s.ContinuityID && c.IsPrimary {
				primary = append(primary, s.ID)
			}
		}
	}
	mode := "reader"
	if q.Mode == "author" {
		mode = "author"
	}
	return Viewer{Mode: mode, Player: q.Player == "1" || q.Player == "true", HideTitles: q.HideTitles,
		ctx: shared.RevealContext{Progress: w.Progress, Arcs: w.Arcs, PrimarySourceIDs: primary}}
}

// Viewer builds a viewer for a request (exported wrapper).
func (r *WorldRepo) Viewer(q ViewerQuery) Viewer {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.viewer(q)
}

func (r *WorldRepo) stubTitle(v Viewer, p *shared.Page) string {
	if v.HideTitles {
		return "???"
	}
	return p.Title
}

// ---------------------------------------------------------------- reading

func (r *WorldRepo) resolverFor(v Viewer) func(wikisyntax.WikiLink) wikisyntax.LinkResolution {
	return func(l wikisyntax.WikiLink) wikisyntax.LinkResolution {
		section := ""
		if l.Section != "" {
			section = "#h-" + shared.Slugify(l.Section)
		}
		if l.Name == "" {
			if section == "" {
				section = "#"
			}
			return wikisyntax.LinkResolution{Href: section, Exists: true}
		}
		t := r.resolve(l.Name, l.Type)
		if t == nil {
			return wikisyntax.LinkResolution{Href: "#/w/" + r.world.Slug + "/new?title=" + encodeURIComponent(l.Name), Exists: false}
		}
		if !pageVisible(v, t) {
			return wikisyntax.LinkResolution{Href: "#", Exists: true, Hidden: true, Title: r.stubTitle(v, t)}
		}
		return wikisyntax.LinkResolution{Href: "#/w/" + r.world.Slug + "/p/" + t.Slug + section, Exists: true, Title: t.Title}
	}
}

// encodeURIComponent matches JavaScript's escaping.
func encodeURIComponent(s string) string {
	e := url.QueryEscape(s)
	e = strings.ReplaceAll(e, "+", "%20")
	for _, c := range []string{"!", "'", "(", ")", "*"} {
		e = strings.ReplaceAll(e, url.QueryEscape(c), c)
	}
	return e
}

func (r *WorldRepo) renderOpts(v Viewer, p *shared.Page, continuity string, depth int) wikisyntax.RenderOptions {
	sources := r.world.Sources
	return wikisyntax.RenderOptions{
		ResolveLink: r.resolverFor(v),
		Continuity:  continuity,
		HideDm:      !v.Author() && v.Player,
		IsRevealed:  func(rv shared.Reveal, key string) bool { return revealOk(v, &rv, p.ID+":"+key) },
		ResolveCitation: func(text string) (string, string, bool) {
			t := strings.ToLower(text)
			for _, s := range sources {
				if strings.Contains(t, strings.ToLower(s.Name)) || strings.HasPrefix(t, strings.ToLower(s.ID)+" ") {
					rest := regexp.MustCompile(`(?i)^`+regexp.QuoteMeta(s.Name)+`\s*`).ReplaceAllString(text, "")
					label := strings.TrimSuffix(s.Name+" · "+rest, " · ")
					return label, s.ID, true
				}
			}
			return text, "", true
		},
		Infobox: func() (string, bool) {
			box := buildInfobox(p, r.typeOf(p), v, continuity)
			return infoboxHTML(box, func(title string) (string, bool) {
				t := r.resolve(title, "")
				if t == nil {
					return "", false
				}
				if pageVisible(v, t) {
					return `<a class="wikilink" href="` + wikisyntax.EscapeHTML("#/w/"+r.world.Slug+"/p/"+t.Slug) + `">` + wikisyntax.EscapeHTML(t.Title) + `</a>`, true
				}
				return `<a class="wikilink gated" href="#">` + wikisyntax.EscapeHTML(r.stubTitle(v, t)) + `</a>`, true
			}), true
		},
		Embed: func(l wikisyntax.WikiLink) (string, bool) {
			if l.Name == "" || depth >= 3 {
				return "", false
			}
			t := r.resolve(l.Name, l.Type)
			if t == nil || !pageVisible(v, t) {
				return "", false
			}
			src := t.Body
			if l.Section != "" {
				s, ok := wikisyntax.ExtractSection(t.Body, l.Section)
				if !ok {
					return "", false
				}
				src = s
			}
			return `<div class="embed">` + wikisyntax.Render(src, r.renderOpts(v, t, continuity, depth+1)).HTML + `</div>`, true
		},
	}
}

func (r *WorldRepo) categoriesOf(p *shared.Page) []string {
	name := p.Type
	if t := r.typeOf(p); t != nil {
		name = t.Name
	}
	out := []string{name}
	for _, c := range p.Categories {
		if !shared.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

type crumb struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Slug  string `json:"slug"`
	Type  string `json:"type"`
}

func brief(p *shared.Page) crumb { return crumb{p.ID, p.Title, p.Slug, p.Type} }

// view is the rendered, spoiler-filtered page (map so optional keys match the TypeScript API exactly).
func (r *WorldRepo) view(ref string, v Viewer, continuity string, hasCont bool) (map[string]any, error) {
	p := r.findPage(ref)
	if p == nil {
		return nil, notFound("page")
	}
	if !pageVisible(v, p) {
		slug := p.Slug
		if v.HideTitles {
			slug = p.ID
		}
		return map[string]any{"id": p.ID, "hidden": true, "title": r.stubTitle(v, p), "message": "You haven't reached this yet", "slug": slug}, nil
	}
	o := r.renderOpts(v, p, continuity, 0)
	o.Infobox = func() (string, bool) { return "", true } // the UI shows the infobox as a sticky card
	res := wikisyntax.Render(p.Body, o)
	t := r.typeOf(p)
	typeName := p.Type
	if t != nil {
		typeName = t.Name
	}
	out := map[string]any{
		"hidden": false, "id": p.ID, "title": p.Title, "slug": p.Slug, "type": p.Type, "typeName": typeName, "status": p.Status,
		"aliases": p.Aliases, "tags": p.Tags, "categories": r.categoriesOf(p), "appliesTo": p.AppliesTo,
		"appliesToSelected": !hasCont || p.AppliesTo.Includes(continuity),
		"breadcrumbs":       breadcrumbs(r, p, v), "dmOnly": p.DmOnly,
		"html": res.HTML, "headings": res.Headings, "infobox": buildInfobox(p, t, v, continuity), "claims": res.Claims,
		"createdAt": p.CreatedAt, "updatedAt": p.UpdatedAt,
	}
	if p.RedirectsTo != "" {
		out["redirectsTo"] = p.RedirectsTo
	}
	if p.Icon != "" {
		out["icon"] = p.Icon
	}
	if p.Cover != "" {
		out["cover"] = p.Cover
	}
	if v.Author() {
		if p.Reveal != nil {
			out["reveal"] = p.Reveal
		}
		out["hiddenBlocks"] = []any{}
	} else {
		out["hiddenBlocks"] = len(res.HiddenBlocks)
	}
	return out, nil
}

func (r *WorldRepo) View(ref string, v Viewer, continuity string, hasCont bool) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.view(ref, v, continuity, hasCont)
}

// Edge is a relation edge in API responses.
type Edge struct {
	ID       string           `json:"id"`
	From     string           `json:"from"`
	To       string           `json:"to"`
	Kind     string           `json:"kind"`
	Label    string           `json:"label,omitempty"`
	Origin   string           `json:"origin"`
	TimeSpan *shared.TimeSpan `json:"timeSpan,omitempty"`
}

type graphNode struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Slug   string `json:"slug"`
	Type   string `json:"type"`
	Degree *int   `json:"degree,omitempty"`
}

func appliesTo(p *shared.Page, continuity string) bool {
	return continuity == "" || p.AppliesTo.Includes(continuity)
}

// relationsData: derived (relation fields) + explicit edges, spoiler-filtered; both endpoints must be visible.
func (r *WorldRepo) relationsData(v Viewer, continuity string) ([]graphNode, []Edge) {
	ok := func(p *shared.Page) bool { return p != nil && pageVisible(v, p) && appliesTo(p, continuity) }
	edges := map[string]Edge{}
	var order []string
	add := func(e Edge) {
		if _, seen := edges[e.ID]; !seen {
			order = append(order, e.ID)
		}
		edges[e.ID] = e
	}
	for _, p := range r.sortedPages() {
		if !ok(p) {
			continue
		}
		t := r.typeOf(p)
		if t == nil {
			continue
		}
		for _, d := range t.Fields {
			raw, has := p.Fields[d.Key]
			if d.Type != "relation" || !has {
				continue
			}
			val, hidden := resolveField(raw, continuity, v, p.ID+"."+d.Key)
			if hidden || val == nil {
				continue
			}
			vals, isArr := val.([]any)
			if !isArr {
				vals = []any{val}
			}
			for _, n := range vals {
				tp := r.resolve(jsString(n), d.RelationTo)
				if !ok(tp) || tp.ID == p.ID {
					continue
				}
				kind := d.RelationKind
				if kind == "" {
					kind = d.Key
				}
				add(Edge{ID: "f:" + p.ID + ":" + d.Key + ":" + tp.ID, From: p.ID, To: tp.ID, Kind: kind, Label: d.Label, Origin: "field"})
			}
		}
	}
	for _, rel := range r.relations() {
		rv := rel.Reveal
		if !revealOk(v, rv, "relation:"+rel.ID) {
			continue
		}
		if continuity != "" && len(rel.ContinuityIDs) > 0 && !shared.Contains(rel.ContinuityIDs, continuity) {
			continue
		}
		if !ok(r.pages[rel.FromID]) || !ok(r.pages[rel.ToID]) {
			continue
		}
		add(Edge{ID: "e:" + rel.ID, From: rel.FromID, To: rel.ToID, Kind: rel.Kind, Label: rel.Label, Origin: "explicit", TimeSpan: rel.TimeSpan})
	}
	seen := map[string]bool{}
	var nodes []graphNode
	var out []Edge
	for _, id := range order {
		e := edges[id]
		out = append(out, e)
		for _, pid := range []string{e.From, e.To} {
			if !seen[pid] {
				seen[pid] = true
				p := r.pages[pid]
				nodes = append(nodes, graphNode{ID: p.ID, Title: p.Title, Slug: p.Slug, Type: p.Type})
			}
		}
	}
	if nodes == nil {
		nodes = []graphNode{}
	}
	if out == nil {
		out = []Edge{}
	}
	return nodes, out
}

func (r *WorldRepo) Relations(v Viewer, continuity string) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, e := r.relationsData(v, continuity)
	return map[string]any{"nodes": n, "edges": e}
}

func (r *WorldRepo) SetRelations(rels []shared.Relation) ([]shared.Relation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := map[string]bool{}
	for _, rel := range rels {
		if r.pages[rel.FromID] == nil || r.pages[rel.ToID] == nil {
			return nil, badRequest("relation %s references an unknown page", rel.ID)
		}
		if seen[rel.ID] {
			return nil, badRequest("duplicate relation ids")
		}
		seen[rel.ID] = true
	}
	if err := r.relationsFile.Save(shared.RelationsFile{SchemaVersion: 1, Relations: rels}); err != nil {
		return nil, err
	}
	r.version++
	return rels, nil
}

var (
	paraSplitRe   = regexp.MustCompile(`\n{2,}`)
	paraSkipRe    = regexp.MustCompile(`^(#|\{\{|:::)`)
	macroStripRe  = regexp.MustCompile(`\{\{[^}]*\}\}`)
	markStripRe   = regexp.MustCompile("[*_`>#]")
	spaceCollapse = regexp.MustCompile(`\s+`)
)

// Card is a hover card: spoiler-filtered summary of a page.
func (r *WorldRepo) Card(ref string, v Viewer, continuity string) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.findPage(ref)
	if p == nil {
		return nil, notFound("page")
	}
	if !pageVisible(v, p) {
		return map[string]any{"hidden": true, "id": p.ID, "title": r.stubTitle(v, p)}, nil
	}
	box := buildInfobox(p, r.typeOf(p), v, continuity)
	para := ""
	for _, x := range paraSplitRe.Split(r.readerText(p, v), -1) {
		x = strings.TrimSpace(x)
		if x != "" && !paraSkipRe.MatchString(x) {
			para = x
			break
		}
	}
	ex := strings.TrimSpace(spaceCollapse.ReplaceAllString(markStripRe.ReplaceAllString(macroStripRe.ReplaceAllString(para, ""), ""), " "))
	if rr := []rune(ex); len(rr) > 220 {
		ex = string(rr[:220])
	}
	rows := box.Rows
	if len(rows) > 4 {
		rows = rows[:4]
	}
	typeName := p.Type
	if t := r.typeOf(p); t != nil {
		typeName = t.Name
	}
	out := map[string]any{"hidden": false, "id": p.ID, "title": p.Title, "slug": p.Slug, "type": p.Type, "typeName": typeName, "status": p.Status, "rows": rows, "excerpt": ex}
	if box.Image != "" {
		out["image"] = box.Image
	}
	return out, nil
}

// worldView masks spoiler-bearing structure (unreached arc names, gated tier systems) for readers.
func (r *WorldRepo) worldView(v Viewer) shared.World {
	w := r.world
	if v.Author() {
		return w
	}
	out := w
	out.Arcs = make([]shared.Arc, len(w.Arcs))
	for i, a := range w.Arcs {
		if shared.RevealSatisfied(shared.Reveal{ArcID: a.ID}, v.ctx) || w.Progress.ShowAll {
			out.Arcs[i] = a
		} else {
			out.Arcs[i] = shared.Arc{ID: a.ID, Name: "???", Order: a.Order, Ranges: map[string]shared.Range{}, Summary: ""}
		}
	}
	out.TierSystems = []shared.TierSystem{}
	for _, t := range w.TierSystems {
		if t.Reveal != nil && !revealOk(v, t.Reveal, "") {
			continue
		}
		nt := t
		nt.Tiers = []shared.Tier{}
		for _, x := range t.Tiers {
			if x.Reveal == nil || revealOk(v, x.Reveal, "") {
				nt.Tiers = append(nt.Tiers, x)
			}
		}
		out.TierSystems = append(out.TierSystems, nt)
	}
	return out
}

func (r *WorldRepo) WorldView(v Viewer) shared.World {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.worldView(v)
}

func (r *WorldRepo) SetTimeline(events []shared.TimelineEvent) ([]shared.TimelineEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.setTimeline(events)
}

func (r *WorldRepo) setTimeline(events []shared.TimelineEvent) ([]shared.TimelineEvent, error) {
	seen := map[string]bool{}
	for _, e := range events {
		if seen[e.ID] {
			return nil, badRequest("duplicate event ids")
		}
		seen[e.ID] = true
		for _, id := range e.PageIDs {
			if r.pages[id] == nil {
				return nil, badRequest("event %q references an unknown page", e.Title)
			}
		}
	}
	if err := r.timelineFile.Save(shared.TimelineFile{SchemaVersion: 1, Events: events}); err != nil {
		return nil, err
	}
	r.version++
	return events, nil
}

// ---------------------------------------------------------------- misc reads

func (r *WorldRepo) Raw(ref string) (shared.Page, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.findPage(ref)
	if p == nil {
		return shared.Page{}, notFound("page")
	}
	return *p, nil
}

// Preview renders unsaved Markdown (author view) for the editor.
func (r *WorldRepo) Preview(body, pageID, continuity string) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := nowISO()
	p := shared.Page{PageMeta: shared.PageMeta{ID: "preview", Type: "concept", Title: "Preview", Slug: "preview", Aliases: []string{}, Status: "draft", Tags: []string{}, Categories: []string{}, Fields: map[string]any{}, AppliesTo: shared.AllContinuities(), CreatedAt: now, UpdatedAt: now}}
	if base := r.pages[pageID]; pageID != "" && base != nil {
		p = *base
	}
	p.Body = body
	v := r.viewer(ViewerQuery{Mode: "author"})
	o := r.renderOpts(v, &p, continuity, 0)
	o.Infobox = func() (string, bool) { return "", true }
	res := wikisyntax.Render(body, o)
	return map[string]any{"html": res.HTML, "headings": res.Headings, "claims": res.Claims}
}

type listItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug"`
	Type      string    `json:"type,omitempty"`
	Status    string    `json:"status,omitempty"`
	Tags      *[]string `json:"tags,omitempty"`
	Aliases   *[]string `json:"aliases,omitempty"`
	UpdatedAt string    `json:"updatedAt,omitempty"`
	Hidden    bool      `json:"hidden"`
	Folder    string    `json:"folder,omitempty"`
	Icon      string    `json:"icon,omitempty"`
	Cover     string    `json:"cover,omitempty"`
}

// ListFilter is the query of GET /pages.
type ListFilter struct {
	Type, Tag, Category, Status, Sort, Order, Cont string
	Offset, Limit                                  int
}

func (r *WorldRepo) List(v Viewer, f ListFilter) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var items []*shared.Page
	for _, p := range r.sortedPages() {
		if f.Type != "" && p.Type != f.Type || f.Tag != "" && !shared.Contains(p.Tags, f.Tag) || f.Status != "" && p.Status != f.Status {
			continue
		}
		if f.Category != "" {
			hit := false
			for _, c := range r.categoriesOf(p) {
				hit = hit || shared.TitleKey(c) == shared.TitleKey(f.Category)
			}
			if !hit {
				continue
			}
		}
		if f.Cont != "" && !p.AppliesTo.Includes(f.Cont) {
			continue
		}
		items = append(items, p)
	}
	type keyed struct {
		p   *shared.Page
		key string
	}
	ks := make([]keyed, len(items))
	for i, p := range items {
		k := strings.ToLower(p.Title)
		switch f.Sort {
		case "updated":
			k = p.UpdatedAt
		case "created":
			k = p.CreatedAt
		}
		ks[i] = keyed{p, k}
	}
	sort.SliceStable(ks, func(i, j int) bool { return ks[i].key < ks[j].key })
	for i := range ks {
		items[i] = ks[i].p
	}
	if f.Order == "desc" {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	total := len(items)
	limit := f.Limit
	if limit == 0 {
		limit = 100
	}
	start := min(f.Offset, total)
	end := min(start+limit, total)
	out := []listItem{}
	for _, p := range items[start:end] {
		if pageVisible(v, p) {
			out = append(out, listItem{ID: p.ID, Title: p.Title, Slug: p.Slug, Type: p.Type, Status: p.Status, Tags: ptr(nonNil(p.Tags)), Aliases: ptr(nonNil(p.Aliases)), UpdatedAt: p.UpdatedAt, Folder: p.Folder, Icon: p.Icon, Cover: p.Cover})
		} else {
			slug := p.Slug
			if v.HideTitles {
				slug = p.ID
			}
			out = append(out, listItem{ID: p.ID, Title: r.stubTitle(v, p), Slug: slug, Hidden: true})
		}
	}
	return map[string]any{"total": total, "items": out}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (r *WorldRepo) Categories(v Viewer) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	counts := map[string]int{}
	for _, p := range r.pages {
		if pageVisible(v, p) {
			for _, c := range r.categoriesOf(p) {
				counts[c]++
			}
		}
	}
	names := make([]string, 0, len(counts))
	for n := range counts {
		names = append(names, n)
	}
	sort.SliceStable(names, func(i, j int) bool { return localeLess(names[i], names[j]) })
	out := []map[string]any{}
	for _, n := range names {
		out = append(out, map[string]any{"name": n, "count": counts[n]})
	}
	return out
}

// Backlinks: pages linking here. Reader mode: only visible sources and links in visible content.
func (r *WorldRepo) Backlinks(ref string, v Viewer) ([]crumb, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	target := r.findPage(ref)
	if target == nil {
		return nil, notFound("page")
	}
	out := []crumb{}
	if !pageVisible(v, target) {
		return out, nil
	}
	var froms []*shared.Page
	for fromID := range r.inbound()[target.ID] {
		froms = append(froms, r.pages[fromID])
	}
	sort.Slice(froms, func(i, j int) bool { return r.ord[froms[i].ID] < r.ord[froms[j].ID] })
	for _, from := range froms {
		if !pageVisible(v, from) {
			continue
		}
		if !v.Author() {
			red := wikisyntax.Redact(from.Body, wikisyntax.RedactOptions{HideDm: v.Player, IsRevealed: func(rv shared.Reveal, key string) bool { return revealOk(v, &rv, from.ID+":"+key) }})
			names := r.computeLinkNames(from, red, func(k string, raw any) bool { _, h := resolveField(raw, "", v, from.ID+"."+k); return h })
			hit := false
			for _, l := range names {
				if t := r.resolve(l.name, l.typ); t != nil && t.ID == target.ID {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
		}
		out = append(out, brief(from))
	}
	sort.SliceStable(out, func(i, j int) bool { return localeLess(out[i].Title, out[j].Title) })
	return out, nil
}

// ---------------------------------------------------------------- search

// readerText is the spoiler-filtered body with links flattened to display text (hidden targets masked).
func (r *WorldRepo) readerText(p *shared.Page, v Viewer) string {
	red := wikisyntax.Redact(p.Body, wikisyntax.RedactOptions{HideDm: v.Player, IsRevealed: func(rv shared.Reveal, k string) bool { return revealOk(v, &rv, p.ID+":"+k) }})
	res := r.resolverFor(v)
	var b strings.Builder
	pos := 0
	for _, l := range wikisyntax.ExtractLinks(red) {
		rr := res(l)
		shown := ""
		switch {
		case rr.Hidden:
			shown = rr.Title
			if shown == "" {
				shown = "???"
			}
		case l.HasLbl:
			shown = l.Label
		case l.Name != "":
			shown = l.Name
		default:
			shown = l.Section
		}
		b.WriteString(red[pos:l.Start])
		b.WriteString(shown)
		pos = l.End
	}
	b.WriteString(red[pos:])
	return b.String()
}

// readerIndex is rebuilt only when visibility inputs change; edits update it incrementally.
func (r *WorldRepo) readerIndex(v Viewer) *SearchIndex {
	key := "reader"
	if v.Player {
		key = "player"
	}
	if v.HideTitles {
		key += ":h"
	} else {
		key += ":s"
	}
	stamp := fmt.Sprintf("%d:%d", r.progressVer, r.visVersion)
	add := func(idx *SearchIndex, p *shared.Page) {
		if pageVisible(v, p) {
			idx.Upsert(r.searchDoc(p, r.readerText(p, v)))
		} else {
			idx.Remove(p.ID)
		}
	}
	if hit := r.readerIdx[key]; hit != nil && hit.stamp == stamp {
		if hit.seq == r.seq {
			return hit.idx
		}
		if len(r.changeLog) > 0 && r.changeLog[0][0].(int) <= hit.seq+1 {
			done := map[string]bool{}
			for _, c := range r.changeLog {
				if c[0].(int) <= hit.seq {
					continue
				}
				id := c[1].(string)
				if done[id] {
					continue
				}
				done[id] = true
				if p := r.pages[id]; p != nil {
					add(hit.idx, p)
				} else {
					hit.idx.Remove(id)
				}
			}
			hit.seq = r.seq
			return hit.idx
		}
	}
	idx := NewSearchIndex()
	for _, p := range r.pages {
		if pageVisible(v, p) {
			add(idx, p)
		}
	}
	r.readerIdx[key] = &readerIdx{stamp: stamp, idx: idx, seq: r.seq}
	return idx
}

type searchResult struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Slug    string  `json:"slug"`
	Type    string  `json:"type"`
	Score   float64 `json:"score"`
	Snippet string  `json:"snippet"`
}

func (r *WorldRepo) SearchPages(q string, v Viewer, limit int) []searchResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit == 0 {
		limit = 25
	}
	idx := r.search
	if !v.Author() {
		idx = r.readerIndex(v)
	}
	out := []searchResult{}
	for _, h := range idx.Search(q, limit) {
		p := r.pages[h.ID]
		if p == nil {
			continue
		}
		body := p.Body
		if !v.Author() {
			body = r.readerText(p, v)
		}
		score := h.Score
		if math.IsNaN(score) {
			score = 0
		}
		out = append(out, searchResult{ID: p.ID, Title: p.Title, Slug: p.Slug, Type: p.Type, Score: score, Snippet: Snippet(body, q)})
	}
	return out
}

type suggestion struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Slug  string `json:"slug"`
	Type  string `json:"type"`
	Alias string `json:"alias,omitempty"`
}

// Suggest powers quick-open and [[ autocomplete: title/alias substring matches (visible pages only).
func (r *WorldRepo) Suggest(prefix string, v Viewer, limit int) []suggestion {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit == 0 {
		limit = 10
	}
	k := shared.TitleKey(prefix)
	out := []suggestion{}
	for _, p := range r.sortedPages() {
		if !pageVisible(v, p) {
			continue
		}
		if strings.Contains(shared.TitleKey(p.Title), k) {
			out = append(out, suggestion{ID: p.ID, Title: p.Title, Slug: p.Slug, Type: p.Type})
		} else {
			for _, a := range p.Aliases {
				if strings.Contains(shared.TitleKey(a), k) {
					out = append(out, suggestion{ID: p.ID, Title: p.Title, Slug: p.Slug, Type: p.Type, Alias: a})
					break
				}
			}
		}
		if len(out) >= limit*4 {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ai, aj := strings.HasPrefix(shared.TitleKey(out[i].Title), k), strings.HasPrefix(shared.TitleKey(out[j].Title), k)
		if ai != aj {
			return ai
		}
		return localeLess(out[i].Title, out[j].Title)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func ptr[T any](v T) *T { return &v }
