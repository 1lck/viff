//go:build vivahead

package viffui

import (
	"testing"
	"time"

	"viff/internal/storage"
)

// TestUIFontSizeSetting types a larger interface size into the settings dialog
// and checks that it reaches the window's text sizes and the Viva theme
// metrics, without a restart and without touching the editor font size that
// drives diffs and the console.
func TestUIFontSizeSetting(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	f.win.openSettings()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	scrollDialogTo(t, f, "Interface font size:")

	f.click("Interface font size:")
	// The field is prefilled with the current size; replace it rather than
	// appending to it.
	if err := f.s.Keys("cmd+a"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Type("16"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.click("OK")
	f.s.Settle(60*time.Millisecond, time.Second)

	if got := f.ws.Settings.UIFontSize; got != 16 {
		t.Fatalf("UIFontSize = %v, want 16", got)
	}
	// The editor font size stays where it was: diffs and the console must not
	// follow the interface size.
	if got := f.ws.Settings.FontSize; got != 13 {
		t.Errorf("FontSize = %v, want the unchanged 13", got)
	}
	if got := f.win.uiFont; got != 16 {
		t.Errorf("window uiFont = %v, want 16", got)
	}
	if got := f.win.uiSmall; got != 15 {
		t.Errorf("window uiSmall = %v, want 15", got)
	}
	if got := f.win.uiTiny; got != 14 {
		t.Errorf("window uiTiny = %v, want 14", got)
	}
	if got := f.win.theme.Metrics.FontSizeM; got != 16 {
		t.Errorf("theme FontSizeM = %v, want 16", got)
	}
	if got := f.win.theme.Metrics.FontSizeS; got != 15 {
		t.Errorf("theme FontSizeS = %v, want 15", got)
	}
	// The diff metrics still read the editor font size.
	if _, _, fs := f.win.metrics(); fs != 13 {
		t.Errorf("diff font size = %v, want the editor size 13", fs)
	}
	f.assertIdle()
}

// A size outside the range is refused by the dialog: the fixed chrome metrics
// cannot hold the text, and a bad value must not be stored on OK.
func TestUIFontSizeOutOfRangeLeavesTheSetting(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	f.win.openSettings()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	scrollDialogTo(t, f, "Interface font size:")
	if _, err := f.s.Locate("OK"); err != nil {
		t.Fatalf("OK should be enabled for the current settings: %v", err)
	}

	f.click("Interface font size:")
	if err := f.s.Keys("cmd+a"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Type("28"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.snap("ui-font-size-invalid")
	// A size the fixed chrome metrics cannot hold disables OK, so the dialog
	// cannot store it.
	if hit, err := f.s.Locate("OK"); err == nil {
		t.Fatalf("OK is still enabled at 28 px: %+v", hit.Bounds)
	}

	if got := f.ws.Settings.UIFontSize; got != storage.DefaultUIFontSize {
		t.Errorf("UIFontSize = %v, want the unchanged default %v", got, storage.DefaultUIFontSize)
	}
	if got := f.win.uiFont; got != storage.DefaultUIFontSize {
		t.Errorf("window uiFont = %v, want the unchanged default %v", got, storage.DefaultUIFontSize)
	}
	f.assertIdle()
}
