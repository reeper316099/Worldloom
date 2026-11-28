package server

import "github.com/reeper316099/worldloom/internal/shared"

// Viewer is everything needed to decide what someone may see; built per request.
type Viewer struct {
	Mode       string // reader | author
	Player     bool   // also hide DM-only content
	HideTitles bool
	ctx        shared.RevealContext
}

func (v Viewer) Author() bool { return v.Mode == "author" }

func revealOk(v Viewer, r *shared.Reveal, key string) bool {
	if v.Author() {
		return true
	}
	return shared.IsVisible([]*shared.Reveal{r}, v.ctx, key)
}

func pageKey(p *shared.Page) string { return "page:" + p.ID }

// pageVisible: can the viewer see this page at all (body, fields, existence in lists)?
func pageVisible(v Viewer, p *shared.Page) bool {
	if v.Author() {
		return true
	}
	if v.Player && p.DmOnly {
		return false
	}
	return shared.IsVisible([]*shared.Reveal{p.Reveal}, v.ctx, pageKey(p))
}
