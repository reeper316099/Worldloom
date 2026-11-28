package server

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/reeper316099/worldloom/internal/shared"
)

// SearchDoc is what gets indexed for one page.
type SearchDoc struct {
	ID, Title, Aliases, Headings, Body, Tags, Type, Status, Sources string
	AppliesTo                                                       shared.AppliesTo
}

// SearchFilters come from operators in the query (type: tag: cont: status: src:).
type SearchFilters struct{ Type, Tag, Cont, Status, Src []string }

var opRe = regexp.MustCompile(`(?i)\b(type|tag|cont|status|src):("[^"]+"|\S+)`)

// ParseQuery splits operators from free text.
func ParseQuery(q string) (string, SearchFilters) {
	var f SearchFilters
	text := opRe.ReplaceAllStringFunc(q, func(m string) string {
		p := opRe.FindStringSubmatch(m)
		v := strings.ToLower(strings.Trim(p[2], `"`))
		switch strings.ToLower(p[1]) {
		case "type":
			f.Type = append(f.Type, v)
		case "tag":
			f.Tag = append(f.Tag, v)
		case "cont":
			f.Cont = append(f.Cont, v)
		case "status":
			f.Status = append(f.Status, v)
		case "src":
			f.Src = append(f.Src, v)
		}
		return ""
	})
	return strings.TrimSpace(text), f
}

// isSep matches MiniSearch's default separator /[\n\r\p{Z}\p{P}]+/u (tabs and symbols are NOT separators).
func isSep(r rune) bool {
	return r == '\n' || r == '\r' || unicode.Is(unicode.Z, r) || unicode.IsPunct(r)
}

// jsSplit mirrors String.prototype.split with that regex: leading/trailing separators yield "" tokens.
func jsSplit(s string) []string {
	var out []string
	start := 0
	inSep := false
	for i, r := range s {
		if isSep(r) {
			if !inSep {
				out = append(out, s[start:i])
				inSep = true
			}
		} else if inSep {
			start = i
			inSep = false
		}
	}
	if inSep {
		out = append(out, "")
	} else {
		out = append(out, s[start:])
	}
	return out
}

// tokenize returns the lowercased non-empty terms of a field or query.
func tokenize(s string) []string {
	raw := jsSplit(s)
	out := raw[:0:0]
	for _, t := range raw {
		if t != "" {
			out = append(out, strings.ToLower(t))
		}
	}
	return out
}

// fieldLength is MiniSearch's field length: the number of distinct raw tokens (case-sensitive, "" included).
func fieldLength(s string) int {
	seen := map[string]struct{}{}
	for _, t := range jsSplit(s) {
		seen[t] = struct{}{}
	}
	return len(seen)
}

const nFields = 5 // title, aliases, headings, body, tags

var boosts = [nFields]float64{10, 8, 3, 1, 2}

type indexedDoc struct {
	doc   SearchDoc
	lens  [nFields]int
	terms []string
}

// SearchIndex is a BM25+ inverted index that scores exactly like MiniSearch 7 (k=1.2, b=0.7, d=0.5;
// per-field document frequency; field boosts title 10, aliases 8, headings 3, tags 2, body 1;
// prefix weight 0.375 and fuzzy 0.2 / weight 0.45; AND semantics; score × matched query terms).
type SearchIndex struct {
	docs   map[string]*indexedDoc
	terms  map[string]*[nFields]map[string]int // term -> field -> doc -> term frequency
	sorted []string
	dirty  bool
	total  [nFields]int
}

func NewSearchIndex() *SearchIndex {
	return &SearchIndex{docs: map[string]*indexedDoc{}, terms: map[string]*[nFields]map[string]int{}}
}

func (x *SearchIndex) Size() int { return len(x.docs) }

func (x *SearchIndex) Upsert(d SearchDoc) {
	x.Remove(d.ID)
	idoc := &indexedDoc{doc: d}
	seen := map[string]bool{}
	for f, text := range [nFields]string{d.Title, d.Aliases, d.Headings, d.Body, d.Tags} {
		idoc.lens[f] = fieldLength(text)
		x.total[f] += idoc.lens[f]
		for _, t := range tokenize(text) {
			ps := x.terms[t]
			if ps == nil {
				ps = &[nFields]map[string]int{}
				x.terms[t] = ps
				x.dirty = true
			}
			if ps[f] == nil {
				ps[f] = map[string]int{}
			}
			ps[f][d.ID]++
			if !seen[t] {
				seen[t] = true
				idoc.terms = append(idoc.terms, t)
			}
		}
	}
	x.docs[d.ID] = idoc
}

func (x *SearchIndex) Remove(id string) {
	d := x.docs[id]
	if d == nil {
		return
	}
	for f := range d.lens {
		x.total[f] -= d.lens[f]
	}
	for _, t := range d.terms {
		ps := x.terms[t]
		if ps == nil {
			continue
		}
		empty := true
		for f := range ps {
			if ps[f] != nil {
				delete(ps[f], id)
				if len(ps[f]) == 0 {
					ps[f] = nil
				} else {
					empty = false
				}
			}
		}
		if empty {
			delete(x.terms, t)
			x.dirty = true
		}
	}
	delete(x.docs, id)
}

func levenshteinWithin(a, b string, max int) (int, bool) {
	ra, rb := []rune(a), []rune(b)
	if d := len(ra) - len(rb); d > max || -d > max {
		return 0, false
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			rowMin = min(rowMin, cur[j])
		}
		if rowMin > max {
			return 0, false
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)], prev[len(rb)] <= max
}

type match struct {
	term   string
	weight float64
}

// expand finds index terms matching a query term exactly, by prefix, or within the fuzzy distance.
func (x *SearchIndex) expand(q string) []match {
	terms := x.sortedTerms()
	out := []match{}
	if _, ok := x.terms[q]; ok {
		out = append(out, match{q, 1})
	}
	i := sort.SearchStrings(terms, q)
	ql := float64(jsLen(q))
	for ; i < len(terms) && strings.HasPrefix(terms[i], q); i++ {
		if terms[i] != q {
			tl := float64(jsLen(terms[i]))
			out = append(out, match{terms[i], 0.375 * tl / (tl + 0.3*(tl-ql))})
		}
	}
	maxD := int(math.Round(ql * 0.2))
	if maxD > 6 {
		maxD = 6
	}
	if maxD > 0 {
		for _, t := range terms {
			if t == q || strings.HasPrefix(t, q) {
				continue
			}
			if d, ok := levenshteinWithin(q, t, maxD); ok {
				tl := float64(jsLen(t))
				out = append(out, match{t, 0.45 * tl / (tl + float64(d))})
			}
		}
	}
	return out
}

// SearchHit is one result.
type SearchHit struct {
	ID    string
	Score float64
}

func (x *SearchIndex) pass(d SearchDoc, f SearchFilters) bool {
	in := func(list []string, v string) bool { return len(list) == 0 || shared.Contains(list, v) }
	if !in(f.Type, d.Type) || !in(f.Status, d.Status) {
		return false
	}
	if len(f.Tag) > 0 {
		tags := strings.Fields(strings.ToLower(d.Tags))
		for _, t := range f.Tag {
			if !shared.Contains(tags, t) {
				return false
			}
		}
	}
	if len(f.Cont) > 0 {
		ok := d.AppliesTo.All
		for _, c := range f.Cont {
			for _, id := range d.AppliesTo.IDs {
				ok = ok || strings.ToLower(id) == c
			}
		}
		if !ok {
			return false
		}
	}
	for _, s := range f.Src {
		if !strings.Contains(strings.ToLower(d.Sources), s) {
			return false
		}
	}
	return true
}

// Search runs a query (with operators) and returns the best hits.
func (x *SearchIndex) Search(q string, limit int) []SearchHit {
	text, f := ParseQuery(q)
	if text == "" {
		var out []SearchHit
		for _, d := range x.docs {
			if x.pass(d.doc, f) {
				out = append(out, SearchHit{d.doc.ID, 0})
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		if len(out) > limit {
			out = out[:limit]
		}
		return out
	}
	n := float64(len(x.docs))
	var scores map[string]float64
	qterms := tokenize(text)
	for qi, qt := range qterms {
		termScores := map[string]float64{}
		for _, m := range x.expand(qt) {
			ps := x.terms[m.term]
			for f := 0; f < nFields; f++ {
				docs := ps[f]
				if len(docs) == 0 {
					continue
				}
				df := float64(len(docs))
				idf := math.Log(1 + (n-df+0.5)/(df+0.5))
				avg := float64(x.total[f]) / math.Max(n, 1)
				for id, tfi := range docs {
					tf := float64(tfi)
					fl := float64(x.docs[id].lens[f])
					bm := idf * (0.5 + tf*(1.2+1)/(tf+1.2*(1-0.7+0.7*fl/avg)))
					termScores[id] += m.weight * boosts[f] * bm
				}
			}
		}
		if qi == 0 {
			scores = termScores
			continue
		}
		next := map[string]float64{}
		for id, s := range scores { // AND: keep docs that match every term
			if ts, ok := termScores[id]; ok {
				next[id] = s + ts
			}
		}
		scores = next
	}
	quality := 0.0 // MiniSearch multiplies by the number of distinct query terms matched
	uniq := map[string]bool{}
	for _, t := range qterms {
		if !uniq[t] {
			uniq[t] = true
			quality++
		}
	}
	for id := range scores {
		scores[id] *= math.Max(quality, 1)
	}
	out := make([]SearchHit, 0, len(scores))
	for id, s := range scores {
		if x.pass(x.docs[id].doc, f) {
			out = append(out, SearchHit{id, s})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

var (
	snipLinkRe  = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	snipMarkRe  = regexp.MustCompile("[#*_`>{}:\\[\\]]+")
	snipSpaceRe = regexp.MustCompile(`\s+`)
)

// Snippet is ~140 characters around the first matching term; body must already be spoiler-filtered.
func Snippet(body, q string) string {
	plain := snipLinkRe.ReplaceAllStringFunc(body, func(s string) string {
		m := snipLinkRe.FindStringSubmatch(s)
		if m[2] != "" {
			return m[2]
		}
		return m[1]
	})
	plain = strings.TrimSpace(snipSpaceRe.ReplaceAllString(snipMarkRe.ReplaceAllString(plain, " "), " "))
	text, _ := ParseQuery(q)
	lower := strings.ToLower(plain)
	best := -1
	for _, t := range strings.Fields(strings.ToLower(text)) {
		if i := strings.Index(lower, t); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	if best < 0 {
		best = 0
	}
	r := []rune(plain)
	ri := len([]rune(plain[:best]))
	s := max(0, ri-30)
	e := min(len(r), s+140)
	out := string(r[s:e])
	if s > 0 {
		out = "…" + out
	}
	if e < len(r) {
		out += "…"
	}
	return out
}

func (x *SearchIndex) sortedTerms() []string {
	if x.dirty || x.sorted == nil {
		x.sorted = x.sorted[:0]
		for t := range x.terms {
			x.sorted = append(x.sorted, t)
		}
		sort.Strings(x.sorted)
		x.dirty = false
	}
	return x.sorted
}
