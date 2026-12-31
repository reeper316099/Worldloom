package shared

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	fieldKeyRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*$`)
)

// ValidationError mirrors a zod issue: a path and a message.
type ValidationError struct {
	Path    string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Path == "" {
		return e.Message
	}
	return e.Path + ": " + e.Message
}

func verr(path, format string, a ...any) error {
	return &ValidationError{Path: path, Message: fmt.Sprintf(format, a...)}
}

func checkID(path, v string) error {
	if len(v) < 1 || len(v) > 100 {
		return verr(path, "must be 1-100 characters")
	}
	return nil
}

func checkSlug(path, v string) error {
	if !slugRe.MatchString(v) || len(v) > 120 {
		return verr(path, "invalid slug")
	}
	return nil
}

// IsSlug reports whether s is a valid slug (lowercase words joined by single hyphens).
func IsSlug(s string) bool { return slugRe.MatchString(s) && len(s) <= 120 }

// ---------------------------------------------------------------- Reveal

// Reveal is a spoiler gate: either {sourceId, at} (inclusive position in a source) or {arcId}.
type Reveal struct {
	SourceID string
	At       float64
	ArcID    string
}

func (r Reveal) IsArc() bool { return r.ArcID != "" }

func (r Reveal) MarshalJSON() ([]byte, error) {
	if r.ArcID != "" {
		return json.Marshal(map[string]any{"arcId": r.ArcID})
	}
	return json.Marshal(map[string]any{"sourceId": r.SourceID, "at": r.At})
}

func (r *Reveal) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	if raw, ok := m["sourceId"]; ok {
		if err := json.Unmarshal(raw, &r.SourceID); err != nil {
			return err
		}
		at, ok := m["at"]
		if !ok {
			return verr("at", "required")
		}
		if err := json.Unmarshal(at, &r.At); err != nil {
			return verr("at", "expected number")
		}
		return checkID("sourceId", r.SourceID)
	}
	if raw, ok := m["arcId"]; ok {
		if err := json.Unmarshal(raw, &r.ArcID); err != nil {
			return err
		}
		return checkID("arcId", r.ArcID)
	}
	return verr("", "reveal needs sourceId+at or arcId")
}

// ---------------------------------------------------------------- World config

type Continuity struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Color     string  `json:"color"`
	Order     float64 `json:"order"`
	IsPrimary bool    `json:"isPrimary"`
}

func (c *Continuity) Normalize() {
	if c.Color == "" {
		c.Color = "#888888"
	}
}

func (c *Continuity) Validate() error {
	if err := checkID("id", c.ID); err != nil {
		return err
	}
	if c.Name == "" {
		return verr("name", "required")
	}
	return nil
}

var SourceKinds = []string{"web_novel", "light_novel", "manga", "manhwa", "manhua", "anime", "game", "campaign", "video", "wiki", "other"}
var unitLabels = []string{"Chapter", "Episode", "Volume", "Session"}

type SourceUnits struct {
	Label string   `json:"label"`
	Count *float64 `json:"count,omitempty"`
}

type SourceLink struct {
	App     string `json:"app"`
	EntryID string `json:"entryId"`
	Title   string `json:"title,omitempty"`
	Field   string `json:"field"`
}

type Source struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Kind         string      `json:"kind"`
	ContinuityID string      `json:"continuityId"`
	Units        SourceUnits `json:"units"`
	URL          string      `json:"url,omitempty"`
	Notes        string      `json:"notes"`
	Link         *SourceLink `json:"link,omitempty"`
}

func (s *Source) Normalize() {
	if s.Link != nil && s.Link.Field == "" {
		s.Link.Field = "current"
	}
}

func (s *Source) Validate() error {
	if err := checkID("id", s.ID); err != nil {
		return err
	}
	if s.Name == "" {
		return verr("name", "required")
	}
	if !contains(SourceKinds, s.Kind) {
		return verr("kind", "invalid enum value %q", s.Kind)
	}
	if err := checkID("continuityId", s.ContinuityID); err != nil {
		return err
	}
	if !contains(unitLabels, s.Units.Label) {
		return verr("units.label", "invalid enum value %q", s.Units.Label)
	}
	if s.Units.Count != nil && (*s.Units.Count <= 0 || *s.Units.Count != float64(int64(*s.Units.Count))) {
		return verr("units.count", "must be a positive integer")
	}
	if s.Link != nil {
		if s.Link.App != "lorekeeper" || s.Link.EntryID == "" || (s.Link.Field != "current" && s.Link.Field != "consumedUpTo") {
			return verr("link", "invalid Lorekeeper link")
		}
	}
	return nil
}

type Range struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

type Arc struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Order   float64          `json:"order"`
	Ranges  map[string]Range `json:"ranges"`
	Summary string           `json:"summary"`
}

func (a *Arc) Normalize() {
	if a.Ranges == nil {
		a.Ranges = map[string]Range{}
	}
}

func (a *Arc) Validate() error {
	if err := checkID("id", a.ID); err != nil {
		return err
	}
	if a.Name == "" {
		return verr("name", "required")
	}
	return nil
}

type Tier struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Order       float64 `json:"order"`
	Description string  `json:"description"`
	Color       string  `json:"color,omitempty"`
	Reveal      *Reveal `json:"reveal,omitempty"`
}

type TierSystem struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Scale  string  `json:"scale"`
	Tiers  []Tier  `json:"tiers"`
	Reveal *Reveal `json:"reveal,omitempty"`
}

func (t *TierSystem) Normalize() {
	if t.Scale == "" {
		t.Scale = "ordinal"
	}
	if t.Tiers == nil {
		t.Tiers = []Tier{}
	}
}

func (t *TierSystem) Validate() error {
	if err := checkID("id", t.ID); err != nil {
		return err
	}
	if t.Name == "" {
		return verr("name", "required")
	}
	if t.Scale != "ordinal" && t.Scale != "numeric" {
		return verr("scale", "invalid enum value")
	}
	for i, tier := range t.Tiers {
		if err := checkID(fmt.Sprintf("tiers.%d.id", i), tier.ID); err != nil {
			return err
		}
	}
	return nil
}

type Progress struct {
	Sources       map[string]float64 `json:"sources"`
	ArcCheckpoint string             `json:"arcCheckpoint,omitempty"`
	ShowAll       bool               `json:"showAll"`
	Revealed      []string           `json:"revealed"`
	ImpliedFloor  string             `json:"impliedFloor"`
}

func (p *Progress) Normalize() {
	if p.Sources == nil {
		p.Sources = map[string]float64{}
	}
	if p.Revealed == nil {
		p.Revealed = []string{}
	}
	if p.ImpliedFloor == "" {
		p.ImpliedFloor = "conservative"
	}
}

func (p *Progress) Validate() error {
	if p.ImpliedFloor != "conservative" && p.ImpliedFloor != "full" {
		return verr("impliedFloor", "invalid enum value")
	}
	return nil
}

type Theme struct {
	ReadingFont string `json:"readingFont"`
}

type World struct {
	SchemaVersion float64         `json:"schemaVersion"`
	SyncID        string          `json:"syncId,omitempty"`
	Name          string          `json:"name"`
	Slug          string          `json:"slug"`
	Description   string          `json:"description"`
	Cover         string          `json:"cover,omitempty"`
	Icon          string          `json:"icon,omitempty"`     // an emoji shown on the world card
	Category      string          `json:"category,omitempty"` // what kind of world: "TV show", "Game", …
	Tags          []string        `json:"tags,omitempty"`
	Accent        string          `json:"accent"`
	Skin          string          `json:"skin,omitempty"`        // chosen look; empty picks one from the slug
	EmblemShape   string          `json:"emblemShape,omitempty"` // chosen emblem frame; empty picks one
	EmblemGlyph   string          `json:"emblemGlyph,omitempty"` // chosen emblem mark; empty picks one
	HomePage      string          `json:"homePage,omitempty"`    // page shown as the welcome text on the world home
	Featured      []string        `json:"featured,omitempty"`    // page ids pinned to the world home
	Theme         Theme           `json:"theme"`
	CreatedAt     string          `json:"createdAt"`
	Continuities  []Continuity    `json:"continuities"`
	Sources       []Source        `json:"sources"`
	Arcs          []Arc           `json:"arcs"`
	TierSystems   []TierSystem    `json:"tierSystems"`
	Calendar      json.RawMessage `json:"calendar,omitempty"`
	Progress      Progress        `json:"progress"`
}

func (w *World) Normalize() {
	if w.SchemaVersion == 0 {
		w.SchemaVersion = 1
	}
	if w.Accent == "" {
		w.Accent = "#7c5cff"
	}
	if w.Theme.ReadingFont == "" {
		w.Theme.ReadingFont = "sans"
	}
	if w.Continuities == nil {
		w.Continuities = []Continuity{}
	}
	if w.Sources == nil {
		w.Sources = []Source{}
	}
	if w.Arcs == nil {
		w.Arcs = []Arc{}
	}
	if w.TierSystems == nil {
		w.TierSystems = []TierSystem{}
	}
	for i := range w.Continuities {
		w.Continuities[i].Normalize()
	}
	for i := range w.Sources {
		w.Sources[i].Normalize()
	}
	for i := range w.Arcs {
		w.Arcs[i].Normalize()
	}
	for i := range w.TierSystems {
		w.TierSystems[i].Normalize()
	}
	w.Progress.Normalize()
}

// The looks a world can choose. They match apps/web/src/skin.ts and emblem.ts (a web test compares them).
var (
	Skins        = []string{"prime", "noir", "blueprint", "retro", "paper"}
	EmblemShapes = []string{"circle", "hex", "diamond", "squircle", "oct", "shield"}
	EmblemGlyphs = []string{"rays", "cross", "wave", "bolt", "orbit", "crescent", "leaf", "spiral"}
)

// CheckLook rejects a choice the app cannot draw. Empty means automatic.
func CheckLook(skin, shape, glyph string) error {
	for _, c := range []struct {
		field, value string
		allowed      []string
	}{{"skin", skin, Skins}, {"emblemShape", shape, EmblemShapes}, {"emblemGlyph", glyph, EmblemGlyphs}} {
		if c.value != "" && !contains(c.allowed, c.value) {
			return &ValidationError{Path: c.field, Message: "not one of the available choices"}
		}
	}
	return nil
}

// Limits for the library fields (category, tags, icon).
const (
	MaxCategory = 40
	MaxTags     = 20
	MaxTag      = 30
	MaxIcon     = 16
	MaxFeatured = 12
)

// CleanTags trims, drops empties and removes case-insensitive duplicates (first spelling wins).
func CleanTags(tags []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#"))
		k := strings.ToLower(t)
		if t == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	return out
}

func (w *World) validateLibrary() error {
	if len(w.Featured) > MaxFeatured {
		return verr("featured", "at most %d pinned pages", MaxFeatured)
	}
	for _, id := range append([]string{w.HomePage}, w.Featured...) {
		if len(id) > 64 {
			return verr("featured", "invalid page id")
		}
	}
	if utf8.RuneCountInString(w.Category) > MaxCategory {
		return verr("category", "at most %d characters", MaxCategory)
	}
	if len(w.Tags) > MaxTags {
		return verr("tags", "at most %d tags", MaxTags)
	}
	for _, t := range w.Tags {
		if utf8.RuneCountInString(t) > MaxTag {
			return verr("tags", "a tag has at most %d characters", MaxTag)
		}
	}
	if utf8.RuneCountInString(w.Icon) > MaxIcon {
		return verr("icon", "use a single emoji")
	}
	return nil
}

func (w *World) Validate() error {
	if err := w.validateLibrary(); err != nil {
		return err
	}
	if w.Name == "" {
		return verr("name", "required")
	}
	if err := checkSlug("slug", w.Slug); err != nil {
		return err
	}
	if w.Theme.ReadingFont != "serif" && w.Theme.ReadingFont != "sans" {
		return verr("theme.readingFont", "invalid enum value")
	}
	for i := range w.Continuities {
		if err := w.Continuities[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("continuities.%d", i), err)
		}
	}
	for i := range w.Sources {
		if err := w.Sources[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("sources.%d", i), err)
		}
	}
	for i := range w.Arcs {
		if err := w.Arcs[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("arcs.%d", i), err)
		}
	}
	for i := range w.TierSystems {
		if err := w.TierSystems[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("tierSystems.%d", i), err)
		}
	}
	return w.Progress.Validate()
}

// ---------------------------------------------------------------- Entity types

var FieldTypes = []string{"text", "longtext", "number", "select", "multiselect", "boolean", "date", "inWorldDate", "relation", "tier", "stat", "image", "url", "source", "arc"}

type FieldDef struct {
	Key           string   `json:"key"`
	Label         string   `json:"label"`
	Type          string   `json:"type"`
	Options       []string `json:"options,omitempty"`
	RelationTo    string   `json:"relationTo,omitempty"`
	RelationKind  string   `json:"relationKind,omitempty"`
	Multiple      *bool    `json:"multiple,omitempty"`
	TierSystemID  string   `json:"tierSystemId,omitempty"`
	Max           *float64 `json:"max,omitempty"`
	PerContinuity bool     `json:"perContinuity"`
	DefaultReveal *Reveal  `json:"defaultReveal,omitempty"`
}

// IsMultiple reports whether a relation field holds several values.
func (f FieldDef) IsMultiple() bool { return f.Multiple != nil && *f.Multiple }

func (f *FieldDef) Validate() error {
	if !fieldKeyRe.MatchString(f.Key) {
		return verr("key", "invalid field key")
	}
	if !contains(FieldTypes, f.Type) {
		return verr("type", "invalid enum value %q", f.Type)
	}
	return nil
}

type EntityType struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Slug         string     `json:"slug"`
	Icon         string     `json:"icon,omitempty"`
	Color        string     `json:"color,omitempty"`
	Fields       []FieldDef `json:"fields"`
	BodyTemplate string     `json:"bodyTemplate"`
}

func (t *EntityType) Normalize() {
	if t.Fields == nil {
		t.Fields = []FieldDef{}
	}
}

func (t *EntityType) Validate() error {
	if err := checkID("id", t.ID); err != nil {
		return err
	}
	if t.Name == "" {
		return verr("name", "required")
	}
	if err := checkSlug("slug", t.Slug); err != nil {
		return err
	}
	for i := range t.Fields {
		if err := t.Fields[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("fields.%d", i), err)
		}
	}
	return nil
}

type EntityTypesFile struct {
	SchemaVersion float64      `json:"schemaVersion"`
	Types         []EntityType `json:"types"`
}

func (f *EntityTypesFile) Normalize() {
	if f.SchemaVersion == 0 {
		f.SchemaVersion = 1
	}
	if f.Types == nil {
		f.Types = []EntityType{}
	}
	for i := range f.Types {
		f.Types[i].Normalize()
	}
}

func (f *EntityTypesFile) Validate() error {
	for i := range f.Types {
		if err := f.Types[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("types.%d", i), err)
		}
	}
	return nil
}

type TypePack struct {
	SchemaVersion float64      `json:"schemaVersion"`
	Kind          string       `json:"kind"`
	Name          string       `json:"name"`
	Description   string       `json:"description"`
	Types         []EntityType `json:"types"`
}

func (p *TypePack) Normalize() {
	if p.SchemaVersion == 0 {
		p.SchemaVersion = 1
	}
	if p.Kind == "" {
		p.Kind = "worldloom-type-pack"
	}
	for i := range p.Types {
		p.Types[i].Normalize()
	}
}

func (p *TypePack) Validate() error {
	if p.Kind != "worldloom-type-pack" {
		return verr("kind", "invalid literal value")
	}
	if p.Name == "" {
		return verr("name", "required")
	}
	if len(p.Types) < 1 {
		return verr("types", "at least one type is required")
	}
	for i := range p.Types {
		if err := p.Types[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("types.%d", i), err)
		}
	}
	return nil
}

// ---------------------------------------------------------------- Pages

var PageStatuses = []string{"stub", "draft", "complete"}

var coverRe = regexp.MustCompile(`^c[0-9]{1,2}$`)

// Page folder limits.
const (
	MaxFolderDepth = 8
	MaxFolderName  = 80
)

// CleanFolder tidies a page folder path: segments are trimmed and empty ones dropped.
func CleanFolder(path string) string {
	var out []string
	for _, s := range strings.Split(path, "/") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, "/")
}

// AppliesTo is either "all" or a list of continuity ids.
type AppliesTo struct {
	All bool
	IDs []string
}

func AllContinuities() AppliesTo { return AppliesTo{All: true} }

func (a AppliesTo) Includes(id string) bool { return a.All || contains(a.IDs, id) }

func (a AppliesTo) MarshalJSON() ([]byte, error) {
	if a.All {
		return []byte(`"all"`), nil
	}
	if a.IDs == nil {
		return []byte(`[]`), nil
	}
	return json.Marshal(a.IDs)
}

func (a *AppliesTo) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if s != "all" {
			return verr("appliesTo", `expected "all" or a list`)
		}
		*a = AppliesTo{All: true}
		return nil
	}
	var ids []string
	if err := json.Unmarshal(b, &ids); err != nil {
		return verr("appliesTo", `expected "all" or a list`)
	}
	*a = AppliesTo{IDs: ids}
	return nil
}

// PageMeta is a page's frontmatter; Page adds the Markdown body.
type PageMeta struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Title       string         `json:"title"`
	Slug        string         `json:"slug"`
	Icon        string         `json:"icon,omitempty"`   // an emoji shown beside the title
	Cover       string         `json:"cover,omitempty"`  // a cover preset id ("c1"…)
	Folder      string         `json:"folder,omitempty"` // sidebar folder path, "Outer/Inner"
	Aliases     []string       `json:"aliases"`
	RedirectsTo string         `json:"redirectsTo,omitempty"`
	Status      string         `json:"status"`
	Tags        []string       `json:"tags"`
	Categories  []string       `json:"categories"`
	Fields      map[string]any `json:"fields"`
	AppliesTo   AppliesTo      `json:"appliesTo"`
	Reveal      *Reveal        `json:"reveal,omitempty"`
	DmOnly      bool           `json:"dmOnly"`
	CreatedAt   string         `json:"createdAt"`
	UpdatedAt   string         `json:"updatedAt"`
}

type Page struct {
	PageMeta
	Body string `json:"body"`
	// KeyOrder remembers the key order of maps inside fields as read from the page file
	// ("fields", "fields.tier", "fields.tier.reveal", …) so saving does not reorder them.
	KeyOrder map[string][]string `json:"-"`
}

// appliesToSet tracks whether appliesTo appeared in the input so the zod default ('all') can be applied.
func (m *PageMeta) UnmarshalJSON(b []byte) error {
	type plain PageMeta
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if _, ok := raw["appliesTo"]; !ok {
		p.AppliesTo = AppliesTo{All: true}
	}
	*m = PageMeta(p)
	return nil
}

func (p *Page) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &p.PageMeta); err != nil {
		return err
	}
	var x struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(b, &x); err != nil {
		return err
	}
	p.Body = x.Body
	return nil
}

func (m *PageMeta) Normalize() {
	m.Folder = CleanFolder(m.Folder)
	if m.Aliases == nil {
		m.Aliases = []string{}
	}
	if m.Status == "" {
		m.Status = "stub"
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	if m.Categories == nil {
		m.Categories = []string{}
	}
	if m.Fields == nil {
		m.Fields = map[string]any{}
	}
	if !m.AppliesTo.All && m.AppliesTo.IDs == nil {
		m.AppliesTo = AppliesTo{All: true}
	}
}

func (m *PageMeta) Validate() error {
	if err := checkID("id", m.ID); err != nil {
		return err
	}
	if m.Title == "" {
		return verr("title", "required")
	}
	if err := checkSlug("slug", m.Slug); err != nil {
		return err
	}
	if utf8.RuneCountInString(m.Icon) > MaxIcon {
		return verr("icon", "use a single emoji")
	}
	if m.Folder != "" {
		parts := strings.Split(m.Folder, "/")
		if len(parts) > MaxFolderDepth {
			return &ValidationError{Path: "folder", Message: fmt.Sprintf("folders can be nested at most %d deep", MaxFolderDepth)}
		}
		for _, s := range parts {
			if utf8.RuneCountInString(s) > MaxFolderName {
				return &ValidationError{Path: "folder", Message: fmt.Sprintf("a folder name can have at most %d characters", MaxFolderName)}
			}
		}
	}
	if m.Cover != "" && !coverRe.MatchString(m.Cover) {
		return verr("cover", "unknown cover")
	}
	if !contains(PageStatuses, m.Status) {
		return verr("status", "invalid enum value %q", m.Status)
	}
	if m.CreatedAt == "" {
		return verr("createdAt", "required")
	}
	if m.UpdatedAt == "" {
		return verr("updatedAt", "required")
	}
	return nil
}

// ---------------------------------------------------------------- Relations, revisions, timeline, boards

type TimeSpan struct {
	FromArcID string `json:"fromArcId,omitempty"`
	ToArcID   string `json:"toArcId,omitempty"`
}

type Relation struct {
	ID            string    `json:"id"`
	FromID        string    `json:"fromId"`
	ToID          string    `json:"toId"`
	Kind          string    `json:"kind"`
	Label         string    `json:"label,omitempty"`
	Reveal        *Reveal   `json:"reveal,omitempty"`
	TimeSpan      *TimeSpan `json:"timeSpan,omitempty"`
	ContinuityIDs []string  `json:"continuityIds,omitempty"`
}

func (r *Relation) Validate() error {
	for _, c := range [][2]string{{"id", r.ID}, {"fromId", r.FromID}, {"toId", r.ToID}} {
		if err := checkID(c[0], c[1]); err != nil {
			return err
		}
	}
	return nil
}

type RelationsFile struct {
	SchemaVersion float64    `json:"schemaVersion"`
	Relations     []Relation `json:"relations"`
}

func (f *RelationsFile) Normalize() {
	if f.SchemaVersion == 0 {
		f.SchemaVersion = 1
	}
	if f.Relations == nil {
		f.Relations = []Relation{}
	}
}

func (f *RelationsFile) Validate() error {
	for i := range f.Relations {
		if err := f.Relations[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("relations.%d", i), err)
		}
	}
	return nil
}

type Revision struct {
	PageID   string `json:"pageId"`
	TS       string `json:"ts"`
	Summary  string `json:"summary"`
	Name     string `json:"name,omitempty"`
	Snapshot Page   `json:"snapshot"`
}

func (r *Revision) Normalize() { r.Snapshot.Normalize() }

func (r *Revision) Validate() error {
	if err := checkID("pageId", r.PageID); err != nil {
		return err
	}
	return prefix("snapshot", r.Snapshot.Validate())
}

type TimelineEvent struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	PageIDs []string `json:"pageIds"`
	Order   float64  `json:"order"`
	Label   string   `json:"label,omitempty"`
	TrackID *string  `json:"trackId"`
	ArcID   string   `json:"arcId,omitempty"`
	Reveal  *Reveal  `json:"reveal,omitempty"`
}

func (e *TimelineEvent) Normalize() {
	if e.PageIDs == nil {
		e.PageIDs = []string{}
	}
}

func (e *TimelineEvent) Validate() error {
	if err := checkID("id", e.ID); err != nil {
		return err
	}
	if e.Title == "" {
		return verr("title", "required")
	}
	return nil
}

// WikiImportsFile remembers where pages imported from a wiki export came from, so a newer export of the same
// wiki can update them in place. Kept beside the pages, never inside them, so the page format is unchanged.
type WikiImportsFile struct {
	SchemaVersion float64               `json:"schemaVersion"`
	Sources       map[string]WikiSource `json:"sources"` // keyed by the wiki's site name
}

// WikiSource is one wiki: when it was last imported, which type each infobox kind went to, and its pages.
type WikiSource struct {
	UpdatedAt string                    `json:"updatedAt"`
	Mapping   map[string]string         `json:"mapping"` // infobox kind -> type slug
	Pages     map[string]WikiSourcePage `json:"pages"`   // keyed by the article's title on the wiki
}

// WikiSourcePage links an article to its page and fingerprints the imported content (type, fields, body,
// categories) so "edited here since the import" can be told apart from "unchanged".
type WikiSourcePage struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

func (f *WikiImportsFile) Normalize() {
	if f.SchemaVersion == 0 {
		f.SchemaVersion = 1
	}
	if f.Sources == nil {
		f.Sources = map[string]WikiSource{}
	}
	for k, s := range f.Sources {
		if s.Mapping == nil {
			s.Mapping = map[string]string{}
		}
		if s.Pages == nil {
			s.Pages = map[string]WikiSourcePage{}
		}
		f.Sources[k] = s
	}
}
func (f *WikiImportsFile) Validate() error { return nil }

type TimelineFile struct {
	SchemaVersion float64         `json:"schemaVersion"`
	Events        []TimelineEvent `json:"events"`
}

func (f *TimelineFile) Normalize() {
	if f.SchemaVersion == 0 {
		f.SchemaVersion = 1
	}
	if f.Events == nil {
		f.Events = []TimelineEvent{}
	}
	for i := range f.Events {
		f.Events[i].Normalize()
	}
}

func (f *TimelineFile) Validate() error {
	for i := range f.Events {
		if err := f.Events[i].Validate(); err != nil {
			return prefix(fmt.Sprintf("events.%d", i), err)
		}
	}
	return nil
}

type BoardTier struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Color string `json:"color"`
}

type BoardContext struct {
	ArcID        string `json:"arcId,omitempty"`
	ContinuityID string `json:"continuityId,omitempty"`
	Note         string `json:"note"`
}

type Board struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Tiers      []BoardTier         `json:"tiers"`
	Placements map[string][]string `json:"placements"`
	Pool       []string            `json:"pool"`
	Context    BoardContext        `json:"context"`
	CreatedAt  string              `json:"createdAt"`
	UpdatedAt  string              `json:"updatedAt"`
}

func (b *Board) Normalize() {
	for i := range b.Tiers {
		if b.Tiers[i].Color == "" {
			b.Tiers[i].Color = "#7c5cff"
		}
	}
	if b.Placements == nil {
		b.Placements = map[string][]string{}
	}
	if b.Pool == nil {
		b.Pool = []string{}
	}
}

func (b *Board) Validate() error {
	if !slugRe.MatchString(b.ID) {
		return verr("id", "invalid board id")
	}
	if b.Name == "" {
		return verr("name", "required")
	}
	if len(b.Tiers) < 1 {
		return verr("tiers", "at least one tier is required")
	}
	return nil
}

// ---------------------------------------------------------------- helpers

// Model is implemented by every schema type: defaults first, then validation (like zod's parse).
type Model interface {
	Normalize()
	Validate() error
}

// Decode unmarshals JSON into a model, applies defaults and validates it.
func Decode[T any, PT interface {
	*T
	Model
}](data []byte) (T, error) {
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return v, err
	}
	PT(&v).Normalize()
	return v, PT(&v).Validate()
}

func prefix(p string, err error) error {
	if err == nil {
		return nil
	}
	if ve, ok := err.(*ValidationError); ok {
		path := p
		if ve.Path != "" {
			path = p + "." + ve.Path
		}
		return &ValidationError{Path: path, Message: ve.Message}
	}
	return fmt.Errorf("%s: %w", p, err)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Contains reports whether list includes v.
func Contains(list []string, v string) bool { return contains(list, v) }
