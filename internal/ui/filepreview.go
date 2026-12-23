package viffui

import (
	"bytes"
	"encoding/csv"
	"path"
	"strconv"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"

	"viff/internal/i18n"
)

const markdownPreviewLimit = 256 << 10

type filePreview struct {
	doc          *markdown.Document
	view         components.MarkdownView
	selection    components.MarkdownSelection
	selecting    bool
	scroll       scroller
	width, size  float32
	mono         ui.MonoFace
	font         string
	columns      []float32
	row, col     int
	cellSelected bool
	all          bool
	limited      bool
}

func (t *diffTab) prepareFilePreview() {
	t.filePreview = nil
	if !t.src.View || t.res.Image != nil || !t.res.New.Text || !t.res.New.Content.Exists || t.res.New.Content.Symlink {
		return
	}
	if t.res.Table != nil {
		t.filePreview = &filePreview{}
		return
	}
	switch strings.ToLower(path.Ext(t.src.Path)) {
	case ".md", ".markdown":
		p := &filePreview{}
		if len(t.res.New.Content.Data) > markdownPreviewLimit {
			p.limited = true
		} else {
			p.doc = &markdown.Document{}
			p.doc.Parse(strings.Join(t.res.New.Lines, "\n"))
		}
		t.filePreview = p
	}
}

func (t *diffTab) filePreviewActive() bool {
	return t.filePreview != nil && !t.filePreview.limited && !t.source && !t.annotate && !t.searchOpen && t.edit == nil
}

func (w *Window) paintFilePreview(t *diffTab, r ui.Rect) {
	p := t.filePreview
	w.c.HitWithOptions(idPreviewBody, r, w.t(i18n.FileviewPreview), ui.HitOptions{})
	if t.res.Table != nil {
		w.paintTablePreview(t, r)
		return
	}
	if len(p.doc.Blocks) == 0 {
		w.paintCentered(r, w.t(i18n.FileviewPreviewEmpty), "", w.pal.TextMuted)
		return
	}
	inner := inset(r, 20, 16)
	if inner.Width <= 0 || inner.Height <= 0 {
		return
	}
	_, lineH, fs := w.metrics()
	if p.width != inner.Width || p.size != fs || p.mono != w.mono || p.font != w.ws.Settings.EditorFont {
		p.view.Layout(w.c, components.MarkdownStyle{Size: fs, LineHeight: lineH, MonoFace: w.mono}, p.doc, inner.Width)
		p.width, p.size, p.mono, p.font = inner.Width, fs, w.mono, w.ws.Settings.EditorFont
	}
	content := p.view.Height() + 32
	p.scroll.clamp(content, r.Height)
	look := components.MarkdownLookFor(w.theme)
	look.Text, look.Muted, look.Link = w.pal.Text, w.pal.TextSecond, w.pal.Brand
	look.Selection = w.pal.TextSelection
	p.view.Paint(w.c, components.MarkdownPaint{Look: look, X: inner.X, Y: inner.Y - p.scroll.Y, Clip: r, Selection: p.selection})
	w.onScrollIn(r, func(dx, dy float32) { p.scroll.Y += dy })
	w.onDrag(idPreviewBody, func(e dragEvent) {
		if e.Phase == dragEnd || w.ed.cur() != t || t.filePreview != p || !t.filePreviewActive() {
			p.selecting = false
			return
		}
		if e.Phase == dragMove && !p.selecting {
			return
		}
		if off, ok := p.view.OffsetAt(ui.Point{X: e.X, Y: e.Y}); ok {
			if e.Phase == dragBegin {
				p.selection.Anchor, p.selecting = off, true
			}
			p.selection.Focus = off
		}
	})
	w.onKeys(idPreviewBody, func(e ui.KeyEvent) bool {
		if e.Key == ui.KeyEscape {
			t.clearTextSel()
			return true
		}
		return previewScrollKey(&p.scroll, e, lineH, r.Height, content)
	})
	w.vbar(idPreviewScroll, r, &p.scroll, content)
}

func previewScrollKey(s *scroller, e ui.KeyEvent, lineH, page, content float32) bool {
	switch e.Key {
	case ui.KeyUp:
		s.Y -= lineH
	case ui.KeyDown:
		s.Y += lineH
	case ui.KeyPageUp:
		s.Y -= page
	case ui.KeyPageDown:
		s.Y += page
	case ui.KeyHome:
		s.Y = 0
	case ui.KeyEnd:
		s.Y = content
	default:
		return false
	}
	s.clamp(content, page)
	return true
}

func (w *Window) paintTablePreview(t *diffTab, r ui.Rect) {
	p, table := t.filePreview, t.res.Table
	if table.Err != nil {
		w.paintCentered(r, w.t(i18n.FileviewTableError), "", w.pal.Error)
		return
	}
	if table.Truncated {
		br := splitTop(&r, 30)
		w.p.fill(br, w.pal.Banner)
		w.p.text(w.t(i18n.FileviewTableLimited), inset(br, 12, 0), w.uiSmall, regular, w.pal.TextSecond)
	}
	if len(table.Rows) == 0 || table.Columns == 0 {
		w.paintCentered(r, w.t(i18n.FileviewPreviewEmpty), "", w.pal.TextMuted)
		return
	}
	cellW, _, fs := w.metrics()
	if p.columns == nil || p.size != fs || p.mono != w.mono || p.font != w.ws.Settings.EditorFont {
		p.columns = make([]float32, table.Columns)
		for _, row := range table.Rows {
			for col, value := range row {
				p.columns[col] = max(p.columns[col], min(280, float32(displayCells(tableCellText(value)))*cellW+24))
			}
		}
		for col := range p.columns {
			p.columns[col] = max(72, p.columns[col])
		}
		p.size, p.mono, p.font = fs, w.mono, w.ws.Settings.EditorFont
	}
	const tableRowH, numberW = float32(28), float32(48)
	header := splitTop(&r, tableRowH)
	content := float32(len(table.Rows))*tableRowH + 12
	contentW := float32(0)
	for _, width := range p.columns {
		contentW += width
	}
	p.scroll.clamp(content, r.Height)
	p.scroll.X = clampF(p.scroll.X, 0, max(0, contentW-(r.Width-numberW)))
	w.p.fill(header, w.pal.IslandAlt)
	w.c.Clip(rect(header.X+numberW, header.Y, header.Width-numberW, header.Height))
	x := header.X + numberW - p.scroll.X
	for col, width := range p.columns {
		w.p.textCenter(strconv.Itoa(col+1), rect(x, header.Y, width, tableRowH), w.uiSmall, regular, w.pal.TextSecond)
		x += width
	}
	w.c.Unclip()
	w.p.hline(header.X, bottom(header)-1, header.Width, w.pal.Border)
	w.c.Clip(r)
	first := max(0, int(p.scroll.Y/tableRowH))
	last := min(len(table.Rows), int((p.scroll.Y+r.Height)/tableRowH)+1)
	for row := first; row < last; row++ {
		y := r.Y + float32(row)*tableRowH - p.scroll.Y
		w.p.fill(rect(r.X, y, numberW, tableRowH), w.pal.IslandAlt)
		w.p.textCenter(strconv.Itoa(row+1), rect(r.X, y, numberW, tableRowH), w.uiSmall, regular, w.pal.TextMuted)
		w.c.Clip(rect(r.X+numberW, r.Y, r.Width-numberW, r.Height))
		x = r.X + numberW - p.scroll.X
		for col, width := range p.columns {
			cell := rect(x, y, width, tableRowH)
			if right(cell) >= r.X+numberW && cell.X < right(r) {
				if p.all || p.cellSelected && p.row == row && p.col == col {
					w.p.fill(cell, w.pal.TextSelection)
				}
				if col < len(table.Rows[row]) {
					w.p.text(tableCellText(table.Rows[row][col]), inset(cell, 10, 0), fs, regular, w.pal.Text)
				}
				w.p.vline(right(cell)-1, cell.Y, cell.Height, w.pal.Border)
			}
			x += width
		}
		w.c.Unclip()
		w.p.hline(r.X, y+tableRowH-1, r.Width, w.pal.Border)
	}
	w.c.Unclip()
	w.onScrollIn(r, func(dx, dy float32) {
		p.scroll.X += dx
		p.scroll.Y += dy
	})
	w.onDrag(idPreviewBody, func(e dragEvent) {
		if e.Phase != dragBegin || e.Y < r.Y {
			return
		}
		p.row = min(len(table.Rows)-1, max(0, int((e.Y-r.Y+p.scroll.Y)/tableRowH)))
		cx := e.X - r.X - numberW + p.scroll.X
		p.col = 0
		for p.col < len(p.columns)-1 && cx >= p.columns[p.col] {
			cx -= p.columns[p.col]
			p.col++
		}
		p.cellSelected, p.all = true, false
	})
	w.onKeys(idPreviewBody, func(e ui.KeyEvent) bool {
		switch e.Key {
		case ui.KeyUp:
			p.row = max(0, p.row-1)
		case ui.KeyDown:
			p.row = min(len(table.Rows)-1, p.row+1)
		case ui.KeyLeft:
			p.col = max(0, p.col-1)
		case ui.KeyRight:
			p.col = min(max(0, table.Columns-1), p.col+1)
		case ui.KeyEscape:
			t.clearTextSel()
			return true
		default:
			return previewScrollKey(&p.scroll, e, tableRowH, r.Height, content)
		}
		p.cellSelected, p.all = true, false
		p.scroll.reveal(float32(p.row)*tableRowH, tableRowH, r.Height)
		left := float32(0)
		for _, width := range p.columns[:p.col] {
			left += width
		}
		p.scroll.X = clampF(p.scroll.X, left+p.columns[p.col]-(r.Width-numberW), left)
		return true
	})
	w.vbar(idPreviewScroll, r, &p.scroll, content)
	w.hbar(idPreviewScrollX, rect(r.X+numberW, r.Y, r.Width-numberW, r.Height), &p.scroll, contentW)
}

func tableCellText(value string) string {
	if off := cellOffset(value, 256); off < len(value) {
		value = value[:off] + "…"
	}
	return expandLine(strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\n", " ↵ "))
}

func (t *diffTab) previewSelectionText() string {
	p := t.filePreview
	if p == nil {
		return ""
	}
	if p.doc != nil {
		return p.view.SelectedText(p.selection)
	}
	table := t.res.Table
	if table == nil {
		return ""
	}
	if p.all {
		var b bytes.Buffer
		writer := csv.NewWriter(&b)
		writer.Comma = '\t'
		_ = writer.WriteAll(table.Rows)
		return b.String()
	}
	if p.cellSelected && p.row >= 0 && p.row < len(table.Rows) && p.col >= 0 && p.col < len(table.Rows[p.row]) {
		return table.Rows[p.row][p.col]
	}
	return ""
}
