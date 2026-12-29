//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/i18n"
)

func clickHitByID(t *testing.T, f *uiFixture, id ui.ID) {
	t.Helper()
	hit, ok := findHitByID(f.s.Snapshot().Hits, id)
	if !ok {
		t.Fatalf("missing hit for ID %v", id)
	}
	if err := f.s.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("Click(%v): %v", id, err)
	}
}

func TestHeadlessContentHashReviewedAndReviewBasketPrompt(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	// 1. Open main.go diff and toggle Reviewed from the Diff toolbar.
	f.click("main.go")
	f.settleTab()
	tab := f.win.ed.cur()
	if tab == nil || tab.src.Path != "main.go" {
		t.Fatal("expected main.go diff tab")
	}
	f.win.toggleTabReviewed(tab)
	f.s.Settle(40*time.Millisecond, time.Second)
	if !f.ws.IsWorkingFileReviewed("main.go") {
		t.Fatal("expected main.go to be marked Reviewed")
	}

	// External AI modifies main.go on disk -> Refresh automatically clears Reviewed!
	f.write("main.go", mainV3+"\n// external AI follow-up edit\n")
	f.ws.Refresh(false)
	f.settle()
	if f.ws.IsWorkingFileReviewed("main.go") {
		t.Fatal("external modification on disk did not clear main.go Reviewed mark")
	}

	// 2. Add a Review Note via dialog, open Review Basket from toolbar button,
	// verify EN and ZH-CN rendering, and Copy Review Prompt to clipboard.
	tab = f.win.ed.cur()
	tab.textSel = textSel{
		anchor: selPoint{line: 0, cell: 0},
		focus:  selPoint{line: 2, cell: 1},
		set:    true,
		kind:   selNewPane,
	}
	f.win.openAddReviewNoteFromTab(tab)
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	if f.win.dialog == nil {
		t.Fatal("expected Add Review Note dialog")
	}
	if err := f.s.Type("Extract port parsing into a dedicated helper"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.click(f.win.t(i18n.ReviewAddNoteOK))
	f.s.Settle(60*time.Millisecond, 2*time.Second)

	if len(f.ws.Repo.ReviewNotes) != 1 {
		t.Fatalf("ReviewNotes = %+v, want 1 note", f.ws.Repo.ReviewNotes)
	}

	// 3. Open read-only File Viewer tab and verify Add Review Note + Notes (N)
	// toolbar buttons work there as well, and deleting a note updates the dialog
	// header count immediately.
	f.win.showDiff(vapp.DiffSource{Path: "main.go", View: true}, true)
	f.settleTab()
	fileTab := f.win.ed.cur()
	if fileTab == nil || !fileTab.src.View {
		t.Fatal("expected read-only File Viewer tab")
	}
	clickHitByID(t, f, idDiffAddNote)
	f.s.Settle(40*time.Millisecond, time.Second)
	if err := f.s.Type("Second note from File Viewer"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.click(f.win.t(i18n.ReviewAddNoteOK))
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if len(f.ws.Repo.ReviewNotes) != 2 || f.ws.Repo.ReviewNotes[1].Side != "file" {
		t.Fatalf("ReviewNotes after File Viewer note = %+v, want 2 notes with side=file", f.ws.Repo.ReviewNotes)
	}

	// 4. Test Compare Commits checkbox pointer hit priority: clicking the
	// checkbox toggles Reviewed instead of being swallowed by the row hit area.
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	prev := strings.TrimSpace(f.git("rev-parse", "HEAD~1"))
	f.win.openCompareCommits(prev, head)
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		return f.s.HasText("file changed") || f.s.HasText("files changed")
	}, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	clickHitByID(t, f, scCompareReviewChecks.At(0))
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if !f.s.HasText("1/1 reviewed") && !f.s.HasText("1/") {
		t.Fatalf("Compare Commits checkbox click did not mark row reviewed; texts: %v", f.s.Texts())
	}
	f.win.closeDialog()
	f.s.Settle(40*time.Millisecond, time.Second)

	// Switch to Simplified Chinese, click "批注 (2)" toolbar button on File Viewer,
	// remove the second note, verify title updates to (1), and copy prompt.
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)

	f.click("批注 (2)")
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if f.win.dialog == nil {
		t.Fatal("expected Review Basket dialog")
	}
	clickHitByID(t, f, scReviewBasketRows.At(1))
	f.s.Settle(40*time.Millisecond, time.Second)
	clickHitByID(t, f, idReviewBasketDelete)
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if !strings.Contains(f.win.dialog.title, "(1)") {
		t.Fatalf("Review Basket title after delete = %q, want (1)", f.win.dialog.title)
	}
	f.click(f.win.t(i18n.ReviewBasketCopyOK))
	f.s.Settle(60*time.Millisecond, 2*time.Second)

	clip := f.s.Driver().Clipboard()
	if !strings.Contains(clip, "`main.go` (L1–L3)") || !strings.Contains(clip, "Extract port parsing into a dedicated helper") {
		t.Fatalf("clipboard review prompt missing expected markdown:\n%s", clip)
	}

	// 5. Verify staged rename + unstaged edit (RM) opens cleanly via openNextUnreviewedWorkingFile.
	f.git("mv", "README.md", "README-renamed.md")
	f.write("README-renamed.md", "renamed and edited in worktree\n")
	f.ws.Refresh(false)
	f.settle()
	f.ws.SetWorkingFilesReviewed([]string{"main.go", "new.txt"}, true)
	f.win.openNextUnreviewedWorkingFile("")
	f.settleTab()
	rmTab := f.win.ed.cur()
	if rmTab == nil || rmTab.src.Path != "README-renamed.md" || rmTab.src.OldPath != "" {
		t.Fatalf("RM NextUnreviewed tab = %+v, want Path=README-renamed.md OldPath=\"\"", rmTab)
	}
	if rmTab.res == nil || !rmTab.res.Old.Content.Exists {
		t.Fatalf("RM unstaged diff missing index old side: %+v", rmTab.res)
	}
	f.assertIdle()
}
