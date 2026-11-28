package shared

import "math"

// RevealContext is what the evaluator needs: progress plus the world's arcs and primary sources.
type RevealContext struct {
	Progress         Progress
	Arcs             []Arc
	PrimarySourceIDs []string
}

func (c RevealContext) arc(id string) *Arc {
	for i := range c.Arcs {
		if c.Arcs[i].ID == id {
			return &c.Arcs[i]
		}
	}
	return nil
}

// EffectiveProgress is each source's own progress, raised by the arc checkpoint's implied floor.
// Conservative: primary sources floor at range.to, others at range.from.
func EffectiveProgress(c RevealContext) map[string]float64 {
	out := make(map[string]float64, len(c.Progress.Sources))
	for k, v := range c.Progress.Sources {
		out[k] = v
	}
	cp := c.arc(c.Progress.ArcCheckpoint)
	if c.Progress.ArcCheckpoint == "" || cp == nil {
		return out
	}
	for sid, r := range cp.Ranges {
		floor := r.From
		if c.Progress.ImpliedFloor == "full" || contains(c.PrimarySourceIDs, sid) {
			floor = r.To
		}
		cur, ok := out[sid]
		if !ok {
			cur = math.Inf(-1)
		}
		out[sid] = math.Max(cur, floor)
	}
	return out
}

// RevealSatisfied reports whether a single gate is open. Unknown progress means hidden.
func RevealSatisfied(r Reveal, c RevealContext) bool {
	return revealSatisfied(r, c, nil)
}

// progressOf returns a source's effective progress without copying the whole map when there is no checkpoint.
func progressOf(c RevealContext, eff map[string]float64, sid string) (float64, bool) {
	if eff != nil {
		p, ok := eff[sid]
		return p, ok
	}
	p, ok := c.Progress.Sources[sid]
	return p, ok
}

func revealSatisfied(r Reveal, c RevealContext, eff map[string]float64) bool {
	if !r.IsArc() {
		p, ok := progressOf(c, eff, r.SourceID)
		return ok && p >= r.At
	}
	a := c.arc(r.ArcID)
	if a == nil {
		return false
	}
	if cp := c.arc(c.Progress.ArcCheckpoint); c.Progress.ArcCheckpoint != "" && cp != nil && cp.Order >= a.Order {
		return true
	}
	for sid, rg := range a.Ranges {
		if p, ok := progressOf(c, eff, sid); ok && p >= rg.From {
			return true
		}
	}
	return false
}

// IsVisible: showAll, or the item was individually revealed, or every gate (item + ancestors) is open.
func IsVisible(reveals []*Reveal, c RevealContext, itemKey string) bool {
	if c.Progress.ShowAll {
		return true
	}
	if itemKey != "" && contains(c.Progress.Revealed, itemKey) {
		return true
	}
	var eff map[string]float64 // only materialised when an arc checkpoint raises floors
	if c.Progress.ArcCheckpoint != "" {
		eff = EffectiveProgress(c)
	}
	for _, r := range reveals {
		if r != nil && !revealSatisfied(*r, c, eff) {
			return false
		}
	}
	return true
}
