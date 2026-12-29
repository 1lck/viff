package viffui

import (
	"math"
	"strings"

	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/ui/icons"
)

const dividerW = 30

// The diff's shared horizontal bar lies in a strip below the panes, so it
// never covers the last row of text. Its right end stops before the change
// ruler or the vertical scroll bar, whichever claims the edge.
const (
	diffBarH    = 12
	diffBarEdge = 12
)

// metrics returns the editor font's cell size and the line height.
func (w *Window) metrics() (cellW, lineH, fs float32) {
	fs = w.ws.Settings.FontSize
	if fs < 8 {
		fs = 13
	}
	cellW, _ = w.c.MonoCellSize(fs, w.mono)
	lineH = float32(math.Round(float64(fs) * 1.45))
	return
}

func (w *Window) blockColor(k domain.ChangeKind) ui.Color {
	switch k {
	case domain.ChangeAdded:
		return w.pal.DiffInserted
	case domain.ChangeDeleted:
		return w.pal.DiffDeleted
	}
	return w.pal.DiffModified
}

// wordColor is the stronger tint of changed words inside a block.
func (w *Window) wordColor(k domain.ChangeKind) ui.Color {
	c := w.blockColor(k)
	if w.pal.Dark {
		return lighten(c, 0.14)
	}
	return lighten(c, -0.10)
}

func (w *Window) paintDiff(t *diffTab, r ui.Rect) {
	res := t.res
	tb := splitTop(&r, 36)
	w.paintDiffToolbar(t, tb)
	w.p.hline(r.X, r.Y, r.Width, w.pal.Border)
	r.Y++
	r.Height--
	if t.searchOpen {
		sb := splitTop(&r, 36)
		w.paintSearchBar(t, sb)
		w.p.hline(r.X, r.Y, r.Width, w.pal.Border)
		r.Y++
		r.Height--
	}
	if t.imageActive() {
		w.paintImageDiff(t, r)
		return
	}
	if res.Notice != "" {
		w.paintCentered(r, res.Notice, "", w.pal.TextMuted)
		return
	}
	if res.ModeChange != "" || res.Identical() {
		msg := w.t(i18n.DiffNoticeIdentical)
		if res.ModeChange != "" {
			msg = w.t(i18n.DiffNoticeModeChanged, res.ModeChange)
			if !res.Identical() {
				msg = w.t(i18n.DiffNoticeModeChangedContent, res.ModeChange)
			}
		}
		br := splitTop(&r, 30)
		w.p.fill(br, w.pal.Banner)
		w.p.iconIn(icons.Info, rect(br.X+8, br.Y, 16, br.Height))
		w.p.text(msg, rect(br.X+30, br.Y, br.Width-40, br.Height), w.uiFont, regular, w.pal.Text)
	}
	titles := splitTop(&r, 28)
	w.p.fill(titles, w.pal.IslandAlt)
	w.p.hline(titles.X, bottom(titles)-1, titles.Width, w.pal.Border)
	if w.ws.Settings.DiffUnified {
		w.paintTitle(rect(titles.X+10, titles.Y, titles.Width-20, titles.Height), res.Old.Title+"  →  "+res.New.Title, "")
		w.paintUnified(t, r)
		return
	}
	available := max(0, r.Width-dividerW)
	fraction := t.split
	if fraction == 0 {
		fraction = 0.5
	}
	minPane := min(float32(120), available/2)
	paneW := clampF(available*fraction, minPane, available-minPane)
	// The widest line decides whether the bar is needed, and the bar takes its
	// strip out of the panes before they are laid out. That height has to come
	// off first, or the bar would sit on the last row of text.
	s := w.ws.Settings
	cellW, lineH, _ := w.metrics()
	gutter := w.gutterWidth(max(len(t.oldDisp), len(t.newDisp)), cellW)
	rightPaneW := max(0, r.Width-paneW-dividerW)
	marksW := float32(0)
	if s.DiffMarks {
		marksW = min(marksWidth, rightPaneW)
	}
	contentW := float32(t.maxCells)*cellW + 40
	viewW := max(0, min(paneW, rightPaneW-marksW)-gutter)
	maxX := max(0, contentW-viewW)
	t.x = clampF(t.x, 0, maxX)
	trackW := r.Width
	if s.DiffMarks {
		trackW -= marksW
	} else {
		trackW -= diffBarEdge
	}
	bar := diffBarStrip(&r, contentW, viewW, trackW)
	left := rect(r.X, r.Y, paneW, r.Height)
	div := rect(r.X+paneW, r.Y, dividerW, r.Height)
	rightP := rect(right(div), r.Y, r.Width-paneW-dividerW, r.Height)
	// The right edge belongs to the change ruler, which carries the visible
	// range and so stands in for the overlay scroll bar. The code map is a
	// file-view feature and takes no room here.
	marksRect := ui.Rect{}
	if s.DiffMarks {
		marksRect = splitRight(&rightP, marksWidth)
	}
	oldPath := ""
	if !t.src.AdHoc && t.src.OldPath != "" && t.src.OldPath != t.src.Path {
		oldPath = t.src.OldPath
	}
	w.paintTitle(rect(left.X+10, titles.Y, left.Width-16, titles.Height), res.Old.Title, oldPath)
	w.paintTitle(rect(rightP.X+10, titles.Y, rightP.Width-16, titles.Height), res.New.Title, "")
	w.p.vline(div.X+dividerW/2, titles.Y, titles.Height, w.pal.Border)
	// The divider is the splitter: dragging anywhere in it resizes the panes,
	// except over the per-block buttons painted below, which keep their own
	// targets. A short grip at its top makes the affordance visible.
	grip := rect(div.X+dividerW/2-1, div.Y+6, 2, 16)
	if w.hovered(idDiffResize) || w.pressed(idDiffResize) {
		w.p.fill(rect(div.X+1, div.Y+1, div.Width-2, div.Height-2), w.pal.ToolHover)
	}
	w.p.fill(grip, w.pal.TextMuted)
	w.c.HitWithOptions(idDiffResize, div, w.t(i18n.DiffResizePanes), ui.HitOptions{Role: ui.RoleSeparator, Cursor: ui.PointerCursorResizeHorizontal})
	w.tip(idDiffResize, w.t(i18n.DiffResizePanes))
	start := paneW
	w.onDrag(idDiffResize, func(e dragEvent) {
		switch e.Phase {
		case dragBegin:
			start = paneW
		case dragMove:
			if available > 0 {
				t.split = clampF(start+e.X-e.StartX, minPane, available-minPane) / available
			}
		}
	})
	w.onKeys(idDiffResize, func(e ui.KeyEvent) bool {
		if available <= 0 {
			return false
		}
		switch e.Key {
		case ui.KeyLeft:
			t.split = clampF(paneW-16, minPane, available-minPane) / available
		case ui.KeyRight:
			t.split = clampF(paneW+16, minPane, available-minPane) / available
		default:
			return false
		}
		return true
	})
	w.onDouble(idDiffResize, func() { t.split = 0 })

	h := r.Height
	newContent := float32(t.foldNew.total+3) * lineH
	oldContent := float32(t.foldOld.total+3) * lineH
	sync := w.ws.Settings.DiffSyncScroll
	t.y = clampF(t.y, 0, max(0, newContent-h))
	var oldY float32
	if sync {
		source := t.foldNew.source(int(t.y / lineH))
		oldLine := int(domain.MapLine(res.Blocks, float64(source), false))
		oldY = float32(t.foldOld.row(oldLine))*lineH + float32(math.Mod(float64(t.y), float64(lineH)))
		oldY = clampF(oldY, 0, max(0, oldContent-3*lineH))
	} else {
		t.yOld = clampF(t.yOld, 0, max(0, oldContent-h))
		oldY = t.yOld
	}

	w.onScrollIn(left, func(dx, dy float32) {
		t.x = clampF(t.x+dx, 0, maxX)
		if sync {
			t.y += dy
		} else {
			t.yOld += dy
		}
	})
	w.onScrollIn(rightP, func(dx, dy float32) {
		t.x = clampF(t.x+dx, 0, maxX)
		t.y += dy
	})
	w.onScrollIn(div, func(dx, dy float32) { t.y += dy })
	w.diffKeys(t, idDiffRight, lineH, h)
	w.diffKeys(t, idDiffLeft, lineH, h)

	w.paintPane(t, left, true, oldY, gutter, idDiffLeft)
	w.paintPane(t, rightP, false, t.y, gutter, idDiffRight)
	w.paintDivider(t, div, oldY, t.y, lineH)
	// The ruler stands for the new side, which is the one the reader scrolls;
	// the old side follows it when scrolling is synchronized. When it is on it
	// replaces the overlay bar, so the two never share the edge.
	if s.DiffMarks {
		w.paintChangeMarks(t, marksRect, t.marksNew, t.foldNew, t.y, h, lineH)
	} else {
		w.vbar(idDiffScrollR, rightP, &scroller{Y: t.y}, newContent)
	}
	if !sync {
		sc := scroller{Y: t.yOld}
		w.vbar(idDiffScrollL, left, &sc, oldContent)
	}
	// The scroll bars work on copies; drags write back through closures.
	w.wrapBarDrag(idDiffScrollR, func(y float32) { t.y = y }, func() float32 { return t.y }, newContent, rightP.Height)
	if !sync {
		w.wrapBarDrag(idDiffScrollL, func(y float32) { t.yOld = y }, func() float32 { return t.yOld }, oldContent, left.Height)
	}
	// One bar under both panes drives their shared horizontal offset. The
	// panes cannot scroll apart because both read the same t.x.
	if bar.Height > 0 {
		w.hbarPage(idDiffScrollX, bar, viewW, contentW, func() float32 { return t.x }, func(x float32) { t.x = x })
	}
}

// diffBarStrip reserves the bottom strip of a diff for its shared horizontal
// scroll bar and returns it, or the zero rect when the widest row fits its
// viewport. viewW is the width the text scrolls in, contentW the widest row,
// and trackW the width the bar spans. r is shortened in place, so the panes
// stop above the bar instead of underneath it.
func diffBarStrip(r *ui.Rect, contentW, viewW, trackW float32) ui.Rect {
	if contentW <= viewW+0.5 || viewW <= 0 || trackW <= 24 || r.Height <= diffBarH {
		return ui.Rect{}
	}
	bar := splitBottom(r, diffBarH)
	bar.Width = trackW
	return bar
}

// wrapBarDrag rebinds a scroll bar's drag to a tab field.
func (w *Window) wrapBarDrag(id ui.ID, set func(float32), get func() float32, content, view float32) {
	if _, ok := w.drags[id]; !ok {
		return
	}
	th := max(view*view/content, 24)
	var start float32
	w.onDrag(id, func(e dragEvent) {
		switch e.Phase {
		case dragBegin:
			start = get()
		case dragMove:
			set(clampF(start+(e.Y-e.StartY)/(view-th)*(content-view), 0, content-view))
		}
	})
}

func (w *Window) paintTitle(r ui.Rect, title, sub string) {
	tw := w.p.text(title, r, w.uiSmall, semibold, w.pal.TextMuted)
	if sub != "" {
		w.p.text("("+sub+")", rect(r.X+tw+8, r.Y, r.Width-tw-8, r.Height), w.uiSmall, regular, w.pal.TextSecond)
	}
}

func (w *Window) gutterWidth(lines int, cellW float32) float32 {
	d := len(itoa(max(lines, 99)))
	return float32(d)*cellW + 28
}

// diffKeys scrolls the focused pane with the keyboard.
func (w *Window) diffKeys(t *diffTab, id ui.ID, lineH, view float32) {
	w.onKeys(id, func(e ui.KeyEvent) bool { return w.scrollKey(t, e, lineH, view) })
}

// scrollKey is the viewer scrolling the diff panes and the file view share.
func (w *Window) scrollKey(t *diffTab, e ui.KeyEvent, lineH, view float32) bool {
	switch e.Key {
	case ui.KeyDown:
		t.y += lineH
	case ui.KeyUp:
		t.y -= lineH
	case ui.KeyPageDown, ui.KeySpace:
		t.y += view - lineH
	case ui.KeyPageUp:
		t.y -= view - lineH
	case ui.KeyHome:
		t.y = 0
	case ui.KeyEnd:
		t.y = 1e9
	case ui.KeyF7:
		w.jumpBlock(t, e.Modifiers&ui.ModifierShift == 0)
	default:
		return false
	}
	return true
}

// paintPane draws one side of a side-by-side diff.
func (w *Window) paintPane(t *diffTab, r ui.Rect, old bool, top float32, gutter float32, id ui.ID) {
	res := t.res
	cellW, lineH, fs := w.metrics()
	disp, syn, blk, orig := t.newDisp, t.newSyn, t.newBlk, res.New.Lines
	sel := t.selNew
	if old {
		disp, syn, blk, orig = t.oldDisp, t.oldSyn, t.oldBlk, res.Old.Lines
		sel = t.selOld
	}
	w.c.HitWithOptions(id, r, "Diff", ui.HitOptions{Role: ui.RoleGroup})
	gr := rect(r.X, r.Y, gutter, r.Height)
	tr := rect(r.X+gutter, r.Y, r.Width-gutter, r.Height)
	// The read-only file view shares this painting with the diff panes; its
	// single new side gets selectable text. A diff pane's side also selects:
	// see selection.go for the separate line lists.
	view := !old && t.src.View
	paneKind := selNewPane
	if old {
		paneKind = selOldPane
	} else if view {
		paneKind = selFile
	}
	projection := t.projection(paneKind)
	selecting := t.textSel.kind == paneKind
	// Each pane keeps its own hit region: a shared ID let the new pane, which
	// registers later, swallow every press meant for the old pane.
	textID := idDiffText
	if old {
		textID = idDiffTextOld
	}
	w.c.Clip(r)
	// The text area is declared before the fold rows: a fold row sits on top of
	// it, so a click on the row expands instead of starting a text selection.
	if view || !t.src.View {
		w.textPointer(t, textID, disp, paneKind, tr, top, cellW, lineH)
	}

	// Line selection for partial staging: click changed line numbers.
	if w.canApply(t) {
		gid := scDiffLineSel.At(0)
		if old {
			gid = scDiffLineSel.At(1)
		}
		w.c.HitWithOptions(gid, gr, "Select lines", ui.HitOptions{SkipFocus: true, Cursor: ui.PointerCursorHand})
		w.tip(gid, w.t(i18n.DiffTipSelectLines))
		w.onDrag(gid, func(e dragEvent) {
			if e.Phase != dragBegin {
				return
			}
			line := projection.source(int((e.Y - r.Y + top) / lineH))
			if line < 0 || line >= len(blk) || blk[line] < 0 {
				return
			}
			if e.Mods&ui.ModifierShift != 0 && t.anchor >= 0 {
				for k := min(t.anchor, line); k <= max(t.anchor, line); k++ {
					if blk[k] >= 0 {
						sel[k] = true
					}
				}
			} else if sel[line] {
				delete(sel, line)
			} else {
				sel[line] = true
			}
			t.anchor = line
		})
	}
	first := max(0, int(top/lineH))
	last := min(projection.total, int((top+r.Height)/lineH)+1)
	style := ui.TextStyle{Size: fs, Color: w.pal.EditorText, Mono: true, MonoFace: w.mono}
	words := w.ws.Settings.DiffHighlightWords
	var runs []ui.TextRun
	foldScope := scDiffFoldRight
	if old {
		foldScope = scDiffFoldLeft
	}
	for row := first; row < last; row++ {
		i := projection.source(row)
		y := r.Y + float32(row)*lineH - top
		if fi, hidden := projection.hiddenAt(row); hidden > 0 {
			w.paintFoldRow(t, fi, hidden, rect(r.X, y, r.Width, lineH), gr, foldScope.At(fi), lineH, r.Height)
			continue
		}
		bi := blk[i]
		if bi >= 0 {
			b := res.Blocks[bi]
			isMoved := w.ws.Settings.DiffMovedBlocks && ((old && i < len(t.movedOld) && t.movedOld[i]) || (!old && i < len(t.movedNew) && t.movedNew[i]))
			c := w.blockColor(b.Kind())
			if isMoved {
				c = w.pal.DiffMoved
			}
			w.p.fill(rect(tr.X, y, tr.Width, lineH), c)
			w.p.fill(rect(gr.X, y, gr.Width, lineH), c.WithAlpha(0.55))
			if isMoved {
				w.p.fill(rect(tr.X, y, 3, lineH), w.pal.RefRemote)
			}
			if words && !isMoved && b.Kind() == domain.ChangeModified && i < len(orig) {
				var ranges []domain.Range
				if old && bi < int32(len(res.InlineOld)) && i-b.OldStart < len(res.InlineOld[bi]) {
					ranges = res.InlineOld[bi][i-b.OldStart]
				}
				if !old && bi < int32(len(res.InlineNew)) && i-b.NewStart < len(res.InlineNew[bi]) {
					ranges = res.InlineNew[bi][i-b.NewStart]
				}
				wc := w.wordColor(b.Kind())
				for _, rg := range ranges {
					x0 := float32(columnOf(orig[i], rg.Start, 4))*cellW + tr.X + 6 - t.x
					x1 := float32(columnOf(orig[i], rg.End, 4))*cellW + tr.X + 6 - t.x
					x0 = max(x0, tr.X)
					if x1 > x0 {
						w.p.round(rect(x0, y+1, x1-x0, lineH-2), 3, wc)
					}
				}
			}
		}
		if selecting {
			w.paintTextSelection(t, textID, i, disp[i], tr, y, cellW, lineH)
		}
		if sel[i] {
			w.p.fill(rect(gr.X, y, gr.Width, lineH), w.pal.Selection)
			w.p.fill(rect(gr.X, y, 3, lineH), w.pal.Brand)
		}
		nc := w.pal.LineNumber
		if bi >= 0 || sel[i] {
			nc = w.pal.LineNumberCaret
		}
		w.p.c.LabelAligned(itoa(i+1), rect(gr.X, y, gr.Width-14, lineH), ui.TextStyle{Size: fs - 1, Color: nc, Mono: true, MonoFace: w.mono}, ui.AlignRight)
		if s := disp[i]; s != "" {
			var spans []span
			if i < len(syn) {
				spans = syn[i]
			}
			runs = w.paintCodeLine(s, spans, tr, y, t.x, cellW, lineH, style, w.pal.EditorText, runs)
		}
		if selecting {
			w.paintTextCaret(t, textID, i, disp[i], tr, y, cellW, lineH)
		}
	}
	// Insertions and deletions show as a line on the side that lacks them.
	for _, b := range res.Blocks {
		s, e := b.NewStart, b.NewEnd
		if old {
			s, e = b.OldStart, b.OldEnd
		}
		if s != e {
			continue
		}
		y := r.Y + float32(projection.row(s))*lineH - top
		if y < r.Y-2 || y > bottom(r)+2 {
			continue
		}
		c := lighten(w.blockColor(b.Kind()), 0.2)
		w.p.fill(rect(r.X, y-1, r.Width, 2), c)
	}
	if !old {
		w.paintHits(t, tr, top, cellW, lineH, projection)
	}
	w.c.Unclip()
	w.p.vline(gr.X+gr.Width-1, r.Y, r.Height, w.pal.Border)
}

// paintFoldRow draws one collapsed unchanged stretch and makes it expandable
// with the pointer and the keyboard. fi indexes the tab's fold list, so the
// same stretch expands in every view of the tab.
func (w *Window) paintFoldRow(t *diffTab, fi, hidden int, r, gutter ui.Rect, id ui.ID, lineH, view float32) {
	bg := w.pal.IslandAlt
	if w.hovered(id) || w.pressed(id) {
		bg = w.pal.ToolHover
	}
	w.p.fill(r, bg)
	w.p.iconIn(icons.ChevronRight, rect(r.X+5, r.Y+(lineH-iconSize)/2, iconSize, iconSize))
	label := w.t(i18n.DiffFoldLines, hidden)
	w.p.text(label, rect(gutter.X+gutter.Width+8, r.Y, r.Width-gutter.Width-16, lineH), w.uiSmall, regular, w.pal.TextSecond)
	w.c.HitWithOptions(id, r, w.t(i18n.DiffFoldExpand, hidden), ui.HitOptions{
		Role: ui.RoleButton, Cursor: ui.PointerCursorHand, Expandable: true,
	})
	w.tip(id, w.t(i18n.DiffFoldExpand, hidden))
	if w.c.Clicked(id) {
		w.after(func() { w.expandFold(t, fi) })
	}
	w.onKeys(id, func(e ui.KeyEvent) bool {
		if e.Key == ui.KeyEnter || e.Key == ui.KeySpace {
			w.after(func() { w.expandFold(t, fi) })
			return true
		}
		// The focused fold row still scrolls the view like the pane does.
		return w.scrollKey(t, e, lineH, view)
	})
}

// expandFold opens one collapsed stretch. The line at the top of the viewport
// stays there, so the reader does not lose their place when content appears.
func (w *Window) expandFold(t *diffTab, fold int) {
	if t.expanded[fold] {
		return
	}
	_, lineH, _ := w.metrics()
	top := max(0, int(t.y/lineH))
	frac := t.y - float32(top)*lineH
	unified := w.ws.Settings.DiffUnified
	var uni, newTop, oldTop int
	var oldFrac float32
	if unified {
		uni = t.foldUni.source(top)
	} else {
		newTop = t.foldNew.source(top)
		oldRow := max(0, int(t.yOld/lineH))
		oldTop = t.foldOld.source(oldRow)
		oldFrac = t.yOld - float32(oldRow)*lineH
	}
	if t.expanded == nil {
		t.expanded = make(map[int]bool)
	}
	t.expanded[fold] = true
	t.rebuildFolds()
	if unified {
		t.y = max(0, float32(t.foldUni.row(uni))*lineH+frac)
		return
	}
	t.y = max(0, float32(t.foldNew.row(newTop))*lineH+frac)
	t.yOld = max(0, float32(t.foldOld.row(oldTop))*lineH+oldFrac)
}

// setDiffCollapse turns unchanged-stretch folding on or off for every open
// diff. Expansion is per load, so turning it back on starts fully folded.
func (w *Window) setDiffCollapse(on bool) {
	s := w.ws.Settings
	if s.DiffCollapse == on {
		return
	}
	s.DiffCollapse = on
	w.saveSettings()
	for _, t := range w.ed.tabs {
		t.expanded = nil
		t.collapse = on
		w.refoldTab(t)
	}
}

// refoldTab rebuilds a tab's folds after the toggle while keeping the source
// line at the top of each viewport in place.
func (w *Window) refoldTab(t *diffTab) {
	if t.res == nil {
		return
	}
	_, lineH, _ := w.metrics()
	row := max(0, int(t.y/lineH))
	frac := t.y - float32(row)*lineH
	oldRow := max(0, int(t.yOld/lineH))
	oldFrac := t.yOld - float32(oldRow)*lineH
	unified := w.ws.Settings.DiffUnified
	uni := t.foldUni.source(row)
	newTop := t.foldNew.source(row)
	oldTop := t.foldOld.source(oldRow)
	t.rebuildFolds()
	if unified {
		t.y = max(0, float32(t.foldUni.row(uni))*lineH+frac)
	} else {
		t.y = max(0, float32(t.foldNew.row(newTop))*lineH+frac)
		t.yOld = max(0, float32(t.foldOld.row(oldTop))*lineH+oldFrac)
	}
}

// canApply reports whether block actions are possible on this diff.
func (w *Window) canApply(t *diffTab) bool {
	if w.readOnly() || !t.src.Working || t.res == nil || t.res.Mode != domain.WhitespaceExact || t.busy {
		return false
	}
	return t.src.Area == domain.AreaUnstaged || t.src.Area == domain.AreaStaged
}

func (w *Window) paintDivider(t *diffTab, div ui.Rect, oldY, newY, lineH float32) {
	res := t.res
	w.c.Clip(div)
	for bi, b := range res.Blocks {
		lt := float32(t.foldOld.row(b.OldStart))*lineH - oldY
		lb := float32(t.foldOld.row(b.OldEnd))*lineH - oldY
		rt := float32(t.foldNew.row(b.NewStart))*lineH - newY
		rb := float32(t.foldNew.row(b.NewEnd))*lineH - newY
		if max(lb, rb) < -4 || min(lt, rt) > div.Height+4 {
			continue
		}
		c := w.blockColor(b.Kind())
		pb := w.c.PathBuilder()
		W := float32(dividerW)
		mid := W / 2
		pb.MoveTo(0, lt)
		pb.CubicTo(mid, lt, mid, rt, W, rt)
		pb.LineTo(W, max(rb, rt+1))
		pb.CubicTo(mid, max(rb, rt+1), mid, max(lb, lt+1), 0, max(lb, lt+1))
		pb.Close()
		w.c.DrawPath(pb.Path(W, div.Height), div, ui.PathStyle{Fill: c})
		_ = bi
	}
	w.c.Unclip()
	if !w.canApply(t) {
		return
	}
	for bi, b := range res.Blocks {
		lt := div.Y + float32(t.foldOld.row(b.OldStart))*lineH - oldY
		rt := div.Y + float32(t.foldNew.row(b.NewStart))*lineH - newY
		if t.src.Area == domain.AreaUnstaged {
			if rt >= div.Y-2 && rt < bottom(div)-14 {
				id := scDiffBlockB.At(bi)
				if w.blockButton(id, rect(right(div)-16, rt+1, 15, 15), icons.ArrowLeft, w.applyTip(t, bi, "Stage")) {
					bi := bi
					w.after(func() { w.applyBlock(t, bi, vapp.BlockStage) })
				}
			}
		}
		if lt >= div.Y-2 && lt < bottom(div)-14 {
			id := scDiffBlockA.At(bi)
			act, label := vapp.BlockRevert, "Revert"
			if t.src.Area == domain.AreaStaged {
				act, label = vapp.BlockUnstage, "Unstage"
			}
			if w.blockButton(id, rect(div.X+1, lt+1, 15, 15), icons.ArrowRight, w.applyTip(t, bi, label)) {
				bi := bi
				w.after(func() { w.applyBlock(t, bi, act) })
			}
		}
	}
}

// applyTip is the tooltip of a block action button; verb names the action.
func (w *Window) applyTip(t *diffTab, bi int, verb string) string {
	n := t.selectedIn(bi)
	switch verb {
	case "Stage":
		switch {
		case n == 1:
			return w.t(i18n.DiffTipStageSelectedOne, n)
		case n > 1:
			return w.t(i18n.DiffTipStageSelectedMany, n)
		}
		return w.t(i18n.DiffTipStageChange)
	case "Revert":
		switch {
		case n == 1:
			return w.t(i18n.DiffTipRevertSelectedOne, n)
		case n > 1:
			return w.t(i18n.DiffTipRevertSelectedMany, n)
		}
		return w.t(i18n.DiffTipRevertChange)
	case "Unstage":
		switch {
		case n == 1:
			return w.t(i18n.DiffTipUnstageSelectedOne, n)
		case n > 1:
			return w.t(i18n.DiffTipUnstageSelectedMany, n)
		}
		return w.t(i18n.DiffTipUnstageChange)
	}
	return verb
}

func (t *diffTab) selectedIn(bi int) int {
	b := t.res.Blocks[bi]
	n := 0
	for k := range t.selOld {
		if k >= b.OldStart && k < b.OldEnd {
			n++
		}
	}
	for k := range t.selNew {
		if k >= b.NewStart && k < b.NewEnd {
			n++
		}
	}
	return n
}

func (w *Window) blockButton(id ui.ID, r ui.Rect, pair icons.Pair, tip string) bool {
	bg := w.pal.Island
	if w.hovered(id) {
		bg = w.pal.ToolPressed
	}
	w.p.round(rect(r.X-1, r.Y-1, r.Width+2, r.Height+2), 4, bg)
	w.p.iconIn(pair, rect(r.X-0.5, r.Y-0.5, r.Width+1, r.Height+1))
	w.c.HitWithOptions(id, rect(r.X-2, r.Y-2, r.Width+4, r.Height+4), tip, ui.HitOptions{Role: ui.RoleButton, SkipFocus: true})
	w.tip(id, tip)
	return w.c.Clicked(id)
}

func (w *Window) applyBlock(t *diffTab, bi int, act vapp.BlockAction) {
	if t.res == nil || bi >= len(t.res.Blocks) {
		return
	}
	var so, sn func(int) bool
	if t.selectedIn(bi) > 0 {
		selO, selN := cloneSet(t.selOld), cloneSet(t.selNew)
		so = func(i int) bool { return selO[i] }
		sn = func(i int) bool { return selN[i] }
	}
	t.busy = true
	w.ws.ApplyBlock(t.res, bi, act, so, sn, func(err error) {
		t.busy = false
		if err == vapp.ErrStale {
			w.loadTab(t)
		}
	})
}

func cloneSet(m map[int]bool) map[int]bool {
	out := make(map[int]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// ---- unified viewer -------------------------------------------------------------

func (w *Window) paintUnified(t *diffTab, r ui.Rect) {
	res := t.res
	cellW, lineH, fs := w.metrics()
	proj := t.foldUni
	content := float32(proj.total+3) * lineH
	// The right edge belongs to the change ruler, which carries the visible
	// range and so stands in for the overlay scroll bar. The code map is a
	// file-view feature and takes no room in a diff.
	s := w.ws.Settings
	marksW := float32(0)
	if s.DiffMarks {
		marksW = min(marksWidth, r.Width)
	}
	numW := float32(len(itoa(max(max(len(t.oldDisp), len(t.newDisp)), 99))))*cellW + 12
	gutter := numW*2 + 24
	contentW := float32(t.maxCells)*cellW + 40
	viewW := max(0, r.Width-marksW-gutter)
	maxX := max(0, contentW-viewW)
	t.x = clampF(t.x, 0, maxX)
	trackW := r.Width - marksW
	if !s.DiffMarks {
		trackW -= diffBarEdge
	}
	bar := diffBarStrip(&r, contentW, viewW, trackW)
	marksRect := ui.Rect{}
	if s.DiffMarks {
		marksRect = splitRight(&r, marksWidth)
	}
	// Reserving the bar shortened r, so clamp the vertical offset against the
	// height the text actually has.
	t.y = clampF(t.y, 0, max(0, content-r.Height))
	gr := rect(r.X, r.Y, gutter, r.Height)
	tr := rect(r.X+gutter, r.Y, r.Width-gutter, r.Height)
	w.onScrollIn(r, func(dx, dy float32) { t.y += dy; t.x = clampF(t.x+dx, 0, maxX) })
	w.c.HitWithOptions(idDiffRight, r, "Diff", ui.HitOptions{Role: ui.RoleGroup})
	w.diffKeys(t, idDiffRight, lineH, r.Height)
	style := ui.TextStyle{Size: fs, Color: w.pal.EditorText, Mono: true, MonoFace: w.mono}
	numStyle := ui.TextStyle{Size: fs - 1, Color: w.pal.LineNumber, Mono: true, MonoFace: w.mono}
	words := w.ws.Settings.DiffHighlightWords
	// Fold rows sit above the text area, so they win the click that opens them.
	w.textPointer(t, idDiffText, t.unifDisp, selUnified, tr, t.y, cellW, lineH)
	first := max(0, int(t.y/lineH))
	last := min(proj.total, int((t.y+r.Height)/lineH)+1)
	var runs []ui.TextRun
	w.c.Clip(r)
	prevBlock := -1
	if first > 0 {
		prevBlock = t.unified[proj.source(first-1)].block
	}
	for row := first; row < last; row++ {
		i := proj.source(row)
		y := r.Y + float32(row)*lineH - t.y
		if fi, hidden := proj.hiddenAt(row); hidden > 0 {
			w.paintFoldRow(t, fi, hidden, rect(r.X, y, r.Width, lineH), gr, scDiffFoldUnified.At(fi), lineH, r.Height)
			prevBlock = -1
			continue
		}
		u := t.unified[i]
		var disp string
		var spans []span
		var orig string
		var ranges []domain.Range
		kind := domain.ChangeKind(255)
		if u.block >= 0 {
			b := res.Blocks[u.block]
			if u.old >= 0 {
				kind = domain.ChangeDeleted
				if b.Kind() == domain.ChangeModified && u.old-b.OldStart < len(res.InlineOld[u.block]) {
					ranges = res.InlineOld[u.block][u.old-b.OldStart]
				}
			} else {
				kind = domain.ChangeAdded
				if b.Kind() == domain.ChangeModified && u.new-b.NewStart < len(res.InlineNew[u.block]) {
					ranges = res.InlineNew[u.block][u.new-b.NewStart]
				}
			}
		}
		if u.new >= 0 && u.old < 0 || (u.new >= 0 && u.block < 0) {
			disp, orig = t.newDisp[u.new], res.New.Lines[u.new]
			if u.new < len(t.newSyn) {
				spans = t.newSyn[u.new]
			}
		} else if u.old >= 0 {
			disp, orig = t.oldDisp[u.old], res.Old.Lines[u.old]
			if u.old < len(t.oldSyn) {
				spans = t.oldSyn[u.old]
			}
		}
		if kind != 255 {
			isMoved := w.ws.Settings.DiffMovedBlocks && ((u.old >= 0 && u.old < len(t.movedOld) && t.movedOld[u.old]) || (u.new >= 0 && u.new < len(t.movedNew) && t.movedNew[u.new]))
			c := w.blockColor(kind)
			if isMoved {
				c = w.pal.DiffMoved
			}
			w.p.fill(rect(tr.X, y, tr.Width, lineH), c)
			w.p.fill(rect(gr.X, y, gr.Width, lineH), c.WithAlpha(0.55))
			if isMoved {
				w.p.fill(rect(tr.X, y, 3, lineH), w.pal.RefRemote)
			}
			if words && !isMoved {
				wc := w.wordColor(kind)
				for _, rg := range ranges {
					x0 := float32(columnOf(orig, rg.Start, 4))*cellW + tr.X + 6 - t.x
					x1 := float32(columnOf(orig, rg.End, 4))*cellW + tr.X + 6 - t.x
					if x1 > x0 {
						w.p.round(rect(x0, y+1, x1-x0, lineH-2), 3, wc)
					}
				}
			}
		}
		if u.old >= 0 {
			w.c.LabelAligned(itoa(u.old+1), rect(gr.X, y, numW, lineH), numStyle, ui.AlignRight)
		}
		if u.new >= 0 {
			w.c.LabelAligned(itoa(u.new+1), rect(gr.X+numW, y, numW, lineH), numStyle, ui.AlignRight)
		}
		if t.textSel.kind == selUnified && disp != "" {
			w.paintTextSelection(t, idDiffText, i, disp, tr, y, cellW, lineH)
		}
		if disp != "" {
			runs = w.paintCodeLine(disp, spans, tr, y, t.x, cellW, lineH, style, w.pal.EditorText, runs)
			if t.textSel.kind == selUnified {
				w.paintTextCaret(t, idDiffText, i, disp, tr, y, cellW, lineH)
			}
		}
		// Block actions at the first row of each block.
		if u.block >= 0 && u.block != prevBlock && w.canApply(t) {
			bi := u.block
			if t.src.Area == domain.AreaUnstaged {
				if w.blockButton(scDiffBlockB.At(bi), rect(gr.X+gutter-38, y+(lineH-15)/2, 15, 15), icons.Add, w.applyTip(t, bi, "Stage")) {
					w.after(func() { w.applyBlock(t, bi, vapp.BlockStage) })
				}
				if w.blockButton(scDiffBlockA.At(bi), rect(gr.X+gutter-20, y+(lineH-15)/2, 15, 15), icons.Revert, w.applyTip(t, bi, "Revert")) {
					w.after(func() { w.applyBlock(t, bi, vapp.BlockRevert) })
				}
			} else {
				if w.blockButton(scDiffBlockA.At(bi), rect(gr.X+gutter-20, y+(lineH-15)/2, 15, 15), icons.Hide, w.applyTip(t, bi, "Unstage")) {
					w.after(func() { w.applyBlock(t, bi, vapp.BlockUnstage) })
				}
			}
		}
		prevBlock = u.block
	}
	w.c.Unclip()
	w.p.vline(gr.X+gr.Width-1, r.Y, r.Height, w.pal.Border)
	if s.DiffMarks {
		w.paintChangeMarks(t, marksRect, t.marksUni, proj, t.y, r.Height, lineH)
	} else {
		sc := scroller{Y: t.y}
		w.vbar(idDiffScrollR, r, &sc, content)
	}
	w.wrapBarDrag(idDiffScrollR, func(y float32) { t.y = y }, func() float32 { return t.y }, content, r.Height)
	if bar.Height > 0 {
		w.hbarPage(idDiffScrollX, bar, viewW, contentW, func() float32 { return t.x }, func(x float32) { t.x = x })
	}
}

// ---- toolbar ---------------------------------------------------------------

// whitespaceLabel names a whitespace mode for the diff toolbar. The label lives
// here rather than on domain.WhitespaceMode so the domain stays free of UI text.
func (w *Window) whitespaceLabel(m domain.WhitespaceMode) string {
	switch m {
	case domain.WhitespaceTrim:
		return w.t(i18n.DiffWhitespaceTrim)
	case domain.WhitespaceIgnore:
		return w.t(i18n.DiffWhitespaceIgnore)
	}
	return w.t(i18n.DiffWhitespaceExact)
}

func (w *Window) paintDiffToolbar(t *diffTab, r ui.Rect) {
	res := t.res
	s := w.ws.Settings
	x, y := r.X+8, r.Y+(r.Height-actionSize)/2
	imgActive := t.imageActive()
	nb := len(res.Blocks)
	if imgActive {
		nb = 0
	}
	if w.action(idDiffPrev, x, y, icons.Up, w.t(i18n.DiffActionPrevDifference), actOpts{disabled: nb == 0}) {
		w.after(func() { w.jumpBlock(t, false) })
	}
	x += actionSize + 2
	if w.action(idDiffNext, x, y, icons.Down, w.t(i18n.DiffActionNextDifference), actOpts{disabled: nb == 0}) {
		w.after(func() { w.jumpBlock(t, true) })
	}
	x += actionSize + 8
	w.p.vline(x-4, y+5, actionSize-10, w.pal.Separator)
	// Jump to Source: open the file this view shows in a new pinned tab. It is
	// always painted so the toolbar keeps a stable layout, and only greys out
	// where there is no source (a conflict view, or a tab that is already the
	// file view).
	jumpOK := t.src.Area != domain.AreaConflicts && !t.src.View && t.src.Path != ""
	if w.action(idDiffJumpSource, x, y, icons.Edit, w.t(i18n.DiffActionJumpSource), actOpts{disabled: !jumpOK}) {
		src := t.src
		w.after(func() {
			if src.Working || (src.AdHoc && src.Commit == "") {
				w.showDiffInNewTab(vapp.DiffSource{Path: src.Path, View: true})
				w.ws.Refresh(false)
				return
			}
			// A commit diff opens that revision of the file, the same tab the
			// log's "Open Repository Version" action produces.
			w.showDiffInNewTab(vapp.DiffSource{Path: src.Path, Commit: src.Commit, View: true})
		})
	}
	if w.ws.Has("linehistory") {
		x += actionSize + 2
		rev, lpath, startLine, endLine, lineOK := t.selectedLineRange()
		if w.action(idFileSelectionHistory, x, y, icons.History, w.t(i18n.LineHistoryToolbarTip), actOpts{disabled: !lineOK}) {
			w.after(func() { w.openLineHistoryDialog(rev, lpath, startLine, endLine) })
		}
	}
	x += actionSize + 8
	w.p.vline(x-4, y+5, actionSize-10, w.pal.Separator)
	if res.Image != nil && res.Image.IsSVG() {
		svgLabel := w.t(i18n.ImgToggleVisual)
		if imgActive {
			svgLabel = w.t(i18n.ImgToggleSource)
		}
		bw := w.p.width(svgLabel, w.uiFont, regular) + 20
		if w.button(idFilePreview, rect(x, r.Y+(r.Height-26)/2, bw, 26), svgLabel, btnBorderless, false) {
			w.after(func() {
				t.source = !t.source
				t.searchOpen = false
				t.clearTextSel()
				if t.source && len(t.res.Blocks) > 0 && t.cur < 0 {
					t.cur = 0
					w.scrollToBlock(t, 0)
				}
			})
		}
		x += bw + 6
	}
	mode := w.t(i18n.DiffViewSideBySide)
	if s.DiffUnified {
		mode = w.t(i18n.DiffViewUnified)
	}
	clicked, cw := w.filterChip(idDiffMode, x, y, actionSize, mode, "")
	if clicked {
		ar := rect(x, y, cw, actionSize)
		w.after(func() {
			w.openMenuBelow(ar, []item{
				{title: w.t(i18n.DiffViewSideBySide), icon: icons.SideBySide, checked: !s.DiffUnified, run: func() { s.DiffUnified = false; t.clearTextSel(); w.saveSettings() }},
				{title: w.t(i18n.DiffViewUnified), icon: icons.Unified, checked: s.DiffUnified, run: func() { s.DiffUnified = true; t.clearTextSel(); w.saveSettings() }},
			}, 200)
		})
	}
	x += cw + 2
	ws := domain.WhitespaceMode(s.DiffWhitespace)
	clicked, cw = w.filterChip(idDiffWS, x, y, actionSize, w.whitespaceLabel(ws), "")
	if clicked {
		ar := rect(x, y, cw, actionSize)
		w.after(func() {
			var items []item
			for _, m := range []domain.WhitespaceMode{domain.WhitespaceExact, domain.WhitespaceTrim, domain.WhitespaceIgnore} {
				m := m
				items = append(items, item{title: w.whitespaceLabel(m), checked: m == ws, run: func() {
					s.DiffWhitespace = int(m)
					w.saveSettings()
					for _, tab := range w.ed.tabs {
						w.loadTab(tab)
					}
				}})
			}
			w.openMenuBelow(ar, items, 200)
		})
	}
	x += cw + 6
	if w.action(idDiffWords, x, y, icons.Highlighting, w.t(i18n.DiffActionHighlightWords), actOpts{toggled: s.DiffHighlightWords}) {
		w.after(func() { s.DiffHighlightWords = !s.DiffHighlightWords; w.saveSettings() })
	}
	x += actionSize + 2
	if w.action(idDiffMoved, x, y, icons.SwapPanels, w.t(i18n.DiffActionMovedBlocks), actOpts{toggled: s.DiffMovedBlocks}) {
		w.after(func() { s.DiffMovedBlocks = !s.DiffMovedBlocks; w.saveSettings() })
	}
	x += actionSize + 2
	if w.action(idDiffSync, x, y, icons.SynchronizeScrolling, w.t(i18n.DiffActionSyncScrolling), actOpts{toggled: s.DiffSyncScroll, disabled: s.DiffUnified}) {
		w.after(func() { s.DiffSyncScroll = !s.DiffSyncScroll; w.saveSettings() })
	}
	x += actionSize + 2
	if w.action(idDiffMarksBtn, x, y, icons.Layout, w.t(i18n.DiffActionMarks), actOpts{toggled: s.DiffMarks}) {
		w.after(func() {
			s.DiffMarks = !s.DiffMarks
			w.saveSettings()
			w.rebuildDiffEdge()
		})
	}
	x += actionSize + 2
	if w.action(idDiffCollapse, x, y, icons.CollapseAll, w.t(i18n.DiffActionCollapse), actOpts{toggled: s.DiffCollapse, disabled: nb == 0}) {
		w.after(func() { w.setDiffCollapse(!s.DiffCollapse) })
	}
	x += actionSize + 2
	if !t.src.View && t.src.Area != domain.AreaConflicts && t.src.Path != "" {
		if !t.src.AdHoc {
			isRev := w.isTabReviewed(t)
			if w.action(idDiffReviewed, x, y, icons.Checked, w.t(i18n.ReviewActionToggleReviewed), actOpts{toggled: isRev}) {
				w.after(func() { w.toggleTabReviewed(t) })
			}
			x += actionSize + 2
			if t.src.Working {
				_, revTotal := w.ws.WorkingReviewProgress()
				if w.action(idDiffNextUnreviewed, x, y, icons.ArrowRight, w.t(i18n.ReviewActionNextUnreviewed), actOpts{disabled: revTotal == 0}) {
					curPath := t.src.Path
					w.after(func() { w.openNextUnreviewedWorkingFile(curPath) })
				}
				x += actionSize + 2
			}
		}
		noteOK := !imgActive && res.Notice == "" && t.src.ClipboardText == nil
		if w.action(idDiffAddNote, x, y, icons.Messages, w.t(i18n.ReviewActionAddNote), actOpts{disabled: !noteOK}) {
			w.after(func() { w.openAddReviewNoteFromTab(t) })
		}
		x += actionSize + 2
	}
	if rs := w.repo(); rs != nil && len(rs.ReviewNotes) > 0 {
		nbLabel := w.t(i18n.ReviewBasketButton, len(rs.ReviewNotes))
		nbW := w.p.width(nbLabel, w.uiFont, regular) + 20
		if w.button(idDiffReviewBasket, rect(x+2, r.Y+(r.Height-24)/2, nbW, 24), nbLabel, btnBorderless, false) {
			w.after(w.openReviewBasketDialog)
		}
		w.tip(idDiffReviewBasket, w.t(i18n.ReviewBasketTip))
		x += nbW + 6
	}

	// Right side: counts and file actions.
	rx := right(r) - 8
	// Staging needs an index. Without one the only meaningful action is
	// scheduling an untracked file; a modified versioned file is committed as
	// it stands, and offering "Stage" for it would only produce an svn error.
	staging := w.ws.Caps.Index || t.src.Area == domain.AreaUntracked
	if t.src.Working && t.src.Area != domain.AreaConflicts {
		if !w.readOnly() && !w.isSSH() {
			if w.action(idDiffOpen, rx-actionSize, y, icons.Edit, w.t(i18n.DiffActionOpenEditor), actOpts{}) {
				p := t.src.Path
				w.after(func() { w.openExternal(p, w.currentLine(t)) })
			}
			rx -= actionSize + 6
		}
		if staging && !w.readOnly() {
			label := w.t(i18n.DiffActionStageFile)
			if t.src.Area == domain.AreaStaged {
				label = w.t(i18n.DiffActionUnstageFile)
			}
			bw := w.p.width(label, w.uiFont, regular) + 20
			if w.button(idDiffStageFile, rect(rx-bw, r.Y+(r.Height-26)/2, bw, 26), label, btnBorderless, t.busy) {
				src := t.src
				w.after(func() {
					paths := []string{src.Path}
					if src.Area == domain.AreaStaged {
						if src.OldPath != "" {
							paths = append(paths, src.OldPath)
						}
						w.ws.UnstagePaths(paths)
					} else {
						w.ws.StagePaths(paths)
					}
				})
			}
			rx -= bw + 10
		}
	}
	count := w.t(i18n.DiffCountNone)
	if nb > 0 {
		count = w.t(i18n.DiffCountMany, nb)
		if nb == 1 {
			count = w.t(i18n.DiffCountOne, nb)
		} else if t.cur >= 0 && t.cur < nb {
			count = w.t(i18n.DiffCountOfTotal, itoa(t.cur+1), itoa(nb))
		}
	}
	if res.Notice != "" || imgActive {
		count = ""
	}
	cw2 := w.p.width(count, w.uiFont, regular)
	if rx-cw2 > x+10 {
		w.p.text(count, rect(rx-cw2, r.Y, cw2+2, r.Height), w.uiFont, regular, w.pal.TextSecond)
	}
}

// currentLine is the 1-based line at the top of the new side.
func (w *Window) currentLine(t *diffTab) int {
	if t.edit != nil {
		return t.edit.caretPos().line + 1
	}
	_, lineH, _ := w.metrics()
	row := int(t.y / lineH)
	if w.ws.Settings.DiffUnified && !t.src.View && len(t.unified) > 0 {
		if i := t.foldUni.source(row); i >= 0 && i < len(t.unified) {
			if n := t.unified[i].new; n >= 0 {
				return n + 1
			}
			if o := t.unified[i].old; o >= 0 {
				return o + 1
			}
		}
	}
	return t.projection(selNewPane).source(row) + 1
}

// jumpBlock moves to the next or previous changed block.
func (w *Window) jumpBlock(t *diffTab, next bool) {
	if t.res == nil || len(t.res.Blocks) == 0 {
		return
	}
	n := len(t.res.Blocks)
	if next {
		t.cur++
		if t.cur >= n {
			t.cur = n - 1
			return
		}
	} else {
		t.cur--
		if t.cur < 0 {
			t.cur = 0
			return
		}
	}
	w.scrollToBlock(t, t.cur)
}

func (w *Window) scrollToBlock(t *diffTab, bi int) {
	if t.res == nil || bi < 0 || bi >= len(t.res.Blocks) {
		return
	}
	_, lineH, _ := w.metrics()
	b := t.res.Blocks[bi]
	row := t.foldNew.row(b.NewStart)
	if w.ws.Settings.DiffUnified {
		for i, u := range t.unified {
			if u.block == bi {
				row = t.foldUni.row(i)
				break
			}
		}
	}
	t.y = max(0, float32(row-4)*lineH)
	t.yOld = max(0, float32(t.foldOld.row(b.OldStart)-4)*lineH)
}

// ---- search ---------------------------------------------------------------

func (w *Window) openDiffSearch() {
	t := w.ed.cur()
	if t == nil || t.res == nil {
		return
	}
	if (t.res.Image != nil && !t.res.Image.IsSVG()) || (!t.res.New.Text && !t.res.Old.Text) {
		return
	}
	t.source = true
	t.clearTextSel()
	t.searchOpen = true
	w.focusNext = idDiffSearch
}

func (w *Window) paintSearchBar(t *diffTab, r ui.Rect) {
	w.p.fill(r, w.pal.IslandAlt)
	fr := rect(r.X+8, r.Y+4, min(360, r.Width-200), 28)
	if w.field(idDiffSearch, t.search, fr, fieldOpts{icon: icons.Search, placeholder: w.t(i18n.DiffSearchPlaceholder)}) {
		w.after(func() { w.nextHit(t, true) })
	}
	w.onKeys(idDiffSearch, func(e ui.KeyEvent) bool {
		switch e.Key {
		case ui.KeyEscape:
			t.searchOpen = false
			return true
		case ui.KeyDown:
			w.nextHit(t, true)
			return true
		case ui.KeyUp:
			w.nextHit(t, false)
			return true
		}
		return false
	})
	q := strings.ToLower(t.search.String())
	if q != t.hitQuery {
		t.hitQuery = q
		t.hits = t.hits[:0]
		t.hitIdx = -1
		if q != "" {
			for i, l := range t.newDisp {
				low := strings.ToLower(l)
				off := 0
				for {
					k := strings.Index(low[off:], q)
					if k < 0 {
						break
					}
					t.hits = append(t.hits, searchHit{line: i, start: off + k, end: off + k + len(q)})
					off += k + max(1, len(q))
					if len(t.hits) > 5000 {
						break
					}
				}
			}
		}
	}
	x := right(fr) + 10
	status := ""
	switch {
	case q == "":
	case len(t.hits) == 0:
		status = w.t(i18n.DiffSearchNoResults)
	case t.hitIdx >= 0:
		status = itoa(t.hitIdx+1) + "/" + itoa(len(t.hits))
	case len(t.hits) == 1:
		status = w.t(i18n.DiffSearchResultOne, len(t.hits))
	default:
		status = w.t(i18n.DiffSearchResultMany, len(t.hits))
	}
	c := w.pal.TextSecond
	if q != "" && len(t.hits) == 0 {
		c = w.pal.Error
	}
	sw := w.p.text(status, rect(x, r.Y, 120, r.Height), w.uiFont, regular, c)
	x += sw + 10
	ay := r.Y + (r.Height-actionSize)/2
	if w.action(idDiffSearchPrev, x, ay, icons.Up, w.t(i18n.DiffSearchPrev), actOpts{disabled: len(t.hits) == 0}) {
		w.after(func() { w.nextHit(t, false) })
	}
	x += actionSize + 2
	if w.action(idDiffSearchNext, x, ay, icons.Down, w.t(i18n.DiffSearchNext), actOpts{disabled: len(t.hits) == 0}) {
		w.after(func() { w.nextHit(t, true) })
	}
	if w.action(idDiffSearchClose, right(r)-8-actionSize, ay, icons.Close, w.t(i18n.DiffSearchClose), actOpts{}) {
		w.after(func() { t.searchOpen = false })
	}
}

func (w *Window) nextHit(t *diffTab, forward bool) {
	if len(t.hits) == 0 {
		return
	}
	if forward {
		t.hitIdx = (t.hitIdx + 1) % len(t.hits)
	} else {
		t.hitIdx--
		if t.hitIdx < 0 {
			t.hitIdx = len(t.hits) - 1
		}
	}
	_, lineH, _ := w.metrics()
	h := t.hits[t.hitIdx]
	// A hit inside a folded stretch cannot be highlighted behind the fold, so
	// reveal its stretch before scrolling to it.
	revealed := false
	for i, f := range t.folds {
		if h.line >= f.newStart && h.line < f.newStart+f.count && !t.expanded[i] {
			if t.expanded == nil {
				t.expanded = make(map[int]bool)
			}
			t.expanded[i] = true
			revealed = true
		}
	}
	if revealed {
		t.rebuildFolds()
	}
	row := t.foldNew.row(h.line)
	if w.ws.Settings.DiffUnified {
		for i, u := range t.unified {
			if u.new == h.line {
				row = t.foldUni.row(i)
				break
			}
		}
	}
	t.y = max(0, float32(row-6)*lineH)
}

func (w *Window) paintHits(t *diffTab, tr ui.Rect, top, cellW, lineH float32, proj foldedLines) {
	if !t.searchOpen || len(t.hits) == 0 || w.ws.Settings.DiffUnified {
		return
	}
	for k, h := range t.hits {
		y := tr.Y + float32(proj.row(h.line))*lineH - top
		if y < tr.Y-lineH || y > bottom(tr) {
			continue
		}
		l := t.newDisp[h.line]
		x0 := tr.X + 6 - t.x + float32(displayCells(l[:h.start]))*cellW
		x1 := tr.X + 6 - t.x + float32(displayCells(l[:h.end]))*cellW
		c := w.pal.SearchMatch
		if k == t.hitIdx {
			c = lighten(c, 0.25)
		}
		w.c.RoundedOutline(rect(x0-1, y+1, x1-x0+2, lineH-2), 3, 1, lighten(c, 0.3))
		w.p.round(rect(x0-1, y+1, x1-x0+2, lineH-2), 3, c.WithAlpha(0.6))
	}
}
