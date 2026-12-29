package viffui

import (
	"sort"
	"strings"
	"time"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/storage"
	"viff/internal/ui/icons"
)

// shelfView is the Shelf tab of the Commit tool window.
type shelfView struct {
	sel        int
	scroll     scroller
	fileScroll scroller
	fileSel    int
}

func (v *shelfView) reset() {
	v.sel = -1
	v.scroll = scroller{}
	v.fileScroll = scroller{}
	v.fileSel = -1
}

func (w *Window) paintShelf(r ui.Rect) {
	v := &w.sh
	rs := w.repo()
	entries := rs.Shelf
	if v.sel >= len(entries) || (v.sel < 0 && len(entries) > 0) {
		v.sel = min(max(v.sel, 0), len(entries)-1)
	}
	tb := splitTop(&r, 34)
	x, y := tb.X+8, tb.Y+(tb.Height-actionSize)/2
	shelfRO := w.readOnly() || w.isSSH()
	if w.action(scShelfActions.At(0), x, y, icons.Shelve, w.t(i18n.ShelfActionShelve), actOpts{disabled: shelfRO || rs.Status.Clean()}) {
		w.after(func() { w.openShelveDialog(nil) })
	}
	x += actionSize + 2
	var cur *storage.ShelfSummary
	if v.sel >= 0 && v.sel < len(entries) {
		cur = &entries[v.sel]
	}
	if w.action(scShelfActions.At(1), x, y, icons.Unshelve, w.t(i18n.ShelfActionUnshelve), actOpts{disabled: shelfRO || cur == nil}) {
		id := cur.ID
		w.after(func() { w.ws.Unshelve(id, nil, false) })
	}
	x += actionSize + 2
	if w.action(scShelfActions.At(2), x, y, icons.Download, w.t(i18n.ShelfActionPop), actOpts{disabled: shelfRO || cur == nil}) {
		id := cur.ID
		w.after(func() { w.ws.Unshelve(id, nil, true) })
	}
	x += actionSize + 2
	if w.action(scShelfActions.At(3), x, y, icons.Delete, w.t(i18n.ShelfActionDelete), actOpts{disabled: shelfRO || cur == nil}) {
		s := *cur
		w.after(func() { w.confirmDeleteShelf(s) })
	}
	w.p.hline(r.X, r.Y, r.Width, w.pal.Border)
	r.Y++
	r.Height--
	if len(entries) == 0 {
		w.p.textCenter(w.t(i18n.ShelfEmpty), rect(r.X, r.Y+r.Height*0.3, r.Width, 22), w.uiFont, regular, w.pal.TextSecond)
		w.p.textCenter(w.t(i18n.ShelfEmptyHint), rect(r.X, r.Y+r.Height*0.3+22, r.Width, 20), w.uiSmall, regular, w.pal.TextDisable)
		return
	}

	listH := min(float32(len(entries))*rowH+8, r.Height*0.5)
	lr := splitTop(&r, listH)
	w.list(idShelfList, scShelfRows, lr, w.t(i18n.ShelfListLabel))
	focused := w.focused(idShelfList)
	content := float32(len(entries))*rowH + 8
	v.scroll.clamp(content, lr.Height)
	w.onScrollIn(lr, func(dx, dy float32) { v.scroll.Y += dy; v.scroll.clamp(content, lr.Height) })
	w.onKeys(idShelfList, func(e ui.KeyEvent) bool {
		switch e.Key {
		case ui.KeyDown:
			if v.sel+1 < len(entries) {
				v.sel++
				v.fileSel = -1
				v.fileScroll = scroller{}
			}
		case ui.KeyUp:
			if v.sel > 0 {
				v.sel--
				v.fileSel = -1
				v.fileScroll = scroller{}
			}
		case ui.KeyDelete, ui.KeyBackspace:
			if cur != nil && !shelfRO {
				w.confirmDeleteShelf(*cur)
			}
		default:
			return false
		}
		return true
	})

	now := time.Now()
	w.c.Clip(lr)
	for i, s := range entries {
		yy := lr.Y + 4 + float32(i)*rowH - v.scroll.Y
		if yy+rowH < lr.Y || yy > bottom(lr) {
			continue
		}
		rr := rect(lr.X, yy, lr.Width, rowH)
		hl := rect(rr.X+6, rr.Y, rr.Width-12, rr.Height)
		id := scShelfRows.At(i)
		if v.sel == i {
			c := w.pal.SelectionInac
			if focused {
				c = w.pal.Selection
			}
			w.p.round(hl, 4, c)
		} else if w.hovered(id) {
			w.p.round(hl, 4, w.pal.Hover)
		}
		w.p.iconIn(icons.Shelve, rect(hl.X+6, yy, 16, rowH))
		when := ago(s.CreatedAt, now, w.clockLayout())
		ww := w.p.width(when, w.uiSmall, regular)
		w.p.text(s.Title, rect(hl.X+28, yy, max(20, hl.Width-28-ww-16), rowH), w.uiFont, regular, w.pal.Text)
		w.p.text(when, rect(right(hl)-ww-8, yy, ww+2, rowH), w.uiSmall, regular, w.pal.TextSecond)
		w.c.HitWithOptions(id, hl, s.Title, ui.HitOptions{Role: ui.RoleOption, SkipFocus: true, Selected: v.sel == i})
		if w.c.Clicked(id) {
			ii := i
			w.after(func() {
				v.sel = ii
				v.fileSel = -1
				v.fileScroll = scroller{}
			})
		}
		entry := s
		w.onDouble(id, func() { w.ws.Unshelve(entry.ID, nil, false) })
		ii := i
		w.onContext(id, func(cx, cy float32) {
			v.sel = ii
			w.openMenu(cx, cy, w.shelfEntryMenu(entry))
		})
	}
	w.c.Unclip()
	w.vbar(idShelfScroll, lr, &v.scroll, content)

	// Files of the selected shelf entry.
	w.p.hline(r.X, r.Y, r.Width, w.pal.Border)
	if cur == nil {
		return
	}
	fr := rect(r.X, r.Y+1, r.Width, max(0, r.Height-1))
	headerR := splitTop(&fr, 26)
	headerText := w.pluralT(len(cur.Files), i18n.ShelfFilesHeaderOne, i18n.ShelfFilesHeaderMany, cur.Title)
	w.p.text(headerText, rect(headerR.X+12, headerR.Y+2, max(0, headerR.Width-24), 22), w.uiSmall, regular, w.pal.TextSecond)

	fileContent := float32(len(cur.Files))*rowH + 8
	v.fileScroll.clamp(fileContent, fr.Height)
	w.onScrollIn(fr, func(dx, dy float32) { v.fileScroll.Y += dy; v.fileScroll.clamp(fileContent, fr.Height) })
	w.c.Clip(fr)
	for i, fm := range cur.Files {
		yy := fr.Y + 4 + float32(i)*rowH - v.fileScroll.Y
		if yy+rowH < fr.Y || yy > bottom(fr) {
			continue
		}
		rr := rect(fr.X+6, yy, fr.Width-12, rowH)
		id := scShelfFileRows.At(i)
		if v.fileSel == i {
			w.p.round(rr, 4, w.pal.Selection)
		} else if w.hovered(id) {
			w.p.round(rr, 4, w.pal.Hover)
		}
		w.p.iconIn(fileIcon(fm.Path), rect(rr.X+8, rr.Y, 16, rowH))
		col := w.statusColor(shelfMetaKind(fm.Kind))
		tw := w.p.text(domain.FileName(fm.Path), rect(rr.X+30, rr.Y, max(20, rr.Width-40), rowH), w.uiFont, regular, col)
		if d := domain.DirName(fm.Path); d != "" {
			w.p.text(d, rect(rr.X+30+tw+8, rr.Y, max(0, rr.Width-tw-48), rowH), w.uiFont, regular, w.pal.TextSecond)
		}
		w.c.HitWithOptions(id, rr, fm.Path, ui.HitOptions{Role: ui.RoleOption, SkipFocus: true, Selected: v.fileSel == i})
		entryID, filePath := cur.ID, fm.Path
		ii := i
		if w.c.Clicked(id) {
			w.after(func() {
				v.fileSel = ii
				w.openShelfPatchPreview(entryID, filePath)
			})
		}
		w.onContext(id, func(cx, cy float32) {
			v.fileSel = ii
			w.openMenu(cx, cy, w.shelfFileMenu(entryID, filePath))
		})
	}
	w.c.Unclip()
	w.vbar(idShelfFileScroll, fr, &v.fileScroll, fileContent)
}

func shelfMetaKind(k string) domain.ChangeKind {
	switch k {
	case "A":
		return domain.ChangeAdded
	case "D":
		return domain.ChangeDeleted
	case "R":
		return domain.ChangeRenamed
	default:
		return domain.ChangeModified
	}
}

func (w *Window) shelfEntryMenu(s storage.ShelfSummary) []item {
	ro := w.readOnly() || w.isSSH()
	return []item{
		{title: w.t(i18n.ShelfActionUnshelve), icon: icons.Unshelve, disabled: ro, run: func() { w.ws.Unshelve(s.ID, nil, false) }},
		{title: w.t(i18n.ShelfActionPop), icon: icons.Download, disabled: ro, run: func() { w.ws.Unshelve(s.ID, nil, true) }},
		sep(),
		{title: w.t(i18n.ShelfActionDelete), icon: icons.Delete, disabled: ro, run: func() { w.confirmDeleteShelf(s) }},
	}
}

func (w *Window) shelfFileMenu(entryID, filePath string) []item {
	ro := w.readOnly() || w.isSSH()
	return []item{
		{title: w.t(i18n.ShelfMenuPreviewPatch), icon: icons.Diff, run: func() { w.openShelfPatchPreview(entryID, filePath) }},
		sep(),
		{title: w.t(i18n.ShelfMenuUnshelveFile), icon: icons.Unshelve, disabled: ro, run: func() { w.ws.Unshelve(entryID, []string{filePath}, false) }},
		{title: w.t(i18n.ShelfMenuPopFile), icon: icons.Download, disabled: ro, run: func() { w.ws.Unshelve(entryID, []string{filePath}, true) }},
	}
}

func (w *Window) confirmDeleteShelf(s storage.ShelfSummary) {
	if w.guardReadOnly() {
		return
	}
	w.confirm(w.t(i18n.ShelfDeleteConfirmTitle), w.t(i18n.ShelfDeleteConfirmBody, s.Title), w.t(i18n.WorkspaceStashDropButton), func() {
		w.ws.DeleteShelf(s.ID)
	})
}

func (w *Window) openShelfPatchPreview(entryID, filePath string) {
	loading := true
	preview := ""
	var loadErr error
	scroll := &scroller{}

	w.ws.LoadShelfEntry(entryID, func(entry *storage.ShelfEntry, err error) {
		loading, loadErr = false, err
		if err == nil && entry != nil {
			for _, f := range entry.Files {
				if f.Path == filePath {
					preview = f.PreviewText()
					break
				}
			}
		}
	})

	w.openDialog(&dialog{
		title:    w.t(i18n.ShelfPreviewTitle, filePath),
		ok:       w.t(i18n.CommonOK),
		noCancel: true,
		width:    760,
		body: func(f *form) {
			f.custom(320, func(pr ui.Rect) {
				w.p.outline(pr, 6, 1, w.pal.ControlBorder, w.pal.Island)
				inner := inset(pr, 1, 1)
				switch {
				case loading:
					w.p.textCenter(w.t(i18n.ChromeCommonLoading), inner, w.uiFont, regular, w.pal.TextSecond)
					return
				case loadErr != nil:
					msg := strings.ReplaceAll(strings.TrimSpace(w.ws.ErrorText(loadErr)), "\n", "  ")
					w.p.textCenter(msg, inner, w.uiFont, regular, w.pal.Error)
					return
				}
				lines := strings.Split(preview, "\n")
				_, lineH, fs := w.metrics()
				content := float32(len(lines))*lineH + 8
				scroll.clamp(content, inner.Height)
				w.onScrollIn(inner, func(dx, dy float32) { scroll.Y += dy; scroll.clamp(content, inner.Height) })
				w.c.Clip(inner)
				first := max(0, int((scroll.Y-4)/lineH))
				last := min(len(lines), int((scroll.Y+inner.Height)/lineH)+2)
				for i := first; i < last; i++ {
					y := inner.Y + 4 + float32(i)*lineH - scroll.Y
					line := expandLine(lines[i])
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
				w.vbar(idShelfPatchBar, inner, scroll, content)
			})
		},
	})
}

func collectSelectedChangePaths(rows []changeRow) (trackedPaths, untrackedPaths, allDisplay []string) {
	seenTracked := make(map[string]bool)
	seenUntracked := make(map[string]bool)
	seenDisplay := make(map[string]bool)
	for _, r := range rows {
		if r.area == domain.AreaConflicts || r.entry.IsSubmodule() || r.entry.Worktree == 'X' || r.entry.Path == "" {
			continue
		}
		if !seenDisplay[r.entry.Path] {
			seenDisplay[r.entry.Path] = true
			allDisplay = append(allDisplay, r.entry.Path)
		}
		if r.area == domain.AreaUntracked || r.entry.Untracked() {
			if !seenUntracked[r.entry.Path] {
				seenUntracked[r.entry.Path] = true
				untrackedPaths = append(untrackedPaths, r.entry.Path)
			}
		} else {
			if !seenTracked[r.entry.Path] {
				seenTracked[r.entry.Path] = true
				trackedPaths = append(trackedPaths, r.entry.Path)
			}
			if r.entry.OrigPath != "" && !seenTracked[r.entry.OrigPath] {
				seenTracked[r.entry.OrigPath] = true
				trackedPaths = append(trackedPaths, r.entry.OrigPath)
			}
		}
	}
	sort.Strings(allDisplay)
	return trackedPaths, untrackedPaths, allDisplay
}

// openStashPathsDialog opens a partial-path Git Stash dialog for the selected
// Commit tree rows, automatically pre-checking Include Untracked when any
// selected file is unversioned and preventing invalid untracked-only pathspecs.
func (w *Window) openStashPathsDialog(rows []changeRow) {
	if w.guardReadOnly() {
		return
	}
	trackedPaths, untrackedPaths, display := collectSelectedChangePaths(rows)
	if len(display) == 0 {
		return
	}
	msg := text.NewEditor("")
	untracked := len(untrackedPaths) > 0
	keep := false
	effectivePaths := func() []string {
		if untracked {
			return append(append([]string(nil), trackedPaths...), untrackedPaths...)
		}
		return trackedPaths
	}
	w.openDialog(&dialog{
		title: w.t(i18n.ShelfDialogStashSelectedTitle),
		ok:    w.t(i18n.DialogCreateStash),
		width: 480,
		body: func(f *form) {
			f.muted(w.t(i18n.DialogBranchLabel, w.repo().HeadLabel()))
			id := f.field(w.t(i18n.DialogMessage), msg, w.t(i18n.DialogOptional), false)
			f.w.dialog.focus = id
			n := min(len(display), 6)
			f.custom(float32(n)*22+4, func(r ui.Rect) {
				w.p.outline(r, 4, 1, w.pal.ControlBorder, w.pal.ControlBg)
				for i := 0; i < n; i++ {
					rr := rect(r.X+8, r.Y+2+float32(i)*22, r.Width-16, 22)
					w.p.iconIn(fileIcon(display[i]), rect(rr.X, rr.Y, 16, 22))
					w.p.text(display[i], rect(rr.X+22, rr.Y, rr.Width-22, 22), w.uiFont, regular, w.pal.Text)
				}
			})
			if len(display) > n {
				f.muted(w.t(i18n.WorkspaceLabelAndMore, len(display)-n))
			}
			f.gap(6)
			if len(untrackedPaths) > 0 {
				f.check(w.t(i18n.DialogIncludeUntracked), &untracked)
			}
			f.check(w.t(i18n.DialogKeepStaged), &keep)
		},
		okDisabled: func() bool { return len(effectivePaths()) == 0 },
		onOK: func() bool {
			w.ws.StashPushPaths(strings.TrimSpace(msg.String()), untracked, keep, effectivePaths())
			return true
		},
	})
}

// openShelveDialog shelves the selected rows (or all working-copy changes when
// rows is empty) into Viff's local patch-backed ShelfStore.
func (w *Window) openShelveDialog(rows []changeRow) {
	if w.guardReadOnly() {
		return
	}
	var paths []string
	var display []string
	if len(rows) > 0 {
		tracked, untracked, disp := collectSelectedChangePaths(rows)
		paths = append(tracked, untracked...)
		display = disp
		if len(display) == 0 {
			return
		}
	} else if rs := w.repo(); rs != nil {
		for _, e := range rs.Status.Entries {
			if !e.Ignored() && !e.Conflicted() && !e.IsSubmodule() && e.Worktree != 'X' {
				display = append(display, e.Path)
			}
		}
		sort.Strings(display)
		if len(display) == 0 {
			return
		}
	}

	defaultTitle := strings.TrimSpace(w.cm.msg.String())
	if i := strings.IndexByte(defaultTitle, '\n'); i >= 0 {
		defaultTitle = strings.TrimSpace(defaultTitle[:i])
	}
	titleEd := text.NewEditor(defaultTitle)
	keepWorking := false

	w.openDialog(&dialog{
		title: w.t(i18n.ShelfDialogShelveTitle),
		ok:    w.t(i18n.ShelfDialogShelveOK),
		width: 480,
		body: func(f *form) {
			f.muted(w.pluralT(len(display), i18n.ShelfDialogFilesSummaryOne, i18n.ShelfDialogFilesSummaryMany))
			id := f.field(w.t(i18n.DialogMessage), titleEd, w.t(i18n.DialogOptional), false)
			f.w.dialog.focus = id
			n := min(len(display), 6)
			f.custom(float32(n)*22+4, func(r ui.Rect) {
				w.p.outline(r, 4, 1, w.pal.ControlBorder, w.pal.ControlBg)
				for i := 0; i < n; i++ {
					rr := rect(r.X+8, r.Y+2+float32(i)*22, r.Width-16, 22)
					w.p.iconIn(fileIcon(display[i]), rect(rr.X, rr.Y, 16, 22))
					w.p.text(display[i], rect(rr.X+22, rr.Y, rr.Width-22, 22), w.uiFont, regular, w.pal.Text)
				}
			})
			if len(display) > n {
				f.muted(w.t(i18n.WorkspaceLabelAndMore, len(display)-n))
			}
			f.gap(6)
			f.check(w.t(i18n.ShelfDialogShelveKeepWorking), &keepWorking)
		},
		onOK: func() bool {
			w.ws.Shelve(strings.TrimSpace(titleEd.String()), paths, keepWorking)
			return true
		},
	})
}
