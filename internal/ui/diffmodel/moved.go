package diffmodel

import (
	"hash/fnv"
	"strings"

	"viff/internal/domain"
)

const (
	// MaxMovedScanLines bounds the combined old+new line count eligible for
	// moved-block detection so multi-thousand-line diffs remain instant.
	MaxMovedScanLines = 4000
	// MinMovedBlockLines is the minimum consecutive line count required to
	// classify a deleted+inserted stretch as a relocated block.
	MinMovedBlockLines = 3
	// maxMovedBucketCandidates bounds hash collisions on repetitive generated lines.
	maxMovedBucketCandidates = 16
)

// DetectMovedLines identifies lines inside changed blocks that were relocated
// between oldLines and newLines (including across indentation changes). It
// returns boolean masks indexed by old line number and new line number, or
// (nil, nil) when no moved blocks exist or the file exceeds MaxMovedScanLines.
func DetectMovedLines(oldLines, newLines []string, blocks []domain.Block) (movedOld, movedNew []bool) {
	if len(blocks) == 0 || len(oldLines) < MinMovedBlockLines || len(newLines) < MinMovedBlockLines {
		return nil, nil
	}
	if len(oldLines)+len(newLines) > MaxMovedScanLines {
		return nil, nil
	}

	type span struct {
		start, end int
	}
	var delSpans, addSpans []span
	for _, b := range blocks {
		if b.OldEnd-b.OldStart >= MinMovedBlockLines {
			delSpans = append(delSpans, span{start: max(0, b.OldStart), end: min(len(oldLines), b.OldEnd)})
		}
		if b.NewEnd-b.NewStart >= MinMovedBlockLines {
			addSpans = append(addSpans, span{start: max(0, b.NewStart), end: min(len(newLines), b.NewEnd)})
		}
	}
	if len(delSpans) == 0 || len(addSpans) == 0 {
		return nil, nil
	}

	normOld := make([]string, len(oldLines))
	for _, sp := range delSpans {
		for i := sp.start; i < sp.end; i++ {
			normOld[i] = strings.TrimSpace(oldLines[i])
		}
	}
	normNew := make([]string, len(newLines))
	for _, sp := range addSpans {
		for i := sp.start; i < sp.end; i++ {
			normNew[i] = strings.TrimSpace(newLines[i])
		}
	}

	type oldPos struct {
		line   int
		endCap int
	}
	buckets := make(map[uint64][]oldPos)
	for _, sp := range delSpans {
		for i := sp.start; i+MinMovedBlockLines <= sp.end; i++ {
			if !hasSubstantiveLine(normOld[i : i+MinMovedBlockLines]) {
				continue
			}
			h := hashWindow(normOld[i : i+MinMovedBlockLines])
			if len(buckets[h]) < maxMovedBucketCandidates {
				buckets[h] = append(buckets[h], oldPos{line: i, endCap: sp.end})
			}
		}
	}
	if len(buckets) == 0 {
		return nil, nil
	}

	usedOld := make([]bool, len(oldLines))
	usedNew := make([]bool, len(newLines))
	found := false

	for _, sp := range addSpans {
		i := sp.start
		for i+MinMovedBlockLines <= sp.end {
			if usedNew[i] || !hasSubstantiveLine(normNew[i:i+MinMovedBlockLines]) {
				i++
				continue
			}
			h := hashWindow(normNew[i : i+MinMovedBlockLines])
			cands := buckets[h]
			bestOld, bestLen := -1, 0
			for _, cand := range cands {
				if usedOld[cand.line] {
					continue
				}
				maxL := min(sp.end-i, cand.endCap-cand.line)
				l := 0
				for l < maxL && !usedOld[cand.line+l] && !usedNew[i+l] && normOld[cand.line+l] == normNew[i+l] {
					l++
				}
				if l >= MinMovedBlockLines && hasSubstantiveLine(normNew[i:i+l]) && l > bestLen {
					bestOld, bestLen = cand.line, l
				}
			}
			if bestLen >= MinMovedBlockLines {
				found = true
				for k := 0; k < bestLen; k++ {
					usedOld[bestOld+k] = true
					usedNew[i+k] = true
				}
				i += bestLen
				continue
			}
			i++
		}
	}
	if !found {
		return nil, nil
	}
	return usedOld, usedNew
}

func hashWindow(lines []string) uint64 {
	h := fnv.New64a()
	for _, l := range lines {
		_, _ = h.Write([]byte(l))
		_, _ = h.Write([]byte{0})
	}
	return h.Sum64()
}

func hasSubstantiveLine(lines []string) bool {
	for _, l := range lines {
		if len(l) >= 4 {
			return true
		}
	}
	return false
}
