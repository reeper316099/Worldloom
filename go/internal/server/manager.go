package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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
)

// Settings is config/settings.json (app-wide preferences).
type Settings struct {
	SchemaVersion   float64      `json:"schemaVersion"`
	Theme           string       `json:"theme"`
	Density         string       `json:"density"`
	HideTitles      bool         `json:"hideTitles"`
	BlurStrength    float64      `json:"blurStrength"`
	HideImages      bool         `json:"hideImages"`
	DeviceID        string       `json:"deviceId"`
	AutoLockMinutes float64      `json:"autoLockMinutes"`
	VimMode         bool         `json:"vimMode"`
	Integrations    Integrations `json:"integrations"`
}

type Integrations struct {
	Lorekeeper LorekeeperConfig `json:"lorekeeper"`
}

func DefaultSettings() Settings {
	return Settings{SchemaVersion: 1, Theme: "dark", Density: "comfortable", BlurStrength: 8, HideImages: true,
		Integrations: Integrations{Lorekeeper: DefaultLorekeeper}}
}

// UnmarshalJSON starts from the defaults so absent keys keep them (zod .default semantics).
func (s *Settings) UnmarshalJSON(b []byte) error {
	type alias Settings
	a := alias(DefaultSettings())
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	*s = Settings(a)
	return nil
}

func (s *Settings) Normalize() {}

func (s *Settings) Validate() error {
	verr := func(p, m string) error { return &shared.ValidationError{Path: p, Message: m} }
	switch {
	case s.Theme != "dark" && s.Theme != "light" && s.Theme != "system":
		return verr("theme", "Invalid enum value. Expected 'dark' | 'light' | 'system', received '"+s.Theme+"'")
	case s.Density != "comfortable" && s.Density != "compact":
		return verr("density", "Invalid enum value. Expected 'comfortable' | 'compact', received '"+s.Density+"'")
	case s.BlurStrength < 0 || s.BlurStrength > 40:
		return verr("blurStrength", "out of range")
	case s.AutoLockMinutes < 0 || s.AutoLockMinutes > 1440 || s.AutoLockMinutes != math.Trunc(s.AutoLockMinutes):
		return verr("autoLockMinutes", "expected an integer from 0 to 1440")
	}
	return nil
}

// DefaultDataDir is the per-OS application data folder (WORLDLOOM_DATA_DIR overrides it).
func DefaultDataDir() string {
	if d := os.Getenv(shared.DataDirEnv); d != "" {
		abs, _ := filepath.Abs(d)
		return abs
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if a := os.Getenv("APPDATA"); a != "" {
			return filepath.Join(a, shared.AppName)
		}
		return filepath.Join(home, "AppData", "Roaming", shared.AppName)
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", shared.AppName)
	}
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, shared.AppName)
	}
	return filepath.Join(home, ".config", shared.AppName)
}

var worldSlugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type failState struct {
	n     int
	until time.Time
}

// WorldManager owns the data folder: settings, every world repo, encryption keys and live events.
type WorldManager struct {
	DataDir    string
	StarterDir string
	repoOpts   RepoOptions
	autoLock   time.Duration // test override; 0 = use settings

	Settings *jsonstore.JSONFile[Settings]
	folders  *jsonstore.JSONFile[FoldersFile]
	folderMu sync.Mutex

	mu       sync.Mutex
	openMu   map[string]*sync.Mutex
	repos    map[string]*WorldRepo
	keys     map[string][]byte // unlocked data keys (memory only)
	lastUse  map[string]time.Time
	failed   map[string]failState
	subs     map[int]func(map[string]any)
	nextSub  int
	stop     chan struct{}
	stopOnce sync.Once
}

func NewWorldManager(dataDir string, repoOpts RepoOptions, starterDir string) *WorldManager {
	m := &WorldManager{DataDir: dataDir, StarterDir: starterDir, repoOpts: repoOpts,
		openMu: map[string]*sync.Mutex{}, repos: map[string]*WorldRepo{}, keys: map[string][]byte{}, lastUse: map[string]time.Time{},
		failed: map[string]failState{}, subs: map[int]func(map[string]any){}, stop: make(chan struct{})}
	m.Settings = jsonstore.NewJSONFile(filepath.Join(dataDir, "config", "settings.json"), jsonstore.Options[Settings]{
		Decode: shared.Decode[Settings], Version: 1, Defaults: DefaultSettings, BackupDir: filepath.Join(dataDir, "backups", "files", "config")})
	return m
}

// SetAutoLockForTests overrides the idle auto-lock interval.
func (m *WorldManager) SetAutoLockForTests(d time.Duration) { m.autoLock = d }

func (m *WorldManager) worldsDir() string { return filepath.Join(m.DataDir, "worlds") }

func (m *WorldManager) Init(launchBackup bool) error {
	if err := os.MkdirAll(m.worldsDir(), 0o755); err != nil {
		return err
	}
	if _, err := m.Settings.Load(); err != nil {
		return err
	}
	if s := m.CurrentSettings(); s.DeviceID == "" {
		s.DeviceID = randHex(8)
		if err := m.Settings.Save(s); err != nil {
			return err
		}
	}
	if err := m.initFolders(); err != nil {
		return err
	}
	go m.autoLockLoop()
	if launchBackup { // off the startup path and delayed, so it never competes with opening the first world
		go func() {
			select {
			case <-m.stop:
				return
			case <-time.After(20 * time.Second):
			}
			_, _ = jsonstore.ZipBackup(m.worldsDir(), filepath.Join(m.DataDir, "backups", "launch"), jsonstore.ZipOptions{MinAge: 6 * time.Hour, Reason: "launch"})
		}()
	}
	return nil
}

func (m *WorldManager) CurrentSettings() Settings {
	if s := m.Settings.Get(); s != nil {
		return *s
	}
	return DefaultSettings()
}

// Subscribe registers a live-event listener; the returned func unsubscribes.
func (m *WorldManager) Subscribe(fn func(map[string]any)) func() {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.nextSub
	m.nextSub++
	m.subs[id] = fn
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.subs, id)
	}
}

func (m *WorldManager) Emit(e map[string]any) {
	m.mu.Lock()
	subs := make([]func(map[string]any), 0, len(m.subs))
	for _, s := range m.subs {
		subs = append(subs, s)
	}
	m.mu.Unlock()
	for _, s := range subs {
		s(e)
	}
}

func (m *WorldManager) Slugs() []string {
	var out []string
	ents, _ := os.ReadDir(m.worldsDir())
	for _, e := range ents {
		if e.IsDir() {
			if _, err := os.Stat(filepath.Join(m.worldsDir(), e.Name(), "world.json")); err == nil {
				out = append(out, e.Name())
			}
		}
	}
	sort.Strings(out)
	return out
}

func (m *WorldManager) slugLock(slug string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.openMu[slug]
	if l == nil {
		l = &sync.Mutex{}
		m.openMu[slug] = l
	}
	return l
}

// Get returns the one repo per world (concurrent first opens share a single load).
func (m *WorldManager) Get(slug string) (*WorldRepo, error) {
	if !worldSlugRe.MatchString(slug) {
		return nil, notFound("world")
	}
	m.mu.Lock()
	if hit := m.repos[slug]; hit != nil {
		m.lastUse[slug] = time.Now()
		m.mu.Unlock()
		return hit, nil
	}
	m.mu.Unlock()
	l := m.slugLock(slug)
	l.Lock()
	defer l.Unlock()
	m.mu.Lock()
	if hit := m.repos[slug]; hit != nil {
		m.mu.Unlock()
		return hit, nil
	}
	key := m.keys[slug]
	m.mu.Unlock()
	dir := filepath.Join(m.worldsDir(), slug)
	if _, err := os.Stat(filepath.Join(dir, "world.json")); err != nil {
		return nil, notFound("world")
	}
	meta, err := readCryptoMeta(dir)
	if err != nil {
		return nil, err
	}
	opts := m.repoOpts
	if meta != nil {
		if key == nil {
			return nil, &APIError{Status: 423, Code: "locked", Message: "This world is locked. Unlock it with its passphrase."}
		}
		if opts.Codec, err = jsonstore.NewAESCodec(key); err != nil {
			return nil, err
		}
	}
	repo, err := OpenRepo(dir, opts)
	if err != nil {
		return nil, err
	}
	repo.OnEvent = func(e map[string]any) {
		out := map[string]any{"world": slug}
		for k, v := range e {
			out[k] = v
		}
		go m.Emit(out) // never call listeners while the repo lock is held
	}
	m.mu.Lock()
	m.repos[slug] = repo
	m.lastUse[slug] = time.Now()
	m.mu.Unlock()
	return repo, nil
}

type WorldSummary struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Accent       string   `json:"accent"`
	Skin         string   `json:"skin,omitempty"`
	EmblemShape  string   `json:"emblemShape,omitempty"`
	EmblemGlyph  string   `json:"emblemGlyph,omitempty"`
	Cover        string   `json:"cover,omitempty"`
	Icon         string   `json:"icon,omitempty"`
	Category     string   `json:"category,omitempty"`
	Tags         []string `json:"tags"`
	PageCount    int      `json:"pageCount"`
	Completeness *int     `json:"completeness,omitempty"` // nil until the world has been opened once
	CreatedAt    string   `json:"createdAt"`
	LastEdited   string   `json:"lastEdited"`
	Encrypted    bool     `json:"encrypted"`
	Locked       bool     `json:"locked"`
	Folder       string   `json:"folder,omitempty"`
	SizeBytes    int64    `json:"sizeBytes"`   // the world's own folder on disk
	BackupBytes  int64    `json:"backupBytes"` // backup copies kept for this world
}

func (m *WorldManager) hasKey(slug string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.keys[slug] != nil
}

// Summaries lists every world for the library. Worlds are not opened here (see summaries.go).
func (m *WorldManager) Summaries() ([]WorldSummary, error) {
	out := []WorldSummary{}
	cache, kept := m.readSummaryCache(), map[string]cachedSummary{}
	for _, s := range m.Slugs() {
		dir := filepath.Join(m.worldsDir(), s)
		cm, _ := readCryptoMeta(dir)
		if cm != nil && !m.hasKey(s) {
			// category and tags live inside the encrypted world.json, so a locked world shows none
			zero := 0
			out = append(out, WorldSummary{Slug: s, Name: cm.Label, Accent: "#7c5cff", Tags: []string{}, Completeness: &zero, Encrypted: true, Locked: true, Folder: m.folderOf(s)})
			continue
		}
		r := m.openRepo(s)
		if r == nil && cm == nil {
			if sum, ok := m.closedSummary(s, m.folderOf(s), cache); ok {
				out = append(out, sum)
				if c, ok := cache[s]; ok {
					kept[s] = c
				}
				continue
			}
		}
		if r == nil {
			var err error
			if r, err = m.Get(s); err != nil {
				return nil, err
			}
		}
		sum := r.summary(s, cm != nil, m.folderOf(s))
		out = append(out, sum)
		if cm == nil { // nothing about an encrypted world is written outside it
			kept[s] = remember(dir, sum)
		}
	}
	m.writeSummaryCache(kept)
	for i := range out {
		m.measure(&out[i])
	}
	return out, nil
}

func (r *WorldRepo) summary(slug string, encrypted bool, folder string) WorldSummary {
	done := r.Health()["completeness"].(int)
	r.mu.Lock()
	defer r.mu.Unlock()
	last := r.world.CreatedAt
	for _, p := range r.pages {
		if p.UpdatedAt > last {
			last = p.UpdatedAt
		}
	}
	return WorldSummary{Slug: slug, Name: r.world.Name, Description: r.world.Description, Accent: r.world.Accent, Cover: r.world.Cover,
		Skin: r.world.Skin, EmblemShape: r.world.EmblemShape, EmblemGlyph: r.world.EmblemGlyph,
		Icon: r.world.Icon, Category: r.world.Category, Tags: nonNil(r.world.Tags),
		PageCount: len(r.pages), Completeness: &done, CreatedAt: r.world.CreatedAt, LastEdited: last, Encrypted: encrypted, Folder: folder}
}

// CreateWorldInput is the body of POST /worlds.
type CreateWorldInput struct {
	Pack         string              `json:"pack"`
	Name         string              `json:"name"`
	Slug         string              `json:"slug"`
	Description  string              `json:"description"`
	Accent       string              `json:"accent"`
	Skin         string              `json:"skin"`
	EmblemShape  string              `json:"emblemShape"`
	EmblemGlyph  string              `json:"emblemGlyph"`
	Continuities []shared.Continuity `json:"continuities"`
	Sources      []shared.Source     `json:"sources"`
	Folder       string              `json:"folder"`
	Icon         string              `json:"icon"`
	Category     string              `json:"category"`
	Tags         []string            `json:"tags"`
}

func (m *WorldManager) Create(in CreateWorldInput) (*WorldRepo, error) {
	base := in.Slug
	if base == "" {
		base = shared.Slugify(in.Name)
	}
	existing := map[string]bool{}
	for _, s := range m.Slugs() {
		existing[s] = true
	}
	if in.Slug != "" && existing[base] {
		return nil, conflict("world %q already exists", base)
	}
	slug := base
	for i := 2; existing[slug]; i++ {
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	conts := in.Continuities
	if len(conts) == 0 {
		conts = []shared.Continuity{{ID: "canon", Name: "Canon", Color: "#7c5cff", Order: 0, IsPrimary: true}}
	}
	accent := in.Accent
	if accent == "" {
		accent = "#7c5cff"
	}
	sources := in.Sources
	if sources == nil {
		sources = []shared.Source{}
	}
	if err := shared.CheckLook(in.Skin, in.EmblemShape, in.EmblemGlyph); err != nil {
		return nil, err
	}
	raw := jsonCompact(map[string]any{"skin": in.Skin, "emblemShape": in.EmblemShape, "emblemGlyph": in.EmblemGlyph, "icon": in.Icon, "category": strings.TrimSpace(in.Category), "tags": shared.CleanTags(in.Tags), "name": in.Name, "slug": slug, "description": in.Description, "accent": accent, "createdAt": nowISO(), "continuities": conts, "sources": sources})
	world, err := shared.Decode[shared.World]([]byte(raw))
	if err != nil {
		return nil, badRequest("%s", err.Error())
	}
	dir := filepath.Join(m.worldsDir(), slug)
	wf := jsonstore.NewJSONFile(filepath.Join(dir, "world.json"), jsonstore.Options[shared.World]{Decode: shared.Decode[shared.World], Version: 1})
	if err := wf.Save(world); err != nil {
		return nil, err
	}
	repo, err := m.Get(slug)
	if err != nil {
		return nil, err
	}
	if in.Pack != "" {
		pack, ok := BuiltinPacks[in.Pack]
		if !ok {
			return nil, badRequest("unknown type pack %q", in.Pack)
		}
		if err := repo.SetTypes(pack.Types); err != nil {
			return nil, err
		}
	}
	if in.Folder != "" {
		if err := m.MoveWorld(slug, in.Folder); err != nil {
			return nil, err
		}
	}
	return repo, nil
}

// ImportBackup creates a new world from a Worldloom JSON backup or sync bundle.
func (m *WorldManager) ImportBackup(raw json.RawMessage, name string) (*WorldRepo, error) {
	var b struct {
		Format    string            `json:"format"`
		Version   int               `json:"version"`
		World     map[string]any    `json:"world"`
		Types     json.RawMessage   `json:"types"`
		Pages     []json.RawMessage `json:"pages"`
		Relations json.RawMessage   `json:"relations"`
		Timeline  json.RawMessage   `json:"timeline"`
		Origin    *struct {
			WorldID string `json:"worldId"`
		} `json:"origin"`
	}
	if json.Unmarshal(raw, &b) != nil || (b.Format != "worldloom-backup" && b.Format != "worldloom-bundle") || b.Version != 1 {
		return nil, badRequest("not a Worldloom backup (format/version mismatch)")
	}
	wm := b.World
	if wm == nil {
		wm = map[string]any{}
	}
	wm["slug"], wm["createdAt"] = "imported", nowISO()
	w, err := shared.Decode[shared.World]([]byte(jsonCompact(wm)))
	if err != nil {
		return nil, badRequest("backup world config is invalid: %s", err.Error())
	}
	if name == "" {
		name = w.Name + " (imported)"
	}
	repo, err := m.Create(CreateWorldInput{Name: name, Description: w.Description, Accent: w.Accent, Icon: w.Icon, Category: w.Category, Tags: w.Tags, Continuities: w.Continuities, Sources: w.Sources})
	if err != nil {
		return nil, err
	}
	fail := func(e error) (*WorldRepo, error) {
		_ = m.Remove(repo.Slug())
		msg := e.Error()
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, badRequest("backup could not be imported: %s", msg)
	}
	if _, err := repo.UpdateWorld(func(x *shared.World) error {
		x.Arcs, x.TierSystems, x.Theme, x.Progress = w.Arcs, w.TierSystems, w.Theme, w.Progress
		if shared.CheckLook(w.Skin, w.EmblemShape, w.EmblemGlyph) == nil {
			x.Skin, x.EmblemShape, x.EmblemGlyph = w.Skin, w.EmblemShape, w.EmblemGlyph
		}
		if w.SyncID != "" {
			x.SyncID = w.SyncID
		}
		return nil
	}); err != nil {
		return fail(err)
	}
	typesRaw := b.Types
	if len(typesRaw) == 0 {
		typesRaw = []byte("null")
	}
	tf, err := shared.Decode[shared.EntityTypesFile]([]byte(`{"types":` + string(typesRaw) + `}`))
	if err != nil {
		return fail(err)
	}
	if err := repo.SetTypes(tf.Types); err != nil {
		return fail(err)
	}
	var pages []shared.Page
	for _, pr := range b.Pages {
		var p shared.Page
		if err := json.Unmarshal(pr, &p); err != nil {
			return fail(err)
		}
		pages = append(pages, p)
	}
	if err := repo.RestorePages(pages); err != nil {
		return fail(err)
	}
	or := func(x json.RawMessage) string {
		if len(x) == 0 || string(x) == "null" {
			return "[]"
		}
		return string(x)
	}
	rf, err := shared.Decode[shared.RelationsFile]([]byte(`{"relations":` + or(b.Relations) + `}`))
	if err != nil {
		return fail(err)
	}
	if _, err := repo.SetRelations(rf.Relations); err != nil {
		return fail(err)
	}
	tl, err := shared.Decode[shared.TimelineFile]([]byte(`{"events":` + or(b.Timeline) + `}`))
	if err != nil {
		return fail(err)
	}
	if _, err := repo.SetTimeline(tl.Events); err != nil {
		return fail(err)
	}
	if b.Format == "worldloom-bundle" && b.Origin != nil && b.Origin.WorldID != "" {
		if err := repo.MarkSynced("bundle:" + b.Origin.WorldID); err != nil { // shared starting point for later merges
			return fail(err)
		}
	}
	return repo, nil
}

// JoinFromFolder creates a new world from a shared sync file (first-time setup on a second machine).
func (m *WorldManager) JoinFromFolder(folder, file, passphrase, name string) (*WorldRepo, error) {
	b, err := ReadSyncFile(folder, file, passphrase)
	if err != nil {
		return nil, err
	}
	repo, err := m.ImportBackup(json.RawMessage(jsonCompact(b)), name)
	if err != nil {
		return nil, err
	}
	return repo, repo.MarkSynced("folder:" + filepath.Clean(folder))
}

func (m *WorldManager) Starters() []starterInfo { return listStarters(m.StarterDir) }

func (m *WorldManager) InstallStarter(id string) (*WorldRepo, error) {
	taken := map[string]bool{}
	for _, s := range m.Slugs() {
		taken[s] = true
	}
	slug, err := installStarter(m.StarterDir, id, m.worldsDir(), taken)
	if err != nil {
		return nil, err
	}
	return m.Get(slug)
}

func (m *WorldManager) dropRepo(slug string) {
	m.mu.Lock()
	r := m.repos[slug]
	delete(m.repos, slug)
	m.mu.Unlock()
	if r != nil {
		_ = r.Close()
	}
}

func (m *WorldManager) Remove(slug string) error {
	dir, err := m.dirOf(slug)
	if err != nil {
		return err
	}
	meta, _ := readCryptoMeta(dir)
	if meta != nil && !m.hasKey(slug) {
		m.forgetFolder(slug)
		return os.RemoveAll(dir) // locked: nothing readable to back up (files are already encrypted)
	}
	repo, err := m.Get(slug)
	if err != nil {
		return err
	}
	if repo.Backup("pre-world-delete") == "" {
		return errors.New("could not write the backup, so the world was not deleted")
	}
	m.dropRepo(slug)
	m.mu.Lock()
	delete(m.keys, slug)
	m.mu.Unlock()
	m.forgetFolder(slug)
	return os.RemoveAll(dir)
}

// ---------------------------------------------------------------- encryption

func (m *WorldManager) dirOf(slug string) (string, error) {
	if !worldSlugRe.MatchString(slug) {
		return "", notFound("world")
	}
	return filepath.Join(m.worldsDir(), slug), nil
}

func (m *WorldManager) EncryptionStatus(slug string) (map[string]any, error) {
	dir, err := m.dirOf(slug)
	if err != nil {
		return nil, err
	}
	meta, err := readCryptoMeta(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"encrypted": meta != nil, "locked": meta != nil && !m.hasKey(slug)}
	if meta != nil {
		out["state"], out["label"] = meta.State, meta.Label
	}
	return out, nil
}

func (m *WorldManager) verify(slug, pass string) (*CryptoMeta, []byte, error) {
	dir, err := m.dirOf(slug)
	if err != nil {
		return nil, nil, err
	}
	meta, err := readCryptoMeta(dir)
	if err != nil {
		return nil, nil, err
	}
	if meta == nil {
		return nil, nil, badRequest("this world is not encrypted")
	}
	m.mu.Lock()
	f := m.failed[slug]
	m.mu.Unlock()
	if wait := time.Until(f.until); wait > 0 {
		return nil, nil, &APIError{Status: 429, Code: "too_many_attempts", Message: fmt.Sprintf("Wait %ds before trying again.", int(math.Ceil(wait.Seconds())))}
	}
	key, err := unwrapKey(meta, pass)
	if err != nil {
		return nil, nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if key == nil {
		n := m.failed[slug].n + 1
		delay := math.Min(5000, 400*math.Pow(2, float64(n-1)))
		m.failed[slug] = failState{n, time.Now().Add(time.Duration(delay) * time.Millisecond)}
		return nil, nil, &APIError{Status: 401, Code: "bad_passphrase", Message: "Wrong passphrase."}
	}
	delete(m.failed, slug)
	return meta, key, nil
}

func (m *WorldManager) Unlock(slug, pass string) (*WorldRepo, error) {
	meta, key, err := m.verify(slug, pass)
	if err != nil {
		return nil, err
	}
	dir, _ := m.dirOf(slug)
	codec, _ := jsonstore.NewAESCodec(key)
	switch meta.State {
	case "encrypting": // finish an interrupted migration
		if _, err := convertTree(dir, codec, codec); err != nil {
			return nil, err
		}
	case "decrypting":
		if _, err := convertTree(dir, nil, codec); err != nil {
			return nil, err
		}
		_ = os.Remove(filepath.Join(dir, CryptoFile))
		m.mu.Lock()
		delete(m.keys, slug)
		m.mu.Unlock()
		return m.Get(slug)
	}
	m.mu.Lock()
	m.keys[slug] = key
	m.mu.Unlock()
	if meta.State != "ready" {
		meta.State = "ready"
		if err := writeCryptoMeta(dir, *meta); err != nil {
			return nil, err
		}
	}
	return m.Get(slug)
}

func (m *WorldManager) Lock(slug string) error {
	dir, err := m.dirOf(slug)
	if err != nil {
		return err
	}
	if meta, _ := readCryptoMeta(dir); meta == nil {
		return badRequest("this world is not encrypted")
	}
	m.dropRepo(slug)
	m.mu.Lock()
	delete(m.keys, slug)
	m.mu.Unlock()
	m.Emit(map[string]any{"world": slug, "type": "locked"})
	return nil
}

func (m *WorldManager) EnableEncryption(slug, pass, label string, purgeBackups bool) (map[string]any, error) {
	if len([]rune(pass)) < 8 {
		return nil, badRequest("Use a passphrase of at least 8 characters.")
	}
	dir, err := m.dirOf(slug)
	if err != nil {
		return nil, err
	}
	if meta, _ := readCryptoMeta(dir); meta != nil {
		return nil, conflict("this world is already encrypted")
	}
	if _, err := m.Get(slug); err != nil { // must exist and be readable
		return nil, err
	}
	if bad := pageProblems(dir); len(bad) > 0 {
		list := strings.Join(bad[:min(len(bad), 3)], "; ")
		if len(bad) > 3 {
			list += fmt.Sprintf("; and %d more", len(bad)-3)
		}
		return nil, badRequest("%s", "Nothing was changed. Fix or move these page files, then encrypt: "+list)
	}
	m.dropRepo(slug)
	dataKey := make([]byte, 32)
	_, _ = rand.Read(dataKey)
	kdf := newKDF(32768)
	wrapped, err := wrapKey(dataKey, pass, kdf)
	if err != nil {
		return nil, err
	}
	if label = strings.TrimSpace(label); label == "" {
		label = "Encrypted world"
	}
	meta := CryptoMeta{Format: "worldloom-crypto", Version: 1, Label: label, State: "encrypting", KDF: kdf, Wrapped: wrapped}
	if err := writeCryptoMeta(dir, meta); err != nil { // first: a crash mid-way leaves a recoverable marker
		return nil, err
	}
	codec, _ := jsonstore.NewAESCodec(dataKey)
	if _, err := convertTree(dir, codec, nil); err != nil {
		return nil, err
	}
	meta.State = "ready"
	if err := writeCryptoMeta(dir, meta); err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.keys[slug] = dataKey
	m.mu.Unlock()
	purged := 0
	if purgeBackups {
		// automatic launch backups may hold an unencrypted copy of every world as it was before encryption
		for _, d := range []string{filepath.Join(m.DataDir, "backups", slug), filepath.Join(m.DataDir, "backups", "files", slug), filepath.Join(m.DataDir, "backups", "launch")} {
			if ents, err := os.ReadDir(d); err == nil {
				purged += len(ents)
			}
			_ = os.RemoveAll(d)
		}
	}
	if _, err := m.Get(slug); err != nil {
		return nil, err
	}
	return map[string]any{"encrypted": true, "purgedBackups": purged}, nil
}

func (m *WorldManager) DisableEncryption(slug, pass string) (map[string]any, error) {
	meta, key, err := m.verify(slug, pass)
	if err != nil {
		return nil, err
	}
	dir, _ := m.dirOf(slug)
	m.dropRepo(slug)
	meta.State = "decrypting"
	if err := writeCryptoMeta(dir, *meta); err != nil {
		return nil, err
	}
	codec, _ := jsonstore.NewAESCodec(key)
	if _, err := convertTree(dir, nil, codec); err != nil {
		return nil, err
	}
	_ = os.Remove(filepath.Join(dir, CryptoFile))
	m.mu.Lock()
	delete(m.keys, slug)
	m.mu.Unlock()
	if _, err := m.Get(slug); err != nil {
		return nil, err
	}
	return map[string]any{"encrypted": false}, nil
}

func (m *WorldManager) ChangePassphrase(slug, oldPass, newPass string) error {
	if len([]rune(newPass)) < 8 {
		return badRequest("Use a passphrase of at least 8 characters.")
	}
	meta, key, err := m.verify(slug, oldPass)
	if err != nil {
		return err
	}
	kdf := newKDF(32768)
	wrapped, err := wrapKey(key, newPass, kdf)
	if err != nil {
		return err
	}
	meta.KDF, meta.Wrapped = kdf, wrapped
	dir, _ := m.dirOf(slug)
	return writeCryptoMeta(dir, *meta)
}

func (m *WorldManager) autoLockLoop() {
	every := 30 * time.Second
	if m.autoLock > 0 {
		every = max(50*time.Millisecond, m.autoLock/4)
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
		}
		limit := m.autoLock
		if limit == 0 {
			limit = time.Duration(m.CurrentSettings().AutoLockMinutes) * time.Minute
		}
		if limit == 0 {
			continue
		}
		m.mu.Lock()
		var idle []string
		for slug := range m.keys {
			if time.Since(m.lastUse[slug]) > limit {
				idle = append(idle, slug)
			}
		}
		m.mu.Unlock()
		for _, s := range idle {
			_ = m.Lock(s)
		}
	}
}

// Touch marks a world as used (resets its auto-lock timer).
func (m *WorldManager) Touch(slug string) {
	m.mu.Lock()
	m.lastUse[slug] = time.Now()
	m.mu.Unlock()
}

func (m *WorldManager) Close() error {
	m.stopOnce.Do(func() { close(m.stop) })
	m.mu.Lock()
	repos := m.repos
	m.repos = map[string]*WorldRepo{}
	m.keys = map[string][]byte{}
	m.mu.Unlock()
	m.rememberOpenWorlds(repos)
	var errs []error
	for _, r := range repos {
		errs = append(errs, r.Close())
	}
	return errors.Join(errs...)
}
