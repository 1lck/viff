// Package diffmodel provides pure, Viva-free layout and projection logic for
// collapsible unchanged stretches in side-by-side and unified diffs. Keeping
// coordinate folding independent of UI rendering makes it fast to test and
// guarantees a single source of truth across diff projections.
package diffmodel

import (
	"sort"

	"viff/internal/domain"
)

// FoldContext is how many unchanged lines stay visible on each side of a
// change. JetBrains and other diff viewers use the same small window: enough
// to read the change in context, few enough that a long file stays short.
const FoldContext = 3

// FoldRange names an unchanged half-open range in source coordinates. Both
// panes collapse the same context, even when earlier edits changed line counts.
// The unified projection reuses OldStart/NewStart as row indexes, because its
// context rows interleave the two sides one to one.
type FoldRange struct {
	OldStart int
	NewStart int
	Count    int
}

// DiffFolds leaves FoldContext lines beside every change. Short gaps stay
// intact; replacing a single line with a fold would save no space.
func DiffFolds(blocks []domain.Block, oldN, newN int) []FoldRange {
	if len(blocks) == 0 {
		return nil
	}
	var folds []FoldRange
	old, newLine := 0, 0
	add := func(oldEnd, newEnd int, leading, trailing bool) {
		n := min(oldEnd-old, newEnd-newLine)
		before, after := FoldContext, FoldContext
		if leading {
			before = 0
		}
		if trailing {
			after = 0
		}
		// One folded line still takes a row, so only two or more hidden lines
		// make the view shorter.
		if n-before-after > 1 {
			folds = append(folds, FoldRange{
				OldStart: old + before,
				NewStart: newLine + before,
				Count:    n - before - after,
			})
		}
	}
	for i, b := range blocks {
		add(b.OldStart, b.NewStart, i == 0, false)
		old, newLine = b.OldEnd, b.NewEnd
	}
	add(oldN, newN, false, true)
	return folds
}

// FoldSpan is one collapsed range: source lines [Start, End) are hidden behind
// Row, and Fold is the index in the tab's fold list so every projection of the
// same fold shares the expansion state.
type FoldSpan struct {
	Start int
	End   int
	Row   int
	Fold  int
}

// FoldedLines projects source lines onto visible rows without rewriting file
// contents or Git block coordinates. A fold occupies one row; source positions
// inside it map to that row. End-of-file positions remain valid boundaries.
type FoldedLines struct {
	Spans []FoldSpan
	Total int
}

// ProjectFolds projects n source lines through folds, skipping any fold index
// marked expanded.
func ProjectFolds(n int, folds []FoldRange, old bool, expanded map[int]bool) FoldedLines {
	p := FoldedLines{Total: n}
	removed := 0
	for i, f := range folds {
		if f.Count <= 0 || expanded[i] {
			continue
		}
		start := f.NewStart
		if old {
			start = f.OldStart
		}
		if start < 0 || start+f.Count > n {
			continue
		}
		p.Spans = append(p.Spans, FoldSpan{
			Start: start,
			End:   start + f.Count,
			Row:   start - removed,
			Fold:  i,
		})
		removed += f.Count - 1
	}
	p.Total -= removed
	return p
}

// Row maps a 0-based source line index to its visible projected row.
func (p FoldedLines) Row(line int) int {
	i := sort.Search(len(p.Spans), func(i int) bool { return p.Spans[i].End > line })
	if i < len(p.Spans) && line >= p.Spans[i].Start {
		return p.Spans[i].Row
	}
	if i == 0 {
		return line
	}
	s := p.Spans[i-1]
	return line - (s.End - s.Row - 1)
}

// Source maps a 0-based visible projected row back to its first source line.
func (p FoldedLines) Source(row int) int {
	i := sort.Search(len(p.Spans), func(i int) bool { return p.Spans[i].Row >= row })
	if i < len(p.Spans) && p.Spans[i].Row == row {
		return p.Spans[i].Start
	}
	if i == 0 {
		return row
	}
	s := p.Spans[i-1]
	return row + s.End - s.Row - 1
}

// HiddenAt reports the fold drawn at row and how many source lines it hides.
// row is not a fold row when fold is -1.
func (p FoldedLines) HiddenAt(row int) (fold, count int) {
	i := sort.Search(len(p.Spans), func(i int) bool { return p.Spans[i].Row >= row })
	if i < len(p.Spans) && p.Spans[i].Row == row {
		return p.Spans[i].Fold, p.Spans[i].End - p.Spans[i].Start
	}
	return -1, 0
}
