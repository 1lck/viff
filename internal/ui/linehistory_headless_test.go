//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"

	vapp "viff/internal/app"
	"viff/internal/i18n"
)

func TestHeadlessLineHistoryDialogAndPickaxeSearch(t *testing.T) {
	f := newUIFixture(t)

	// Commit history where NEEDLE_XYZ_42 is added in code in one commit,
	// mentioned only in the commit message in a second commit, and rotated in code
	// in a third commit.
	f.commit("Clean fixture baseline", "2026-10-13T09:00:00")
	f.write("needle.go", "package main\n\nfunc token() string {\n\treturn \"NEEDLE_XYZ_42\"\n}\n")
	f.commit("Introduce token function", "2026-10-14T09:00:00")
	f.write("docs_note.txt", "unrelated note\n")
	f.commit("Docs mentioning NEEDLE_XYZ_42 in message only", "2026-10-15T09:00:00")
	f.write("needle.go", "package main\n\nfunc token() string {\n\treturn \"ROTATED_XYZ_99\"\n}\n")
	f.commit("Rotate token return value", "2026-10-16T09:00:00")

	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	// 1. Open needle.go in File Viewer, select lines 3..5, and open Show History for Selection.
	f.win.openFileView("needle.go", "", false)
	f.settleTab()
	tab := f.win.ed.cur()
	if tab == nil || !tab.src.View {
		t.Fatal("expected needle.go file view tab")
	}
	tab.textSel = textSel{
		anchor: selPoint{line: 2, cell: 0},
		focus:  selPoint{line: 4, cell: 1},
		set:    true,
		kind:   selFile,
	}
	rev, lpath, startLine, endLine, ok := tab.selectedLineRange()
	if !ok || lpath != "needle.go" || startLine != 3 || endLine != 5 {
		t.Fatalf("selectedLineRange() = (%+v, %q, %d, %d, %v), want needle.go L3..L5", rev, lpath, startLine, endLine, ok)
	}
	f.win.openLineHistoryDialog(rev, lpath, startLine, endLine)
	f.win.Invalidate()
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		if f.s.HasText(f.win.t(i18n.LineHistoryLoading)) {
			return false
		}
		_, ok := f.s.Hit(f.win.t(i18n.LineHistoryShowInLog))
		return ok
	}, 10*time.Second); err != nil {
		t.Fatalf("line history dialog did not load commits: %v\ntexts: %s", err, strings.Join(f.s.Texts(), " | "))
	}
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	snap := f.s.Snapshot()
	row0, ok0 := findHitByID(snap.Hits, scLineHistoryRows.At(0))
	row1, ok1 := findHitByID(snap.Hits, scLineHistoryRows.At(1))
	if !ok0 || !ok1 || row0.Label != "Rotate token return value" || row1.Label != "Introduce token function" {
		t.Fatalf("line history rows = (%+v/%v, %+v/%v), want Rotate & Introduce commits", row0, ok0, row1, ok1)
	}
	if _, extra := findHitByID(snap.Hits, scLineHistoryRows.At(2)); extra {
		t.Fatal("unexpected third row in line history dialog")
	}

	// Confirming the dialog ("Show in Log") closes the dialog and reveals the selected commit in Log.
	f.click(f.win.t(i18n.LineHistoryShowInLog))
	f.settle()
	if f.win.dialog != nil {
		t.Fatal("expected line history dialog to close after Show in Log")
	}
	if len(f.ws.Repo.Log.Commits) == 0 || f.win.lg.cursor == "" {
		t.Fatal("expected Show in Log to select commit in Log")
	}

	// 2. Test Pickaxe Search chip in Log toolbar: Message mode vs Diff (-S) vs Regex (-G).
	f.win.gitOpen = true
	f.win.gitTab = 0
	setText(f.win.lg.search, "NEEDLE_XYZ_42")
	f.win.applyLogText()
	f.settle()
	// Default message grep matches ONLY the commit whose message mentioned NEEDLE_XYZ_42.
	if len(f.ws.Repo.Log.Commits) != 1 || f.ws.Repo.Log.Commits[0].Subject != "Docs mentioning NEEDLE_XYZ_42 in message only" {
		t.Fatalf("default message grep commits = %+v", f.ws.Repo.Log.Commits)
	}

	// Switch Match chip -> Diff Content (-S).
	f.click(f.win.t(i18n.LogSearchModeLabel))
	f.click(f.win.t(i18n.LogSearchModePickaxeLiteral))
	f.settle()
	if f.ws.Repo.Log.Filter.Pickaxe != vapp.PickaxeLiteral {
		t.Fatalf("Pickaxe = %v, want PickaxeLiteral", f.ws.Repo.Log.Filter.Pickaxe)
	}
	if len(f.ws.Repo.Log.Commits) != 2 {
		t.Fatalf("PickaxeLiteral commits = %+v, want 2 commits (Introduce & Rotate)", f.ws.Repo.Log.Commits)
	}

	// Switch language to Simplified Chinese and switch Match chip -> Diff Regex (-G).
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)

	setText(f.win.lg.search, `(NEEDLE|ROTATED)_XYZ_[0-9]+`)
	f.click(f.win.t(i18n.LogSearchModeLabel) + ": " + f.win.t(i18n.LogSearchModeChipLiteral))
	f.click(f.win.t(i18n.LogSearchModePickaxeRegex))
	f.settle()
	if f.ws.Repo.Log.Filter.Pickaxe != vapp.PickaxeRegex || len(f.ws.Repo.Log.Commits) != 2 {
		t.Fatalf("PickaxeRegex in zh-CN commits = %+v", f.ws.Repo.Log.Commits)
	}

	// Regression: invoking showInLog while Pickaxe mode (-S / -G) is active for a
	// commit excluded by that pickaxe query must reset Pickaxe to PickaxeNone and
	// reveal the requested commit rather than leaving the Log blank.
	msgOnlyHash := strings.TrimSpace(f.git("rev-parse", "HEAD~1"))
	f.win.showInLog(msgOnlyHash)
	f.settle()
	if f.ws.Repo.Log.Filter.Pickaxe != vapp.PickaxeNone {
		t.Fatalf("showInLog left Pickaxe = %v, want PickaxeNone", f.ws.Repo.Log.Filter.Pickaxe)
	}
	if f.win.lg.cursor != msgOnlyHash {
		t.Fatalf("showInLog cursor = %q, want %q", f.win.lg.cursor, msgOnlyHash)
	}
	f.assertIdle()
}
