package diffmodel

import (
	"testing"

	"viff/internal/domain"
)

func TestComputeUnchangedFoldsPreservesContextAroundChanges(t *testing.T) {
	folds := ComputeUnchangedFolds(20, [][2]int{{10, 11}}, 3, 4)
	if len(folds) != 2 {
		t.Fatalf("folds = %+v, want 2 spans", folds)
	}
	if folds[0].Start != 0 || folds[0].End != 7 || folds[0].Lines() != 7 {
		t.Fatalf("folds[0] = %+v, want [0, 7)", folds[0])
	}
	if folds[1].Start != 14 || folds[1].End != 20 || folds[1].Lines() != 6 {
		t.Fatalf("folds[1] = %+v, want [14, 20)", folds[1])
	}
}

func TestDetectMovedBlocksMarksVerbatimRelocatedFunction(t *testing.T) {
	oldLines := []string{
		"package demo",
		"func helper() int {",
		"\treturn 42",
		"}",
		"func main() {",
		"\tv := helper()",
		"\tprintln(v)",
		"}",
	}
	newLines := []string{
		"package demo",
		"func main() {",
		"\tv := helper()",
		"\tprintln(v)",
		"}",
		"// relocated below main",
		"func helper() int {",
		"\treturn 42",
		"}",
	}
	blocks := domain.DiffLines(oldLines, newLines, domain.WhitespaceExact, 0)
	movedOld, movedNew := DetectMovedBlocks(oldLines, newLines, blocks, 3)

	for _, idx := range []int{1, 2, 3} {
		if !movedOld[idx] {
			t.Fatalf("old line %d (%q) should be marked moved", idx, oldLines[idx])
		}
	}
	for _, idx := range []int{6, 7, 8} {
		if !movedNew[idx] {
			t.Fatalf("new line %d (%q) should be marked moved", idx, newLines[idx])
		}
	}
	if movedNew[5] {
		t.Fatalf("newly added comment line 5 should not be marked moved")
	}

	// Symmetric case: moving helper upward from below main to above main.
	revBlocks := domain.DiffLines(newLines, oldLines, domain.WhitespaceExact, 0)
	revOld, revNew := DetectMovedBlocks(newLines, oldLines, revBlocks, 3)
	for _, idx := range []int{6, 7, 8} {
		if !revOld[idx] {
			t.Fatalf("reverse old line %d (%q) should be marked moved", idx, newLines[idx])
		}
	}
	for _, idx := range []int{1, 2, 3} {
		if !revNew[idx] {
			t.Fatalf("reverse new line %d (%q) should be marked moved", idx, oldLines[idx])
		}
	}
}
