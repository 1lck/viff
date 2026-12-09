package viffui

import (
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/ui"

	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/ui/icons"
)

const (
	commitMessageSubjectLineH = 20
	commitMessageBodyLineH    = 19
	// commitMessageFooterH is the room the hash/author, date and branch rows
	// need under the message, plus the breathing room the panel keeps below
	// them when scrolled to the end.
	commitMessageFooterH = 70

	// commitMessageWrapChunk bounds how much of a paragraph one WrapLines call
	// sees. WrapLines measures the whole remaining paragraph once per emitted
	// line, so wrapping a very long paragraph in one call is quadratic in its
	// length; a paragraph is wrapped in overlapping windows instead.
	commitMessageWrapChunk = 512
	// commitMessageWrapLookahead is the text a window keeps past the chunk so
	// its last kept line breaks exactly where the whole paragraph would. It
	// only has to cover one line at the widest panel.
	commitMessageWrapLookahead = 512
)

// commitMessageRow is one wrapped display row of a commit message along with
// its vertical layout and the original separator that precedes it when copying
// across wrapped lines.
type commitMessageRow struct {
	text   string
	y      float32
	h      float32
	weight float32
	join   string
}

// commitMessageLayout is a commit message wrapped for one view width. The Log
// tab repaints on every scroll step, so a long message is wrapped once and
// reused until the selection, the message or the panel width changes.
type commitMessageLayout struct {
	gen        uint64
	hash       string
	subject    string
	body       string
	width      float32
	font       float32
	fontFamily string

	subjectLines []string
	bodyLines    []string
	rows         []commitMessageRow
	total        float32
}

// msgPos is a caret position inside commitMessageLayout: a row index and a
// UTF-8 byte offset on a rune boundary within that row's text.
type msgPos struct {
	row int
	off int
}

// msgSel tracks the text selection inside the commit details message pane.
// Selections are bound to the layout snapshot (gen, hash, width) so switching
// commits, repositories or panel widths never highlights stale byte offsets.
type msgSel struct {
	gen           uint64
	hash          string
	width         float32
	font          float32
	anchor, focus msgPos
	set           bool
}

func (s msgSel) normalize() (start, end msgPos) {
	if s.anchor.row > s.focus.row || (s.anchor.row == s.focus.row && s.anchor.off > s.focus.off) {
		return s.focus, s.anchor
	}
	return s.anchor, s.focus
}

func (s msgSel) empty() bool {
	return !s.set || s.anchor == s.focus
}

func (s msgSel) matches(l *commitMessageLayout) bool {
	return s.set && l != nil && s.gen == l.gen && s.hash == l.hash && s.width == l.width && s.font == l.font
}

func (s msgSel) span(row, textLen int) (from, to int, ok bool) {
	if s.empty() {
		return 0, 0, false
	}
	start, end := s.normalize()
	if row < start.row || row > end.row {
		return 0, 0, false
	}
	from, to = 0, textLen
	if row == start.row {
		from = start.off
	}
	if row == end.row {
		to = end.off
	}
	from = max(0, min(from, textLen))
	to = max(from, min(to, textLen))
	if to <= from {
		return 0, 0, false
	}
	return from, to, true
}

func (s msgSel) text(rows []commitMessageRow) string {
	if s.empty() || len(rows) == 0 {
		return ""
	}
	start, end := s.normalize()
	first := max(0, min(start.row, len(rows)-1))
	last := max(first, min(end.row, len(rows)-1))
	var b strings.Builder
	for r := first; r <= last; r++ {
		if r > first {
			b.WriteString(rows[r].join)
		}
		line := rows[r].text
		from, to := 0, len(line)
		if r == start.row {
			from = start.off
		}
		if r == end.row {
			to = end.off
		}
		from = max(0, min(from, len(line)))
		to = max(from, min(to, len(line)))
		b.WriteString(line[from:to])
	}
	return b.String()
}

// wrapCommitMessageParagraph wraps one paragraph (which has no newline) and
// keeps every line. Short paragraphs go straight to WrapLines; long ones are
// wrapped in overlapping windows, which keeps the full typography while the
// work stays near-linear in the paragraph length.
func (w *Window) wrapCommitMessageParagraph(text string, weight, width float32) []string {
	if text == "" || width <= 0 || w.c == nil {
		return nil
	}
	if len(text) <= commitMessageWrapChunk {
		return w.c.WrapLines(nil, text, w.uiFont, weight, width, utf8.RuneCountInString(text)+1)
	}
	lines := make([]string, 0, len(text)/24)
	rest := text
	for len(rest) > commitMessageWrapChunk {
		end := min(len(rest), commitMessageWrapChunk+commitMessageWrapLookahead)
		wrapped := w.c.WrapLines(nil, rest[:end], w.uiFont, weight, width, utf8.RuneCountInString(rest[:end])+1)
		// Keep the lines that lie wholly inside the chunk; the line crossing
		// the chunk boundary may have been cut by the window and is wrapped
		// again from its own start in the next window.
		cursor, kept := 0, 0
		for _, line := range wrapped {
			if line == "" {
				continue
			}
			pos := strings.Index(rest[cursor:], line)
			if pos < 0 {
				break
			}
			start, stop := cursor+pos, cursor+pos+len(line)
			if start >= commitMessageWrapChunk || stop > commitMessageWrapChunk {
				break
			}
			lines = append(lines, line)
			cursor, kept = stop, stop
		}
		if kept == 0 {
			// No complete line in this window (one word wider than the
			// window): let WrapLines deal with the rest in one call.
			return append(lines, w.c.WrapLines(nil, rest, w.uiFont, weight, width, utf8.RuneCountInString(rest)+1)...)
		}
		// WrapLines trims the whitespace a line break falls on; a window that
		// starts mid-paragraph sees that whitespace as text, so drop it too.
		rest = strings.TrimLeft(rest[kept:], " ")
	}
	return append(lines, w.c.WrapLines(nil, rest, w.uiFont, weight, width, utf8.RuneCountInString(rest)+1)...)
}

// paragraphJoins recovers the original separator between consecutive wrapped
// lines of a single paragraph so copying soft-wrapped English preserves spaces
// while copying soft-wrapped CJK or broken long tokens adds none.
func paragraphJoins(para string, lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	joins := make([]string, len(lines))
	cursor := 0
	for i, line := range lines {
		if line == "" {
			if i > 0 {
				joins[i] = " "
			}
			continue
		}
		pos := strings.Index(para[cursor:], line)
		if pos < 0 {
			if i > 0 {
				joins[i] = " "
			}
			continue
		}
		if i > 0 {
			joins[i] = para[cursor : cursor+pos]
		}
		cursor += pos + len(line)
	}
	return joins
}

// commitFullMessage returns the full commit message for d, falling back to the
// subject when the full body was not loaded or is empty.
func commitFullMessage(d *domain.CommitDetail) string {
	if d == nil {
		return ""
	}
	if msg := strings.TrimRight(d.Body, "\r\n"); msg != "" {
		return msg
	}
	return strings.TrimRight(d.Subject, "\r\n")
}

// copyCommitMessage copies a commit's full message, using the already loaded
// detail when available and querying the workspace otherwise.
func (w *Window) copyCommitMessage(hash, fallbackSubject string) {
	if hash == "" {
		return
	}
	if rs := w.repo(); rs != nil && rs.Detail != nil && rs.Detail.Hash == hash {
		msg := commitFullMessage(rs.Detail)
		if msg == "" {
			msg = strings.TrimRight(fallbackSubject, "\r\n")
		}
		if msg != "" {
			w.copyText(msg)
		}
		return
	}
	w.ws.CommitMessage(hash, func(message string, err error) {
		if err != nil {
			w.ws.NotifyError(w.t(i18n.ChromeNotifyCannotLoadCommitMessage), err)
			return
		}
		msg := strings.TrimRight(message, "\r\n")
		if msg == "" {
			msg = strings.TrimRight(fallbackSubject, "\r\n")
		}
		if msg != "" {
			w.copyText(msg)
		}
	})
}

// commitMessageBody is the message under the subject. Git stores the subject as
// the message's first paragraph, so drop that duplicate: the heading shows it.
func commitMessageBody(d *domain.CommitDetail) string {
	body := strings.TrimSpace(d.Body)
	if strings.HasPrefix(body, d.Subject) {
		body = strings.TrimSpace(body[len(d.Subject):])
	}
	return body
}

// commitMessageLayoutFor returns the layout for d at the given panel width,
// building it when the commit, the message or the width changed.
func (w *Window) commitMessageLayoutFor(d *domain.CommitDetail, width float32) *commitMessageLayout {
	v := &w.lg
	body := commitMessageBody(d)
	gen := uint64(0)
	if rs := w.repo(); rs != nil {
		gen = rs.Gen
	}
	fontFamily := ""
	if w.ws != nil && w.ws.Settings != nil {
		fontFamily = w.ws.Settings.EditorFont
	}
	if l := v.msgLayout; l != nil && l.gen == gen && l.hash == d.Hash && l.width == width && l.font == w.uiFont && l.fontFamily == fontFamily && l.subject == d.Subject && l.body == body {
		return l
	}
	if v.msgLayout != nil && (v.msgLayout.gen != gen || v.msgLayout.hash != d.Hash) {
		// A new commit (or repository) starts at its own top, not where the
		// previous message was left scrolled to.
		v.msgScroll.Y = 0
	}
	v.msgSel = msgSel{}
	l := &commitMessageLayout{gen: gen, hash: d.Hash, subject: d.Subject, body: body, width: width, font: w.uiFont, fontFamily: fontFamily}
	l.subjectLines = w.wrapCommitMessageParagraph(d.Subject, semibold, width)
	subjJoins := paragraphJoins(d.Subject, l.subjectLines)
	for i, line := range l.subjectLines {
		l.rows = append(l.rows, commitMessageRow{
			text:   line,
			y:      float32(i) * commitMessageSubjectLineH,
			h:      commitMessageSubjectLineH,
			weight: semibold,
			join:   subjJoins[i],
		})
	}
	bodyTop := float32(len(l.subjectLines))*commitMessageSubjectLineH + 8
	if body != "" {
		bodyRow := 0
		for pIdx, para := range strings.Split(body, "\n") {
			paraJoin := ""
			if pIdx == 0 && len(l.subjectLines) > 0 {
				paraJoin = "\n\n"
			} else if pIdx > 0 {
				paraJoin = "\n"
			}
			if para == "" {
				l.bodyLines = append(l.bodyLines, "")
				l.rows = append(l.rows, commitMessageRow{
					text:   "",
					y:      bodyTop + float32(bodyRow)*commitMessageBodyLineH,
					h:      commitMessageBodyLineH,
					weight: regular,
					join:   paraJoin,
				})
				bodyRow++
				continue
			}
			wrapped := w.wrapCommitMessageParagraph(para, regular, width)
			joins := paragraphJoins(para, wrapped)
			for k, line := range wrapped {
				join := joins[k]
				if k == 0 {
					join = paraJoin
				}
				l.bodyLines = append(l.bodyLines, line)
				l.rows = append(l.rows, commitMessageRow{
					text:   line,
					y:      bodyTop + float32(bodyRow)*commitMessageBodyLineH,
					h:      commitMessageBodyLineH,
					weight: regular,
					join:   join,
				})
				bodyRow++
			}
		}
	}
	l.total = float32(len(l.subjectLines))*commitMessageSubjectLineH + 8 +
		float32(len(l.bodyLines))*commitMessageBodyLineH + commitMessageFooterH
	v.msgLayout = l
	return l
}

// utf8WordSpan returns the byte range of the word surrounding byteOff in line,
// or an empty range when byteOff does not sit on a word rune.
func utf8WordSpan(line string, byteOff int) (from, to int) {
	if line == "" {
		return 0, 0
	}
	type tok struct {
		r          rune
		start, end int
	}
	tokens := make([]tok, 0, len(line))
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		tokens = append(tokens, tok{r: r, start: i, end: i + size})
		i += size
	}
	idx := -1
	for i, t := range tokens {
		if byteOff < t.end {
			idx = i
			break
		}
	}
	if idx < 0 && byteOff == len(line) && len(tokens) > 0 && isWordRune(tokens[len(tokens)-1].r) {
		idx = len(tokens) - 1
	}
	if idx < 0 || !isWordRune(tokens[idx].r) {
		return byteOff, byteOff
	}
	first, last := idx, idx
	for first > 0 && isWordRune(tokens[first-1].r) {
		first--
	}
	for last+1 < len(tokens) && isWordRune(tokens[last+1].r) {
		last++
	}
	return tokens[first].start, tokens[last].end
}

func prevRuneOffset(s string, off int) int {
	off = max(0, min(off, len(s)))
	if off == 0 {
		return 0
	}
	_, size := utf8.DecodeLastRuneInString(s[:off])
	return off - size
}

func nextRuneOffset(s string, off int) int {
	off = max(0, min(off, len(s)))
	if off >= len(s) {
		return len(s)
	}
	_, size := utf8.DecodeRuneInString(s[off:])
	return off + size
}

func (w *Window) msgRowAt(l *commitMessageLayout, originY, scrollY, y float32) int {
	if l == nil || len(l.rows) == 0 {
		return -1
	}
	cy := y - (originY - scrollY)
	if cy <= l.rows[0].y {
		return 0
	}
	for i, row := range l.rows {
		if cy < row.y+row.h {
			return i
		}
		if i+1 < len(l.rows) {
			next := l.rows[i+1]
			if cy < next.y {
				// Snap across the gap between subject and body by midpoint.
				if cy-(row.y+row.h) < next.y-cy {
					return i
				}
				return i + 1
			}
		}
	}
	return len(l.rows) - 1
}

func (w *Window) msgPosAt(l *commitMessageLayout, originX, originY, scrollY, x, y float32) msgPos {
	if l == nil || len(l.rows) == 0 {
		return msgPos{}
	}
	cy := y - (originY - scrollY)
	if cy < l.rows[0].y {
		return msgPos{row: 0, off: 0}
	}
	last := l.rows[len(l.rows)-1]
	if cy >= last.y+last.h {
		return msgPos{row: len(l.rows) - 1, off: len(last.text)}
	}
	ri := w.msgRowAt(l, originY, scrollY, y)
	row := l.rows[ri]
	if row.text == "" || w.c == nil {
		return msgPos{row: ri, off: 0}
	}
	dx := max(0, x-originX)
	off := w.c.TextOffsetAt(row.text, w.uiFont, row.weight, dx)
	off = max(0, min(off, len(row.text)))
	return msgPos{row: ri, off: off}
}

func (w *Window) moveMsgCaret(l *commitMessageLayout, cur msgPos, key ui.Key) msgPos {
	if l == nil || len(l.rows) == 0 {
		return cur
	}
	ri := max(0, min(cur.row, len(l.rows)-1))
	row := l.rows[ri]
	off := max(0, min(cur.off, len(row.text)))
	switch key {
	case ui.KeyHome:
		return msgPos{row: ri, off: 0}
	case ui.KeyEnd:
		return msgPos{row: ri, off: len(row.text)}
	case ui.KeyLeft:
		if off > 0 {
			return msgPos{row: ri, off: prevRuneOffset(row.text, off)}
		}
		if ri == 0 {
			return msgPos{row: 0, off: 0}
		}
		return msgPos{row: ri - 1, off: len(l.rows[ri-1].text)}
	case ui.KeyRight:
		if off < len(row.text) {
			return msgPos{row: ri, off: nextRuneOffset(row.text, off)}
		}
		if ri == len(l.rows)-1 {
			return msgPos{row: ri, off: len(row.text)}
		}
		return msgPos{row: ri + 1, off: 0}
	case ui.KeyUp, ui.KeyDown:
		target := ri - 1
		if key == ui.KeyDown {
			target = ri + 1
		}
		if target < 0 || target >= len(l.rows) {
			return msgPos{row: ri, off: off}
		}
		var x float32
		if w.c != nil && row.text != "" {
			x = w.c.TextCaret(row.text, w.uiFont, row.weight, off)
		}
		nextRow := l.rows[target]
		if nextRow.text == "" || w.c == nil {
			return msgPos{row: target, off: 0}
		}
		nextOff := w.c.TextOffsetAt(nextRow.text, w.uiFont, nextRow.weight, x)
		nextOff = max(0, min(nextOff, len(nextRow.text)))
		return msgPos{row: target, off: nextOff}
	}
	return msgPos{row: ri, off: off}
}

func (w *Window) selectedCommitMessageText() string {
	v := &w.lg
	if !v.msgSel.matches(v.msgLayout) || v.msgSel.empty() {
		return ""
	}
	return v.msgSel.text(v.msgLayout.rows)
}

func (w *Window) selectAllCommitMessage() bool {
	v := &w.lg
	l := v.msgLayout
	if l == nil || len(l.rows) == 0 {
		return false
	}
	last := len(l.rows) - 1
	v.msgSel = msgSel{
		gen:    l.gen,
		hash:   l.hash,
		width:  l.width,
		font:   l.font,
		anchor: msgPos{row: 0, off: 0},
		focus:  msgPos{row: last, off: len(l.rows[last].text)},
		set:    true,
	}
	return !v.msgSel.empty()
}

func (w *Window) copyCommitMessageSelection() bool {
	if w.c == nil {
		return false
	}
	if _, editing := w.editors[w.c.Focused()]; editing {
		return false
	}
	text := w.selectedCommitMessageText()
	if text == "" {
		return false
	}
	w.copyText(text)
	return true
}

func (w *Window) paintLogCommitMessage(msg ui.Rect, d *domain.CommitDetail) {
	const copyBtnSize = float32(22)
	rs := w.repo()
	v := &w.lg
	// Leave right-edge room for the one-click copy button so long lines wrap
	// cleanly to its left instead of running underneath it.
	mr := rect(msg.X+14, msg.Y+10, max(0, msg.Width-14-copyBtnSize-16), max(0, msg.Height-20))
	layout := w.commitMessageLayoutFor(d, mr.Width)
	v.msgScroll.clamp(layout.total, mr.Height)
	w.onScrollIn(msg, func(dx, dy float32) {
		v.msgScroll.Y += dy
		v.msgScroll.clamp(layout.total, mr.Height)
	})
	w.c.HitWithOptions(idDetailsMsg, msg, w.t(i18n.WorkspaceLabelCommitMessage), ui.HitOptions{
		Role:   ui.RoleGroup,
		Cursor: ui.PointerCursorText,
	})
	w.onDrag(idDetailsMsg, func(e dragEvent) {
		p := w.msgPosAt(layout, mr.X, mr.Y, v.msgScroll.Y, e.X, e.Y)
		switch e.Phase {
		case dragBegin:
			w.focusNext = idDetailsMsg
			if e.Mods&ui.ModifierShift != 0 && v.msgSel.matches(layout) {
				v.msgSel.focus = p
				return
			}
			v.msgSel = msgSel{
				gen:    layout.gen,
				hash:   layout.hash,
				width:  layout.width,
				font:   layout.font,
				anchor: p,
				focus:  p,
				set:    true,
			}
		case dragMove:
			if v.msgSel.matches(layout) {
				v.msgSel.focus = p
			}
		}
	})
	w.onDouble(idDetailsMsg, func() {
		if len(layout.rows) == 0 {
			return
		}
		p := w.msgPosAt(layout, mr.X, mr.Y, v.msgScroll.Y, w.mouse.X, w.mouse.Y)
		from, to := utf8WordSpan(layout.rows[p.row].text, p.off)
		if to > from {
			w.focusNext = idDetailsMsg
			v.msgSel = msgSel{
				gen:    layout.gen,
				hash:   layout.hash,
				width:  layout.width,
				font:   layout.font,
				anchor: msgPos{row: p.row, off: from},
				focus:  msgPos{row: p.row, off: to},
				set:    true,
			}
		}
	})
	w.onKeys(idDetailsMsg, func(e ui.KeyEvent) bool {
		if len(layout.rows) == 0 {
			return false
		}
		switch e.Key {
		case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd:
		default:
			return false
		}
		extend := e.Modifiers&ui.ModifierShift != 0
		if !v.msgSel.matches(layout) {
			if !extend {
				return false
			}
			v.msgSel = msgSel{
				gen:    layout.gen,
				hash:   layout.hash,
				width:  layout.width,
				font:   layout.font,
				anchor: msgPos{row: 0, off: 0},
				focus:  msgPos{row: 0, off: 0},
				set:    true,
			}
		}
		next := w.moveMsgCaret(layout, v.msgSel.focus, e.Key)
		if extend {
			v.msgSel.focus = next
		} else {
			v.msgSel.anchor, v.msgSel.focus = next, next
		}
		row := layout.rows[next.row]
		v.msgScroll.reveal(row.y, row.h, mr.Height)
		return true
	})
	full := commitFullMessage(d)
	hash := d.Hash
	w.onContext(idDetailsMsg, func(x, y float32) {
		var items []item
		if selText := w.selectedCommitMessageText(); selText != "" {
			items = append(items, item{
				title:    w.t(i18n.ChromeMenuCopy),
				icon:     icons.Copy,
				shortcut: "⌘C",
				run:      func() { w.copyText(selText) },
			})
		}
		items = append(items,
			item{
				title:    w.t(i18n.ChromeMenuCopyCommitMessage),
				icon:     icons.Copy,
				disabled: full == "",
				run:      func() { w.copyText(full) },
			},
			item{
				title: w.t(i18n.ChromeMenuCopyRevision),
				icon:  icons.Copy,
				run:   func() { w.copyText(hash) },
			},
			sep(),
			item{
				title:    w.t(i18n.ChromeMenuSelectAll),
				shortcut: "⌘A",
				disabled: len(layout.rows) == 0,
				run: func() {
					w.selectAllCommitMessage()
					w.focusNext = idDetailsMsg
				},
			},
		)
		w.openMenu(x, y, items)
	})

	w.c.Clip(msg)
	baseY := mr.Y - v.msgScroll.Y
	focused := w.focused(idDetailsMsg)
	selColor := w.pal.SelectionInac
	if focused {
		selColor = w.pal.Selection
	}
	hasSel := v.msgSel.matches(layout)
	for i, row := range layout.rows {
		rowY := baseY + row.y
		if rowY+row.h < mr.Y || rowY > bottom(mr) {
			continue
		}
		if hasSel {
			if from, to, ok := v.msgSel.span(i, len(row.text)); ok && row.text != "" {
				for _, sp := range w.c.TextSelection(nil, row.text, w.uiFont, row.weight, from, to) {
					w.p.fill(rect(mr.X+sp.X, rowY, sp.Width, row.h), selColor)
				}
			}
			if focused && v.msgSel.focus.row == i {
				var cx float32
				if row.text != "" {
					cx = w.c.TextCaret(row.text, w.uiFont, row.weight, v.msgSel.focus.off)
				}
				w.p.vline(mr.X+cx, rowY+1, row.h-2, w.pal.Text)
			}
		}
		w.p.text(row.text, rect(mr.X, rowY, mr.Width, row.h), w.uiFont, row.weight, w.pal.Text)
	}
	yy := baseY + float32(len(layout.subjectLines))*commitMessageSubjectLineH + 8 +
		float32(len(layout.bodyLines))*commitMessageBodyLineH
	if len(layout.bodyLines) > 0 {
		yy += 8
	}
	meta := domain.ShortHash(d.Hash) + "  " + d.Author + " <" + d.AuthorEmail + ">"
	w.p.text(meta, rect(mr.X, yy, mr.Width, 19), w.uiSmall, regular, w.pal.TextMuted)
	yy += 19
	when := "on " + d.AuthorTime.Format("Jan 2, 2006 at "+w.clockLayout())
	if d.Committer != d.Author {
		when += " · committed by " + d.Committer
	}
	w.p.text(when, rect(mr.X, yy, mr.Width, 19), w.uiSmall, regular, w.pal.TextMuted)
	yy += 19
	if br := rs.DetailBranches; len(br) > 0 {
		s := "In " + plural(len(br), "branch", "branches") + ": " + strings.Join(br, ", ")
		w.p.text(s, rect(mr.X, yy, mr.Width, 19), w.uiSmall, regular, w.pal.TextSecond)
	}
	w.c.Unclip()

	if msg.Width >= copyBtnSize+16 {
		if w.action(idDetailsCopyMsg, right(msg)-8-copyBtnSize, msg.Y+6, icons.Copy, w.t(i18n.ChromeMenuCopyCommitMessage), actOpts{size: copyBtnSize, disabled: full == ""}) {
			w.after(func() { w.copyText(full) })
		}
	}
}
