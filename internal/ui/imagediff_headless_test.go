//go:build vivahead

package viffui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
)

var (
	headlessWebPRed4x3 = []byte{
		82, 73, 70, 70, 26, 0, 0, 0, 87, 69, 66, 80, 86, 80, 56, 76,
		13, 0, 0, 0, 47, 3, 128, 0, 0, 40, 74, 185, 203, 211, 255, 2, 0, 0,
	}
	headlessWebPBlue4x3 = []byte{
		82, 73, 70, 70, 26, 0, 0, 0, 87, 69, 66, 80, 86, 80, 56, 76,
		13, 0, 0, 0, 47, 3, 128, 0, 0, 168, 91, 61, 106, 222, 255, 2, 0, 0,
	}
)

func encodeTestPNG(t *testing.T, w, h int, fill color.RGBA, patch image.Rectangle, patchCol color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := fill
			if (image.Point{X: x, Y: y}).In(patch) {
				c = patchCol
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestHeadlessImageDiffFourModesSVGSourceAndWebP(t *testing.T) {
	f := newUIFixture(t)

	pngBase := encodeTestPNG(t, 8, 6, color.RGBA{R: 30, G: 90, B: 210, A: 255}, image.Rectangle{}, color.RGBA{})
	pngEdited := encodeTestPNG(t, 8, 6, color.RGBA{R: 30, G: 90, B: 210, A: 255}, image.Rect(0, 0, 3, 2), color.RGBA{R: 250, G: 210, B: 40, A: 255})

	svgBase := "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\">\n  <circle cx=\"12\" cy=\"12\" r=\"8\" fill=\"#e04050\"/>\n</svg>\n"
	svgEdited := "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\">\n  <rect x=\"3\" y=\"3\" width=\"18\" height=\"18\" rx=\"4\" fill=\"#2ea060\"/>\n</svg>\n"

	writeRaw := func(rel string, data []byte) {
		if err := os.WriteFile(filepath.Join(f.dir, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeRaw("photo.png", pngBase)
	writeRaw("banner.webp", headlessWebPRed4x3)
	f.write("logo.svg", svgBase)
	f.git("add", "photo.png", "banner.webp", "logo.svg")
	f.git("commit", "-q", "-m", "Add baseline PNG, WebP, and SVG assets")

	writeRaw("photo.png", pngEdited)
	writeRaw("banner.webp", headlessWebPBlue4x3)
	writeRaw("added.png", pngBase)
	f.write("logo.svg", svgEdited)

	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	// 1. PNG 4-mode comparison: Side by Side -> Swipe -> Onion Skin -> Pixel Diff.
	f.win.showDiff(vapp.DiffSource{Path: "photo.png", Working: true, Area: domain.AreaUnstaged}, true)
	f.settleTab()
	if !f.s.HasText("Side by Side") || !f.s.HasText("Swipe") || !f.s.HasText("Onion Skin") || !f.s.HasText("Pixel Diff") {
		t.Fatalf("expected all 4 image diff mode tabs, texts=%v", f.s.Texts())
	}

	// Switch to Swipe mode via keyboard Enter on focused mode tab, then back & test pointer/keys.
	f.win.focusNext = scImgMode.At(1)
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	f.s.Keys("enter")
	f.settle()
	tab := f.win.ed.cur()
	if tab.imgMode != imgModeSwipe {
		t.Fatalf("imgMode after keyboard Enter = %d, want Swipe (%d)", tab.imgMode, imgModeSwipe)
	}
	swipeHit, ok := findHitByID(f.s.Snapshot().Hits, idImgSwipeStage)
	if !ok {
		t.Fatal("expected idImgSwipeStage hit region in Swipe mode")
	}
	if err := f.s.Click(swipeHit.Bounds.X+swipeHit.Bounds.Width*0.75, swipeHit.Bounds.Y+swipeHit.Bounds.Height*0.5); err != nil {
		t.Fatal(err)
	}
	f.s.Keys("right")
	f.settle()
	if got := tab.swipePos(); got < 0.70 || got > 0.90 {
		t.Fatalf("swipePos after pointer/key adjust = %.2f, want ~0.80", got)
	}

	// Switch to Onion Skin mode and adjust opacity slider.
	if err := f.s.ClickLabel("Onion Skin"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if tab.imgMode != imgModeOnion || !f.s.HasText("Opacity: 50%") {
		t.Fatalf("expected Onion Skin at 50%% opacity, mode=%d texts=%v", tab.imgMode, f.s.Texts())
	}
	alphaHit, ok := findHitByID(f.s.Snapshot().Hits, idImgAlphaSlide)
	if !ok {
		t.Fatal("expected idImgAlphaSlide hit region in Onion Skin mode")
	}
	if err := f.s.Click(alphaHit.Bounds.X+alphaHit.Bounds.Width*0.5, alphaHit.Bounds.Y+alphaHit.Bounds.Height*0.5); err != nil {
		t.Fatal(err)
	}
	f.s.Keys("right")
	f.settle()
	if tab.picOnion == nil || tab.onionAlpha() <= 0.50 {
		t.Fatalf("expected updated onion bitmap and alpha > 0.50, got bmp=%v alpha=%.2f", tab.picOnion != nil, tab.onionAlpha())
	}

	// Switch to Pixel Diff mode and verify exact 6 / 48 px changed (12.50%) summary.
	if err := f.s.ClickLabel("Pixel Diff"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if tab.imgMode != imgModePixelDiff || tab.picDiff == nil {
		t.Fatalf("expected Pixel Diff bitmap, mode=%d bmp=%v", tab.imgMode, tab.picDiff != nil)
	}
	if tab.picDiffChanged != 6 || tab.picDiffTotal != 48 {
		t.Fatalf("pixel diff stats = %d / %d, want 6 / 48", tab.picDiffChanged, tab.picDiffTotal)
	}
	if !f.s.HasText("6 / 48 px changed (12.50%)") {
		t.Fatalf("expected pixel diff summary in toolbar, texts=%v", f.s.Texts())
	}

	// 2. Added picture (one side missing): overlay modes disable and fall back to Side by Side.
	f.win.showDiff(vapp.DiffSource{Path: "added.png", Working: true, Area: domain.AreaUntracked}, true)
	f.settleTab()
	if swipeTab, ok := findHitByID(f.s.Snapshot().Hits, scImgMode.At(1)); !ok || !swipeTab.Disabled {
		t.Fatalf("expected Swipe mode disabled on one-sided picture diff, hit=%+v ok=%v", swipeTab, ok)
	}

	// 3. WebP diff and single-file preview decode cleanly.
	f.win.showDiff(vapp.DiffSource{Path: "banner.webp", Working: true, Area: domain.AreaUnstaged}, true)
	f.settleTab()
	webpTab := f.win.ed.cur()
	if webpTab.picOld == nil || webpTab.picNew == nil || webpTab.picOldErr != "" || webpTab.picNewErr != "" {
		t.Fatalf("webp decode: old=%v(%q) new=%v(%q)", webpTab.picOld != nil, webpTab.picOldErr, webpTab.picNew != nil, webpTab.picNewErr)
	}
	if err := f.s.ClickLabel("Pixel Diff"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if webpTab.picDiffChanged != 12 || webpTab.picDiffTotal != 12 {
		t.Fatalf("webp pixel diff = %d / %d, want 12 / 12", webpTab.picDiffChanged, webpTab.picDiffTotal)
	}
	f.win.openFileView("banner.webp", "", false)
	f.win.Invalidate()
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		cur := f.win.ed.cur()
		return cur != nil && cur.src.View && cur.src.Path == "banner.webp" && !cur.loading && cur.res != nil && cur.res.Image != nil
	}, 5*time.Second); err != nil {
		t.Fatalf("webp single-file preview did not load: %v", err)
	}
	f.settle()
	if cur := f.win.ed.cur(); cur.picNew == nil || cur.picNewErr != "" {
		t.Fatalf("webp single-file preview decode: bmp=%v err=%q", cur.picNew != nil, cur.picNewErr)
	}

	// 4. SVG diff: Visual 4-mode vector diff <-> XML Source line diff.
	f.win.showDiff(vapp.DiffSource{Path: "logo.svg", Working: true, Area: domain.AreaUnstaged}, true)
	f.settleTab()
	svgTab := f.win.ed.cur()
	if !svgTab.imageActive() || !f.s.HasText("XML Source") {
		t.Fatalf("expected SVG diff to open in Visual mode with XML Source toggle, texts=%v", f.s.Texts())
	}
	if err := f.s.ClickLabel("Pixel Diff"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if svgTab.picDiffChanged == 0 || svgTab.picDiffTotal != 24*24 {
		t.Fatalf("svg pixel diff = %d / %d, want >0 / 576", svgTab.picDiffChanged, svgTab.picDiffTotal)
	}

	// Toggle to XML Source in diff view.
	if err := f.s.ClickLabel("XML Source"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if svgTab.imageActive() || len(svgTab.res.Blocks) == 0 || !f.s.HasText("Visual") {
		t.Fatalf("expected SVG XML Source diff mode, imageActive=%v blocks=%d texts=%v", svgTab.imageActive(), len(svgTab.res.Blocks), f.s.Texts())
	}
	hasXML := false
	for _, txt := range f.s.Texts() {
		if strings.Contains(txt, "circle") || strings.Contains(txt, "rect") {
			hasXML = true
			break
		}
	}
	if !hasXML {
		t.Fatalf("expected SVG XML lines rendered in source diff, texts=%v", f.s.Texts())
	}

	// Toggle back to Visual, verify Light theme + zh-CN copy, and check single-file SVG viewer.
	if err := f.s.ClickLabel("Visual"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.ws.Settings.Theme = "light"
	f.win.applyTheme()
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	if !f.s.HasText("并排对比") || !f.s.HasText("滑动分割") || !f.s.HasText("洋葱皮叠影") || !f.s.HasText("像素差异") || !f.s.HasText("XML 源码") {
		t.Fatalf("expected zh-CN image diff controls in light theme, texts=%v", f.s.Texts())
	}

	f.ws.Settings.Language = string(i18n.EN)
	f.win.applyLanguage()
	f.ws.Settings.Theme = "dark"
	f.win.applyTheme()
	f.win.openFileView("logo.svg", "", false)
	f.win.Invalidate()
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		cur := f.win.ed.cur()
		return cur != nil && cur.src.View && !cur.loading && cur.res != nil && cur.res.Image != nil
	}, 5*time.Second); err != nil {
		t.Fatalf("svg file view did not load: %v", err)
	}
	f.settle()
	viewTab := f.win.ed.cur()
	if !viewTab.imageActive() || !f.win.canEdit(viewTab) {
		t.Fatalf("svg file view: imageActive=%v canEdit=%v", viewTab.imageActive(), f.win.canEdit(viewTab))
	}
	if err := f.s.ClickLabel("XML Source"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if viewTab.imageActive() || !f.s.HasText("Visual") {
		t.Fatalf("expected single-file SVG viewer to switch to XML source, texts=%v", f.s.Texts())
	}

	f.assertIdle()
}
