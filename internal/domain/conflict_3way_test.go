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
