package viffui

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
)

func (w *Window) isTabReviewed(t *diffTab) bool {
	if t == nil || t.src.View || t.src.AdHoc || t.src.Path == "" {
		return false
	}
	if t.src.Working {
		return w.ws.IsWorkingFileReviewed(t.src.Path)
	}
	if t.src.Commit != "" {
		return w.ws.IsCommitFileReviewed(t.src.Parent, t.src.Commit, t.src.Path, t.src.OldPath, t.src.Kind)
	}
	return false
}

func (w *Window) toggleTabReviewed(t *diffTab) {
	if t == nil || t.src.View || t.src.AdHoc || t.src.Path == "" {
		return
	}
	if t.src.Working {
		w.ws.ToggleWorkingFileReviewed(t.src.Path)
		return
	}
	if t.src.Commit != "" {
		w.ws.ToggleCommitFileReviewed(t.src.Parent, t.src.Commit, t.src.Path, t.src.OldPath, t.src.Kind)
	}
}

func (w *Window) openNextUnreviewedWorkingFile(afterPath string) {
	entry, area, ok := w.ws.NextUnreviewedWorkingFile(afterPath)
	if !ok {
		w.ws.Notify(vapp.NoticeInfo, w.t(i18n.ReviewNoticeAllReviewed), "")
		return
	}
	src := vapp.DiffSource{
		Path:    entry.Path,
		Area:    area,
		Working: true,
		Kind:    entry.KindIn(area),
	}
	if area == domain.AreaStaged || src.Kind == domain.ChangeRenamed {
		src.OldPath = entry.OrigPath
	}
	w.showDiff(src, false)
}

func (w *Window) openAddReviewNoteFromTab(t *diffTab) {
	if t == nil || t.res == nil || t.src.Path == "" || t.src.ClipboardText != nil {
		return
	}
	if rPath, rSide, rStart, rEnd, rSnip, ok := t.selectedReviewLocation(); ok {
		w.openAddReviewNoteDialog(rPath, rSide, rStart, rEnd, rSnip)
		return
	}
	line := max(1, w.currentLine(t))
	lines := t.newDisp
	side := "new"
	if t.src.View {
		side = "file"
	}
	path := t.src.Path
	if len(lines) == 0 && len(t.oldDisp) > 0 {
		lines = t.oldDisp
		side = "old"
		if t.src.OldPath != "" {
			path = t.src.OldPath
		}
	}
	if len(lines) == 0 {
		w.openAddReviewNoteDialog(path, side, 1, 1, "")
		return
	}
	idx := min(line-1, len(lines)-1)
	s0 := max(0, idx-2)
	e0 := min(len(lines)-1, idx+2)
	w.openAddReviewNoteDialog(path, side, s0+1, e0+1, strings.Join(lines[s0:e0+1], "\n"))
}

// openAddReviewNoteDialog captures a reviewer comment on a selected diff/file
// line range and appends it to the active repository's session Review Basket.
func (w *Window) openAddReviewNoteDialog(path, side string, startLine, endLine int, snippet string) {
	commentField := &textareaField{
		ed:          text.NewEditor(""),
		label:       w.t(i18n.ReviewAddNoteCommentLabel),
		placeholder: w.t(i18n.ReviewAddNotePlaceholder),
	}
	snipScroll := &scroller{}

	w.openDialog(&dialog{
		title:    w.t(i18n.ReviewAddNoteTitle, path, startLine, endLine),
		ok:       w.t(i18n.ReviewAddNoteOK),
		textarea: idReviewCommentText,
		focus:    idReviewCommentText,
		width:    680,
		body: func(f *form) {
			if snippet != "" {
				f.custom(136, func(pr ui.Rect) {
					w.p.outline(pr, 6, 1, w.pal.ControlBorder, w.pal.Island)
					inner := inset(pr, 1, 1)
					lines := strings.Split(snippet, "\n")
					_, lineH, fs := w.metrics()
					content := float32(len(lines))*lineH + 8
					snipScroll.clamp(content, inner.Height)
					w.onScrollIn(inner, func(dx, dy float32) { snipScroll.Y += dy; snipScroll.clamp(content, inner.Height) })
					w.c.Clip(inner)
					first := max(0, int((snipScroll.Y-4)/lineH))
					last := min(len(lines), int((snipScroll.Y+inner.Height)/lineH)+2)
					for i := first; i < last; i++ {
						y := inner.Y + 4 + float32(i)*lineH - snipScroll.Y
						txt := expandLine(lines[i])
						if strings.HasPrefix(txt, "+") {
							w.p.fill(rect(inner.X, y, inner.Width, lineH), w.pal.DiffInserted)
						} else if strings.HasPrefix(txt, "-") {
							w.p.fill(rect(inner.X, y, inner.Width, lineH), w.pal.DiffDeleted)
						}
						w.c.Label(txt, rect(inner.X+8, y, max(0, inner.Width-16), lineH), ui.TextStyle{
							Size:     fs,
							Color:    w.pal.EditorText,
							Mono:     true,
							MonoFace: w.mono,
						})
					}
					w.c.Unclip()
					w.vbar(idReviewSnippetScroll, inner, snipScroll, content)
				})
				f.gap(10)
			}
			f.custom(116, func(r ui.Rect) { commentField.paint(w, idReviewCommentText, r) })
		},
		okDisabled: func() bool { return strings.TrimSpace(commentField.ed.String()) == "" },
		onOK: func() bool {
			if _, err := w.ws.AddReviewNote(path, side, startLine, endLine, snippet, commentField.ed.String()); err != nil {
				w.dialog.err = err.Error()
				return false
			}
			w.ws.Notify(vapp.NoticeInfo, w.t(i18n.ReviewNoticeNoteAdded), fmt.Sprintf("%s : L%d–L%d", path, startLine, endLine))
			return true
		},
	})
}

// openReviewBasketDialog displays all collected session review notes, lets the
// user delete individual notes or clear the basket, previews the formatted
// Markdown prompt, and copies it to the system clipboard in one click.
func (w *Window) openReviewBasketDialog() {
	sel := 0
	listScroll := &scroller{}
	previewScroll := &scroller{}

	notes := func() []vapp.ReviewNote {
		if rs := w.repo(); rs != nil {
			return rs.ReviewNotes
		}
		return nil
	}

	w.openDialog(&dialog{
		title: w.t(i18n.ReviewBasketTitle, len(notes())),
		ok:    w.t(i18n.ReviewBasketCopyOK),
		extra: w.t(i18n.ReviewBasketClearAll),
		extraDisabled: func() bool {
			return len(notes()) == 0
		},
		onExtra: func() {
			w.ws.ClearReviewNotes()
			if w.dialog != nil {
				w.dialog.title = w.t(i18n.ReviewBasketTitle, len(notes()))
			}
			sel = -1
		},
		width: 820,
		body: func(f *form) {
			curNotes := notes()
			nextTitle := w.t(i18n.ReviewBasketTitle, len(curNotes))
			if f.w.dialog.title != nextTitle {
				f.w.dialog.title = nextTitle
				w.c.RequestFrame()
			}
			if sel >= len(curNotes) {
				sel = len(curNotes) - 1
			}
			if sel < 0 && len(curNotes) > 0 {
				sel = 0
			}
			f.custom(160, func(lr ui.Rect) {
				w.p.outline(lr, 6, 1, w.pal.ControlBorder, w.pal.ControlBg)
				inner := inset(lr, 1, 1)
				if len(curNotes) == 0 {
					w.p.textCenter(w.t(i18n.ReviewBasketEmpty), inner, w.uiFont, regular, w.pal.TextSecond)
					return
				}
				w.list(idReviewBasketList, scReviewBasketRows, inner, f.w.dialog.title)
				content := float32(len(curNotes))*rowH + 8
				listScroll.clamp(content, inner.Height)
				w.onScrollIn(inner, func(dx, dy float32) { listScroll.Y += dy; listScroll.clamp(content, inner.Height) })
				w.onKeys(idReviewBasketList, func(e ui.KeyEvent) bool {
					switch e.Key {
					case ui.KeyDown:
						if sel+1 < len(curNotes) {
							sel++
							listScroll.reveal(float32(sel)*rowH+4, rowH, inner.Height)
						}
						return true
					case ui.KeyUp:
						if sel > 0 {
							sel--
							listScroll.reveal(float32(sel)*rowH+4, rowH, inner.Height)
						}
						return true
					case ui.KeyDelete, ui.KeyBackspace:
						if sel >= 0 && sel < len(curNotes) {
							w.ws.RemoveReviewNote(curNotes[sel].ID)
							if w.dialog != nil {
								w.dialog.title = w.t(i18n.ReviewBasketTitle, len(notes()))
							}
						}
						return true
					}
					return false
				})
				w.c.Clip(inner)
				for i, n := range curNotes {
					y := inner.Y + 4 + float32(i)*rowH - listScroll.Y
					if y+rowH < inner.Y || y > bottom(inner) {
						continue
					}
					row := rect(inner.X+4, y, inner.Width-8, rowH)
					id := scReviewBasketRows.At(i)
					if sel == i {
						w.p.round(row, 4, w.pal.Selection)
					} else if w.hovered(id) {
						w.p.round(row, 4, w.pal.Hover)
					}
					loc := fmt.Sprintf("%s : L%d", n.Path, n.StartLine)
					if n.EndLine > n.StartLine {
						loc = fmt.Sprintf("%s : L%d–L%d", n.Path, n.StartLine, n.EndLine)
					}
					x := row.X + 8
					x += w.p.text(loc, rect(x, y, min(260, row.Width*0.4), rowH), w.uiSmall, semibold, w.pal.Brand) + 10
					oneLine := strings.ReplaceAll(n.Comment, "\n", " ")
					w.p.text(oneLine, rect(x, y, max(20, right(row)-x-34), rowH), w.uiFont, regular, w.pal.Text)
					w.c.HitWithOptions(id, row, loc, ui.HitOptions{Role: ui.RoleOption, SkipFocus: true, Selected: sel == i})
					if w.c.Clicked(id) {
						ii := i
						w.after(func() { sel = ii })
					}
				}
				w.c.Unclip()
				w.vbar(idReviewBasketScroll, inner, listScroll, content)
			})
			if sel >= 0 && sel < len(curNotes) {
				f.gap(6)
				targetID := curNotes[sel].ID
				f.custom(28, func(br ui.Rect) {
					lbl := w.t(i18n.ReviewBasketDeleteNote)
					bw := w.buttonWidth(lbl)
					if w.button(idReviewBasketDelete, rect(right(br)-bw, br.Y, bw, 26), lbl, btnNormal, false) {
						w.after(func() {
							w.ws.RemoveReviewNote(targetID)
							if w.dialog != nil {
								w.dialog.title = w.t(i18n.ReviewBasketTitle, len(notes()))
							}
						})
					}
				})
			}
			f.gap(6)
			f.custom(210, func(pr ui.Rect) {
				w.p.outline(pr, 6, 1, w.pal.ControlBorder, w.pal.Island)
				inner := inset(pr, 1, 1)
				prompt := w.ws.FormatReviewPrompt()
				if prompt == "" {
					return
				}
				lines := strings.Split(prompt, "\n")
				_, lineH, fs := w.metrics()
				content := float32(len(lines))*lineH + 8
				previewScroll.clamp(content, inner.Height)
				w.onScrollIn(inner, func(dx, dy float32) { previewScroll.Y += dy; previewScroll.clamp(content, inner.Height) })
				w.c.Clip(inner)
				first := max(0, int((previewScroll.Y-4)/lineH))
				last := min(len(lines), int((previewScroll.Y+inner.Height)/lineH)+2)
				for i := first; i < last; i++ {
					y := inner.Y + 4 + float32(i)*lineH - previewScroll.Y
					w.c.Label(expandLine(lines[i]), rect(inner.X+8, y, max(0, inner.Width-16), lineH), ui.TextStyle{
						Size:     fs,
						Color:    w.pal.EditorText,
						Mono:     true,
						MonoFace: w.mono,
					})
				}
				w.c.Unclip()
				w.vbar(idReviewBasketPreviewScroll, inner, previewScroll, content)
			})
			f.gap(8)
			f.muted(w.t(i18n.ReviewBasketHint))
		},
		okDisabled: func() bool { return len(notes()) == 0 },
		onOK: func() bool {
			prompt := w.ws.FormatReviewPrompt()
			if prompt == "" {
				return false
			}
			w.copyText(prompt)
			w.ws.Notify(vapp.NoticeSuccess, w.t(i18n.ReviewNoticePromptCopied), "")
			return true
		},
	})
}
