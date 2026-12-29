//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	vapp "viff/internal/app"
	"viff/internal/domain"
)

// TestDiffLongSVGLineKeepsLabelTexturesBounded reproduces the macOS crash
// ("darwin: failed to rebuild text label textures") when opening a file whose
// single line is thousands of characters wide, such as a minified SVG <path>.
// Every painted text label must stay bounded to the viewport width (well below
// Metal's 16,384 px texture limit at HiDPI scale), while horizontal scrolling
// still reveals the end of the line in both side-by-side and unified views.
func TestDiffLongSVGLineKeepsLabelTexturesBounded(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	const tail = `SVG_TAIL_SENTINEL" fill="currentColor"/></svg>`
	longLine := `<svg viewBox="0 0 24 24"><path d="M0 0 ` + strings.Repeat("L12 34 C56 78 90 12 34 56 ", 140) + tail
	f.write("assets/icon.svg", "<svg>\n"+longLine+"\n</svg>\n")
	f.git("add", "assets/icon.svg")
	f.gitDated("2026-12-03T09:00:00", "commit", "-q", "-m", "Add minified SVG icon")

	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	assertBounded := func(label string) {
		t.Helper()
		for _, txt := range f.s.Snapshot().Texts {
			// On a 2x Retina display Metal caps 2D textures at 16,384 px (8,192 pt).
			// Viewport-sliced code lines stay far smaller than the window width.
			if txt.Bounds.Width > 4096 {
				t.Fatalf("%s: text label width %v exceeds 4096 pt (value len=%d)", label, txt.Bounds.Width, len(txt.Value))
			}
		}
	}

	for _, unified := range []bool{false, true} {
		mode := "side-by-side"
		if unified {
			mode = "unified"
		}
		f.win.ws.Settings.DiffUnified = unified
		f.win.showDiff(vapp.DiffSource{
			Path:   "assets/icon.svg",
			Commit: head,
			Kind:   domain.ChangeAdded,
		}, true)
		f.settleTab()
		tab := f.win.ed.cur()
		if tab == nil {
			t.Fatalf("%s: missing active diff tab", mode)
		}
		tab.source = false
		tab.x = 0
		diffHScrollPaint(t, f)
		assertBounded(mode + " visual")
		if _, err := f.s.Image(); err != nil {
			t.Fatalf("%s visual: render failed: %v", mode, err)
		}

		// Switch from default Visual SVG preview to XML Source diff at x=0, then
		// scroll all the way right: the tail must become painted and textures stay bounded.
		tab.source = true
		tab.x = 0
		diffHScrollPaint(t, f)
		assertBounded(mode + " source initial")
		if _, err := f.s.Image(); err != nil {
			t.Fatalf("%s source initial: render failed: %v", mode, err)
		}

		tab.x = 1e6
		diffHScrollPaint(t, f)
		assertBounded(mode + " scrolled right")
		if _, err := f.s.Image(); err != nil {
			t.Fatalf("%s scrolled right: render failed: %v", mode, err)
		}
		foundTail := false
		for _, txt := range f.s.Snapshot().Texts {
			if strings.Contains(txt.Value, "SVG_TAIL_SENTINEL") {
				foundTail = true
				break
			}
		}
		if !foundTail {
			t.Errorf("%s: scrolling right did not paint the tail of the long SVG line", mode)
		}
	}

	// Read-only file view (both Visual SVG preview and XML Source) and file edit
	// mode must also slice long lines to the viewport.
	f.win.openRepoFile("assets/icon.svg", true)
	f.settleTab()
	if err := f.s.Settle(60*time.Millisecond, time.Second); err != nil {
		t.Fatalf("file view paint failed for long SVG line: %v", err)
	}
	assertBounded("file view visual")
	if _, err := f.s.Image(); err != nil {
		t.Fatalf("file view visual: render failed: %v", err)
	}
	tab := f.win.ed.cur()
	if tab == nil {
		t.Fatal("missing active file view tab")
	}
	tab.source = true
	tab.x = 0
	diffHScrollPaint(t, f)
	assertBounded("file view source")
	if _, err := f.s.Image(); err != nil {
		t.Fatalf("file view source: render failed: %v", err)
	}
	f.win.enterEdit(tab)
	if err := f.s.Settle(60*time.Millisecond, time.Second); err != nil {
		t.Fatalf("file edit paint failed for long SVG line: %v", err)
	}
	assertBounded("file edit")
	if _, err := f.s.Image(); err != nil {
		t.Fatalf("file edit: render failed: %v", err)
	}
	f.assertIdle()
}
