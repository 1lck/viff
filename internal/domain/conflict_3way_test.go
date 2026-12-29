package domain

import (
	"slices"
	"strings"
	"testing"
)

func TestMapConflictBlockBaseAndMergeDisjoint3Way(t *testing.T) {
	base := []string{"package cfg", "host = localhost", "port = 8080", "timeout = 30"}
	buffer := strings.Join([]string{
		"package cfg",
		"<<<<<<< HEAD",
		"host = 127.0.0.1",
		"port = 8080",
		"=======",
		"host = localhost",
		"port = 9090",
		">>>>>>> feature",
		"timeout = 30",
	}, "\n")
	bufLines, _ := SplitLines(buffer)

	mappedBase, ok := MapConflictBlockBaseLines(base, bufLines, 0)
	if !ok || !slices.Equal(mappedBase, []string{"host = localhost", "port = 8080"}) {
		t.Fatalf("MapConflictBlockBaseLines = (%v, %v), want [host = localhost, port = 8080]", mappedBase, ok)
	}

	// Resetting block 0 to Base restores common-ancestor lines.
	restored, err := ReplaceConflictBlock(buffer, 0, mappedBase)
	if err != nil {
		t.Fatalf("ReplaceConflictBlock: %v", err)
	}
	if want := strings.Join(base, "\n"); restored != want {
		t.Fatalf("restored = %q, want %q", restored, want)
	}

	// MergeDisjoint3Way merges adjacent non-overlapping edits cleanly.
	merged, clean := MergeDisjoint3Way(
		mappedBase,
		[]string{"host = 127.0.0.1", "port = 8080"},
		[]string{"host = localhost", "port = 9090"},
	)
	if !clean || !slices.Equal(merged, []string{"host = 127.0.0.1", "port = 9090"}) {
		t.Fatalf("MergeDisjoint3Way disjoint = (%v, %v), want [host = 127.0.0.1, port = 9090]", merged, clean)
	}

	// Overlapping differing edits on the same Base line return clean == false.
	if _, overlapClean := MergeDisjoint3Way(
		[]string{"port = 8080"},
		[]string{"port = 8081"},
		[]string{"port = 9090"},
	); overlapClean {
		t.Fatal("expected overlapping differing edits to refuse auto-merge")
	}
}

func TestMapConflictBlockBaseRejectsHoistedAndZdiff3Ambiguity(t *testing.T) {
	// Counterexample 1: length-changing edit hoisted above <<<<<<< before a
	// modify/delete conflict must NOT return an empty Base slice.
	base1 := []string{"common1", "conflict_line", "end"}
	hoistedModDel := strings.Split(strings.Join([]string{
		"h1",
		"h2",
		"h3",
		"<<<<<<< HEAD",
		"ours_modified",
		"=======",
		">>>>>>> branch",
		"end",
	}, "\n"), "\n")
	if got, ok := MapConflictBlockBaseLines(base1, hoistedModDel, 0); ok {
		t.Fatalf("expected unanchored hoisted modify/delete conflict to return ok=false, got (%v, true)", got)
	}

	// Counterexample 2: length-changing edit hoisted above <<<<<<< before two
	// lines must NOT return a shifted Base slice that would duplicate lines.
	base2 := []string{"old_header", "host = localhost", "port = 8080"}
	hoistedDisjoint := strings.Split(strings.Join([]string{
		"new_h1",
		"new_h2",
		"<<<<<<< HEAD",
		"host = 127.0.0.1",
		"port = 8080",
		"=======",
		"host = localhost",
		"port = 9090",
		">>>>>>> branch",
	}, "\n"), "\n")
	if got, ok := MapConflictBlockBaseLines(base2, hoistedDisjoint, 0); ok {
		t.Fatalf("expected unanchored hoisted header conflict to return ok=false, got (%v, true)", got)
	}

	// zdiff3 markers with hoisted common prefix/suffix leave ||||||| untrimmed;
	// when stage-1 baseLines are present, MapConflictBlockBaseLines must refuse
	// rather than returning the untrimmed ||||||| lines.
	baseZ := []string{"old_pre", "conflict_a", "old_post"}
	zdiff3Buf := strings.Split(strings.Join([]string{
		"new_pre",
		"<<<<<<< HEAD",
		"ours_x",
		"||||||| merged common ancestors",
		"old_pre",
		"conflict_a",
		"old_post",
		"=======",
		"theirs_y",
		">>>>>>> branch",
		"new_post",
	}, "\n"), "\n")
	if got, ok := MapConflictBlockBaseLines(baseZ, zdiff3Buf, 0); ok {
		t.Fatalf("expected zdiff3 hoisted markers to return ok=false, got (%v, true)", got)
	}
}

func TestMergeDisjoint3WayRejectsBoundaryTouchingInsertions(t *testing.T) {
	// Insertion at start boundary of other side's modification/deletion.
	if got, ok := MergeDisjoint3Way(
		[]string{"a", "b"},
		[]string{"inserted", "a", "b"},
		[]string{"a_mod", "b"},
	); ok {
		t.Fatalf("expected start-boundary insertion against modification to refuse auto-merge, got %v", got)
	}
	// Insertion at end boundary of other side's modification/deletion.
	if got, ok := MergeDisjoint3Way(
		[]string{"a", "b"},
		[]string{"a_mod", "b"},
		[]string{"a", "inserted", "b"},
	); ok {
		t.Fatalf("expected end-boundary insertion against modification to refuse auto-merge, got %v", got)
	}
	// Insertion strictly inside a multi-line deletion/rewrite.
	if got, ok := MergeDisjoint3Way(
		[]string{"a", "b", "c"},
		[]string{"rewritten"},
		[]string{"a", "inserted", "b", "c"},
	); ok {
		t.Fatalf("expected interior insertion inside multi-line rewrite to refuse auto-merge, got %v", got)
	}
}
