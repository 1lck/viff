package diffmodel

import (
	"testing"

	"viff/internal/domain"
)

func TestDiffFoldsAndProjectionRoundTrip(t *testing.T) {
	blocks := []domain.Block{{OldStart: 10, OldEnd: 11, NewStart: 10, NewEnd: 12}}
	folds := DiffFolds(blocks, 22, 23)
	if len(folds) != 2 {
		t.Fatalf("folds = %+v, want 2 spans", folds)
	}
	if folds[0] != (FoldRange{OldStart: 0, NewStart: 0, Count: 7}) {
		t.Fatalf("folds[0] = %+v, want {0 0 7}", folds[0])
	}
	if folds[1] != (FoldRange{OldStart: 14, NewStart: 15, Count: 8}) {
		t.Fatalf("folds[1] = %+v, want {14 15 8}", folds[1])
	}

	projNew := ProjectFolds(23, folds, false, nil)
	// 23 lines - (7-1) - (8-1) = 10 visible rows.
	if projNew.Total != 10 {
		t.Fatalf("projNew.Total = %d, want 10", projNew.Total)
	}
	if foldIdx, count := projNew.HiddenAt(0); foldIdx != 0 || count != 7 {
		t.Fatalf("HiddenAt(0) = (%d, %d), want (0, 7)", foldIdx, count)
	}
	// Source line 10 (start of changed block) maps to row 10 - 6 = 4.
	if got := projNew.Row(10); got != 4 {
		t.Fatalf("Row(10) = %d, want 4", got)
	}
	if got := projNew.Source(4); got != 10 {
		t.Fatalf("Source(4) = %d, want 10", got)
	}

	// Expanding fold 0 restores its 6 hidden rows while keeping fold 1 collapsed.
	projExpanded := ProjectFolds(23, folds, false, map[int]bool{0: true})
	if projExpanded.Total != 16 {
		t.Fatalf("projExpanded.Total = %d, want 16", projExpanded.Total)
	}
}

func TestDetectMovedLinesAndBudget(t *testing.T) {
	oldLines := []string{
		"package demo",
		"func helper() int {",
		"\tx := 42",
		"\treturn x + 1",
		"}",
		"func main() {",
		"\tprintln(1)",
		"\tprintln(2)",
		"\tprintln(3)",
		"}",
	}
	// helper() is relocated below main() and indented inside a block.
	newLines := []string{
		"package demo",
		"func main() {",
		"\tprintln(1)",
		"\tprintln(2)",
		"\tprintln(3)",
		"}",
		"\tfunc helper() int {",
		"\t\tx := 42",
		"\t\treturn x + 1",
		"\t}",
	}
	blocks := domain.DiffLines(oldLines, newLines, domain.WhitespaceExact, 0)
	movedOld, movedNew := DetectMovedLines(oldLines, newLines, blocks)
	if len(movedOld) == 0 || len(movedNew) == 0 {
		t.Fatalf("expected moved lines to be detected; blocks=%+v", blocks)
	}
	for _, idx := range []int{1, 2, 3} {
		if !movedOld[idx] {
			t.Fatalf("expected old line %d (%q) marked moved", idx, oldLines[idx])
		}
	}
	for _, idx := range []int{6, 7, 8} {
		if !movedNew[idx] {
			t.Fatalf("expected new line %d (%q) marked moved", idx, newLines[idx])
		}
	}

	// Files exceeding MaxMovedScanLines skip scanning cleanly.
	huge := make([]string, MaxMovedScanLines)
	for i := range huge {
		huge[i] = "line content"
	}
	if mo, mn := DetectMovedLines(huge, huge, []domain.Block{{OldStart: 0, OldEnd: 10, NewStart: 20, NewEnd: 30}}); mo != nil || mn != nil {
		t.Fatal("expected nil masks above MaxMovedScanLines")
	}
}
