package server

import "strings"

// DiffPart is one hunk of a line diff (op: eq | add | del).
type DiffPart struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// splitLines keeps each line's terminator, like jsdiff's line tokenizer.
func splitLines(s string) []string {
	var out []string
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

// diffLines is a Myers O(ND) line diff; within a changed hunk deletions come before additions.
func diffLines(a, b string) []DiffPart {
	x, y := splitLines(a), splitLines(b)
	n, m := len(x), len(y)
	max := n + m
	v := make([]int, 2*max+3)
	var trace [][]int
	off := max + 1
	found := false
	for d := 0; d <= max && !found; d++ {
		snap := make([]int, len(v))
		copy(snap, v)
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var i int
			if k == -d || k != d && v[off+k-1] < v[off+k+1] {
				i = v[off+k+1]
			} else {
				i = v[off+k-1] + 1
			}
			j := i - k
			for i < n && j < m && x[i] == y[j] {
				i, j = i+1, j+1
			}
			v[off+k] = i
			if i >= n && j >= m {
				found = true
				break
			}
		}
	}
	// backtrack
	type step struct {
		op   byte
		text string
	}
	var steps []step
	i, j := n, m
	for d := len(trace) - 1; d > 0; d-- {
		vv := trace[d]
		k := i - j
		var pk int
		if k == -d || k != d && vv[off+k-1] < vv[off+k+1] {
			pk = k + 1
		} else {
			pk = k - 1
		}
		pi := vv[off+pk]
		pj := pi - pk
		for i > pi && j > pj {
			i, j = i-1, j-1
			steps = append(steps, step{'=', x[i]})
		}
		if i == pi {
			j--
			steps = append(steps, step{'+', y[j]})
		} else {
			i--
			steps = append(steps, step{'-', x[i]})
		}
	}
	for i > 0 && j > 0 {
		i, j = i-1, j-1
		steps = append(steps, step{'=', x[i]})
	}
	// steps are reversed; merge runs, ordering del before add within each changed hunk
	var out []DiffPart
	var del, add strings.Builder
	flush := func() {
		if del.Len() > 0 {
			out = append(out, DiffPart{"del", del.String()})
			del.Reset()
		}
		if add.Len() > 0 {
			out = append(out, DiffPart{"add", add.String()})
			add.Reset()
		}
	}
	for s := len(steps) - 1; s >= 0; s-- {
		st := steps[s]
		switch st.op {
		case '-':
			del.WriteString(st.text)
		case '+':
			add.WriteString(st.text)
		default:
			flush()
			if len(out) > 0 && out[len(out)-1].Op == "eq" {
				out[len(out)-1].Text += st.text
			} else {
				out = append(out, DiffPart{"eq", st.text})
			}
		}
	}
	flush()
	if out == nil {
		out = []DiffPart{}
	}
	return out
}
