package domain

import (
	"errors"
	"fmt"
	"strings"
)

// ResolveChoice names the content of one conflict block that the user accepts.
type ResolveChoice uint8

const (
	// ResolveOurs keeps the block's ours lines: the current branch for a
	// merge, the current HEAD for a cherry-pick, the onto side for a rebase.
	ResolveOurs ResolveChoice = iota
	// ResolveTheirs keeps the block's theirs lines: the other branch or the
	// commit that is being brought in.
	ResolveTheirs
	// ResolveBoth keeps ours followed by theirs, in that order.
	ResolveBoth
)

// String is the choice as shown in the UI: "Ours", "Theirs" or "Both".
func (c ResolveChoice) String() string {
	switch c {
	case ResolveOurs:
		return "Ours"
	case ResolveTheirs:
		return "Theirs"
	case ResolveBoth:
		return "Both"
	}
	return "Unknown"
}

// Valid reports whether c is a choice ResolveConflictText understands.
func (c ResolveChoice) Valid() bool { return c <= ResolveBoth }

// Errors returned when a file cannot be resolved safely. The file is never
// changed when one of these is returned.
var (
	// ErrConflictAbsent means the text holds no conflict block.
	ErrConflictAbsent = errors.New("the file has no conflict blocks")
	// ErrConflictBlock means the requested block does not exist; the view the
	// caller used is probably stale.
	ErrConflictBlock = errors.New("the conflict block does not exist")
	// ErrConflictMarkers means the markers are incomplete, out of order or
	// were edited by hand, so block boundaries cannot be trusted.
	ErrConflictMarkers = errors.New("the conflict markers are incomplete or out of order")
	// ErrConflictAmbiguous means the resolved text would still contain
	// marker-like lines that make the remaining blocks ambiguous, so nothing
	// is written.
	ErrConflictAmbiguous = errors.New("resolving the block would leave ambiguous conflict markers")
)

// conflictBOM is the UTF-8 byte-order mark. The diff viewer drops it before
// showing lines; resolving keeps it where it was.
const conflictBOM = "\xef\xbb\xbf"

// ResolveConflictText accepts one conflict block of text and returns the whole
// text with that block replaced by the chosen side(s). Lines outside the block
// are copied byte for byte, so other blocks and line endings stay as they are.
//
// The marker lines are dropped, as is a diff3 base section: accepting "both"
// keeps ours followed by theirs, never the base. The block index counts the
// blocks ParseConflictMarkers finds, the same numbering the conflict viewer
// uses.
//
// It returns an error, and never a partly resolved text, when the markers are
// not well formed, when the block does not exist, or when the result would
// leave ambiguous conflict markers behind.
func ResolveConflictText(text string, block int, choice ResolveChoice) (string, error) {
	if !choice.Valid() {
		return "", fmt.Errorf("unknown conflict choice %d", choice)
	}
	prefix := ""
	if strings.HasPrefix(text, conflictBOM) {
		prefix, text = conflictBOM, text[len(conflictBOM):]
	}
	lines := strings.Split(text, "\n")
	parse := ParseConflictMarkers(lines)
	if !parse.Reliable {
		return "", ErrConflictMarkers
	}
	if len(parse.Blocks) == 0 {
		return "", ErrConflictAbsent
	}
	if block < 0 || block >= len(parse.Blocks) {
		return "", fmt.Errorf("%w: block %d of %d", ErrConflictBlock, block, len(parse.Blocks))
	}
	b := parse.Blocks[block]
	if err := checkConflictBlock(b, len(lines)); err != nil {
		return "", err
	}
	out := make([]string, 0, len(lines))
	out = append(out, lines[:b.Begin]...)
	switch choice {
	case ResolveOurs:
		out = append(out, lines[b.OursStart:b.OursEnd]...)
	case ResolveTheirs:
		out = append(out, lines[b.TheirsStart:b.TheirsEnd]...)
	case ResolveBoth:
		out = append(out, lines[b.OursStart:b.OursEnd]...)
		out = append(out, lines[b.TheirsStart:b.TheirsEnd]...)
	}
	out = append(out, lines[b.Finish+1:]...)
	result := strings.Join(out, "\n")
	// A block that ends a file without a final newline can leave the chosen
	// line's carriage return as the last byte once the closing marker is
	// gone: the text belongs to a CRLF line whose terminator is now unused.
	if b.Finish == len(lines)-1 && !strings.HasSuffix(text, "\n") && strings.HasSuffix(result, "\r") {
		result = strings.TrimSuffix(result, "\r")
	}
	// Resolving one block must not disturb another: the result must parse as
	// the same blocks minus the one that was accepted.
	after := ParseConflictMarkers(strings.Split(result, "\n"))
	if !after.Reliable || len(after.Blocks) != len(parse.Blocks)-1 {
		return "", ErrConflictAmbiguous
	}
	return prefix + result, nil
}

// ReplaceConflictBlock replaces one conflict block of text with replacement
// lines (preserving BOM, CRLF line endings when the surrounding file uses CRLF,
// and verifying that remaining conflict markers stay unambiguous).
func ReplaceConflictBlock(text string, block int, replacement []string) (string, error) {
	prefix := ""
	if strings.HasPrefix(text, conflictBOM) {
		prefix, text = conflictBOM, text[len(conflictBOM):]
	}
	lines := strings.Split(text, "\n")
	parse := ParseConflictMarkers(lines)
	if !parse.Reliable {
		return "", ErrConflictMarkers
	}
	if len(parse.Blocks) == 0 {
		return "", ErrConflictAbsent
	}
	if block < 0 || block >= len(parse.Blocks) {
		return "", fmt.Errorf("%w: block %d of %d", ErrConflictBlock, block, len(parse.Blocks))
	}
	b := parse.Blocks[block]
	if err := checkConflictBlock(b, len(lines)); err != nil {
		return "", err
	}
	useCR := strings.HasSuffix(lines[b.Begin], "\r")
	formatted := make([]string, len(replacement))
	for i, l := range replacement {
		clean := strings.TrimSuffix(l, "\r")
		if useCR {
			clean += "\r"
		}
		formatted[i] = clean
	}
	out := make([]string, 0, len(lines)+len(formatted))
	out = append(out, lines[:b.Begin]...)
	out = append(out, formatted...)
	out = append(out, lines[b.Finish+1:]...)
	result := strings.Join(out, "\n")
	if b.Finish == len(lines)-1 && !strings.HasSuffix(text, "\n") && strings.HasSuffix(result, "\r") {
		result = strings.TrimSuffix(result, "\r")
	}
	after := ParseConflictMarkers(strings.Split(result, "\n"))
	if !after.Reliable || len(after.Blocks) != len(parse.Blocks)-1 {
		return "", ErrConflictAmbiguous
	}
	return prefix + result, nil
}

// MapConflictBlockBaseLines extracts the common-ancestor (Base) lines for
// conflict blockIdx. When stage-1 baseLines are available, both Ours and Theirs
// projections of bufferLines are aligned against baseLines and accepted only
// when the lines immediately outside the conflict markers anchor unambiguously
// to the same unchanged Base boundaries (preventing shifted slices when Git
// hoists pre/post-conflict edits or leaves zdiff3 base sections untrimmed).
// Only when baseLines is nil does it fall back to an inline diff3 `|||||||`
// section.
func MapConflictBlockBaseLines(baseLines, bufferLines []string, blockIdx int) ([]string, bool) {
	parse := ParseConflictMarkers(bufferLines)
	if !parse.Reliable || blockIdx < 0 || blockIdx >= len(parse.Blocks) {
		return nil, false
	}
	b := parse.Blocks[blockIdx]
	if baseLines == nil {
		if b.HasBase() {
			return trimCRSlice(bufferLines[b.BaseStart:b.BaseEnd]), true
		}
		return nil, false
	}

	baseClean := trimCRSlice(baseLines)
	oursProj, oursStart, oursEnd := projectConflictSide(bufferLines, parse.Blocks, blockIdx, true)
	theirsProj, theirsStart, theirsEnd := projectConflictSide(bufferLines, parse.Blocks, blockIdx, false)
	oursDiffs := DiffLines(baseClean, oursProj, WhitespaceExact, 0)
	theirsDiffs := DiffLines(baseClean, theirsProj, WhitespaceExact, 0)

	var bs int
	if b.Begin == 0 {
		bs = 0
	} else {
		if blockIdx > 0 && parse.Blocks[blockIdx-1].Finish >= b.Begin-1 {
			return nil, false
		}
		prevO, okO := matchedBaseIndex(len(baseClean), oursDiffs, oursStart-1)
		prevT, okT := matchedBaseIndex(len(baseClean), theirsDiffs, theirsStart-1)
		if !okO || !okT || prevO != prevT {
			return nil, false
		}
		bs = prevO + 1
	}

	var be int
	if b.Finish == len(bufferLines)-1 {
		be = len(baseClean)
	} else {
		if blockIdx < len(parse.Blocks)-1 && parse.Blocks[blockIdx+1].Begin <= b.Finish+1 {
			return nil, false
		}
		nextO, okO := matchedBaseIndex(len(baseClean), oursDiffs, oursEnd)
		nextT, okT := matchedBaseIndex(len(baseClean), theirsDiffs, theirsEnd)
		if !okO || !okT || nextO != nextT {
			return nil, false
		}
		be = nextO
	}

	if bs < 0 || bs > be || be > len(baseClean) {
		return nil, false
	}
	return append([]string(nil), baseClean[bs:be]...), true
}

func projectConflictSide(bufferLines []string, blocks []ConflictBlock, targetIdx int, takeOurs bool) (proj []string, pStart, pEnd int) {
	cursor := 0
	for idx, bk := range blocks {
		for _, l := range bufferLines[cursor:bk.Begin] {
			proj = append(proj, strings.TrimSuffix(l, "\r"))
		}
		if idx == targetIdx {
			pStart = len(proj)
		}
		s, e := bk.TheirsStart, bk.TheirsEnd
		if takeOurs {
			s, e = bk.OursStart, bk.OursEnd
		}
		for _, l := range bufferLines[s:e] {
			proj = append(proj, strings.TrimSuffix(l, "\r"))
		}
		if idx == targetIdx {
			pEnd = len(proj)
		}
		cursor = bk.Finish + 1
	}
	for _, l := range bufferLines[cursor:] {
		proj = append(proj, strings.TrimSuffix(l, "\r"))
	}
	return proj, pStart, pEnd
}

func matchedBaseIndex(baseLen int, diffs []Block, newIdx int) (int, bool) {
	if newIdx < 0 {
		return 0, false
	}
	prevOld, prevNew := 0, 0
	for _, db := range diffs {
		if newIdx < db.NewStart {
			oldIdx := prevOld + (newIdx - prevNew)
			return oldIdx, oldIdx >= 0 && oldIdx < baseLen
		}
		if newIdx < db.NewEnd {
			return 0, false
		}
		prevOld, prevNew = db.OldEnd, db.NewEnd
	}
	oldIdx := prevOld + (newIdx - prevNew)
	return oldIdx, oldIdx >= 0 && oldIdx < baseLen
}

// MergeDisjoint3Way attempts an exact 3-way line merge of ours and theirs
// relative to base. It succeeds only when every changed line span in ours and
// theirs either modifies strictly non-overlapping Base lines (e.g. adjacent-line
// hunks combined by Git where both spans replace non-empty Base ranges) or
// makes the exact same edit; any overlapping edit or zero-width insertion
// touching another edit's boundary returns (nil, false).
func MergeDisjoint3Way(base, ours, theirs []string) ([]string, bool) {
	oursClean := trimCRSlice(ours)
	theirsClean := trimCRSlice(theirs)
	baseClean := trimCRSlice(base)

	oursDiffs := DiffLines(baseClean, oursClean, WhitespaceExact, 0)
	theirsDiffs := DiffLines(baseClean, theirsClean, WhitespaceExact, 0)
	if len(oursDiffs) == 0 {
		return theirsClean, true
	}
	if len(theirsDiffs) == 0 {
		return oursClean, true
	}

	var out []string
	basePos := 0
	oi, ti := 0, 0
	for oi < len(oursDiffs) && ti < len(theirsDiffs) {
		od, td := oursDiffs[oi], theirsDiffs[ti]
		if od.OldStart == td.OldStart && od.OldEnd == td.OldEnd && equalSlice(oursClean[od.NewStart:od.NewEnd], theirsClean[td.NewStart:td.NewEnd]) {
			out = append(out, baseClean[basePos:od.OldStart]...)
			out = append(out, oursClean[od.NewStart:od.NewEnd]...)
			basePos = od.OldEnd
			oi++
			ti++
			continue
		}
		maxStart := max(od.OldStart, td.OldStart)
		minEnd := min(od.OldEnd, td.OldEnd)
		if maxStart < minEnd {
			return nil, false
		}
		if maxStart == minEnd && (od.OldStart == od.OldEnd || td.OldStart == td.OldEnd) {
			return nil, false
		}
		if od.OldEnd <= td.OldStart {
			if od.OldStart < basePos {
				return nil, false
			}
			out = append(out, baseClean[basePos:od.OldStart]...)
			out = append(out, oursClean[od.NewStart:od.NewEnd]...)
			basePos = od.OldEnd
			oi++
		} else {
			if td.OldStart < basePos {
				return nil, false
			}
			out = append(out, baseClean[basePos:td.OldStart]...)
			out = append(out, theirsClean[td.NewStart:td.NewEnd]...)
			basePos = td.OldEnd
			ti++
		}
	}
	for ; oi < len(oursDiffs); oi++ {
		od := oursDiffs[oi]
		if od.OldStart < basePos {
			return nil, false
		}
		out = append(out, baseClean[basePos:od.OldStart]...)
		out = append(out, oursClean[od.NewStart:od.NewEnd]...)
		basePos = od.OldEnd
	}
	for ; ti < len(theirsDiffs); ti++ {
		td := theirsDiffs[ti]
		if td.OldStart < basePos {
			return nil, false
		}
		out = append(out, baseClean[basePos:td.OldStart]...)
		out = append(out, theirsClean[td.NewStart:td.NewEnd]...)
		basePos = td.OldEnd
	}
	out = append(out, baseClean[basePos:]...)
	return out, true
}

func trimCRSlice(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.TrimSuffix(s, "\r")
	}
	return out
}

func equalSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// checkConflictBlock verifies the ranges of a parsed block point forward and
// stay inside the text. A reliable parse implies this, but the resolver
// depends on it, so it is checked before any line is copied.
func checkConflictBlock(b ConflictBlock, n int) error {
	// TheirsEnd and Finish are the same line: ParseConflictMarkers records
	// the closing marker as both the exclusive end of the theirs section and
	// the marker line itself.
	ok := b.Begin >= 0 && b.Begin < b.OursStart && b.OursStart <= b.OursEnd &&
		b.OursEnd < b.TheirsStart && b.TheirsStart <= b.TheirsEnd &&
		b.TheirsEnd <= b.Finish && b.Finish < n
	if b.HasBase() {
		ok = ok && b.BaseStart == b.OursEnd+1 && b.BaseEnd >= b.BaseStart && b.BaseEnd+1 == b.TheirsStart
	}
	if !ok {
		return ErrConflictMarkers
	}
	return nil
}
