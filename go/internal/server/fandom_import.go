package server

// Import from a MediaWiki/Fandom XML export: the file is converted into ordinary import items, so it gets the
// same preview, backup and undo as every other import.

import (
	"regexp"
	"sort"
	"strings"

	"github.com/reeper316099/worldloom/internal/fandom"
	"github.com/reeper316099/worldloom/internal/shared"
)

const maxNewFields = 40

// FandomKind is a group of articles sharing an infobox ("" = articles without one).
type FandomKind struct {
	Kind      string `json:"kind"`
	Count     int    `json:"count"`
	Suggested string `json:"suggested"` // type slug
}

type fandomWiki struct {
	export    *fandom.Export
	articles  []fandom.Article
	redirects int
	merged    int
}

// readFandom converts every article, folding "Name/Tab" subpages into "Name" and redirects into aliases.
func readFandom(xml string) (*fandomWiki, error) {
	ex, err := fandom.Parse(strings.NewReader(xml))
	if err != nil {
		return nil, badRequest("%s", err.Error())
	}
	w := &fandomWiki{export: ex}
	titles := map[string]bool{}
	for _, p := range ex.Pages {
		if p.Redirect == "" {
			titles[p.Title] = true
		}
	}
	index := map[string]int{}
	var tabs []fandom.RawPage
	for _, p := range ex.Pages {
		if p.Redirect != "" {
			continue
		}
		if base, _, ok := strings.Cut(p.Title, "/"); ok && titles[base] {
			tabs = append(tabs, p)
			continue
		}
		index[p.Title] = len(w.articles)
		w.articles = append(w.articles, fandom.Convert(p.Title, p.Text))
	}
	for _, p := range tabs {
		base, tab, _ := strings.Cut(p.Title, "/")
		a := &w.articles[index[base]]
		sub := fandom.Convert(base, p.Text)
		for name, n := range sub.Dropped {
			a.Dropped[name] += n
		}
		if sub.Body != "" {
			// the tab's own headings move down one level under the tab's heading
			a.Body += "\n## " + tab + "\n\n" + subHeadingRe.ReplaceAllString(sub.Body, "#$1")
		}
		w.merged++
	}
	for _, p := range ex.Pages {
		if p.Redirect == "" {
			continue
		}
		w.redirects++
		target, _, _ := strings.Cut(p.Redirect, "#")
		if i, ok := index[target]; ok && !titles[p.Title] && !strings.Contains(p.Title, "/") {
			w.articles[i].Aliases = append(w.articles[i].Aliases, p.Title)
		}
	}
	return w, nil
}

var subHeadingRe = regexp.MustCompile(`(?m)^(#{2,5} )`)

func suggestType(kind string, types []shared.EntityType) string {
	if t := matchType(types, kind); t != nil {
		return t.Slug
	}
	for _, word := range strings.Fields(kind) {
		if t := matchType(types, word); t != nil {
			return t.Slug
		}
	}
	for _, word := range strings.Fields(strings.ToLower(kind)) {
		if t := matchType(types, kindSynonyms[strings.TrimSuffix(word, "s")]); t != nil {
			return t.Slug
		}
	}
	return ""
}

// kindSynonyms maps common infobox words to the default types.
var kindSynonyms = map[string]string{
	"person": "character", "organization": "faction", "organisation": "faction", "group": "faction", "clan": "faction", "division": "faction", "team": "faction",
	"place": "location", "area": "location", "technique": "ability", "power": "ability", "spell": "ability", "weapon": "item", "object": "item",
	"race": "concept", "episode": "event", "chapter": "event", "battle": "event",
}

func (w *fandomWiki) kinds(types []shared.EntityType) []FandomKind {
	n := map[string]int{}
	for _, a := range w.articles {
		n[a.Kind]++
	}
	out := []FandomKind{}
	for k, c := range n {
		out = append(out, FandomKind{Kind: k, Count: c, Suggested: suggestType(k, types)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

var (
	nonKeyRe    = regexp.MustCompile(`[^A-Za-z0-9]+`)
	valueLinkRe = regexp.MustCompile(`\[\[([^\[\]|]*)(?:\|([^\[\]]*))?\]\]`)
	mdLinkRe    = regexp.MustCompile(`\[([^\[\]]*)\]\([^()\s]*\)`)
)

func fieldKey(name string) string {
	parts := strings.Fields(nonKeyRe.ReplaceAllString(foldAccents(name), " "))
	for i := range parts {
		parts[i] = strings.ToLower(parts[i])
		if i > 0 {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	key := strings.Join(parts, "")
	if key == "" || key[0] >= '0' && key[0] <= '9' {
		key = "field" + key
	}
	return key
}

var accents = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ä", "a", "ā", "a", "é", "e", "è", "e", "ê", "e", "ē", "e", "í", "i", "ī", "i",
	"ó", "o", "ô", "o", "ö", "o", "ō", "o", "ú", "u", "ü", "u", "ū", "u", "ñ", "n", "ç", "c")

func foldAccents(s string) string { return accents.Replace(strings.ToLower(s)) }

// plainValue shows an infobox value as text (infobox rows do not render Markdown).
func plainValue(s string) string {
	s = valueLinkRe.ReplaceAllStringFunc(s, func(m string) string {
		g := valueLinkRe.FindStringSubmatch(m)
		if g[2] != "" {
			return g[2]
		}
		return g[1]
	})
	return mdLinkRe.ReplaceAllString(s, "$1")
}

type fandomPlan struct {
	items     []ImportItem
	types     []shared.EntityType // the world's types with any new infobox fields added
	newFields map[string][]string // type slug -> labels
	dropped   map[string]int
}

// plan builds import items for the kinds the user mapped to a type.
func (w *fandomWiki) plan(mapping map[string]string, types []shared.EntityType) fandomPlan {
	p := fandomPlan{types: append([]shared.EntityType{}, types...), newFields: map[string][]string{}, dropped: map[string]int{}}
	bySlug := map[string]int{}
	for i, t := range p.types {
		bySlug[t.Slug] = i
	}
	// which infobox rows each target type receives, and how often
	use := map[string]map[string]int{}
	order := map[string][]string{}
	for _, a := range w.articles {
		slug := mapping[a.Kind]
		if _, ok := bySlug[slug]; !ok {
			continue
		}
		if use[slug] == nil {
			use[slug] = map[string]int{}
		}
		for _, row := range a.Infobox {
			name := strings.ToLower(row.Name)
			if use[slug][name] == 0 {
				order[slug] = append(order[slug], name)
			}
			use[slug][name]++
		}
	}
	keys := map[string]map[string]string{} // type slug -> row name -> field key
	for slug, names := range order {
		i := bySlug[slug]
		t := p.types[i]
		t.Fields = append([]shared.FieldDef{}, t.Fields...)
		keys[slug] = map[string]string{}
		taken := map[string]bool{}
		for _, f := range t.Fields {
			taken[f.Key] = true
		}
		for _, name := range names {
			key := fieldKey(name)
			found := false
			for _, f := range t.Fields {
				if f.Type == "text" && (strings.EqualFold(f.Key, key) || strings.EqualFold(f.Label, name)) {
					keys[slug][name], found = f.Key, true
					break
				}
			}
			// one-off rows are not worth a field of their own
			if found || use[slug][name] < 2 && len(w.articles) > 5 || len(p.newFields[slug]) >= maxNewFields {
				continue
			}
			label := []rune(name)
			text := strings.ToUpper(string(label[:1])) + string(label[1:])
			if taken[key] {
				key, text = key+"Wiki", text+" (wiki)"
				if taken[key] {
					continue
				}
			}
			taken[key] = true
			keys[slug][name] = key
			t.Fields = append(t.Fields, shared.FieldDef{Key: key, Label: text, Type: "text"})
			p.newFields[slug] = append(p.newFields[slug], text)
		}
		p.types[i] = t
	}
	site := strings.TrimSpace(strings.ReplaceAll(w.export.Site, "/", " "))
	if site == "" {
		site = "Wiki import"
	}
	for _, a := range w.articles {
		slug := mapping[a.Kind]
		group := a.Kind
		if group == "" {
			group = "Other"
		}
		it := ImportItem{Type: slug, Title: a.Title, Aliases: a.Aliases, Tags: []string{}, Categories: a.Categories, Status: "draft",
			Folder: shared.CleanFolder(site + "/" + group), Fields: map[string]any{}, Source: a.Title, Warnings: []string{}, Body: a.Body}
		if _, ok := bySlug[slug]; !ok {
			it.Type, it.Action = "", "skip"
		} else {
			for _, row := range a.Infobox {
				if key := keys[slug][strings.ToLower(row.Name)]; key != "" {
					it.Fields[key] = plainValue(row.Value)
				} else {
					it.Warnings = append(it.Warnings, "infobox row left out: "+row.Name)
				}
			}
			if u := w.export.URL(a.Title); u != "" {
				it.Body += "\n---\n\nImported from [" + strings.NewReplacer("[", "(", "]", ")").Replace(site) + "](" + u + "). Wiki text is usually licensed CC BY-SA, which asks for this credit.\n"
			}
			for name, n := range a.Dropped {
				p.dropped[name] += n
			}
		}
		p.items = append(p.items, it)
	}
	return p
}

type nameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func topCounts(m map[string]int, n int) []nameCount {
	out := []nameCount{}
	for k, c := range m {
		out = append(out, nameCount{k, c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// FandomInput is the body of POST /worlds/{w}/import/fandom.
type FandomInput struct {
	XML     string            `json:"xml"`
	Mapping map[string]string `json:"mapping"` // infobox kind -> type slug; absent or "" skips the kind
	Mode    string            `json:"mode"`    // skip | overwrite | rename | update (update pages imported earlier)
	// Conflicts decides, in update mode, what happens to a page edited both here and on the wiki:
	// "keep" (default) leaves yours alone, "wiki" replaces it with the wiki's version.
	Conflicts string `json:"conflicts"`
	Step      string `json:"step"` // analyze | preview | commit
}

// FandomImport runs one step of the wiki import.
func (r *WorldRepo) FandomImport(in FandomInput) (map[string]any, error) {
	if in.Mode == "" {
		in.Mode = "skip"
	}
	if in.Mode != "skip" && in.Mode != "overwrite" && in.Mode != "rename" && in.Mode != "update" {
		return nil, badRequest("mode must be skip, overwrite, rename or update")
	}
	if in.Step != "analyze" && in.Step != "preview" && in.Step != "commit" {
		return nil, badRequest("step must be analyze, preview or commit")
	}
	w, err := readFandom(in.XML)
	if err != nil {
		return nil, err
	}
	types := r.Types()
	if in.Step == "analyze" {
		out := map[string]any{"site": w.export.Site, "articles": len(w.articles), "redirects": w.redirects, "merged": w.merged, "kinds": w.kinds(types)}
		r.mu.Lock()
		if src := r.wikiSource(w.siteKey()); len(src.Pages) > 0 {
			remembered := map[string]string{}
			for k, v := range src.Mapping {
				if r.typeBySlug(v) != nil {
					remembered[k] = v
				}
			}
			out["previous"] = map[string]any{"updatedAt": src.UpdatedAt, "pages": len(src.Pages), "mapping": remembered}
		}
		r.mu.Unlock()
		return out, nil
	}
	p := w.plan(in.Mapping, types)
	if in.Mode == "update" {
		takeWiki := in.Conflicts == "wiki"
		if in.Step == "preview" {
			r.mu.Lock()
			up := r.planFandomUpdate(w, p.items, takeWiki)
			r.mu.Unlock()
			items := []map[string]any{}
			for _, e := range up.entries {
				if e.action != "skip" && e.action != "unchanged" && len(items) < 300 {
					items = append(items, map[string]any{"title": e.item.Title, "type": e.item.Type, "action": e.action, "source": e.item.Source, "warnings": e.item.Warnings})
				}
			}
			cut := func(l []string) []string {
				if len(l) > 50 {
					return l[:50]
				}
				return l
			}
			return map[string]any{"counts": up.counts(), "items": items, "newFields": p.newFields, "dropped": topCounts(p.dropped, 20),
				"missing": cut(up.missing), "missingCount": len(up.missing), "gone": cut(up.gone)}, nil
		}
		if len(p.newFields) > 0 {
			if err := r.SetTypes(p.types); err != nil {
				return nil, err
			}
		}
		return r.commitFandomUpdate(w, p.items, in.Mapping, takeWiki)
	}
	if in.Step == "preview" {
		counts := map[string]int{"create": 0, "overwrite": 0, "rename": 0, "skip": 0}
		items := []map[string]any{}
		for _, it := range r.PlanImport(p.items, in.Mode) {
			counts[it.Action]++
			if it.Action != "skip" && len(items) < 300 {
				items = append(items, map[string]any{"title": it.Title, "type": it.Type, "action": it.Action, "source": it.Source, "warnings": it.Warnings})
			}
		}
		return map[string]any{"counts": counts, "items": items, "newFields": p.newFields, "dropped": topCounts(p.dropped, 20)}, nil
	}
	if len(p.newFields) > 0 {
		if err := r.SetTypes(p.types); err != nil {
			return nil, err
		}
	}
	planned := r.PlanImport(p.items, in.Mode)
	res, err := r.CommitImport(p.items, in.Mode)
	if err != nil {
		return nil, err
	}
	r.recordWikiImport(w, planned, in.Mapping)
	return res, nil
}
