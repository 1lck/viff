package viffui

import (
	"slices"
	"testing"
)

func TestBuildCompactFileTreePrefixCompactionAndSharedParents(t *testing.T) {
	items := []string{
		"docs/decisions/0055.md",
		"internal/app/a.go",
		"internal/ui/b.go",
		"internal/ui/icons/c.go",
		"pkg/deep/chain/file.go",
		"root.txt",
	}
	rows := buildCompactFileTree(items, func(s string) string { return s }, 0, "", nil)

	type wantRow struct {
		dir     bool
		label   string
		dirPath string
		depth   int
		count   int
	}
	want := []wantRow{
		{dir: true, label: "docs/decisions", dirPath: "docs/decisions", depth: 0, count: 1},
		{dir: false, label: "0055.md", depth: 1},
		{dir: true, label: "internal", dirPath: "internal", depth: 0, count: 3},
		{dir: true, label: "app", dirPath: "internal/app", depth: 1, count: 1},
		{dir: false, label: "a.go", depth: 2},
		{dir: true, label: "ui", dirPath: "internal/ui", depth: 1, count: 2},
		{dir: true, label: "icons", dirPath: "internal/ui/icons", depth: 2, count: 1},
		{dir: false, label: "c.go", depth: 3},
		{dir: false, label: "b.go", depth: 2},
		{dir: true, label: "pkg/deep/chain", dirPath: "pkg/deep/chain", depth: 0, count: 1},
		{dir: false, label: "file.go", depth: 1},
		{dir: false, label: "root.txt", depth: 0},
	}

	if len(rows) != len(want) {
		t.Fatalf("len(rows) = %d, want %d: %+v", len(rows), len(want), rows)
	}
	for i, w := range want {
		got := rows[i]
		if got.dir != w.dir || got.label != w.label || got.dirPath != w.dirPath || got.depth != w.depth || got.count != w.count {
			t.Errorf("row[%d] = %+v, want %+v", i, got, w)
		}
	}
	// Verify recursive indices on "internal" cover all 3 descendant items.
	if !slices.Equal(rows[2].indices, []int{1, 2, 3}) {
		t.Fatalf("internal.indices = %v, want [1 2 3]", rows[2].indices)
	}
}

func TestBuildCompactFileTreeCompactsInsideSharedParent(t *testing.T) {
	items := []string{
		"internal/app/sub/deep/a.go",
		"internal/ui/b.go",
	}
	rows := buildCompactFileTree(items, func(s string) string { return s }, 1, "1:", nil)

	if len(rows) != 5 {
		t.Fatalf("len(rows) = %d, want 5: %+v", len(rows), rows)
	}
	if !rows[0].dir || rows[0].label != "internal" || rows[0].depth != 1 || rows[0].key != "1:internal/" {
		t.Fatalf("row[0] = %+v", rows[0])
	}
	if !rows[1].dir || rows[1].label != "app/sub/deep" || rows[1].dirPath != "internal/app/sub/deep" || rows[1].depth != 2 {
		t.Fatalf("row[1] = %+v", rows[1])
	}
}

func TestBuildCompactFileTreeCollapseAndHelpers(t *testing.T) {
	items := []string{
		"internal/app/a.go",
		"internal/ui/icons/c.go",
		"root.txt",
	}
	collapsed := map[string]bool{}
	collapseAllTreeDirs(items, func(s string) string { return s }, "2:", collapsed)
	if !collapsed["2:internal/"] || !collapsed["2:internal/app/"] || !collapsed["2:internal/ui/icons/"] {
		t.Fatalf("collapseAllTreeDirs missed nested keys: %v", collapsed)
	}

	rows := buildCompactFileTree(items, func(s string) string { return s }, 1, "2:", collapsed)
	if len(rows) != 2 || !rows[0].dir || rows[0].count != 2 || rows[1].label != "root.txt" {
		t.Fatalf("collapsed rows = %+v", rows)
	}

	if !dirContainsPath("internal", "internal/ui/icons/c.go") || dirContainsPath("internal", "internal2/a.go") {
		t.Fatal("dirContainsPath prefix boundary check failed")
	}
	sel := map[string]bool{"2:internal/ui/": true}
	if !hasSelectedDirAncestor(sel, "2:", "internal/ui/icons/c.go") {
		t.Fatal("hasSelectedDirAncestor missed ancestor internal/ui/")
	}
	if hasSelectedDirAncestor(sel, "2:", "internal/app/a.go") {
		t.Fatal("hasSelectedDirAncestor falsely matched internal/app/a.go")
	}
}
