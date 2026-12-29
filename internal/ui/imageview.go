package viffui

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"github.com/vivaui/viva/ui"
	_ "golang.org/x/image/webp"

	vapp "viff/internal/app"
	"viff/internal/i18n"
	"viff/internal/svgrender"
)

// maxPictureSide bounds the texture an image diff decodes to. A photograph
// larger than this is sampled down: the panes never show it bigger than a
// screenful, and a 12-megapixel texture would cost tens of megabytes.
const maxPictureSide = 2048
const maxPicturePixels = 16 << 20

const (
	imgModeSideBySide uint8 = iota
	imgModeSwipe
	imgModeOnion
	imgModePixelDiff
)

// imageActive reports whether the tab is currently rendered as a picture rather
// than text. Raster formats always render as pictures; SVG tabs render as
// pictures by default and switch to XML text when source, blame, search, or
// in-app editing is active.
func (t *diffTab) imageActive() bool {
	if t == nil || t.res == nil || t.res.Image == nil {
		return false
	}
	if t.res.Image.IsSVG() {
		return !t.source && !t.annotate && !t.searchOpen && t.edit == nil
	}
	return true
}

func (t *diffTab) swipePos() float32 {
	if !t.imgSwipeSet {
		return 0.5
	}
	return clampF(t.imgSwipe, 0, 1)
}

func (t *diffTab) onionAlpha() float32 {
	if !t.imgAlphaSet {
		return 0.5
	}
	return clampF(t.imgAlpha, 0, 1)
}

// picture returns the decoded picture of one side, decoding a tab's side once.
func (t *diffTab) picture(old bool, res *vapp.DiffResult) (*ui.Bitmap, string) {
	if old {
		if t.picOld != nil || t.picOldErr != "" {
			return t.picOld, t.picOldErr
		}
		b, err := decodePicture(res.Old.Content.Data)
		if err != nil {
			t.picOldErr = err.Error()
			return nil, t.picOldErr
		}
		t.picOld = b
		return b, ""
	}
	if t.picNew != nil || t.picNewErr != "" {
		return t.picNew, t.picNewErr
	}
	b, err := decodePicture(res.New.Content.Data)
	if err != nil {
		t.picNewErr = err.Error()
		return nil, t.picNewErr
	}
	t.picNew = b
	return b, ""
}

// decodePicture turns encoded raster or SVG bytes into premultiplied BGRA
// pixels, the form Canvas.DrawBitmap takes. It samples a picture that is larger
// than maxPictureSide down to it, which is enough for any pane.
func decodePicture(data []byte) (*ui.Bitmap, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var src image.Image
	if svgrender.Sniff(data) {
		rgba, err := svgrender.Render(data, maxPictureSide)
		if err != nil {
			return nil, err
		}
		src = rgba
	} else {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPicturePixels/cfg.Height {
			return nil, fmt.Errorf("the picture exceeds the %d-pixel decoding limit", maxPicturePixels)
		}
		var decErr error
		src, _, decErr = image.Decode(bytes.NewReader(data))
		if decErr != nil {
			return nil, decErr
		}
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, fmt.Errorf("the picture has no pixels")
	}
	step := 1
	for max(sw, sh)/step > maxPictureSide {
		step++
	}
	dw, dh := max(1, sw/step), max(1, sh/step)
	pix := make([]byte, dw*dh*4)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			// RGBA reports premultiplied 16-bit values, which is what the
			// renderer expects.
			r, g, blue, a := src.At(b.Min.X+x*step, b.Min.Y+y*step).RGBA()
			i := (y*dw + x) * 4
			pix[i] = byte(blue >> 8)
			pix[i+1] = byte(g >> 8)
			pix[i+2] = byte(r >> 8)
			pix[i+3] = byte(a >> 8)
		}
	}
	h := fnv.New64a()
	_, _ = h.Write(data)
	return &ui.Bitmap{Pix: pix, Width: dw, Height: dh, Stride: dw * 4, ID: h.Sum64(), Version: 1}, nil
}

// fitPicture centres a picture of w×h inside area at its own aspect ratio.
func fitPicture(area ui.Rect, w, h int) ui.Rect {
	if w <= 0 || h <= 0 || area.Width <= 0 || area.Height <= 0 {
		return area
	}
	scale := min(area.Width/float32(w), area.Height/float32(h))
	dw, dh := float32(w)*scale, float32(h)*scale
	return rect(area.X+(area.Width-dw)/2, area.Y+(area.Height-dh)/2, dw, dh)
}

func derivedBitmapID(oldID, newID uint64, tag string, param int) uint64 {
	h := fnv.New64a()
	var buf [20]byte
	binary.LittleEndian.PutUint64(buf[0:8], oldID)
	binary.LittleEndian.PutUint64(buf[8:16], newID)
	binary.LittleEndian.PutUint32(buf[16:20], uint32(param))
	_, _ = h.Write(buf[:])
	_, _ = h.Write([]byte(tag))
	return h.Sum64()
}

func (t *diffTab) ensureOnionBitmap(bOld, bNew *ui.Bitmap) *ui.Bitmap {
	step := int(math.Round(float64(t.onionAlpha()) * 100))
	if t.picOnion != nil && t.picOnionStep == step {
		return t.picOnion
	}
	cw, ch := max(bOld.Width, bNew.Width), max(bOld.Height, bNew.Height)
	pix := make([]byte, cw*ch*4)
	wOld, wNew := 100-step, step
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			var ob, og, or, oa int
			if x < bOld.Width && y < bOld.Height {
				oi := (y*bOld.Width + x) * 4
				ob, og, or, oa = int(bOld.Pix[oi]), int(bOld.Pix[oi+1]), int(bOld.Pix[oi+2]), int(bOld.Pix[oi+3])
			}
			var nb, ng, nr, na int
			if x < bNew.Width && y < bNew.Height {
				ni := (y*bNew.Width + x) * 4
				nb, ng, nr, na = int(bNew.Pix[ni]), int(bNew.Pix[ni+1]), int(bNew.Pix[ni+2]), int(bNew.Pix[ni+3])
			}
			di := (y*cw + x) * 4
			pix[di] = byte((ob*wOld + nb*wNew + 50) / 100)
			pix[di+1] = byte((og*wOld + ng*wNew + 50) / 100)
			pix[di+2] = byte((or*wOld + nr*wNew + 50) / 100)
			pix[di+3] = byte((oa*wOld + na*wNew + 50) / 100)
		}
	}
	t.picOnionStep = step
	t.picOnion = &ui.Bitmap{
		Pix:     pix,
		Width:   cw,
		Height:  ch,
		Stride:  cw * 4,
		ID:      derivedBitmapID(bOld.ID, bNew.ID, "onion", step),
		Version: 1,
	}
	return t.picOnion
}

func (t *diffTab) ensurePixelDiffBitmap(bOld, bNew *ui.Bitmap, pal *Palette) *ui.Bitmap {
	if t.picDiff != nil && t.picDiffDark == pal.Dark {
		return t.picDiff
	}
	cw, ch := max(bOld.Width, bNew.Width), max(bOld.Height, bNew.Height)
	pix := make([]byte, cw*ch*4)
	hiR := int(clamp01(pal.StatusConflict.Red) * 255)
	hiG := int(clamp01(pal.StatusConflict.Green) * 255)
	hiB := int(clamp01(pal.StatusConflict.Blue) * 255)
	changed := 0
	total := 0
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			inOld := x < bOld.Width && y < bOld.Height
			inNew := x < bNew.Width && y < bNew.Height
			if !inOld && !inNew {
				continue
			}
			total++
			di := (y*cw + x) * 4
			if !inOld || !inNew {
				changed++
				pix[di] = byte(hiB * 220 / 255)
				pix[di+1] = byte(hiG * 220 / 255)
				pix[di+2] = byte(hiR * 220 / 255)
				pix[di+3] = 220
				continue
			}
			oi := (y*bOld.Width + x) * 4
			ni := (y*bNew.Width + x) * 4
			ob, og, or, oa := int(bOld.Pix[oi]), int(bOld.Pix[oi+1]), int(bOld.Pix[oi+2]), int(bOld.Pix[oi+3])
			nb, ng, nr, na := int(bNew.Pix[ni]), int(bNew.Pix[ni+1]), int(bNew.Pix[ni+2]), int(bNew.Pix[ni+3])
			delta := absInt(or-nr) + absInt(og-ng) + absInt(ob-nb) + absInt(oa-na)
			if delta == 0 {
				lum := (nr*77 + ng*150 + nb*29) >> 8
				pix[di] = byte(lum * 35 / 100)
				pix[di+1] = byte(lum * 35 / 100)
				pix[di+2] = byte(lum * 35 / 100)
				pix[di+3] = byte(na * 35 / 100)
				continue
			}
			changed++
			// Scale alpha between 205 and 255 so even 1-channel subtle pixel
			// changes stand out sharply against the dimmed silhouette.
			alpha := min(255, 205+delta/4)
			pix[di] = byte(hiB * alpha / 255)
			pix[di+1] = byte(hiG * alpha / 255)
			pix[di+2] = byte(hiR * alpha / 255)
			pix[di+3] = byte(alpha)
		}
	}
	darkParam := 0
	if pal.Dark {
		darkParam = 1
	}
	t.picDiffDark = pal.Dark
	t.picDiffChanged = changed
	t.picDiffTotal = total
	t.picDiff = &ui.Bitmap{
		Pix:     pix,
		Width:   cw,
		Height:  ch,
		Stride:  cw * 4,
		ID:      derivedBitmapID(bOld.ID, bNew.ID, "pixdiff", darkParam),
		Version: 1,
	}
	return t.picDiff
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// paintCheckerboard draws a bounded alternating grid inside dst using theme
// surface tokens so transparent regions in PNG/WebP/SVG images remain legible.
func (w *Window) paintCheckerboard(dst ui.Rect) {
	if dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	w.p.fill(dst, w.pal.Island)
	tile := max(float32(14), max(dst.Width, dst.Height)/24)
	w.c.Clip(dst)
	row := 0
	for y := dst.Y; y < bottom(dst); y += tile {
		h := min(tile, bottom(dst)-y)
		col := 0
		for x := dst.X; x < right(dst); x += tile {
			if (row+col)&1 == 1 {
				w.p.fill(rect(x, y, min(tile, right(dst)-x), h), w.pal.IslandAlt)
			}
			col++
		}
		row++
	}
	w.c.Unclip()
}

func (w *Window) paintImageModeTab(id ui.ID, r ui.Rect, label string, selected, disabled bool, onActivate func()) {
	switch {
	case selected:
		w.p.outline(r, radiusCtl, 1, w.pal.TabSelectedBorder, w.pal.TabSelected)
	case !disabled && (w.hovered(id) || w.pressed(id)):
		w.p.round(r, radiusCtl, w.pal.ToolHover)
	}
	if w.focused(id) && !disabled {
		w.focusRing(r, radiusCtl)
	}
	fg := w.pal.Text
	weight := regular
	if selected {
		weight = semibold
	}
	if disabled {
		fg = w.pal.TextDisable
	}
	w.p.textCenter(label, r, w.uiSmall, weight, fg)
	w.c.HitWithOptions(id, r, label, ui.HitOptions{
		Role:     ui.RoleTab,
		Selected: selected,
		Disabled: disabled,
		Cursor:   ui.PointerCursorHand,
	})
	if !disabled && w.c.Clicked(id) {
		w.after(onActivate)
	}
	w.onKeys(id, func(e ui.KeyEvent) bool {
		if !disabled && (e.Key == ui.KeyEnter || e.Key == ui.KeySpace) {
			w.after(onActivate)
			return true
		}
		return false
	})
}

// paintImageDiff draws the interactive picture comparison view: Side by Side,
// Swipe, Onion Skin, and Pixel Diff.
func (w *Window) paintImageDiff(t *diffTab, r ui.Rect) {
	res := t.res
	bothSides := res.Image.Old.Format != "" && res.Image.New.Format != ""
	mode := t.imgMode
	if !bothSides {
		mode = imgModeSideBySide
	}

	var bOld, bNew *ui.Bitmap
	var errOld, errNew string
	if mode != imgModeSideBySide {
		bOld, errOld = t.picture(true, res)
		bNew, errNew = t.picture(false, res)
		if errOld == "" && errNew == "" && bOld != nil && bNew != nil && mode == imgModePixelDiff {
			t.ensurePixelDiffBitmap(bOld, bNew, w.pal)
		}
	}

	bar := splitTop(&r, 34)
	w.p.fill(bar, w.pal.IslandAlt)
	w.p.hline(bar.X, bottom(bar)-1, bar.Width, w.pal.Border)

	modes := [4]struct {
		mode  uint8
		label string
		dis   bool
	}{
		{imgModeSideBySide, w.t(i18n.ImgModeSideBySide), false},
		{imgModeSwipe, w.t(i18n.ImgModeSwipe), !bothSides},
		{imgModeOnion, w.t(i18n.ImgModeOnion), !bothSides},
		{imgModePixelDiff, w.t(i18n.ImgModePixelDiff), !bothSides},
	}
	x := bar.X + 10
	by := bar.Y + (bar.Height-24)/2
	for i, m := range modes {
		bw := w.p.width(m.label, w.uiSmall, semibold) + 20
		nextMode := m.mode
		w.paintImageModeTab(scImgMode.At(i), rect(x, by, bw, 24), m.label, mode == m.mode, m.dis, func() {
			t.imgMode = nextMode
		})
		x += bw + 4
	}

	// Mode-specific controls and summaries on the trailing side of the mode bar.
	rx := right(bar) - 12
	switch mode {
	case imgModeSwipe:
		hint := w.t(i18n.ImgSwipeHint)
		hw := w.p.width(hint, w.uiSmall, regular)
		if rx-hw > x+12 {
			w.p.text(hint, rect(rx-hw, bar.Y, hw+2, bar.Height), w.uiSmall, regular, w.pal.TextSecond)
		}
	case imgModeOnion:
		alpha := t.onionAlpha()
		pct := int(math.Round(float64(alpha) * 100))
		lbl := w.t(i18n.ImgAlphaLabel, pct)
		lw := w.p.width(lbl, w.uiSmall, regular)
		const trackW = float32(116)
		if rx-trackW-10-lw > x+12 {
			track := rect(rx-trackW, bar.Y+(bar.Height-4)/2, trackW, 4)
			hitRect := rect(track.X-6, bar.Y+4, track.Width+12, bar.Height-8)
			w.p.round(track, 2, w.pal.ControlBorder)
			fillW := track.Width * alpha
			if fillW > 0 {
				w.p.round(rect(track.X, track.Y, fillW, track.Height), 2, w.pal.Brand)
			}
			thumbX := track.X + fillW - 6
			thumb := rect(thumbX, bar.Y+(bar.Height-12)/2, 12, 12)
			w.p.round(thumb, 6, w.pal.Brand)
			if w.focused(idImgAlphaSlide) {
				w.focusRing(hitRect, radiusCtl)
			}
			w.c.HitWithOptions(idImgAlphaSlide, hitRect, lbl, ui.HitOptions{
				Role:   ui.RoleSlider,
				Value:  fmt.Sprintf("%d%%", pct),
				Cursor: ui.PointerCursorHand,
			})
			w.onDrag(idImgAlphaSlide, func(e dragEvent) {
				if e.Phase == dragBegin || e.Phase == dragMove {
					if track.Width > 0 {
						t.imgAlpha = clampF((e.X-track.X)/track.Width, 0, 1)
						t.imgAlphaSet = true
					}
				}
			})
			w.onKeys(idImgAlphaSlide, func(e ui.KeyEvent) bool {
				cur := t.onionAlpha()
				switch e.Key {
				case ui.KeyLeft, ui.KeyDown:
					t.imgAlpha = clampF(cur-0.05, 0, 1)
				case ui.KeyRight, ui.KeyUp:
					t.imgAlpha = clampF(cur+0.05, 0, 1)
				case ui.KeyHome:
					t.imgAlpha = 0
				case ui.KeyEnd:
					t.imgAlpha = 1
				default:
					return false
				}
				t.imgAlphaSet = true
				return true
			})
			w.p.text(lbl, rect(track.X-10-lw, bar.Y, lw+4, bar.Height), w.uiSmall, regular, w.pal.TextSecond)
		}
	case imgModePixelDiff:
		summary := w.t(i18n.ImgPixelIdentical)
		col := w.pal.TextSecond
		if t.picDiffChanged > 0 && t.picDiffTotal > 0 {
			pct := float64(t.picDiffChanged) * 100 / float64(t.picDiffTotal)
			summary = w.t(i18n.ImgPixelSummary, t.picDiffChanged, t.picDiffTotal, pct)
			col = w.pal.StatusConflict
		}
		sw := w.p.width(summary, w.uiSmall, semibold)
		if rx-sw > x+12 {
			w.p.text(summary, rect(rx-sw, bar.Y, sw+4, bar.Height), w.uiSmall, semibold, col)
		}
	}

	if mode == imgModeSideBySide {
		titles := splitTop(&r, 28)
		w.p.fill(titles, w.pal.IslandAlt)
		w.p.hline(titles.X, bottom(titles)-1, titles.Width, w.pal.Border)
		half := titles.Width / 2
		w.paintTitle(rect(titles.X+10, titles.Y, half-16, titles.Height), res.Old.Title, "")
		w.paintTitle(rect(titles.X+half+10, titles.Y, max(half-16, 0), titles.Height), res.New.Title, "")

		w.p.fill(r, w.pal.Island)
		w.p.vline(r.X+half, r.Y, r.Height, w.pal.Border)
		w.paintPicturePane(t, rect(r.X, r.Y, half, r.Height), true, res)
		w.paintPicturePane(t, rect(r.X+half, r.Y, r.Width-half, r.Height), false, res)
		return
	}

	titles := splitTop(&r, 28)
	w.p.fill(titles, w.pal.IslandAlt)
	w.p.hline(titles.X, bottom(titles)-1, titles.Width, w.pal.Border)
	w.paintTitle(rect(titles.X+10, titles.Y, titles.Width-20, titles.Height), res.Old.Title+"  →  "+res.New.Title, "")

	w.p.fill(r, w.pal.Island)
	if errOld != "" || errNew != "" {
		msg := errOld
		if msg == "" {
			msg = errNew
		}
		w.paintCentered(r, w.t(i18n.PictureCannotDecode), msg, w.pal.Error)
		return
	}
	if bOld == nil || bNew == nil {
		return
	}

	inner := inset(r, 16, 16)
	if inner.Width <= 0 || inner.Height <= 24 {
		return
	}
	area := inner
	area.Height -= 22
	w.p.fill(area, w.pal.IslandAlt)

	cw, ch := max(bOld.Width, bNew.Width), max(bOld.Height, bNew.Height)
	stage := fitPicture(inset(area, 12, 12), cw, ch)
	if stage.Width <= 0 || stage.Height <= 0 {
		return
	}
	w.paintCheckerboard(stage)

	switch mode {
	case imgModeSwipe:
		scale := stage.Width / float32(cw)
		dstOld := rect(stage.X, stage.Y, float32(bOld.Width)*scale, float32(bOld.Height)*scale)
		dstNew := rect(stage.X, stage.Y, float32(bNew.Width)*scale, float32(bNew.Height)*scale)
		pos := t.swipePos()
		splitX := stage.X + stage.Width*pos

		if splitX > stage.X {
			w.c.Clip(rect(stage.X, stage.Y, splitX-stage.X, stage.Height))
			w.c.DrawBitmap(*bOld, dstOld)
			w.c.Unclip()
		}
		if right(stage) > splitX {
			w.c.Clip(rect(splitX, stage.Y, right(stage)-splitX, stage.Height))
			w.c.DrawBitmap(*bNew, dstNew)
			w.c.Unclip()
		}
		w.p.outline(stage, 4, 1, w.pal.ControlBorder, ui.Color{})
		w.p.fill(rect(splitX-1, stage.Y, 2, stage.Height), w.pal.Brand)
		knob := rect(splitX-6, stage.Y+(stage.Height-28)/2, 12, 28)
		w.p.outline(knob, 6, 1.5, w.pal.Brand, w.pal.ControlRaised)
		if w.focused(idImgSwipeStage) {
			w.focusRing(stage, 4)
		}
		hitArea := rect(stage.X-8, stage.Y, stage.Width+16, stage.Height)
		w.c.HitWithOptions(idImgSwipeStage, hitArea, w.t(i18n.ImgModeSwipe), ui.HitOptions{
			Role:   ui.RoleSlider,
			Value:  fmt.Sprintf("%d%%", int(math.Round(float64(pos)*100))),
			Cursor: ui.PointerCursorResizeHorizontal,
		})
		w.onDrag(idImgSwipeStage, func(e dragEvent) {
			if e.Phase == dragBegin || e.Phase == dragMove {
				if stage.Width > 0 {
					t.imgSwipe = clampF((e.X-stage.X)/stage.Width, 0, 1)
					t.imgSwipeSet = true
				}
			}
		})
		w.onKeys(idImgSwipeStage, func(e ui.KeyEvent) bool {
			cur := t.swipePos()
			switch e.Key {
			case ui.KeyLeft:
				t.imgSwipe = clampF(cur-0.05, 0, 1)
			case ui.KeyRight:
				t.imgSwipe = clampF(cur+0.05, 0, 1)
			case ui.KeyHome:
				t.imgSwipe = 0
			case ui.KeyEnd:
				t.imgSwipe = 1
			default:
				return false
			}
			t.imgSwipeSet = true
			return true
		})

	case imgModeOnion:
		bmp := t.ensureOnionBitmap(bOld, bNew)
		w.c.DrawBitmap(*bmp, stage)
		w.p.outline(stage, 4, 1, w.pal.ControlBorder, ui.Color{})

	case imgModePixelDiff:
		bmp := t.ensurePixelDiffBitmap(bOld, bNew, w.pal)
		w.c.DrawBitmap(*bmp, stage)
		w.p.outline(stage, 4, 1, w.pal.ControlBorder, ui.Color{})
	}

	oldMeta := pictureMetaLabel(w, res.Image.Old, res.Old.Content.Size)
	newMeta := pictureMetaLabel(w, res.Image.New, res.New.Content.Size)
	w.p.textCenter(oldMeta+"   →   "+newMeta, rect(r.X, bottom(stage)+6, r.Width, 18), w.uiSmall, regular, w.pal.TextMuted)
}

func pictureMetaLabel(w *Window, side vapp.ImageSide, size int64) string {
	label := fmt.Sprintf("%s %d×%d  %s", side.Format, side.Width, side.Height, sizeLabel(size))
	if side.Format == "GIF" {
		label += w.t(i18n.PictureFirstFrameOnly)
	}
	return label
}

// paintPicturePane draws one side: the picture scaled to the pane, or why
// there is nothing to draw.
func (w *Window) paintPicturePane(t *diffTab, r ui.Rect, old bool, res *vapp.DiffResult) {
	if r.Width <= 0 || r.Height <= 0 {
		return
	}
	side, content := res.Image.New, res.New.Content
	if old {
		side, content = res.Image.Old, res.Old.Content
	}
	const pad = 16
	inner := inset(r, pad, pad)
	if inner.Width <= 0 || inner.Height <= 0 {
		return
	}
	if side.Format == "" {
		msg := w.t(i18n.PictureNoNewVersion)
		if old {
			msg = w.t(i18n.PictureNoOldVersion)
		}
		w.p.fill(inner, w.pal.IslandAlt)
		w.paintCentered(inner, msg, w.t(i18n.PictureNoSide), w.pal.TextSecond)
		return
	}
	label := pictureMetaLabel(w, side, content.Size)
	b, imgErr := t.picture(old, res)
	if imgErr != "" {
		w.paintCentered(r, w.t(i18n.PictureCannotDecode), imgErr, w.pal.Error)
		return
	}
	if b == nil {
		w.paintCentered(r, label, "", w.pal.TextMuted)
		return
	}
	area := inner
	area.Height -= 22 // room for the label under the picture
	w.p.fill(area, w.pal.IslandAlt)
	dst := fitPicture(inset(area, 10, 10), b.Width, b.Height)
	w.paintCheckerboard(dst)
	w.c.DrawBitmap(*b, dst)
	w.p.outline(dst, 4, 1, w.pal.ControlBorder, ui.Color{})
	w.p.textCenter(label, rect(r.X, bottom(dst)+6, r.Width, 18), w.uiSmall, regular, w.pal.TextMuted)
}

// sizeLabel writes a byte count the way the rest of the diff views do.
func sizeLabel(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	case n > 0:
		return fmt.Sprintf("%d bytes", n)
	}
	return ""
}
