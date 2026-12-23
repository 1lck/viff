//go:build vivahead

package viffui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"viff/internal/i18n"
)

func uiAddAddConflict(t *testing.T, f *uiFixture, path, ours, theirs string) {
	t.Helper()
	f.git("checkout", "-q", "-b", "other")
	f.write(path, theirs)
	f.git("add", path)
	f.git("commit", "-q", "-m", "theirs add "+path)
	f.git("checkout", "-q", "main")
	f.write(path, ours)
	f.git("add", path)
	f.git("commit", "-q", "-m", "ours add "+path)
	cmd := exec.Command("git", "merge", "other")
	cmd.Dir = f.dir
	cmd.Env = append(append(os.Environ(), f.env...), "GIT_EDITOR=true")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("add/add merge unexpectedly succeeded:\n%s", out)
	}
}

func makeConflictText(first, tail string, middle int) string {
	var b strings.Builder
	b.WriteString(first)
	b.WriteByte('\n')
	for i := 1; i <= middle; i++ {
		fmt.Fprintf(&b, "shared-context-line-%02d\n", i)
	}
	b.WriteString(tail)
	b.WriteByte('\n')
	return b.String()
}

// TestConflictBasePaneToggleScrollAndEdit verifies the toggleable, resizable,
// read-only Base (common ancestor) pane on a 3-way modify/modify conflict.
func TestConflictBasePaneToggleScrollAndEdit(t *testing.T) {
	f := newUIFixture(t)
	baseLong := "base-ancestor-marker-" + strings.Repeat("x", 180)
	base := makeConflictText(baseLong, "base-tail-marker", 36)
	ours := makeConflictText("ours-marker", "ours-tail-marker", 36)
	theirs := makeConflictText("theirs-marker", "theirs-tail-marker", 36)
	uiMergeConflict(t, f, "conflict.txt", base, ours, theirs)

	f.start(1280, 800)
	f.win.openRepo(f.dir)
	f.settle()
	uiWaitConflicts(t, f)
	f.settle()
	tab := openConflictResult(t, f, "conflict.txt")

	// Initially hidden and enabled.
	showHit, ok := f.s.Hit(f.win.t(i18n.ConflictActionShowBase))
	if !ok || showHit.Role != ui.RoleButton || showHit.Disabled {
		t.Fatalf("Show Base hit = %+v, %t; want enabled button", showHit, ok)
	}
	if f.s.HasText(f.win.t(i18n.ConflictLabelBase)) || f.s.HasText("base-ancestor-marker") {
		t.Fatalf("Base pane should start hidden:\n%s", strings.Join(f.s.Texts(), " | "))
	}
	// Ensure the toggle button does not collide with right-hand conflict navigation.
	for _, navLabel := range []string{f.win.t(i18n.ConflictActionPrevious), f.win.t(i18n.ConflictActionNext)} {
		if nav, ok := paintedHit(f, navLabel); ok {
			if showHit.Bounds.X < nav.Bounds.X+nav.Bounds.Width && showHit.Bounds.X+showHit.Bounds.Width > nav.Bounds.X &&
				showHit.Bounds.Y < nav.Bounds.Y+nav.Bounds.Height && showHit.Bounds.Y+showHit.Bounds.Height > nav.Bounds.Y {
				t.Fatalf("Show Base %+v overlaps %s %+v", showHit.Bounds, navLabel, nav.Bounds)
			}
		}
	}

	// Open Base pane.
	f.click(f.win.t(i18n.ConflictActionShowBase))
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return tab.showBase && f.s.HasText(f.win.t(i18n.ConflictActionHideBase))
	}, conflictWait); err != nil {
		t.Fatalf("Base pane did not open: %v", err)
	}
	f.settle()
	if !f.s.HasText(f.win.t(i18n.ConflictLabelBase)) || !f.s.HasText(f.win.t(i18n.ConflictLabelReadOnly)) {
		t.Fatalf("Base pane header missing:\n%s", strings.Join(f.s.Texts(), " | "))
	}
	if !f.s.HasText("base-ancestor-marker") {
		t.Fatalf("Base pane text missing:\n%s", strings.Join(f.s.Texts(), " | "))
	}

	// Dark and light themes render cleanly without error.
	f.win.pal = DarkPalette()
	f.win.Invalidate()
	f.settle()
	if _, err := f.s.Image(); err != nil {
		t.Fatalf("dark theme image: %v", err)
	}
	f.snap("conflict-base-dark")

	f.win.pal = LightPalette()
	f.win.Invalidate()
	f.settle()
	if _, err := f.s.Image(); err != nil {
		t.Fatalf("light theme image: %v", err)
	}
	f.snap("conflict-base-light")

	// Result editing and Accept Ours still work while Base is visible.
	e := tab.cedit
	if e == nil {
		t.Fatal("Result buffer missing while Base pane is open")
	}
	if err := f.s.Click(e.tr.X+6, e.tr.Y+e.lineH/2); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	if err := f.s.Type("manual\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return tab.cedit != nil && strings.HasPrefix(tab.cedit.ed.String(), "manual\n")
	}, conflictWait); err != nil {
		t.Fatalf("typing in Result failed with Base open: %v", err)
	}
	f.click(f.win.t(i18n.ConflictAcceptOurs))
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return tab.cedit != nil && strings.HasPrefix(tab.cedit.ed.String(), "manual\nours-marker\n")
	}, conflictWait); err != nil {
		t.Fatalf("Accept Ours failed with Base open: %v (%q)", err, conflictBuffer(t, tab))
	}
	if !tab.showBase || !f.s.HasText(f.win.t(i18n.ConflictLabelBase)) {
		t.Fatal("Accept Ours closed the Base pane")
	}

	// Horizontal scroll keeps wide Base content reachable (the long line is line 0).
	baseX := e.tr.X + 20
	baseY := e.tr.Y + e.tr.Height + 45
	if err := f.s.Scroll(ui.ScrollEvent{X: baseX, Y: baseY, DeltaX: 200, Precise: true}); err != nil {
		t.Fatalf("horizontal wheel in Base pane: %v", err)
	}
	f.settle()
	if tab.x <= 0 {
		t.Fatalf("horizontal scroll inside Base pane was clamped to 0")
	}
	// Reset horizontal scroll so column-0 markers are visible during the vertical scroll check.
	if err := f.s.Scroll(ui.ScrollEvent{X: baseX, Y: baseY, DeltaX: -200, Precise: true}); err != nil {
		t.Fatalf("reset horizontal scroll: %v", err)
	}
	f.settle()

	// Wheel scrolling over the Base pane scrolls all panes in sync. Scroll to
	// bring the tail of the Base file (line 37, 0-based) into the Base viewport.
	_, lineH, _ := f.win.metrics()
	yBefore := tab.y
	dy := 37*lineH - tab.y
	if err := f.s.Scroll(ui.ScrollEvent{X: baseX, Y: baseY, DeltaY: dy, Precise: true}); err != nil {
		t.Fatalf("wheel in Base pane: %v", err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return tab.y > yBefore
	}, conflictWait); err != nil {
		t.Fatalf("wheel inside Base pane (%v,%v; e.tr=%+v) did not scroll: before=%v after=%v", baseX, baseY, e.tr, yBefore, tab.y)
	}
	f.settle()
	if !f.s.HasText("base-tail-marker") {
		t.Fatalf("scrolling did not reveal Base tail line:\n%s", strings.Join(f.s.Texts(), " | "))
	}
	if !f.s.HasText("shared-context-line-36") {
		t.Fatalf("scrolling in Base did not sync upper panes:\n%s", strings.Join(f.s.Texts(), " | "))
	}

	f.assertIdle()

	// Hide Base pane again.
	f.click(f.win.t(i18n.ConflictActionHideBase))
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return !tab.showBase && f.s.HasText(f.win.t(i18n.ConflictActionShowBase))
	}, conflictWait); err != nil {
		t.Fatalf("Base pane did not close: %v", err)
	}
	f.settle()
	if f.s.HasText(f.win.t(i18n.ConflictLabelBase)) {
		t.Fatalf("Base pane still visible after Hide Base:\n%s", strings.Join(f.s.Texts(), " | "))
	}
	f.assertIdle()
}

// TestConflictBasePaneDisabledForAddAdd verifies that conflicts without a
// stage-1 common ancestor disable the toggle and never show the Base pane.
func TestConflictBasePaneDisabledForAddAdd(t *testing.T) {
	f := newUIFixture(t)
	uiAddAddConflict(t, f, "added.txt", "ours added\n", "theirs added\n")

	f.start(1280, 800)
	f.win.openRepo(f.dir)
	f.settle()
	uiWaitConflicts(t, f)
	f.settle()
	tab := openConflictResult(t, f, "added.txt")

	hit, ok := paintedHit(f, f.win.t(i18n.ConflictActionShowBase))
	if !ok {
		t.Fatalf("Show Base button missing for add/add conflict:\n%s", strings.Join(f.s.Texts(), " | "))
	}
	if !hit.Disabled {
		t.Fatalf("Show Base button enabled for add/add conflict: %+v", hit)
	}
	if err := f.s.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("click disabled Show Base: %v", err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	if tab.showBase || f.s.HasText(f.win.t(i18n.ConflictLabelBase)) {
		t.Fatal("disabled Show Base opened the Base pane")
	}
	f.assertIdle()
}
