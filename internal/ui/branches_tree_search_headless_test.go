//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"

	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/storage"
)

func TestBranchesDirectoryTreeAndSearch(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			f := newUIFixture(t)
			f.git("branch", "feature/ui/tree")
			f.git("branch", "feature/ui/search")
			f.git("branch", "docs/guide/intro")
			f.git("push", "-q", "origin", "feature/ui/tree")

			f.ws.Settings.Theme = theme
			f.win.applyTheme()
			f.start(1440, 900)
			f.win.openRepo(f.dir)
			f.settle()
			f.win.gitOpen, f.win.gitTab = true, 0
			f.win.Invalidate()
			f.settle()

			// Initially flat.
			if f.ws.Settings.BranchesTree {
				t.Fatal("BranchesTree should default to false")
			}

			// Toggle directory tree on via toolbar button and verify persistence.
			clickHitID(t, f, idBrTree)
			if !f.ws.Settings.BranchesTree {
				t.Fatal("clicking idBrTree did not enable BranchesTree")
			}
			if f.win.saveTimer == nil {
				t.Fatal("toggling idBrTree did not schedule saveSettings")
			}
			f.win.flushSettings()
			reloaded := storage.Load(f.ws.Settings.Path())
			if !reloaded.BranchesTree {
				t.Fatal("BranchesTree was not persisted to settings.json")
			}

			findRow := func(key string) (int, brRow) {
				t.Helper()
				f.win.buildBranchRows()
				for i, r := range f.win.lg.brRows {
					if r.key == key {
						return i, r
					}
				}
				t.Fatalf("missing branch row %q in %+v", key, f.win.lg.brRows)
				return -1, brRow{}
			}

			// Compacted single-child folder chain and nested shared folder.
			_, docsDir := findRow("g:local:dir:docs/guide/")
			if !docsDir.group || docsDir.title != "docs/guide" || docsDir.depth != 1 {
				t.Fatalf("docs/guide dir row = %+v, want compacted group at depth 1", docsDir)
			}
			featIdx, featDir := findRow("g:local:dir:feature/")
			if !featDir.group || featDir.title != "feature" || featDir.depth != 1 {
				t.Fatalf("feature dir row = %+v, want group at depth 1", featDir)
			}
			_, uiDir := findRow("g:local:dir:feature/ui/")
			if !uiDir.group || uiDir.title != "ui" || uiDir.depth != 2 {
				t.Fatalf("feature/ui dir row = %+v, want nested group at depth 2", uiDir)
			}
			_, leaf := findRow("refs/heads/feature/ui/tree")
			if leaf.group || leaf.title != "tree" || leaf.depth != 3 || leaf.ref == nil || leaf.ref.Short != "feature/ui/tree" {
				t.Fatalf("local leaf row = %+v, want title tree depth 3", leaf)
			}
			_, remDir := findRow("g:remote:origin:dir:feature/")
			if !remDir.group || remDir.title != "feature" || remDir.depth != 2 {
				t.Fatalf("remote feature dir row = %+v, want group at depth 2", remDir)
			}
			_, remLeaf := findRow("refs/remotes/origin/feature/ui/tree")
			if remLeaf.group || remLeaf.title != "tree" || remLeaf.depth != 4 {
				t.Fatalf("remote leaf row = %+v, want title tree depth 4", remLeaf)
			}

			f.snap("01-branches-tree-" + theme)

			// Click folder row to collapse and expand.
			clickHitID(t, f, scBranchRows.At(featIdx))
			if !f.win.lg.brClosed["g:local:dir:feature/"] {
				t.Fatal("clicking feature folder did not collapse it")
			}
			f.win.buildBranchRows()
			for _, r := range f.win.lg.brRows {
				if r.key == "refs/heads/feature/ui/tree" {
					t.Fatal("collapsed feature folder still showed descendant row")
				}
			}
			clickHitID(t, f, scBranchRows.At(featIdx))
			if f.win.lg.brClosed["g:local:dir:feature/"] {
				t.Fatal("clicking collapsed feature folder did not expand it")
			}

			// Collapse remote + feature locally, then search to confirm auto-expand and filtering.
			f.win.lg.brClosed["g:local:dir:feature/"] = true
			f.win.lg.brClosed["g:remote"] = true
			f.win.Invalidate()
			f.settle()

			clickHitID(t, f, idBrSearch)
			if err := f.s.Type("ui/search"); err != nil {
				t.Fatal(err)
			}
			f.settle()
			f.win.buildBranchRows()
			foundSearch := false
			for _, r := range f.win.lg.brRows {
				if r.key == "g:remote" || r.key == "g:tags" {
					t.Fatalf("search should hide empty section %q", r.key)
				}
				if r.key == "refs/heads/feature/ui/search" {
					foundSearch = true
				}
				if r.key == "refs/heads/feature/ui/tree" {
					t.Fatalf("search leaked non-matching branch %q", r.key)
				}
			}
			if !foundSearch {
				t.Fatalf("search did not auto-expand and show feature/ui/search: %+v", f.win.lg.brRows)
			}

			f.snap("02-branches-search-" + theme)

			// Down focuses branch list; Esc in search clears filter.
			if err := f.s.Keys("down"); err != nil {
				t.Fatal(err)
			}
			f.settle()
			if !f.win.focused(idBranchesTree) {
				t.Fatal("Down from branch search did not focus idBranchesTree")
			}

			// Test keyboard Left/Right collapse/expand on a folder row when not searching.
			clickHitID(t, f, idBrSearch)
			if err := f.s.Keys("escape"); err != nil {
				t.Fatal(err)
			}
			f.settle()
			if got := f.win.lg.brSearch.String(); got != "" {
				t.Fatalf("Escape did not clear branch search: %q", got)
			}
			if err := f.s.Keys("down"); err != nil {
				t.Fatal(err)
			}
			f.settle()
			if !f.win.focused(idBranchesTree) {
				t.Fatal("Down after clearing search did not focus idBranchesTree")
			}
			f.win.lg.brClosed["g:local:dir:feature/"] = false
			f.win.lg.brClosed["g:remote"] = false
			f.win.lg.brSel = "g:local:dir:feature/"
			f.win.Invalidate()
			f.settle()
			if f.win.lg.brClosed["g:local:dir:feature/"] {
				t.Fatal("expected feature folder to be expanded before Left key")
			}
			if err := f.s.Keys("left"); err != nil {
				t.Fatal(err)
			}
			f.settle()
			if !f.win.lg.brClosed["g:local:dir:feature/"] {
				t.Fatal("Left arrow did not collapse focused feature folder")
			}
			if err := f.s.Keys("right"); err != nil {
				t.Fatal(err)
			}
			f.settle()
			if f.win.lg.brClosed["g:local:dir:feature/"] {
				t.Fatal("Right arrow did not expand focused feature folder")
			}

			// Empty search state.
			clickHitID(t, f, idBrSearch)
			if err := f.s.Type("definitely-no-such-branch"); err != nil {
				t.Fatal(err)
			}
			f.settle()
			if !f.s.HasText(f.win.t(i18n.BranchSearchEmpty)) {
				t.Fatalf("empty search message missing; texts: %s", strings.Join(f.s.Texts(), " | "))
			}
			f.assertIdle()
		})
	}
}

func TestDeleteLocalBranchPromptsRemoteDelete(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	var tracked domain.Ref
	for _, r := range f.ws.Repo.Refs {
		if r.Kind == domain.RefLocal && r.Short == "feature/search" {
			tracked = r
			break
		}
	}
	if tracked.Name == "" {
		t.Fatal("fixture missing local branch feature/search")
	}

	// Ensure remote branch exists before deletion.
	if out := strings.TrimSpace(f.git("ls-remote", "--heads", "origin", "feature/search")); out == "" {
		t.Fatal("expected origin/feature/search to exist before test")
	}

	f.ws.DeleteBranch(tracked, false)
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.s.HasText("Delete Remote Branch")
	}, 5*time.Second); err != nil {
		t.Fatalf("notice balloon did not show Delete Remote Branch action: %v\ntexts: %s", err, strings.Join(f.s.Texts(), " | "))
	}

	// Verify both actions fit within the balloon bounds.
	var balloonRight float32
	for _, h := range f.s.Snapshot().Hits {
		if h.ID == scNoticeBalloon.At(0) {
			balloonRight = right(h.Bounds)
		}
	}
	for _, label := range []string{"Restore", "Delete Remote Branch"} {
		h, ok := f.s.Hit(label)
		if !ok {
			t.Fatalf("missing notice action %q", label)
		}
		if balloonRight > 0 && right(h.Bounds) > balloonRight {
			t.Fatalf("notice action %q overflows balloon: right=%v > balloon=%v", label, right(h.Bounds), balloonRight)
		}
	}
	f.snap("03-delete-branch-notice")

	f.click("Delete Remote Branch")
	f.settle()
	if f.win.dialog == nil || f.win.dialog.title != f.win.t(i18n.ChromeDialogDeleteRemoteBranch) {
		t.Fatalf("expected Delete Remote Branch confirmation dialog, got %+v", f.win.dialog)
	}
	f.click(f.win.t(i18n.ChromeActionDelete))
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return !f.ws.Busy() && strings.TrimSpace(f.git("ls-remote", "--heads", "origin", "feature/search")) == ""
	}, 5*time.Second); err != nil {
		t.Fatalf("remote branch was not deleted after confirming: %v", err)
	}
	f.assertIdle()
}
