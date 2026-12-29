package viffui

import (
	"strings"
	"time"

	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/vcs"
)

// openLineHistoryDialog traces how a 1-based inclusive line range [startLine,
// endLine] of path at rev evolved across commits and renames (`git log -L`).
func (w *Window) openLineHistoryDialog(rev vcs.Revision, path string, startLine, endLine int) {
	var entries []domain.LineHistoryEntry
	loading, loadErr := true, error(nil)
	sel := -1
	listScroll := &scroller{}
	patchScroll := &scroller{}
	var dlg *dialog

	cancelQuery := w.ws.LineHistory(rev, path, startLine, endLine, func(list []domain.LineHistoryEntry, err error) {
		entries, loading, loadErr = list, false, err
		if err == nil && len(list) > 0 {
			sel = 0
			if dlg != nil && w.dialog == dlg {
				dlg.focus = idLineHistoryList
				dlg.focused = false
			}
		}
	})

	revealInLog := func() {
		cancelQuery()
		if sel < 0 || sel >= len(entries) {
			return
		}
		hash := entries[sel].Commit.Hash
		w.dialog = nil
		w.showInLog(hash)
	}
	openCommitDiff := func() {
		cancelQuery()
		if sel < 0 || sel >= len(entries) {
			return
		}
		e := entries[sel]
		parent := ""
		if len(e.Commit.Parents) > 0 {
			parent = e.Commit.Parents[0]
		}
		p := e.Path
		if p == "" {
			p = path
		}
		w.dialog = nil
		w.showDiff(vapp.DiffSource{
			Path:    p,
			OldPath: e.OldPath,
			Commit:  e.Commit.Hash,
			Parent:  parent,
		}, true)
	}

	title := w.t(i18n.LineHistoryTitleRange, path, startLine, endLine)
	if startLine == endLine {
		title = w.t(i18n.LineHistoryTitleSingle, path, startLine)
	}

	dlg = &dialog{
		title:         title,
		ok:            w.t(i18n.LineHistoryShowInLog),
		extra:         w.t(i18n.LineHistoryOpenDiff),
		extraDisabled: func() bool { return sel < 0 || sel >= len(entries) },
		width:         820,
		onCancel:      cancelQuery,
		onExtra: func() {
			openCommitDiff()
		},
		body: func(f *form) {
			f.custom(176, func(lr ui.Rect) {
				w.p.outline(lr, 6, 1, w.pal.ControlBorder, w.pal.ControlBg)
				inner := inset(lr, 1, 1)
				switch {
				case loading:
					w.p.textCenter(w.t(i18n.LineHistoryLoading), inner, w.uiFont, regular, w.pal.TextSecond)
					return
				case loadErr != nil:
					msg := strings.ReplaceAll(strings.TrimSpace(w.ws.ErrorText(loadErr)), "\n", "  ")
					w.p.textCenter(msg, inner, w.uiFont, regular, w.pal.Error)
					return
				case len(entries) == 0:
					w.p.textCenter(w.t(i18n.LineHistoryEmpty), inner, w.uiFont, regular, w.pal.TextSecond)
					return
				}
				w.list(idLineHistoryList, scLineHistoryRows, inner, title)
				content := float32(len(entries))*rowH + 8
				listScroll.clamp(content, inner.Height)
				w.onScrollIn(inner, func(dx, dy float32) { listScroll.Y += dy; listScroll.clamp(content, inner.Height) })
				w.onKeys(idLineHistoryList, func(e ui.KeyEvent) bool {
					switch e.Key {
					case ui.KeyDown:
						if sel+1 < len(entries) {
							sel++
							patchScroll.Y = 0
							listScroll.reveal(float32(sel)*rowH+4, rowH, inner.Height)
						}
						return true
					case ui.KeyUp:
						if sel > 0 {
							sel--
							patchScroll.Y = 0
							listScroll.reveal(float32(sel)*rowH+4, rowH, inner.Height)
						}
						return true
					}
					return false
				})
				now := time.Now()
				w.c.Clip(inner)
				for i, e := range entries {
					y := inner.Y + 4 + float32(i)*rowH - listScroll.Y
					if y+rowH < inner.Y || y > bottom(inner) {
						continue
					}
					row := rect(inner.X+4, y, inner.Width-8, rowH)
					id := scLineHistoryRows.At(i)
					if sel == i {
						w.p.round(row, 4, w.pal.Selection)
					} else if w.hovered(id) {
						w.p.round(row, 4, w.pal.Hover)
					}
					x := row.X + 8
					short := domain.ShortHash(e.Commit.Hash)
					x += w.p.text(short, rect(x, y, 72, rowH), w.uiSmall, semibold, w.pal.Brand) + 10
					when := ago(e.Commit.AuthorTime, now, w.clockLayout())
					meta := e.Commit.Author + "  ·  " + when
					mw := w.p.width(meta, w.uiSmall, regular)
					subjW := max(40, right(row)-x-mw-18)
					subj := e.Commit.Subject
					if e.OldPath != "" {
						subj += "  (" + e.OldPath + " → " + e.Path + ")"
					}
					w.p.text(subj, rect(x, y, subjW, rowH), w.uiFont, regular, w.pal.Text)
					w.p.text(meta, rect(right(row)-mw-8, y, mw+2, rowH), w.uiSmall, regular, w.pal.TextSecond)
					w.c.HitWithOptions(id, row, e.Commit.Subject, ui.HitOptions{Role: ui.RoleOption, SkipFocus: true, Selected: sel == i})
					if w.c.Clicked(id) {
						ii := i
						w.after(func() {
							sel = ii
							patchScroll.Y = 0
						})
					}
					ii := i
					w.onDouble(id, func() {
						sel = ii
						revealInLog()
					})
				}
				w.c.Unclip()
				w.vbar(idLineHistoryScroll, inner, listScroll, content)
			})
			f.gap(10)
			f.custom(220, func(pr ui.Rect) {
				w.p.outline(pr, 6, 1, w.pal.ControlBorder, w.pal.Island)
				inner := inset(pr, 1, 1)
				if sel < 0 || sel >= len(entries) {
					return
				}
				patchLines := strings.Split(entries[sel].Patch, "\n")
				_, lineH, fs := w.metrics()
				content := float32(len(patchLines))*lineH + 8
				patchScroll.clamp(content, inner.Height)
				w.onScrollIn(inner, func(dx, dy float32) { patchScroll.Y += dy; patchScroll.clamp(content, inner.Height) })
				w.c.Clip(inner)
				first := max(0, int((patchScroll.Y-4)/lineH))
				last := min(len(patchLines), int((patchScroll.Y+inner.Height)/lineH)+2)
				for i := first; i < last; i++ {
					y := inner.Y + 4 + float32(i)*lineH - patchScroll.Y
					line := expandLine(patchLines[i])
					fg := w.pal.EditorText
					switch {
					case strings.HasPrefix(line, "diff --git"), strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
						fg = w.pal.TextMuted
					case strings.HasPrefix(line, "@@"):
						fg = w.pal.Brand
					case strings.HasPrefix(line, "+"):
						w.p.fill(rect(inner.X, y, inner.Width, lineH), w.pal.DiffInserted)
					case strings.HasPrefix(line, "-"):
						w.p.fill(rect(inner.X, y, inner.Width, lineH), w.pal.DiffDeleted)
					}
					w.c.Label(line, rect(inner.X+8, y, max(0, inner.Width-16), lineH), ui.TextStyle{
						Size:     fs,
						Color:    fg,
						Mono:     true,
						MonoFace: w.mono,
					})
				}
				w.c.Unclip()
				w.vbar(idLineHistoryPatchScroll, inner, patchScroll, content)
			})
			f.gap(8)
			f.muted(w.t(i18n.LineHistoryHint))
		},
		okDisabled: func() bool { return sel < 0 || sel >= len(entries) },
		onOK:       func() bool { revealInLog(); return true },
	}
	w.openDialog(dlg)
}
