// Package diffmodel provides pure, Viva-free layout and structural analysis
// for unified and side-by-side diffs: unchanged-context folding and moved-block
// detection over domain.Block slices. Keeping these algorithms independent of
// UI rendering makes them fast to test and reusable across diff and review views.
package diffmodel

import (
	"strings"

	"viff/internal/domain"
)

// MinMovedBlockLines is the minimum number of consecutive lines a deleted region
// and an inserted region must share to be classified as a relocated code block.
const MinMovedBlockLines = 3

// FoldSpan describes a collapsible stretch of unchanged lines `[Start, End)`.
type FoldSpan struct {
	Start int
	End   int
}

// Lines returns how many unchanged lines the span folds away.
func (f FoldSpan) Lines() int {
	if f.End <= f.Start {
		return 0
	}
	return f.End - f.Start
}

// ComputeUnchangedFolds locates stretches of unchanged lines `[0, totalLines)`
// outside `changed` intervals `[start, end)` that can be folded while keeping
// `contextLines` visible around every modified hunk.
func ComputeUnchangedFolds(totalLines int, changed [][2]int, contextLines, minFoldLines int) []FoldSpan {
	if totalLines <= 0 {
		return nil
	}
	if contextLines < 0 {
		contextLines = 0
	}
	if minFoldLines < 1 {
		minFoldLines = 1
	}
	isChanged := make([]bool, totalLines)
	for _, r := range changed {
		s := max(0, r[0])
		e := min(totalLines, r[1])
		for i := s; i < e; i++ {
			isChanged[i] = true
		}
	}

	var spans []FoldSpan
	for i := 0; i < totalLines; {
		if isChanged[i] {
			i++
			continue
		}
		runStart := i
		for i < totalLines && !isChanged[i] {
			i++
		}
		runEnd := i
		foldStart := runStart
		if runStart > 0 {
			foldStart += contextLines
		}
		foldEnd := runEnd
		if runEnd < totalLines {
			foldEnd -= contextLines
		}
		if foldEnd-foldStart >= minFoldLines {
			spans = append(spans, FoldSpan{Start: foldStart, End: foldEnd})
		}
	}
	return spans
}

// DetectMovedBlocks inspects `blocks` between `oldLines` and `newLines` and
// returns boolean masks (`movedOld`, `movedNew`) marking old/new line indices
// that belong to contiguous stretches (`>= minLines` with at least 2 non-blank
// lines) deleted in one block and inserted verbatim in another block.
func DetectMovedBlocks(oldLines, newLines []string, blocks []domain.Block, minLines int) (movedOld, movedNew []bool) {
	movedOld = make([]bool, len(oldLines))
	movedNew = make([]bool, len(newLines))
	if len(blocks) < 2 || len(oldLines) == 0 || len(newLines) == 0 {
		return movedOld, movedNew
	}
	if minLines < 1 {
		minLines = MinMovedBlockLines
	}

	aligned := alignBlockBoundaries(oldLines, newLines, blocks)

	type seg struct {
		blockIdx int
		start    int
		texts    []string
	}
	var dels, adds []seg
	for bi, b := range aligned {
		if b.OldEnd-b.OldStart >= minLines && b.OldStart >= 0 && b.OldEnd <= len(oldLines) {
			texts := make([]string, b.OldEnd-b.OldStart)
			for i := range texts {
				texts[i] = normalizeMovedLine(oldLines[b.OldStart+i])
			}
			dels = append(dels, seg{blockIdx: bi, start: b.OldStart, texts: texts})
		}
		if b.NewEnd-b.NewStart >= minLines && b.NewStart >= 0 && b.NewEnd <= len(newLines) {
			texts := make([]string, b.NewEnd-b.NewStart)
			for i := range texts {
				texts[i] = normalizeMovedLine(newLines[b.NewStart+i])
			}
			adds = append(adds, seg{blockIdx: bi, start: b.NewStart, texts: texts})
		}
	}
	if len(dels) == 0 || len(adds) == 0 {
		return movedOld, movedNew
	}

	for _, dr := range dels {
		dLen := len(dr.texts)
		for di := 0; di+minLines <= dLen; {
			bestLen := 0
			bestAddStart := -1
			for _, ar := range adds {
				if ar.blockIdx == dr.blockIdx {
					continue
				}
				aLen := len(ar.texts)
				for ai := 0; ai+minLines <= aLen; ai++ {
					if movedNew[ar.start+ai] || dr.texts[di] != ar.texts[ai] {
						continue
					}
					k := 0
					nonBlank := 0
					for di+k < dLen && ai+k < aLen &&
						!movedNew[ar.start+ai+k] &&
						dr.texts[di+k] == ar.texts[ai+k] {
						if strings.TrimSpace(dr.texts[di+k]) != "" {
							nonBlank++
						}
						k++
					}
					if k >= minLines && nonBlank >= 2 && k > bestLen {
						bestLen = k
						bestAddStart = ar.start + ai
					}
				}
			}
			if bestLen >= minLines && bestAddStart >= 0 {
				for k := 0; k < bestLen; k++ {
					movedOld[dr.start+di+k] = true
					movedNew[bestAddStart+k] = true
				}
				di += bestLen
			} else {
				di++
			}
		}
	}
	return movedOld, movedNew
}

func normalizeMovedLine(s string) string {
	return strings.TrimRight(s, "\r\n")
}

// alignBlockBoundaries slides pure-insertion and pure-deletion diff blocks
// downward when Myers suffix trimming split a trailing delimiter (such as "}")
// across an identical line at the block boundary, without overlapping adjacent
// blocks.
func alignBlockBoundaries(oldLines, newLines []string, blocks []domain.Block) []domain.Block {
	out := make([]domain.Block, len(blocks))
	copy(out, blocks)
	for i := range out {
		b := &out[i]
		maxOld := len(oldLines)
		maxNew := len(newLines)
		if i+1 < len(out) {
			maxOld = out[i+1].OldStart
			maxNew = out[i+1].NewStart
		}
		if b.OldStart == b.OldEnd && b.NewStart < b.NewEnd {
			for b.OldEnd < maxOld && b.NewEnd < maxNew &&
				normalizeMovedLine(newLines[b.NewStart]) == normalizeMovedLine(newLines[b.NewEnd]) {
				b.OldStart++
				b.OldEnd++
				b.NewStart++
				b.NewEnd++
			}
		} else if b.NewStart == b.NewEnd && b.OldStart < b.OldEnd {
			for b.OldEnd < maxOld && b.NewEnd < maxNew &&
				normalizeMovedLine(oldLines[b.OldStart]) == normalizeMovedLine(oldLines[b.OldEnd]) {
				b.OldStart++
				b.OldEnd++
				b.NewStart++
				b.NewEnd++
			}
		}
	}
	return out
}
