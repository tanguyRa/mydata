// Package diff computes line diffs of text versions.
//
// Lines are compared whole, including their newline, with Myers' O(ND)
// algorithm in its linear-space form (divide and conquer on the middle
// snake), so the diff is minimal and memory stays proportional to the
// input. Output follows GNU `diff -u`: 3 lines of context, changes at most
// 6 equal lines apart share a hunk, removals come before additions within
// a change, and a last line without a newline is followed by
// "\ No newline at end of file".
package diff

import (
	"fmt"
	"strings"
)

// context is the number of equal lines shown around a change.
const context = 3

// Unified returns the unified line diff (3 lines of context, GNU diff -u
// layout) turning a into b, with "--- fromName" and "+++ toName" headers,
// or "" when a and b are equal.
func Unified(fromName, toName string, a, b []byte) string {
	al, bl := splitLines(string(a)), splitLines(string(b))
	ops := script(al, bl)
	var out strings.Builder
	for i := 0; i < len(ops); {
		// Find the next change.
		for i < len(ops) && ops[i].kind == ' ' {
			i++
		}
		if i == len(ops) {
			break
		}
		if out.Len() == 0 {
			fmt.Fprintf(&out, "--- %s\n+++ %s\n", fromName, toName)
		}
		// Extend the hunk over changes separated by at most 2*context
		// equal lines.
		start := max(0, i-context)
		last := i
		for j := i + 1; j < len(ops) && j-last-1 <= 2*context; j++ {
			if ops[j].kind != ' ' {
				last = j
			}
		}
		end := min(len(ops), last+1+context)
		writeHunk(&out, ops[start:end], al, bl)
		i = end
	}
	return out.String()
}

// op is one line of the edit script: ' ' (equal), '-' (a[a] removed) or
// '+' (b[b] added). a and b are the positions reached in each input.
type op struct {
	kind byte
	a, b int
}

func writeHunk(out *strings.Builder, ops []op, a, b []string) {
	var na, nb int
	for _, o := range ops {
		if o.kind != '+' {
			na++
		}
		if o.kind != '-' {
			nb++
		}
	}
	fmt.Fprintf(out, "@@ -%s +%s @@\n", hunkRange(ops[0].a, na), hunkRange(ops[0].b, nb))
	for _, o := range ops {
		var line string
		if o.kind == '+' {
			line = b[o.b]
		} else {
			line = a[o.a]
		}
		out.WriteByte(o.kind)
		out.WriteString(line)
		if !strings.HasSuffix(line, "\n") {
			out.WriteString("\n\\ No newline at end of file\n")
		}
	}
}

// hunkRange formats a hunk's range as GNU diff does: "start,count" with a
// 1-based start, "start" alone for one line, and the line before the
// range for an empty one.
func hunkRange(start, count int) string {
	switch count {
	case 0:
		return fmt.Sprintf("%d,0", start)
	case 1:
		return fmt.Sprintf("%d", start+1)
	}
	return fmt.Sprintf("%d,%d", start+1, count)
}

// splitLines splits s after each newline; a last line without one is kept.
func splitLines(s string) []string {
	var lines []string
	for s != "" {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i+1])
		s = s[i+1:]
	}
	return lines
}

// script returns the edit script turning a into b, removals before
// additions within each change.
func script(a, b []string) []op {
	// Compare small integers rather than strings.
	ids := map[string]int{}
	intern := func(lines []string) []int {
		out := make([]int, len(lines))
		for i, l := range lines {
			id, ok := ids[l]
			if !ok {
				id = len(ids)
				ids[l] = id
			}
			out[i] = id
		}
		return out
	}
	m := &myers{
		a: intern(a), b: intern(b),
		removed: make([]bool, len(a)), added: make([]bool, len(b)),
	}
	m.compare(0, len(a), 0, len(b))

	ops := make([]op, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && m.removed[i]:
			ops = append(ops, op{'-', i, j})
			i++
		case j < len(b) && m.added[j]:
			ops = append(ops, op{'+', i, j})
			j++
		default:
			ops = append(ops, op{' ', i, j})
			i++
			j++
		}
	}
	return ops
}

// myers marks the lines of a removed and the lines of b added by a
// minimal diff.
type myers struct {
	a, b           []int
	removed, added []bool
	vf, vb         []int // scratch for middleSnake
}

func (m *myers) compare(aLo, aHi, bLo, bHi int) {
	for aLo < aHi && bLo < bHi && m.a[aLo] == m.b[bLo] {
		aLo++
		bLo++
	}
	for aLo < aHi && bLo < bHi && m.a[aHi-1] == m.b[bHi-1] {
		aHi--
		bHi--
	}
	switch {
	case aLo == aHi:
		for j := bLo; j < bHi; j++ {
			m.added[j] = true
		}
	case bLo == bHi:
		for i := aLo; i < aHi; i++ {
			m.removed[i] = true
		}
	default:
		// Both sides are non-empty and differ at both ends, so a minimal
		// diff has at least 2 edits and each half strictly fewer.
		x, y, u, v := m.middleSnake(aLo, aHi, bLo, bHi)
		m.compare(aLo, x, bLo, y)
		m.compare(u, aHi, v, bHi)
	}
}

// middleSnake returns the middle snake (x, y)-(u, v) of an optimal path
// from (aLo, bLo) to (aHi, bHi), searching from both ends at once.
func (m *myers) middleSnake(aLo, aHi, bLo, bHi int) (x, y, u, v int) {
	n, mm := aHi-aLo, bHi-bLo
	delta := n - mm
	odd := delta&1 != 0
	dmax := (n + mm + 1) / 2
	off := dmax + 1
	size := 2*dmax + 3
	if cap(m.vf) < size {
		m.vf, m.vb = make([]int, size), make([]int, size)
	}
	vf, vb := m.vf[:size], m.vb[:size]
	vf[off+1], vb[off+1] = 0, 0
	for d := 0; d <= dmax; d++ {
		// Forward: vf[k] is the furthest x on diagonal k = x - y.
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && vf[off+k-1] < vf[off+k+1]) {
				x = vf[off+k+1]
			} else {
				x = vf[off+k-1] + 1
			}
			y := x - k
			x0, y0 := x, y
			for x < n && y < mm && m.a[aLo+x] == m.b[bLo+y] {
				x++
				y++
			}
			vf[off+k] = x
			// The same diagonal seen backward is delta - k, explored for
			// d-1 steps so far.
			if kr := delta - k; odd && kr >= -(d-1) && kr <= d-1 && x+vb[off+kr] >= n {
				return aLo + x0, bLo + y0, aLo + x, bLo + y
			}
		}
		// Backward: vb[k] is the furthest distance x from the ends, with
		// y = x - k also counted from the ends.
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && vb[off+k-1] < vb[off+k+1]) {
				x = vb[off+k+1]
			} else {
				x = vb[off+k-1] + 1
			}
			y := x - k
			x0, y0 := x, y
			for x < n && y < mm && m.a[aHi-1-x] == m.b[bHi-1-y] {
				x++
				y++
			}
			vb[off+k] = x
			if kf := delta - k; !odd && kf >= -d && kf <= d && x+vf[off+kf] >= n {
				return aHi - x, bHi - y, aHi - x0, bHi - y0
			}
		}
	}
	// Unreachable: an optimal path has at most n+mm edits.
	panic("diff: no middle snake")
}
