//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	"viff/internal/i18n"
)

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

	// Switch to Simplified Chinese, click "批注 (1)" toolbar button, and copy prompt.
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)

	f.click("批注 (1)")
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if f.win.dialog == nil {
		t.Fatal("expected Review Basket dialog")
	}
	f.click(f.win.t(i18n.ReviewBasketCopyOK))
	f.s.Settle(60*time.Millisecond, 2*time.Second)

	clip := f.s.Driver().Clipboard()
	if !strings.Contains(clip, "`main.go` (L1–L3)") || !strings.Contains(clip, "Extract port parsing into a dedicated helper") {
		t.Fatalf("clipboard review prompt missing expected markdown:\n%s", clip)
	}
	f.assertIdle()
}
