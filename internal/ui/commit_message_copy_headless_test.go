//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"viff/internal/i18n"
)

func TestCommitMessageOneClickCopy(t *testing.T) {
	const (
		subject = "feat: copy full commit message"
		body    = "First paragraph with details.\n\nSecond paragraph: 中文说明内容"
		full    = subject + "\n\n" + body
	)
	f := cmOpen(t, subject, body)
	cmPaint(f)

	for _, theme := range []string{"light", "dark"} {
		f.ws.Settings.Theme = theme
		f.win.applyTheme()
		f.win.Invalidate()
		f.settle()
		f.s.Driver().SetClipboard("")
		f.click("Copy Commit Message")
		if got := f.s.Driver().Clipboard(); got != full {
			t.Fatalf("%s theme: clipboard = %q, want %q", theme, got, full)
		}
	}
	f.assertIdle()
}

func TestCommitMessageSelectAndCopyShortcuts(t *testing.T) {
	const (
		subject = "feat: select commit message across wrapped lines"
		body    = "alpha_word beta gamma delta epsilon zeta eta theta iota kappa lambda mu\n\n中文第一段继续测试自动换行后的连续复制效果不会多出空格"
		full    = subject + "\n\n" + body
	)
	f := cmOpen(t, subject, body)
	// Narrow enough so the body wraps into multiple rows.
	if err := f.s.Resize(960, 760); err != nil {
		t.Fatal(err)
	}
	cmPaint(f)
	layout := cmLayout(f)
	if len(layout.rows) < 4 {
		t.Fatalf("expected wrapped commit message rows >= 4, got %d", len(layout.rows))
	}

	var hit ui.Hit
	var ok bool
	for _, h := range f.s.Snapshot().Hits {
		if h.ID == idDetailsMsg {
			hit, ok = h, true
			break
		}
	}
	if !ok {
		t.Fatal("commit message hit region missing")
	}
	// Match mr inside paintLogCommitMessage.
	mrX := hit.Bounds.X + 14
	mrY := hit.Bounds.Y + 10
	rowPos := func(rowIdx int, byteOff int) (float32, float32) {
		row := layout.rows[rowIdx]
		x := mrX
		if byteOff > 0 && row.text != "" {
			x += f.win.c.TextCaret(row.text, f.win.uiFont, row.weight, byteOff)
		}
		y := mrY - f.win.lg.msgScroll.Y + row.y + row.h/2
		return x, y
	}

	// 1. Drag across wrapped body rows (first two rows of body).
	bodyStart := len(layout.subjectLines)
	if len(layout.rows) <= bodyStart+1 {
		t.Fatalf("expected wrapped body rows, got total=%d subject=%d", len(layout.rows), bodyStart)
	}
	sx, sy := rowPos(bodyStart, 0)
	ex, ey := rowPos(bodyStart+1, len(layout.rows[bodyStart+1].text))
	if err := f.s.Press(sx, sy); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Move(ex, ey); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Release(ex, ey); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Settle(60*time.Millisecond, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	f.s.Driver().SetClipboard("")
	if err := f.s.Keys("cmd+c"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	wantSoft := layout.rows[bodyStart].text + layout.rows[bodyStart+1].join + layout.rows[bodyStart+1].text
	if got := f.s.Driver().Clipboard(); got != wantSoft {
		t.Fatalf("drag copy across soft wrap = %q, want %q", got, wantSoft)
	}

	// 2. Right-click while selection is active: both "Copy" and "Copy Commit Message" are shown.
	if err := f.s.RightClick(sx+10, sy); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if !f.s.HasText("Copy Commit Message") || !f.s.HasText("Select All") {
		t.Fatalf("expected context menu items, hits: %s", strings.Join(f.s.Texts(), " | "))
	}
	f.s.Driver().SetClipboard("")
	f.click("Copy")
	if got := f.s.Driver().Clipboard(); got != wantSoft {
		t.Fatalf("context menu Copy = %q, want %q", got, wantSoft)
	}

	// 3. Double-click on a word ("alpha_word").
	wx, wy := rowPos(bodyStart, 3)
	if err := f.s.DoubleClick(wx, wy); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.s.Driver().SetClipboard("")
	if err := f.s.Keys("cmd+c"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	if got := f.s.Driver().Clipboard(); got != "alpha_word" {
		t.Fatalf("double-click word copy = %q, want %q", got, "alpha_word")
	}

	// 4. Escape clears selection; Shift+Right extends from caret.
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	if f.win.lg.msgSel.set {
		t.Fatal("Escape did not clear message selection")
	}
	if err := f.s.Keys("shift+right"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Keys("shift+right"); err != nil {
		t.Fatal(err)
	}
	f.s.Driver().SetClipboard("")
	if err := f.s.Keys("cmd+c"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	if got := f.s.Driver().Clipboard(); got != "fe" {
		t.Fatalf("Shift+Right copy = %q, want %q", got, "fe")
	}

	// 5. Cmd+A selects the entire commit message, Cmd+C copies it.
	if err := f.s.Keys("cmd+a"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.s.Driver().SetClipboard("")
	if err := f.s.Keys("cmd+c"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	if got := f.s.Driver().Clipboard(); got != full {
		t.Fatalf("Select All copy = %q, want %q", got, full)
	}

	// 6. Right-click menu -> Copy Commit Message.
	if err := f.s.RightClick(sx+10, sy); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.s.Driver().SetClipboard("")
	f.click("Copy Commit Message")
	if got := f.s.Driver().Clipboard(); got != full {
		t.Fatalf("context menu Copy Commit Message = %q, want %q", got, full)
	}

	// 7. Switching to another commit resets selection.
	f.click("Log the listen address")
	f.settle()
	if f.win.lg.msgSel.set {
		t.Fatal("switching commit kept previous msgSel")
	}
}

func TestCommitMessageLogContextMenuCopy(t *testing.T) {
	const (
		subject = "feat: log row copy subject"
		body    = "Detailed body line 1\nDetailed body line 2"
		full    = subject + "\n\n" + body
	)
	f := newUIFixture(t)
	cmCommit(f, subject, body)
	f.start(1280, 800)
	f.win.openRepo(f.dir)
	f.settle()

	// Right-click an unselected commit row directly in the Log table.
	f.s.Driver().SetClipboard("")
	if err := f.s.RightClickLabel(subject); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.click("Copy Commit Message")
	f.settle()
	if got := f.s.Driver().Clipboard(); got != full {
		t.Fatalf("single log row Copy Commit Message = %q, want %q", got, full)
	}

	// Works in read-only mode too (when detail is loaded).
	origRoot := f.ws.Repo.Repo.Root
	f.ws.Repo.Repo.Root = "ssh://remote/repo"
	f.win.Invalidate()
	f.settle()
	f.s.Driver().SetClipboard("")
	if err := f.s.RightClickLabel(subject); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.click("Copy Commit Message")
	f.settle()
	if got := f.s.Driver().Clipboard(); got != full {
		t.Fatalf("read-only Copy Commit Message = %q, want %q", got, full)
	}
	f.ws.Repo.Repo.Root = origRoot

	// Multi-selection in log table copies subjects separated by newline.
	commits := f.ws.Repo.Log.Commits
	if len(commits) < 2 {
		t.Fatalf("expected >= 2 commits, got %d", len(commits))
	}
	clear(f.win.lg.sel)
	f.win.lg.sel[commits[0].Hash] = true
	f.win.lg.sel[commits[1].Hash] = true
	f.win.Invalidate()
	f.settle()
	f.s.Driver().SetClipboard("")
	if err := f.s.RightClickLabel(commits[0].Subject); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.click("Copy Commit Message")
	f.settle()
	wantMulti := commits[0].Subject + "\n" + commits[1].Subject
	if got := f.s.Driver().Clipboard(); got != wantMulti {
		t.Fatalf("multi log rows Copy Commit Message = %q, want %q", got, wantMulti)
	}
}

func TestCommitPanelMessageContextMenuCopy(t *testing.T) {
	f := newUIFixture(t)
	f.start(1280, 800)
	f.win.openRepo(f.dir)
	f.settle()

	hit, ok := f.s.Hit("Commit message")
	if !ok {
		t.Fatal("commit panel textarea hit missing")
	}
	// The first "Commit message" hit in the Commit panel (left dock) is the editor.
	for _, h := range f.s.Snapshot().Hits {
		if h.ID == idCmMessage {
			hit = h
			break
		}
	}
	cx, cy := hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2

	// Empty editor: Copy Commit Message is disabled.
	if err := f.s.RightClick(cx, cy); err != nil {
		t.Fatal(err)
	}
	f.settle()
	var copyBtn ui.Hit
	var foundCopy bool
	for _, h := range f.s.Snapshot().Hits {
		if h.Role == ui.RoleMenuItem && h.Label == "Copy Commit Message" {
			copyBtn, foundCopy = h, true
			break
		}
	}
	if !foundCopy || !copyBtn.Disabled {
		t.Fatalf("expected disabled Copy Commit Message on empty editor, got found=%v disabled=%v", foundCopy, copyBtn.Disabled)
	}
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}

	// With text and a selection: both Copy and Copy Commit Message work; Chinese locale too.
	const drafted = "feat: draft message\n\nBody text"
	setText(f.win.cm.msg, drafted)
	f.win.cm.msg.SetSelection(text.Range{Start: 0, End: 4})
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.settle()

	if err := f.s.RightClick(cx, cy); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.s.Driver().SetClipboard("")
	f.click("复制")
	if got := f.s.Driver().Clipboard(); got != "feat" {
		t.Fatalf("ZHCN Copy selection = %q, want %q", got, "feat")
	}

	if err := f.s.RightClick(cx, cy); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.s.Driver().SetClipboard("")
	f.click("复制提交信息")
	if got := f.s.Driver().Clipboard(); got != drafted {
		t.Fatalf("ZHCN Copy Commit Message = %q, want %q", got, drafted)
	}

	if err := f.s.RightClick(cx, cy); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.click("全选")
	sel := f.win.cm.msg.Selection()
	if sel.Start != 0 || sel.End != len([]rune(drafted)) {
		t.Fatalf("ZHCN Select All selection = %+v, want [0, %d]", sel, len([]rune(drafted)))
	}
}
