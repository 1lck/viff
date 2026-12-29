package viffui

import (
	"viff/internal/domain"
	"viff/internal/ui/diffmodel"
)

const foldContext = diffmodel.FoldContext

// foldRange wraps diffmodel.FoldRange so internal/ui views keep concise field
// access while internal/ui/diffmodel owns the pure folding algorithm.
type foldRange struct {
	oldStart, newStart, count int
}

func diffFolds(blocks []domain.Block, oldN, newN int) []foldRange {
	raw := diffmodel.DiffFolds(blocks, oldN, newN)
	if len(raw) == 0 {
		return nil
	}
	out := make([]foldRange, len(raw))
	for i, f := range raw {
		out[i] = foldRange{oldStart: f.OldStart, newStart: f.NewStart, count: f.Count}
	}
	return out
}

type foldSpan struct {
	start, end, row, fold int
}

type foldedLines struct {
	inner diffmodel.FoldedLines
	spans []foldSpan
	total int
}

func projectFolds(n int, folds []foldRange, old bool, expanded map[int]bool) foldedLines {
	mf := make([]diffmodel.FoldRange, len(folds))
	for i, f := range folds {
		mf[i] = diffmodel.FoldRange{OldStart: f.oldStart, NewStart: f.newStart, Count: f.count}
	}
	p := diffmodel.ProjectFolds(n, mf, old, expanded)
	spans := make([]foldSpan, len(p.Spans))
	for i, s := range p.Spans {
		spans[i] = foldSpan{start: s.Start, end: s.End, row: s.Row, fold: s.Fold}
	}
	return foldedLines{inner: p, spans: spans, total: p.Total}
}

func (p foldedLines) row(line int) int {
	if p.inner.Total == 0 && p.total > 0 {
		return line
	}
	return p.inner.Row(line)
}

func (p foldedLines) source(row int) int {
	if p.inner.Total == 0 && p.total > 0 {
		return row
	}
	return p.inner.Source(row)
}

func (p foldedLines) hiddenAt(row int) (fold, count int) {
	if p.inner.Total == 0 && p.total > 0 {
		return -1, 0
	}
	return p.inner.HiddenAt(row)
}

// rebuildFolds runs on content, expansion or toggle changes, never for each
// painted row. Both side-by-side panes and the unified rows share one fold
// list, so expanding a block expands it in every view of the tab.
func (t *diffTab) rebuildFolds() {
	t.folds = nil
	if t.collapse && t.res != nil && !t.src.View && t.res.Conflict == nil {
		t.folds = diffFolds(t.res.Blocks, len(t.oldDisp), len(t.newDisp))
	}
	t.foldOld = projectFolds(len(t.oldDisp), t.folds, true, t.expanded)
	t.foldNew = projectFolds(len(t.newDisp), t.folds, false, t.expanded)
	// The unified viewer's context rows are the same unchanged lines, one row
	// per line, so each side-by-side fold has a matching row range. Keep one
	// placeholder per fold (count 0 is skipped) so expansion indexes stay
	// aligned across the three projections.
	unified := make([]foldRange, len(t.folds))
	next := 0
	for row, u := range t.unified {
		if next == len(t.folds) {
			break
		}
		f := t.folds[next]
		if u.block < 0 && u.old == f.oldStart && u.new == f.newStart {
			unified[next] = foldRange{oldStart: row, newStart: row, count: f.count}
			next++
		}
	}
	t.foldUni = projectFolds(len(t.unified), unified, false, t.expanded)
}

func (t *diffTab) projection(kind selKind) foldedLines {
	switch kind {
	case selOldPane:
		return t.foldOld
	case selNewPane:
		return t.foldNew
	case selUnified:
		return t.foldUni
	default:
		return foldedLines{inner: diffmodel.FoldedLines{Total: len(t.newDisp)}, total: len(t.newDisp)}
	}
}
