//go:build vivahead

package viffui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"viff/internal/domain"
)

func clickHitID(t *testing.T, f *uiFixture, id ui.ID) {
	t.Helper()
	for _, h := range f.s.Snapshot().Hits {
		if h.ID == id {
			if err := f.s.Click(h.Bounds.X+h.Bounds.Width/2, h.Bounds.Y+h.Bounds.Height/2); err != nil {
				t.Fatalf("click %v: %v", id, err)
			}
			f.s.Settle(40*time.Millisecond, time.Second)
			return
		}
	}
	t.Fatalf("hit %v not found; texts: %s", id, strings.Join(f.s.Texts(), " | "))
}

func TestCommitPanelNestedPrefixCompactedTree(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "dark"
		if !dark {
			name = "light"
		}
		t.Run(name, func(t *testing.T) {
			f := newUIFixture(t)
			f.git("reset", "--hard", "-q")
			f.git("clean", "-fdq")

			f.write("docs/decisions/note.md", "adr\n")
			f.write("internal/app/a.go", "package app\n")
			f.write("internal/ui/b.go", "package ui\n")
			f.write("internal/ui/icons/c.go", "package icons\n")
			f.write("root.txt", "root\n")

			if dark {
				f.ws.Settings.Theme = "dark"
				f.win.pal = DarkPalette()
			} else {
				f.ws.Settings.Theme = "light"
				f.win.pal = LightPalette()
			}
			f.win.theme = f.win.pal.viewTheme()
			f.start(1440, 900)
			f.win.cm.msgCollapsed = true
			f.win.openRepo(f.dir)
			f.settle()

			// Toggle Group by Directory on via the toolbar button.
			clickHitID(t, f, idCmGroup)
			if !f.ws.Settings.CommitTree {
				t.Fatal("clicking idCmGroup did not enable CommitTree")
			}

			v := &f.win.cm
			findDir := func(dirPath string) (int, changeRow) {
				for i, r := range v.rows {
					if r.kind == rowDir && r.area == domain.AreaUntracked && r.dir == dirPath {
						return i, r
					}
				}
				t.Fatalf("missing dir row %q in %+v", dirPath, v.rows)
				return -1, changeRow{}
			}

			_, docsRow := findDir("docs/decisions")
			if docsRow.label != "docs/decisions" || docsRow.depth != 1 || docsRow.count != 1 {
				t.Fatalf("docs/decisions row = %+v, want compacted depth 1 count 1", docsRow)
			}
			idxInternal, internalRow := findDir("internal")
			if internalRow.label != "internal" || internalRow.depth != 1 || internalRow.count != 3 {
				t.Fatalf("internal row = %+v, want depth 1 count 3", internalRow)
			}
			_, appRow := findDir("internal/app")
			if appRow.label != "app" || appRow.depth != 2 || appRow.count != 1 {
				t.Fatalf("internal/app row = %+v, want label app depth 2 count 1", appRow)
			}
			idxUI, uiRow := findDir("internal/ui")
			if uiRow.label != "ui" || uiRow.depth != 2 || uiRow.count != 2 {
				t.Fatalf("internal/ui row = %+v, want label ui depth 2 count 2", uiRow)
			}
			_, iconsRow := findDir("internal/ui/icons")
			if iconsRow.label != "icons" || iconsRow.depth != 3 || iconsRow.count != 1 {
				t.Fatalf("internal/ui/icons row = %+v, want label icons depth 3 count 1", iconsRow)
			}

			f.snap("01-commit-tree-" + name)

			// rowPaths on nested parent directory must return every descendant path.
			gotPaths := slices.Clone(f.win.rowPaths(internalRow))
			slices.Sort(gotPaths)
			wantPaths := []string{"internal/app/a.go", "internal/ui/b.go", "internal/ui/icons/c.go"}
			if !slices.Equal(gotPaths, wantPaths) {
				t.Fatalf("rowPaths(internal) = %v, want %v", gotPaths, wantPaths)
			}

			// Checking parent directory selects all 3 descendant files.
			clear(v.sel)
			f.win.toggleRowCheck(idxInternal)
			if !f.win.changesRowChecked(idxInternal) {
				t.Fatal("internal checkbox not filled after toggle")
			}
			for _, p := range wantPaths {
				if !v.sel[rowKey(domain.AreaUntracked, p)] {
					t.Fatalf("missing checked descendant %q: %v", p, v.sel)
				}
			}

			// Unchecking clears them, then checking only internal/ui and
			// collapsing ancestor internal must still yield only ui's 2 files.
			f.win.toggleRowCheck(idxInternal)
			if len(v.sel) != 0 {
				t.Fatalf("uncheck left selection %v", v.sel)
			}
			v.sel[uiRow.key] = true
			v.collapsed[internalRow.key] = true
			f.win.buildRows()
			selected := f.win.selectedEntries()
			var selPaths []string
			for _, r := range selected {
				selPaths = append(selPaths, r.entry.Path)
			}
			slices.Sort(selPaths)
			if !slices.Equal(selPaths, []string{"internal/ui/b.go", "internal/ui/icons/c.go"}) {
				t.Fatalf("selectedEntries with collapsed ancestor = %v", selPaths)
			}

			// Expand back via Left/Right keyboard navigation (collapse docs/decisions
			// or ensure internal row is scrolled into view, focus idChangesList, then Right).
			clear(v.sel)
			idxInternal, internalRow = findDir("internal")
			v.sel[internalRow.key] = true
			v.cursor = internalRow.key
			v.collapsed[internalRow.key] = true
			f.win.Invalidate()
			f.s.Settle(40*time.Millisecond, time.Second)
			_ = idxUI
			clickHitID(t, f, scChangeRows.At(idxInternal))
			if !v.collapsed[internalRow.key] {
				// First click toggled expand because internal was already solely selected;
				// collapse via Left key then expand via Right key to exercise both.
				if err := f.s.Keys("left"); err != nil {
					t.Fatal(err)
				}
				f.s.Settle(40*time.Millisecond, time.Second)
				if !v.collapsed[internalRow.key] {
					t.Fatal("Left key did not collapse directory")
				}
			}
			if err := f.s.Keys("right"); err != nil {
				t.Fatal(err)
			}
			f.s.Settle(40*time.Millisecond, time.Second)
			if v.collapsed[internalRow.key] {
				t.Fatal("Right key did not expand collapsed directory")
			}
			f.assertIdle()
		})
	}
}

func TestDetailsAndMultiCommitDirectoryTree(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "dark"
		if !dark {
			name = "light"
		}
		t.Run(name, func(t *testing.T) {
			f := newUIFixture(t)
			f.git("reset", "--hard", "-q")
			f.git("clean", "-fdq")

			f.write("docs/decisions/x.md", "doc\n")
			f.write("internal/app/x.go", "package app\n")
			f.write("internal/ui/y.go", "package ui\n")
			f.write("internal/ui/sub/z.go", "package sub\n")
			f.write("top.txt", "top\n")
			f.commit("Nested tree commit", "2026-10-14T09:00:00")

			f.write("internal/ui/sub/z.go", "package sub\n// updated\n")
			f.write("extra/deep/file.txt", "extra\n")
			f.commit("Second nested commit", "2026-10-14T10:00:00")

			if dark {
				f.ws.Settings.Theme = "dark"
				f.win.pal = DarkPalette()
			} else {
				f.ws.Settings.Theme = "light"
				f.win.pal = LightPalette()
			}
			f.win.theme = f.win.pal.viewTheme()
			f.start(1440, 900)
			f.win.cm.msgCollapsed = true
			f.win.openRepo(f.dir)
			f.settle()

			// Select "Nested tree commit" in Log.
			if err := f.s.ClickLabel("Nested tree commit"); err != nil {
				t.Fatalf("select commit: %v", err)
			}
			if err := f.s.WaitFor(func(app.Snapshot) bool {
				rs := f.ws.Repo
				return rs != nil && rs.Detail != nil && rs.Detail.Hash == rs.DetailHash && len(rs.Detail.Changes) == 5
			}, 10*time.Second); err != nil {
				t.Fatalf("detail did not load: %v", err)
			}
			f.s.Settle(40*time.Millisecond, time.Second)

			// Enable DetailsTree via header toggle.
			clickHitID(t, f, idDetailsGroup)
			if !f.ws.Settings.DetailsTree {
				t.Fatal("clicking idDetailsGroup did not enable DetailsTree")
			}

			rows := f.win.lg.dtRows
			if len(rows) != 10 {
				t.Fatalf("details tree len = %d, want 10: %+v", len(rows), rows)
			}
			if !rows[0].dir || rows[0].label != "docs/decisions" || rows[0].depth != 0 {
				t.Fatalf("row[0] = %+v, want compacted docs/decisions at depth 0", rows[0])
			}
			if !rows[2].dir || rows[2].label != "internal" || rows[2].count != 3 {
				t.Fatalf("row[2] = %+v, want internal count 3", rows[2])
			}

			f.snap("01-details-tree-" + name)

			// Collapse All and Expand All header buttons.
			clickHitID(t, f, idDetailsCollapse)
			if len(f.win.lg.dtRows) != 3 {
				t.Fatalf("after collapse all, len(dtRows) = %d, want 3 (docs/decisions, internal, top.txt)", len(f.win.lg.dtRows))
			}
			clickHitID(t, f, idDetailsExpand)
			if len(f.win.lg.dtRows) != 10 {
				t.Fatalf("after expand all, len(dtRows) = %d, want 10", len(f.win.lg.dtRows))
			}

			// Clicking a file opens its diff tab, while dir rows do not.
			fileRowHit, ok := findHitByID(f.s.Snapshot().Hits, scDetailRows.At(1))
			if !ok {
				t.Fatal("missing scDetailRows.At(1)")
			}
			if err := f.s.Click(fileRowHit.Bounds.X+fileRowHit.Bounds.Width/2, fileRowHit.Bounds.Y+fileRowHit.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			f.settleTab()
			if cur := f.win.ed.cur(); cur == nil || cur.src.Path != "docs/decisions/x.md" {
				t.Fatalf("opened tab = %+v, want docs/decisions/x.md", cur)
			}

			// Multi-commit selection also renders compacted directory tree.
			if dark {
				sum := f.multiCommitSelect(t, "Nested tree commit", "Second nested commit")
				if len(sum.Files) != 6 {
					t.Fatalf("multi-commit files = %d, want 6", len(sum.Files))
				}
				mrows := f.win.lg.multi.rows
				if len(mrows) <= len(sum.Files) {
					t.Fatalf("expected directory rows in multi-commit tree, got %+v", mrows)
				}
				foundExtra := false
				for _, mr := range mrows {
					if mr.dir && mr.label == "extra/deep" {
						foundExtra = true
					}
				}
				if !foundExtra {
					t.Fatalf("multi-commit tree missing compacted extra/deep dir: %+v", mrows)
				}
				f.snap("02-multi-commit-tree-dark")
			}
			f.assertIdle()
		})
	}
}
