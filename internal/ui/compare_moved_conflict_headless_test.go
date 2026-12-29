//go:build vivahead

package viffui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
)

func clickHitID11(t *testing.T, f *uiFixture, id ui.ID) {
	t.Helper()
	hit, ok := findHitByID(f.s.Snapshot().Hits, id)
	if !ok {
		t.Fatalf("missing hit for ID %v", id)
	}
	if err := f.s.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("Click(%v): %v", id, err)
	}
}

func TestHeadlessCompareClipboardTwoFilesMovedBlocksAnd3WayConflict(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	// 1. Open read-only File Viewer on main.go, populate headless clipboard, and
	// trigger Compare with Clipboard via idFileCompareClipboard!
	f.win.showDiff(vapp.DiffSource{Path: "main.go", View: true}, true)
	f.settleTab()
	f.s.Driver().SetClipboard("package main\n\nfunc clipboardOnly() {}\n")
	clickHitID11(t, f, idFileCompareClipboard)
	f.settleTab()

	clipTab := f.win.ed.cur()
	if clipTab == nil || !clipTab.src.AdHoc || clipTab.src.ClipboardText == nil {
		t.Fatalf("expected AdHoc Compare with Clipboard tab, got %+v", clipTab)
	}
	if len(clipTab.res.Blocks) == 0 {
		t.Fatal("expected diff blocks between main.go and clipboard")
	}
	if tip := f.win.tabTip(clipTab); tip != "main.go ↔ Clipboard" {
		t.Fatalf("clipboard tabTip = %q, want %q", tip, "main.go ↔ Clipboard")
	}
	if noteHit, ok := findHitByID(f.s.Snapshot().Hits, idDiffAddNote); !ok || !noteHit.Disabled {
		t.Fatalf("expected Add Review Note disabled on Compare with Clipboard tab, hit=%+v ok=%v", noteHit, ok)
	}

	// 2. Test Compare Two Files + Moved-Block highlighting across Dark & Light themes!
	f.write("left.go", strings.Join([]string{
		"package p",
		"func relocatedHelper() int {",
		"\tv := 100",
		"\treturn v + 1",
		"}",
		"func run() {",
		"\tprintln(1)",
		"\tprintln(2)",
		"\tprintln(3)",
		"}",
	}, "\n")+"\n")
	f.write("right.go", strings.Join([]string{
		"package p",
		"func run() {",
		"\tprintln(1)",
		"\tprintln(2)",
		"\tprintln(3)",
		"}",
		"func relocatedHelper() int {",
		"\tv := 100",
		"\treturn v + 1",
		"}",
	}, "\n")+"\n")
	f.win.selectFileForCompare("left.go")
	f.win.compareTwoFiles(f.win.markedComparePath, "right.go")
	f.settleTab()

	twoTab := f.win.ed.cur()
	if twoTab == nil || !twoTab.src.AdHoc || twoTab.src.OldPath != "left.go" || twoTab.src.Path != "right.go" {
		t.Fatalf("expected left.go <-> right.go AdHoc tab, got %+v", twoTab)
	}
	if tip := f.win.tabTip(twoTab); tip != "left.go ↔ right.go" {
		t.Fatalf("two-file tabTip = %q, want %q", tip, "left.go ↔ right.go")
	}
	if f.s.HasText("(left.go)") {
		t.Fatalf("expected Compare Two Files left header not to duplicate (left.go), texts=%v", f.s.Texts())
	}
	hasMoved := false
	for _, m := range twoTab.movedNew {
		if m {
			hasMoved = true
			break
		}
	}
	if !hasMoved {
		t.Fatalf("expected movedNew lines on relocatedHelper(), got movedNew=%v", twoTab.movedNew)
	}
	// Toggle moved-block button and switch to Light theme and back to verify rendering in both palettes.
	clickHitID11(t, f, idDiffMoved)
	f.s.Settle(40*time.Millisecond, time.Second)
	if f.ws.Settings.DiffMovedBlocks {
		t.Fatal("expected idDiffMoved click to toggle DiffMovedBlocks off")
	}
	clickHitID11(t, f, idDiffMoved)
	f.ws.Settings.Theme = "light"
	f.win.applyTheme()
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	f.ws.Settings.Theme = "dark"
	f.win.applyTheme()
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)

	// 3. Create a real merge conflict with TWO conflict blocks:
	// - Block 0: adjacent non-overlapping edits on lines 2 & 3 (auto-resolvable!)
	// - Block 1: overlapping edits on the same Base line (resolved to Base via idResolveBase!)
	f.git("reset", "--hard", "HEAD")
	f.git("clean", "-fd")
	baseFile := strings.Join([]string{
		"package cfg",
		"host = localhost",
		"port = 8080",
		"// separator 1",
		"// separator 2",
		"// separator 3",
		"// separator 4",
		"// separator 5",
		"mode = legacy",
	}, "\n") + "\n"
	f.write("conflict.cfg", baseFile)
	f.git("add", "conflict.cfg")
	f.git("commit", "-q", "-m", "Add conflict.cfg base")

	f.git("checkout", "-q", "-b", "branch-theirs")
	f.write("conflict.cfg", strings.Join([]string{
		"package cfg",
		"host = localhost",
		"port = 9090",
		"// separator 1",
		"// separator 2",
		"// separator 3",
		"// separator 4",
		"// separator 5",
		"mode = theirs-v2",
	}, "\n")+"\n")
	f.git("commit", "-q", "-am", "Theirs conflict edits")

	f.git("checkout", "-q", "main")
	f.write("conflict.cfg", strings.Join([]string{
		"package cfg",
		"host = 127.0.0.1",
		"port = 8080",
		"// separator 1",
		"// separator 2",
		"// separator 3",
		"// separator 4",
		"// separator 5",
		"mode = ours-v2",
	}, "\n")+"\n")
	f.git("commit", "-q", "-am", "Ours conflict edits")

	_, _ = f.gitMayFail("merge", "branch-theirs")
	f.ws.Refresh(true)
	f.settle()

	f.win.showDiff(vapp.DiffSource{Path: "conflict.cfg", Area: domain.AreaConflicts, Working: true}, true)
	f.settleTab()
	cTab := f.win.ed.cur()
	if cTab == nil || cTab.cedit == nil || len(cTab.cedit.markers.Blocks) != 2 {
		t.Fatalf("expected editable 2-block conflict tab, got %+v", cTab)
	}

	// Auto-Resolve Non-Overlapping merges Block 0 (host=127.0.0.1 + port=9090) and leaves Block 1!
	clickHitID11(t, f, idResolveAuto)
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if len(cTab.cedit.markers.Blocks) != 1 {
		t.Fatalf("expected 1 remaining overlapping block after idResolveAuto, got %d", len(cTab.cedit.markers.Blocks))
	}

	// Switch to Simplified Chinese, click "共同祖先（Base）" (idResolveBase) on remaining Block 1, and Save!
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		return f.s.HasText(f.win.t(i18n.ConflictAcceptBase))
	}, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	clickHitID11(t, f, idResolveBase)
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if len(cTab.cedit.markers.Blocks) != 0 {
		t.Fatalf("expected 0 conflict blocks after accepting Base, got %d", len(cTab.cedit.markers.Blocks))
	}
	if !f.win.focused(idConflictText) {
		t.Fatalf("expected idConflictText to retain focus after clicking Base so ⌘Z undoes buffer edit, focused=%v", f.win.c.Focused())
	}

	clickHitID11(t, f, idConflictSave)
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		b, err := os.ReadFile(filepath.Join(f.dir, "conflict.cfg"))
		return err == nil && !strings.Contains(string(b), "<<<<<<<")
	}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	f.settle()
	savedBytes, err := os.ReadFile(filepath.Join(f.dir, "conflict.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	savedText := string(savedBytes)
	if !strings.Contains(savedText, "host = 127.0.0.1\nport = 9090") || !strings.Contains(savedText, "mode = legacy") {
		t.Fatalf("unexpected resolved conflict.cfg:\n%s", savedText)
	}
	f.assertIdle()
}
