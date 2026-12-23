//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/domain"
)

// fileViewSelectionContent has a tab (painted as spaces), a wide rune and
// partial lines, so the test covers the display-cell mapping end to end.
const fileViewSelectionContent = "alpha\tbeta\nwide 世界 line\nlast line\n"

// TestFileViewTextSelection opens a read-only file view, drags a selection
// through the same pointer path a mouse takes, copies it with Command+C and
// checks that reload and a tab switch drop the selection again.
func TestFileViewTextSelection(t *testing.T) {
	f := newUIFixture(t)
	f.write("selection.txt", fileViewSelectionContent)
	f.start(1280, 800)
	f.win.openRepo(f.dir)
	f.settle()

	f.win.openFileView("selection.txt", "", false)
	f.settleTab()
	tab := f.win.ed.cur()
	if tab == nil || !tab.src.View {
		t.Fatal("file view did not open")
	}
	if len(tab.newDisp) != 3 {
		t.Fatalf("file view lines = %d, want 3: %q", len(tab.newDisp), tab.newDisp)
	}
	if !f.s.HasText("alpha   beta") {
		t.Fatalf("file view does not paint the expanded tab: %s", strings.Join(f.s.Texts(), " | "))
	}
	if !f.s.HasText("wide 世界 line") {
		t.Fatalf("file view does not paint the wide line: %s", strings.Join(f.s.Texts(), " | "))
	}

	hit, ok := f.s.Hit("File contents")
	if !ok {
		t.Fatalf("the text area is not a reachable control: %s", strings.Join(f.s.Texts(), " | "))
	}
	cellW, lineH, _ := f.win.metrics()
	at := func(cell, line int) (float32, float32) {
		return hit.Bounds.X + 6 + float32(cell)*cellW, hit.Bounds.Y + float32(line)*lineH + lineH/2
	}
	drag := func(fromCell, fromLine, toCell, toLine int) {
		t.Helper()
		sx, sy := at(fromCell, fromLine)
		ex, ey := at(toCell, toLine)
		if err := f.s.Press(sx, sy); err != nil {
			t.Fatalf("press: %v", err)
		}
		if err := f.s.Move(ex, ey); err != nil {
			t.Fatalf("drag: %v", err)
		}
		if err := f.s.Release(ex, ey); err != nil {
			t.Fatalf("release: %v", err)
		}
		if err := f.s.Settle(60*time.Millisecond, 2*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	copySelection := func() string {
		t.Helper()
		if err := f.s.Keys("cmd+c"); err != nil {
			t.Fatalf("cmd+c: %v", err)
		}
		if err := f.s.Settle(40*time.Millisecond, time.Second); err != nil {
			t.Fatal(err)
		}
		return f.s.Driver().Clipboard()
	}

	// A drag from line 0 cell 2 to line 2 cell 4 keeps the partial first and
	// last lines, the expanded tab and the wide rune.
	drag(2, 0, 4, 2)
	if tab.textSel.anchor != (selPoint{line: 0, cell: 2}) || tab.textSel.focus != (selPoint{line: 2, cell: 4}) {
		t.Fatalf("selection = %+v, want line 0 cell 2 to line 2 cell 4", tab.textSel)
	}
	want := "pha   beta\nwide 世界 line\nlast"
	if got := tab.selectionText(); got != want {
		t.Errorf("selectionText() = %q, want %q", got, want)
	}
	if got := copySelection(); got != want {
		t.Errorf("Command+C clipboard = %q, want %q", got, want)
	}
	f.snap("file-view-text-selection")

	// Escape clears it; Shift+Down then extends from the top of the viewport.
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	if tab.textSel.set {
		t.Fatal("Escape kept the selection")
	}
	if err := f.s.Keys("shift+down"); err != nil {
		t.Fatal(err)
	}
	if tab.textSel.anchor != (selPoint{line: 0, cell: 0}) || tab.textSel.focus != (selPoint{line: 1, cell: 0}) {
		t.Fatalf("Shift+Down selection = %+v, want line 0 cell 0 to line 1 cell 0", tab.textSel)
	}
	if got := copySelection(); got != "alpha   beta\n" {
		t.Errorf("Shift+Down copy = %q, want %q", got, "alpha   beta\n")
	}

	// A reload re-reads the file and drops the selection.
	f.win.loadTab(tab)
	f.settleTab()
	if tab.textSel.set {
		t.Fatal("reload kept the selection")
	}

	// Select All covers the whole file without a trailing newline.
	if err := f.s.Keys("cmd+a"); err != nil {
		t.Fatalf("cmd+a: %v", err)
	}
	if err := f.s.Settle(40*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	last := len(tab.newDisp) - 1
	if tab.textSel.anchor != (selPoint{line: 0, cell: 0}) ||
		tab.textSel.focus != (selPoint{line: last, cell: displayCells(tab.newDisp[last])}) {
		t.Fatalf("Select All = %+v", tab.textSel)
	}
	if got, want := copySelection(), strings.Join(tab.newDisp, "\n"); got != want {
		t.Errorf("Select All copy = %q, want %q", got, want)
	}

	// Opening a diff tab switches away: the file view's selection resets.
	f.click("main.go")
	f.settleTab()
	diff := f.win.ed.cur()
	if diff == nil || diff.src.View {
		t.Fatalf("expected a diff tab, got %+v", diff)
	}
	if tab.textSel.set {
		t.Error("switching tabs kept the file view's selection")
	}

	// A press-drag inside the diff paints no selection: diffs and the line
	// selection used for staging are untouched.
	diffHit, ok := f.s.Hit("Diff")
	if !ok {
		t.Fatalf("the diff pane is not reachable: %s", strings.Join(f.s.Texts(), " | "))
	}
	cx, cy := diffHit.Bounds.X+diffHit.Bounds.Width/2, diffHit.Bounds.Y+diffHit.Bounds.Height/2
	if err := f.s.Press(cx, cy); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Move(cx, cy+3*lineH); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Release(cx, cy+3*lineH); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Settle(60*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	if diff.textSel.set {
		t.Error("a diff tab took a text selection")
	}

	// Back on the view tab, a double click selects the word under the pointer
	// and a plain click clears it again. Headless Keys lower "]" to "}", so the
	// Command+Shift+] tab chord goes through the shortcut handler directly.
	if !f.win.shortcut(ui.KeyEvent{Text: "]", Modifiers: ui.ModifierMeta | ui.ModifierShift}) {
		t.Fatal("Command+Shift+] did not switch tabs")
	}
	if err := f.s.Settle(40*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	if f.win.ed.cur() != tab {
		t.Fatalf("tab switch did not return to the file view")
	}
	x, y := at(9, 0)
	if err := f.s.DoubleClick(x, y); err != nil {
		t.Fatalf("double click: %v", err)
	}
	if err := f.s.Settle(60*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	if got := tab.selectionText(); got != "beta" {
		t.Errorf("double click selected %q, want %q", got, "beta")
	}
	if err := f.s.Click(x, y); err != nil {
		t.Fatalf("click: %v", err)
	}
	if err := f.s.Settle(40*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	if !tab.textSel.empty() {
		t.Errorf("a click without a drag left a range: %+v", tab.textSel)
	}
	f.assertIdle()
}

// selectionRunsContent mixes a tab, ASCII and wide CJK on one line, so the
// painted runs, the cell mapping the pointer uses and the copied text all have
// to agree on the same width.
const selectionRunsContent = "alpha\tbeta\nwide 世界 line\tend\nlast line\n"

// gridRuns checks the invariant that keeps painted glyphs on the fixed-pitch
// cell grid the pointer, the highlight and copy all count in. Viva places a
// run's glyphs on the grid only when the run is all printable ASCII (one
// character per cell) or a single non-ASCII character (centered within its
// cells); any other run follows the font's own advances instead. A run that
// mixes ASCII and wide text therefore drifts away from the cells the selection
// counts, which is the #126 mismatch: the copied text no longer matches the
// glyphs the reader highlighted.
func gridRuns(t *testing.T, value string, runs []ui.TextRun) {
	t.Helper()
	if len(runs) == 0 {
		t.Errorf("%q was painted without runs, so its glyphs follow the font advances", value)
		return
	}
	off, col := 0, int32(0)
	for _, run := range runs {
		if run.Bytes <= 0 || off+int(run.Bytes) > len(value) {
			t.Fatalf("%q: run of %d bytes at offset %d overflows", value, run.Bytes, off)
		}
		seg := value[off : off+int(run.Bytes)]
		off += int(run.Bytes)
		if run.Column != col {
			t.Errorf("%q: run %q starts at column %d, want %d", value, seg, run.Column, col)
		}
		cells, runes, ascii := int32(0), 0, true
		for _, r := range seg {
			runes++
			cells += int32(cellWidthOf(r))
			if r < 0x20 || r >= 0x7f {
				ascii = false
			}
		}
		if run.Cells != cells {
			t.Errorf("%q: run %q spans %d cells, want %d", value, seg, run.Cells, cells)
		}
		if !ascii && runes != 1 {
			t.Errorf("%q: run %q holds a non-ASCII rune with other characters, so its glyph does not sit on its cells", value, seg)
		}
		col += run.Cells
	}
	if off != len(value) {
		t.Errorf("%q: runs cover %d of %d bytes", value, off, len(value))
	}
	if col != int32(displayCells(value)) {
		t.Errorf("%q: runs cover %d cells, want %d", value, col, displayCells(value))
	}
}

// paintedLine returns the text a display line was painted as, if it is on
// screen.
func paintedLine(t *testing.T, texts []ui.Text, want string) (ui.Text, bool) {
	t.Helper()
	for _, txt := range texts {
		if txt.Value == want {
			return txt, true
		}
	}
	return ui.Text{}, false
}

// TestSelectionRunsStayOnTheGrid is the regression for #126: copied text must
// match the highlighted glyphs. It paints a line that mixes ASCII, wide CJK and
// an expanded tab, checks every painted run can sit on the cell grid, and drags
// over the wide word to copy exactly the cells the highlight covers.
func TestSelectionRunsStayOnTheGrid(t *testing.T) {
	f := newUIFixture(t)
	f.write("selection.txt", selectionRunsContent)
	f.start(1280, 800)
	f.win.openRepo(f.dir)
	f.settle()

	f.win.openFileView("selection.txt", "", false)
	f.settleTab()
	tab := f.win.ed.cur()
	if tab == nil || !tab.src.View {
		t.Fatal("file view did not open")
	}

	snap := f.s.Snapshot()
	wide := expandLine("wide 世界 line\tend")
	if wide != tab.newDisp[1] {
		t.Fatalf("display line 1 = %q, want %q", tab.newDisp[1], wide)
	}
	txt, ok := paintedLine(t, snap.Texts, wide)
	if !ok {
		t.Fatalf("the wide line %q was not painted: %s", wide, strings.Join(f.s.Texts(), " | "))
	}
	gridRuns(t, txt.Value, snap.TextRuns(txt))

	// Line 0's tab is expanded to spaces; it is pure ASCII and must also cover
	// the grid exactly.
	if txt, ok := paintedLine(t, snap.Texts, tab.newDisp[0]); ok {
		gridRuns(t, txt.Value, snap.TextRuns(txt))
	}

	hit, ok := f.s.Hit("File contents")
	if !ok {
		t.Fatal("the text area is not reachable")
	}
	cellW, lineH, _ := f.win.metrics()
	// On line 1, ASCII "wide " occupies cells 0..5 and the wide word 世界 the
	// next four, so cells 5..9 select exactly 世界.
	y := hit.Bounds.Y + lineH + lineH/2
	xFrom := hit.Bounds.X + 6 + 5*cellW
	xTo := hit.Bounds.X + 6 + 9*cellW
	if err := f.s.Press(xFrom, y); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Move(xTo, y); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Release(xTo, y); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Settle(60*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	if got := tab.selectionText(); got != "世界" {
		t.Fatalf("selection over cells 5..9 = %q, want %q", got, "世界")
	}
	if err := f.s.Keys("cmd+c"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Settle(40*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	if got := f.s.Driver().Clipboard(); got != "世界" {
		t.Fatalf("Command+C copied %q, want %q", got, "世界")
	}
	f.assertIdle()
}

// cjkFoldFile is a long file of CJK comments around one changed line whose
// string is wide enough to overflow the pane, so the diff both folds the
// unchanged stretches and scrolls horizontally.
func cjkFoldFile(changed bool) string {
	var b strings.Builder
	b.WriteString("package 演示\n\n")
	for i := 0; i < 24; i++ {
		b.WriteString("// 第")
		b.WriteString(itoa(i))
		b.WriteString("行 filler 注释\n")
	}
	word := "原文"
	if changed {
		word = "改动"
	}
	b.WriteString("func 世界线() string { return \"")
	b.WriteString(strings.Repeat("abcdefghij", 24))
	b.WriteString(word)
	b.WriteString("\" }\n")
	for i := 25; i < 48; i++ {
		b.WriteString("// 第")
		b.WriteString(itoa(i))
		b.WriteString("行 filler 注释\n")
	}
	return b.String()
}

// paintedLineSlice returns the viewport-sliced text that paintCodeLine drew for
// full inside pane at tab's current horizontal scroll offset, along with the
// display cell where that slice begins.
func paintedLineSlice(f *uiFixture, texts []ui.Text, full string, pane ui.Rect) (ui.Text, int, bool) {
	tab := f.win.ed.cur()
	if tab == nil {
		return ui.Text{}, 0, false
	}
	cellW, _, _ := f.win.metrics()
	fromCell := max(0, int((tab.x-codeLinePadX)/cellW))
	bs, _, sc, _, ok := sliceCells(full, fromCell, displayCells(full))
	if !ok {
		return ui.Text{}, 0, false
	}
	tail := full[bs:]
	for _, txt := range texts {
		if txt.RunCount == 0 || len(txt.Value) < 16 {
			continue
		}
		if txt.Bounds.X < pane.X || txt.Bounds.X >= pane.X+pane.Width {
			continue
		}
		if strings.HasPrefix(tail, txt.Value) {
			return txt, sc, true
		}
	}
	return ui.Text{}, 0, false
}

// TestDiffSelectionRunsThroughFoldAndScroll paints the same wide line in a
// side-by-side diff: the folded projection maps rows to source lines, the pane
// scrolls horizontally, and a drag over the CJK still has to copy exactly the
// highlighted cells. The painted runs must stay on the grid in both the folded
// and the scrolled paint.
func TestDiffSelectionRunsThroughFoldAndScroll(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	f.write("demo/cjk.go", cjkFoldFile(false))
	f.git("add", "demo/cjk.go")
	f.gitDated("2026-11-02T10:00:00", "commit", "-q", "-m", "Add the CJK file")
	f.write("demo/cjk.go", cjkFoldFile(true))
	f.win.showDiff(vapp.DiffSource{
		Path:    "demo/cjk.go",
		Area:    domain.AreaUnstaged,
		Working: true,
		Kind:    domain.ChangeModified,
	}, true)
	f.settleTab()
	if err := f.s.Settle(60*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	tab := f.win.ed.cur()
	if tab == nil {
		t.Fatal("the diff tab did not open")
	}
	if tab.foldNew.total >= len(tab.newDisp) {
		t.Fatalf("the diff did not fold: %d of %d rows", tab.foldNew.total, len(tab.newDisp))
	}
	changed := -1
	for i, line := range tab.newDisp {
		if strings.Contains(line, "世界线") {
			changed = i
			break
		}
	}
	if changed < 0 {
		t.Fatalf("the changed line is missing from %q", tab.newDisp)
	}

	// Keep the changed line on screen and start from the top.
	tab.y, tab.x = 0, 0
	diffHScrollPaint(t, f)

	wide := tab.newDisp[changed]
	snap := f.s.Snapshot()
	r := diffHScrollHit(t, f, idDiffRight)
	txt, sc, ok := paintedLineSlice(f, snap.Texts, wide, r)
	if !ok {
		t.Fatalf("the changed line %q was not painted: %s", wide, strings.Join(f.s.Texts(), " | "))
	}
	if !strings.Contains(txt.Value, "世界线") {
		t.Fatalf("visible slice %q omitted 世界线 at x=0", txt.Value)
	}
	gridRuns(t, txt.Value, snap.TextRuns(txt))

	// A drag over the function name 世界线 on the new pane must copy it: the
	// row is a folded projection, so this exercises row -> source line -> cell.
	cellW, lineH, _ := f.win.metrics()
	gutter := f.win.gutterWidth(max(len(tab.oldDisp), len(tab.newDisp)), cellW)
	originX := r.X + gutter + codeLinePadX - tab.x
	y := r.Y + float32(tab.foldNew.row(changed))*lineH - tab.y + lineH/2
	if err := f.s.Press(originX+5*cellW, y); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Move(originX+11*cellW, y); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Release(originX+11*cellW, y); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Settle(60*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}
	if got := tab.selectionText(); got != "世界线" {
		t.Fatalf("drag over the CJK name copied %q, want %q", got, "世界线")
	}

	// Scrolling horizontally must move the painted slice's virtual column 0 left
	// without breaking the runs: the glyphs and the cells the selection counts
	// travel together even when a wide rune straddles the left viewport edge.
	before, beforeSC, ok := paintedLineSlice(f, f.s.Snapshot().Texts, wide, r)
	if !ok {
		t.Fatalf("the changed line vanished before scrolling")
	}
	tab.x = 60
	diffHScrollPaint(t, f)
	snap = f.s.Snapshot()
	txt, sc, ok = paintedLineSlice(f, snap.Texts, wide, r)
	if !ok {
		t.Fatalf("the changed line vanished after scrolling: %s", strings.Join(f.s.Texts(), " | "))
	}
	gridRuns(t, txt.Value, snap.TextRuns(txt))
	beforeOrigin := before.Bounds.X - float32(beforeSC)*cellW
	afterOrigin := txt.Bounds.X - float32(sc)*cellW
	if afterOrigin >= beforeOrigin {
		t.Fatalf("the scrolled line did not move left: %v (cell %d) -> %v (cell %d)", beforeOrigin, beforeSC, afterOrigin, sc)
	}

	// The unified viewer paints the same wide line through its own row list.
	f.win.ws.Settings.DiffUnified = true
	diffHScrollPaint(t, f)
	snap = f.s.Snapshot()
	r = diffHScrollHit(t, f, idDiffRight)
	txt, _, ok = paintedLineSlice(f, snap.Texts, wide, r)
	if !ok {
		t.Fatalf("the changed line %q was not painted in unified mode: %s", wide, strings.Join(f.s.Texts(), " | "))
	}
	gridRuns(t, txt.Value, snap.TextRuns(txt))
	f.assertIdle()
}
