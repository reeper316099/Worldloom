package server

import (
	"encoding/json"
	"math"
	"sort"
	"strings"

	"github.com/reeper316099/worldloom/internal/shared"
)

func (r *WorldRepo) arcOrder(id string) (float64, bool) {
	for _, a := range r.world.Arcs {
		if a.ID == id {
			return a.Order, true
		}
	}
	return 0, false
}

func (r *WorldRepo) reached(v Viewer, arcID string) bool {
	return v.Author() || r.world.Progress.ShowAll || shared.RevealSatisfied(shared.Reveal{ArcID: arcID}, v.ctx)
}

// ---------------------------------------------------------------- graph

type GraphOpts struct {
	Cont, Focus, Arc string
	Types, Kinds     []string
	Hops             int
}

func (r *WorldRepo) Graph(v Viewer, o GraphOpts) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	nodes, base := r.relationsData(v, o.Cont)
	at, hasAt := r.arcOrder(o.Arc)
	var edges []Edge
	for _, e := range base {
		if hasAt && o.Arc != "" && e.TimeSpan != nil {
			from, hf := r.arcOrder(e.TimeSpan.FromArcID)
			to, ht := r.arcOrder(e.TimeSpan.ToArcID)
			if hf && e.TimeSpan.FromArcID != "" && at < from || ht && e.TimeSpan.ToArcID != "" && at > to {
				continue
			}
		}
		edges = append(edges, e)
	}
	if len(o.Kinds) > 0 {
		edges = filterEdges(edges, func(e Edge) bool { return shared.Contains(o.Kinds, e.Kind) })
	}
	byID := map[string]graphNode{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	if len(o.Types) > 0 {
		edges = filterEdges(edges, func(e Edge) bool {
			return shared.Contains(o.Types, byID[e.From].Type) && shared.Contains(o.Types, byID[e.To].Type)
		})
	}
	if o.Focus != "" {
		f := r.findPage(o.Focus)
		if f == nil || !pageVisible(v, f) {
			return map[string]any{"nodes": []graphNode{}, "edges": []Edge{}, "kinds": []string{}}
		}
		adj := map[string][]string{}
		for _, e := range edges {
			adj[e.From] = append(adj[e.From], e.To)
			adj[e.To] = append(adj[e.To], e.From)
		}
		seen := map[string]bool{f.ID: true}
		frontier := []string{f.ID}
		hops := o.Hops
		if hops == 0 {
			hops = 2
		}
		for h := 0; h < hops; h++ {
			var next []string
			for _, id := range frontier {
				for _, n := range adj[id] {
					if !seen[n] {
						seen[n] = true
						next = append(next, n)
					}
				}
			}
			frontier = next
		}
		edges = filterEdges(edges, func(e Edge) bool { return seen[e.From] && seen[e.To] })
		if len(edges) == 0 {
			zero := 0
			return map[string]any{"nodes": []graphNode{{ID: f.ID, Title: f.Title, Slug: f.Slug, Type: f.Type, Degree: &zero}}, "edges": []Edge{}, "kinds": []string{}}
		}
	}
	deg := map[string]int{}
	var order []string
	kindSet := map[string]bool{}
	for _, e := range edges {
		kindSet[e.Kind] = true
		for _, id := range []string{e.From, e.To} {
			if _, ok := deg[id]; !ok {
				order = append(order, id)
			}
			deg[id]++
		}
	}
	outNodes := []graphNode{}
	for _, id := range order {
		n := byID[id]
		d := deg[id]
		n.Degree = &d
		outNodes = append(outNodes, n)
	}
	kinds := []string{}
	for k := range kindSet {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	if edges == nil {
		edges = []Edge{}
	}
	return map[string]any{"nodes": outNodes, "edges": edges, "kinds": kinds}
}

func filterEdges(in []Edge, keep func(Edge) bool) []Edge {
	out := []Edge{}
	for _, e := range in {
		if keep(e) {
			out = append(out, e)
		}
	}
	return out
}

// ---------------------------------------------------------------- tree

type TreeNode struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Slug     string     `json:"slug"`
	Type     string     `json:"type"`
	Children []TreeNode `json:"children"`
}

type TreeOpts struct{ Cont, Type, Field, Kind, Parent, Root string }

// sortedPages returns pages in insertion order (like iterating a JavaScript Map). The id order is cached
// until a page is added or removed.
func (r *WorldRepo) sortedPages() []*shared.Page {
	if r.orderCache == nil {
		ids := make([]string, 0, len(r.pages))
		for id := range r.pages {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return r.ord[ids[i]] < r.ord[ids[j]] })
		r.orderCache = ids
	}
	out := make([]*shared.Page, len(r.orderCache))
	for i, id := range r.orderCache {
		out[i] = r.pages[id]
	}
	return out
}

// Tree builds a forest from a parent-pointer relation field (child -> parent) or relation edges of one kind.
func (r *WorldRepo) Tree(v Viewer, o TreeOpts) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	parentsOf := map[string]map[string]bool{}
	nodes := map[string]*shared.Page{}
	ok := func(p *shared.Page) bool { return p != nil && pageVisible(v, p) && appliesTo(p, o.Cont) }
	link := func(child, parent *shared.Page) {
		if child.ID == parent.ID {
			return
		}
		nodes[child.ID], nodes[parent.ID] = child, parent
		if parentsOf[child.ID] == nil {
			parentsOf[child.ID] = map[string]bool{}
		}
		parentsOf[child.ID][parent.ID] = true
	}
	if o.Field != "" {
		for _, p := range r.sortedPages() {
			if !ok(p) || o.Type != "" && p.Type != o.Type {
				continue
			}
			var def *shared.FieldDef
			if t := r.typeOf(p); t != nil {
				for i := range t.Fields {
					if t.Fields[i].Key == o.Field {
						def = &t.Fields[i]
						break
					}
				}
			}
			raw, has := p.Fields[o.Field]
			if def == nil || !has {
				continue
			}
			val, hidden := resolveField(raw, o.Cont, v, p.ID+"."+o.Field)
			if hidden || val == nil {
				continue
			}
			for _, n := range asList(val) {
				if par := r.resolve(jsString(n), def.RelationTo); ok(par) {
					link(p, par)
				}
			}
			if o.Type != "" {
				nodes[p.ID] = p
			}
		}
	} else if o.Kind != "" {
		_, edges := r.relationsData(v, o.Cont)
		for _, e := range edges {
			if e.Kind != o.Kind {
				continue
			}
			a, b := r.pages[e.From], r.pages[e.To]
			if !ok(a) || !ok(b) {
				continue
			}
			if o.Parent == "from" {
				link(b, a)
			} else {
				link(a, b)
			}
		}
	}
	children := map[string][]string{}
	for c, ps := range parentsOf {
		for p := range ps {
			children[p] = append(children[p], c)
		}
	}
	var build func(id string, path map[string]bool) TreeNode
	build = func(id string, path map[string]bool) TreeNode {
		p := nodes[id]
		np := map[string]bool{id: true}
		for k := range path {
			np[k] = true
		}
		kids := []TreeNode{}
		for _, k := range children[id] {
			if !path[k] {
				kids = append(kids, build(k, np))
			}
		}
		sortTree(kids)
		return TreeNode{ID: p.ID, Title: p.Title, Slug: p.Slug, Type: p.Type, Children: kids}
	}
	var roots []string
	if o.Root != "" {
		if rt := r.findPage(o.Root); rt != nil && nodes[rt.ID] != nil {
			roots = []string{rt.ID}
		}
	} else {
		for _, p := range r.sortedPages() {
			if nodes[p.ID] != nil && len(parentsOf[p.ID]) == 0 {
				roots = append(roots, p.ID)
			}
		}
	}
	forest := []TreeNode{}
	for _, id := range roots {
		forest = append(forest, build(id, map[string]bool{}))
	}
	sortTree(forest)
	return map[string]any{"roots": forest, "count": len(nodes)}
}

func sortTree(t []TreeNode) {
	sort.SliceStable(t, func(i, j int) bool {
		if c := localeCompare(t[i].Title, t[j].Title); c != 0 {
			return c < 0
		}
		return t[i].ID < t[j].ID
	})
}

func asList(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return []any{v}
}

// breadcrumbs: parent chain via a single-valued relation field whose kind is "parent".
func breadcrumbs(r *WorldRepo, p *shared.Page, v Viewer) []crumb {
	out := []crumb{}
	cur := p
	seen := map[string]bool{p.ID: true}
	for i := 0; i < 6 && cur != nil; i++ {
		var def *shared.FieldDef
		if t := r.typeOf(cur); t != nil {
			for j := range t.Fields {
				d := &t.Fields[j]
				if d.Type == "relation" && d.RelationKind == "parent" && (d.Multiple == nil || !*d.Multiple) {
					def = d
					break
				}
			}
		}
		if def == nil {
			break
		}
		raw, has := cur.Fields[def.Key]
		if !has {
			break
		}
		val, hidden := resolveField(raw, "", v, cur.ID+"."+def.Key)
		var par *shared.Page
		if !hidden && val != nil {
			if a, ok := val.([]any); ok {
				if len(a) > 0 {
					par = r.resolve(jsString(a[0]), def.RelationTo)
				}
			} else {
				par = r.resolve(jsString(val), def.RelationTo)
			}
		}
		if par == nil || seen[par.ID] || !pageVisible(v, par) {
			break
		}
		seen[par.ID] = true
		out = append([]crumb{brief(par)}, out...)
		cur = par
	}
	return out
}

// ---------------------------------------------------------------- timeline

type TimelineQuery struct{ Cont, Arc, Page string }

type timelineEvent struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Summary string  `json:"summary"`
	Order   float64 `json:"order"`
	Label   string  `json:"label,omitempty"`
	TrackID *string `json:"trackId"`
	ArcID   string  `json:"arcId,omitempty"`
	Pages   []crumb `json:"pages"`
}

func (r *WorldRepo) Timeline(v Viewer, q TimelineQuery) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := r.world
	var focus *shared.Page
	if q.Page != "" {
		focus = r.findPage(q.Page)
	}
	events := []timelineEvent{}
	for _, e := range r.events() {
		if !revealOk(v, e.Reveal, "event:"+e.ID) {
			continue
		}
		if e.ArcID != "" && !r.reached(v, e.ArcID) {
			continue
		}
		if q.Cont != "" && e.TrackID != nil && *e.TrackID != "" && *e.TrackID != q.Cont {
			continue
		}
		if q.Arc != "" && e.ArcID != q.Arc {
			continue
		}
		var pages []*shared.Page
		for _, id := range e.PageIDs {
			if p := r.pages[id]; p != nil {
				pages = append(pages, p)
			}
		}
		hidden, hasFocus := false, focus == nil
		for _, p := range pages {
			hidden = hidden || !pageVisible(v, p)
			hasFocus = hasFocus || p.ID == focus.ID
		}
		if hidden || !hasFocus {
			continue
		}
		cs := []crumb{}
		for _, p := range pages {
			cs = append(cs, brief(p))
		}
		events = append(events, timelineEvent{ID: e.ID, Title: e.Title, Summary: e.Summary, Order: e.Order, Label: e.Label, TrackID: e.TrackID, ArcID: e.ArcID, Pages: cs})
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Order < events[j].Order })
	tracks := []map[string]any{}
	for _, c := range w.Continuities {
		if q.Cont == "" || c.ID == q.Cont {
			tracks = append(tracks, map[string]any{"id": c.ID, "name": c.Name, "color": c.Color})
		}
	}
	arcs := []map[string]any{}
	for _, a := range w.Arcs {
		if !r.reached(v, a.ID) {
			continue
		}
		lo, hi, n := math.Inf(1), math.Inf(-1), 0
		for _, e := range events {
			if e.ArcID == a.ID {
				lo, hi, n = math.Min(lo, e.Order), math.Max(hi, e.Order), n+1
			}
		}
		if n > 0 {
			arcs = append(arcs, map[string]any{"id": a.ID, "name": a.Name, "order": a.Order, "from": lo, "to": hi})
		}
	}
	return map[string]any{"tracks": tracks, "arcs": arcs, "events": events}
}

// ---------------------------------------------------------------- tiers

func (r *WorldRepo) TierSystems(v Viewer) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []map[string]any{}
	for _, s := range r.world.TierSystems {
		if revealOk(v, s.Reveal, "tiers:"+s.ID) {
			out = append(out, map[string]any{"id": s.ID, "name": s.Name, "scale": s.Scale})
		}
	}
	return out
}

type ladderEntry struct {
	crumb
	Tier string `json:"tier"`
}

type ladderTier struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Order       float64       `json:"order"`
	Color       string        `json:"color,omitempty"`
	Description string        `json:"description"`
	Entries     []ladderEntry `json:"entries"`
}

type Ladder struct {
	System map[string]any `json:"system"`
	Tiers  []ladderTier   `json:"tiers"`
}

func (r *WorldRepo) Ladder(v Viewer, systemID, cont, arc string) (*Ladder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ladder(v, systemID, cont, arc)
}

func (r *WorldRepo) ladder(v Viewer, systemID, cont, arc string) (*Ladder, error) {
	var sys *shared.TierSystem
	for i := range r.world.TierSystems {
		if r.world.TierSystems[i].ID == systemID {
			sys = &r.world.TierSystems[i]
		}
	}
	if sys == nil || !revealOk(v, sys.Reveal, "tiers:"+sys.ID) {
		return nil, notFound("tier system")
	}
	var tiers []shared.Tier
	for _, t := range sys.Tiers {
		if revealOk(v, t.Reveal, "tier:"+sys.ID+"."+t.ID) {
			tiers = append(tiers, t)
		}
	}
	sort.SliceStable(tiers, func(i, j int) bool { return tiers[i].Order < tiers[j].Order })
	byKey := map[string]*shared.Tier{}
	for i := range tiers {
		byKey[strings.ToLower(tiers[i].ID)] = &tiers[i]
		byKey[strings.ToLower(tiers[i].Name)] = &tiers[i]
	}
	atOrder, hasAt := r.arcOrder(arc)
	hasAt = hasAt && arc != ""
	entries := map[string][]ladderEntry{}
	for _, p := range r.sortedPages() {
		if !pageVisible(v, p) || !appliesTo(p, cont) {
			continue
		}
		t := r.typeOf(p)
		if t == nil {
			continue
		}
		for _, d := range t.Fields {
			raw, has := p.Fields[d.Key]
			if d.Type != "tier" || d.TierSystemID != "" && d.TierSystemID != sys.ID || !has {
				continue
			}
			val, hidden := resolveField(raw, cont, v, p.ID+"."+d.Key)
			if hidden || val == nil {
				continue
			}
			name := jsString(val)
			if m, ok := raw.(map[string]any); ok && hasAt {
				if hist, ok := m["history"].([]any); ok {
					best, bestOrd, found := "", math.Inf(-1), false
					for _, h := range hist {
						hm, _ := h.(map[string]any)
						aid, _ := hm["arcId"].(string)
						o, ok := r.arcOrder(aid)
						if !ok {
							o = math.Inf(1)
						}
						if o <= atOrder && (!found || o >= bestOrd) {
							best, bestOrd, found = jsString(hm["value"]), o, true
						}
					}
					if found {
						name = best
					} else if len(hist) > 0 {
						continue
					}
				}
			}
			if tier := byKey[strings.ToLower(name)]; tier != nil {
				entries[tier.ID] = append(entries[tier.ID], ladderEntry{brief(p), tier.Name})
			}
		}
	}
	out := &Ladder{System: map[string]any{"id": sys.ID, "name": sys.Name, "scale": sys.Scale}, Tiers: []ladderTier{}}
	for _, t := range tiers {
		es := entries[t.ID]
		if es == nil {
			es = []ladderEntry{}
		}
		sort.SliceStable(es, func(i, j int) bool { return localeLess(es[i].Title, es[j].Title) })
		out.Tiers = append(out.Tiers, ladderTier{ID: t.ID, Name: t.Name, Order: t.Order, Color: t.Color, Description: t.Description, Entries: es})
	}
	return out, nil
}

// ---------------------------------------------------------------- compare

func (r *WorldRepo) CompareMany(v Viewer, refs []string, cont string) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var found []*shared.Page
	for _, ref := range refs {
		if p := r.findPage(ref); p != nil {
			found = append(found, p)
		}
	}
	if len(found) > 5 {
		found = found[:5]
	}
	type pv struct {
		p   *shared.Page
		box Infobox
	}
	var views []pv
	pagesOut := []map[string]any{}
	var stubs []map[string]any
	for _, p := range found {
		if !pageVisible(v, p) {
			stubs = append(stubs, map[string]any{"id": p.ID, "hidden": true, "title": r.stubTitle(v, p)})
			continue
		}
		views = append(views, pv{p, buildInfobox(p, r.typeOf(p), v, cont)})
		pagesOut = append(pagesOut, map[string]any{"id": p.ID, "title": p.Title, "slug": p.Slug, "type": p.Type, "hidden": false})
	}
	pagesOut = append(pagesOut, stubs...)
	findRow := func(b Infobox, key string) *InfoboxRow {
		for i := range b.Rows {
			if b.Rows[i].Key == key {
				return &b.Rows[i]
			}
		}
		return nil
	}
	var keys []string
	for _, x := range views {
		for _, row := range x.box.Rows {
			if !shared.Contains(keys, row.Key) {
				keys = append(keys, row.Key)
			}
		}
	}
	rows := []map[string]any{}
	for _, key := range keys {
		values := map[string]any{}
		label := key
		uniq := map[string]bool{}
		for _, x := range views {
			row := findRow(x.box, key)
			if row == nil { // undefined in JavaScript: no key, and distinct from null
				uniq["\x00undefined"] = true
				continue
			}
			label = row.Label
			values[x.p.ID] = row.Value
			b, _ := json.Marshal(row.Value)
			uniq[string(b)] = true
		}
		rows = append(rows, map[string]any{"key": key, "label": label, "values": values, "differs": len(uniq) > 1})
	}
	_, edges := r.relationsData(v, cont)
	nb := map[string]map[string]bool{}
	for _, x := range views {
		nb[x.p.ID] = map[string]bool{}
	}
	for _, e := range edges {
		if s := nb[e.From]; s != nil {
			s[e.To] = true
		}
		if s := nb[e.To]; s != nil {
			s[e.From] = true
		}
	}
	shared_ := []crumb{}
	if len(views) > 1 {
		var firstOrder []string
		for _, e := range edges { // deterministic order of the first page's neighbours
			for _, pair := range [][2]string{{e.From, e.To}, {e.To, e.From}} {
				if pair[0] == views[0].p.ID && !shared.Contains(firstOrder, pair[1]) {
					firstOrder = append(firstOrder, pair[1])
				}
			}
		}
		for _, id := range firstOrder {
			all := true
			for _, s := range nb {
				all = all && s[id]
			}
			if all && nb[id] == nil {
				shared_ = append(shared_, brief(r.pages[id]))
			}
		}
	}
	byField := map[string]any{}
	var relKeys []string
	for _, x := range views {
		if t := r.typeOf(x.p); t != nil {
			for _, d := range t.Fields {
				if d.Type == "relation" && !shared.Contains(relKeys, d.Key) {
					relKeys = append(relKeys, d.Key)
				}
			}
		}
	}
	for _, key := range relKeys {
		per := map[string][]string{}
		var perOrder []string
		label := key
		for _, x := range views {
			t := r.typeOf(x.p)
			var d *shared.FieldDef
			if t != nil {
				for i := range t.Fields {
					if t.Fields[i].Key == key {
						d = &t.Fields[i]
					}
				}
			}
			if d == nil {
				continue
			}
			label = d.Label
			set := []string{}
			if row := findRow(x.box, key); row != nil && !row.Hidden {
				for _, n := range asList(row.Value) {
					if s := jsString(n); !shared.Contains(set, s) {
						set = append(set, s)
					}
				}
			}
			per[x.p.ID] = set
			perOrder = append(perOrder, x.p.ID)
		}
		if len(per) < 2 {
			continue
		}
		sharedNames := []string{}
		for _, n := range per[perOrder[0]] {
			all := true
			for _, s := range per {
				all = all && shared.Contains(s, n)
			}
			if all {
				sharedNames = append(sharedNames, n)
			}
		}
		unique := map[string][]string{}
		any_ := false
		for id, s := range per {
			u := []string{}
			for _, n := range s {
				if !shared.Contains(sharedNames, n) {
					u = append(u, n)
				}
			}
			unique[id] = u
			any_ = any_ || len(u) > 0
		}
		if len(sharedNames) > 0 || any_ {
			byField[key] = map[string]any{"label": label, "shared": sharedNames, "unique": unique}
		}
	}
	tiers := []map[string]any{}
	for _, sys := range r.world.TierSystems {
		if !revealOk(v, sys.Reveal, "tiers:"+sys.ID) {
			continue
		}
		lad, err := r.ladder(v, sys.ID, cont, "")
		if err != nil {
			continue
		}
		placements := map[string]string{}
		order := map[string]float64{}
		for _, t := range lad.Tiers {
			order[t.Name] = t.Order
			for _, e := range t.Entries {
				for _, x := range views {
					if x.p.ID == e.ID {
						placements[e.ID] = t.Name
					}
				}
			}
		}
		if len(placements) > 0 {
			tiers = append(tiers, map[string]any{"systemId": sys.ID, "name": sys.Name, "placements": placements, "order": order})
		}
	}
	return map[string]any{"pages": pagesOut, "rows": rows, "sharedNeighbors": shared_, "byField": byField, "tiers": tiers}
}
