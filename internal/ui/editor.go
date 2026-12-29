package viffui

import (
	"path"
	"strings"
	"time"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/platform"
	"viff/internal/ui/diffmodel"
	"viff/internal/ui/icons"
)

// editorView is the editor island: tabs of diffs.
type editorView struct {
	tabs   []*diffTab
	active int
	seq    uint64
}

// diffTab is one open diff.
type diffTab struct {
	src      vapp.DiffSource
	preview  bool
	res      *vapp.DiffResult
	err      error
	loading  bool
	seq      uint64
	statusAt time.Time

	y, yOld                   float32 // vertical scroll in pixels (new side; old side when unsynced)
	x                         float32
	split                     float32 // left pane fraction; zero selects the default half width
	collapse                  bool    // fold unchanged stretches, from the DiffCollapse setting
	folds                     []foldRange
	expanded                  map[int]bool
	foldOld, foldNew, foldUni foldedLines
	cur                       int
	// pendingLine, when positive, asks the next paint of the file view to
	// reveal that 1-based line. openRepoFileAt sets it for a search hit.
	pendingLine int
	selOld      map[int]bool
	selNew      map[int]bool
	anchor      int

	oldDisp, newDisp   []string
	oldSyn, newSyn     [][]span
	oldBlk, newBlk     []int32
	movedOld, movedNew []bool
	unified            []uline
	unifDisp           []string // display text of each unified row, indexed like unified
	maxCells           int

	searchOpen bool
	search     *text.Editor
	hits       []searchHit
	hitIdx     int
	hitQuery   string

	conflictBlock int
	busy          bool
	showBase      bool
	baseRatio     float32 // fraction of the conflict body height for Base; zero defaults to 0.30

	// Decoded pictures of an image diff, kept per tab so a repaint does not
	// decode again.
	picOld, picNew       *ui.Bitmap
	picOldErr, picNewErr string
	imgMode              uint8
	imgSwipe             float32
	imgAlpha             float32
	imgSwipeSet          bool
	imgAlphaSet          bool
	picDiff              *ui.Bitmap
	picDiffDark          bool
	picDiffChanged       int
	picDiffTotal         int
	picOnion             *ui.Bitmap
	picOnionStep         int

	// File view annotations (Git blame).
	annotate  bool
	blame     *domain.Blame
	blameErr  error
	blameSeq  uint64
	blameRank []int
	blameN    int

	// textSel is the read-only file view's text selection (selection.go). It
	// is meaningful only when src.View and edit is nil.
	textSel     textSel
	filePreview *filePreview
	source      bool

	// edit is the in-app editor state while the tab edits its working-tree
	// file (fileedit.go); nil means the read-only viewer.
	edit *fileEdit
	// cedit is the editable Result pane of a conflict tab (conflictedit.go);
	// nil means the read-only three-pane view or a conflict that cannot be
	// edited in place.
	cedit *conflictEdit
	// editOK is the content half of canEdit, computed once per load so the
	// toolbar does not scan the file on every paint. Conflicts are checked
	// live in canEdit because they change with the status.
	editOK bool
	// reenterEdit asks loadTab to switch back to the editor once a reload
	// requested by Reload has landed.
	reenterEdit bool

	// The right edge's caches, filled once per load by prepareTab. marks hold
	// one entry per changed stretch; codeMap holds the file viewer's character
	// columns and codemapImg the bitmap rasterized from them. The code map is a
	// file-view feature: a diff already shows its changes through the marks.
	marksNew, marksOld, marksUni []miniMark
	codeMap                      []codemapLine
	codemapImg                   *codemapImage
}

// uline is one row of the unified view.
type uline struct {
	old, new int // line indexes, -1 when absent
	block    int // -1 for unchanged
}

type searchHit struct {
	line       int
	start, end int // byte offsets in the display line
}

func (v *editorView) reset() {
	v.tabs = nil
	v.active = 0
}

// activate switches to tab i, dropping text selections: a selection belongs to
// the visit, not to the tab, so it does not reappear when the reader comes back.
func (v *editorView) activate(i int) {
	if i < 0 || i >= len(v.tabs) {
		return
	}
	for _, t := range v.tabs {
		t.clearTextSel()
	}
	v.active = i
}

func (v *editorView) cur() *diffTab {
	if v.active >= 0 && v.active < len(v.tabs) {
		return v.tabs[v.active]
	}
	return nil
}

func (t *diffTab) title() string {
	if t.src.AdHoc && t.src.AdHocTitle != "" {
		return t.src.AdHocTitle
	}
	name := domain.FileName(t.src.Path)
	if t.src.View && t.src.Commit != "" {
		name += " (" + domain.ShortHash(t.src.Commit) + ")"
	}
	if t.edit != nil && t.edit.dirty || t.cedit != nil && t.cedit.dirty {
		name += " *"
	}
	return name
}

// showDiff opens a source in the preview tab, or in a pinned tab.
func (w *Window) showDiff(src vapp.DiffSource, pin bool) {
	v := &w.ed
	key := src.Key()
	for i, t := range v.tabs {
		if t.src.Key() == key {
			v.activate(i)
			if pin {
				t.preview = false
			}
			if src.AdHoc {
				t.src = src
				w.loadTab(t)
				return
			}
			if t.res == nil && !t.loading {
				w.loadTab(t)
			}
			return
		}
	}
	t := &diffTab{src: src, preview: !pin, selOld: map[int]bool{}, selNew: map[int]bool{}, search: text.NewEditor(""), anchor: -1}
	for i, o := range v.tabs {
		if o.preview {
			if o.dirtyBuffer() {
				// The preview holds unsaved text: keep it as a pinned tab and
				// open the new source beside it instead of replacing it.
				o.preview = false
				continue
			}
			// The replaced preview's native input must not be kept alive by the
			// input cache (the text field ID is shared with the new tab).
			if o.edit != nil {
				w.clearEditInput()
			}
			if o.cedit != nil {
				w.clearConflictInput()
			}
			v.tabs[i] = t
			v.activate(i)
			w.loadTab(t)
			return
		}
	}
	v.tabs = append(v.tabs, t)
	v.activate(len(v.tabs) - 1)
	w.loadTab(t)
}

// showDiffInNewTab opens a source in a new pinned tab without touching the
// current one. showDiff would reuse an existing tab with the same key and
// replace the preview tab, which is exactly the tab a reader is looking at
// when they jump to a file's source; this keeps that tab and adds the file
// beside it.
func (w *Window) showDiffInNewTab(src vapp.DiffSource) *diffTab {
	// A single-version view has one editable buffer: a second tab for the same
	// path would let two editors race the same file, and the hash check would
	// make the loser fail with only Reload as recovery. Reuse the open tab.
	if src.View {
		key := src.Key()
		for i, t := range w.ed.tabs {
			if t.src.Key() != key {
				continue
			}
			t.preview = false
			w.ed.activate(i)
			if t.res == nil && !t.loading {
				w.loadTab(t)
			}
			return t
		}
	}
	t := &diffTab{src: src, selOld: map[int]bool{}, selNew: map[int]bool{}, search: text.NewEditor(""), anchor: -1}
	w.ed.tabs = append(w.ed.tabs, t)
	w.ed.activate(len(w.ed.tabs) - 1)
	w.loadTab(t)
	return t
}

func (w *Window) closeTab(i int) {
	v := &w.ed
	if i < 0 || i >= len(v.tabs) {
		return
	}
	// Drop the decoded pictures and the editor before the tab leaves the slice:
	// one image diff can hold 16 MiB per side, and a dirty editor holds its own
	// copy of the file text.
	v.tabs[i].picOld, v.tabs[i].picNew = nil, nil
	v.tabs[i].picDiff, v.tabs[i].picOnion = nil, nil
	if v.tabs[i].edit != nil {
		w.clearEditInput()
	}
	if v.tabs[i].cedit != nil {
		w.clearConflictInput()
	}
	v.tabs[i].edit = nil
	v.tabs[i].cedit = nil
	delete(conflictCache, v.tabs[i])
	v.tabs = append(v.tabs[:i], v.tabs[i+1:]...)
	if v.active >= len(v.tabs) {
		v.active = len(v.tabs) - 1
	} else if v.active > i {
		v.active--
	}
	if v.active < 0 {
		v.active = 0
	}
	for _, t := range v.tabs {
		t.clearTextSel()
	}
}

func (w *Window) whitespace() domain.WhitespaceMode {
	return domain.WhitespaceMode(w.ws.Settings.DiffWhitespace)
}

// loadTab (re)loads a tab's diff, keeping its scroll position and dropping any
// text selection, which would index text that is about to change.
func (w *Window) loadTab(t *diffTab) {
	t.clearTextSel()
	w.ed.seq++
	seq := w.ed.seq
	t.seq = seq
	t.loading = true
	if rs := w.repo(); rs != nil {
		t.statusAt = rs.StatusTime
	}
	w.ws.LoadDiff(t.src, w.whitespace(), func(res *vapp.DiffResult, err error) {
		if t.seq != seq {
			return
		}
		t.loading = false
		t.err = err
		if err != nil {
			t.reenterEdit = false
			return
		}
		first := t.res == nil
		t.picOld, t.picNew = nil, nil
		t.picDiff, t.picOnion = nil, nil
		t.picDiffChanged, t.picDiffTotal = 0, 0
		t.picOnionStep = -1
		t.picOldErr, t.picNewErr = "", ""
		t.res = res
		w.prepareTab(t)
		if t.edit != nil {
			// A reload that lands while the tab is editing (the user pressed
			// ⌘E again before it finished) must not leave the disk rows under
			// the existing buffer; the next sync rebuilds from the editor.
			t.edit.synced = false
		}
		if res.Conflict != nil {
			created := t.cedit == nil
			w.syncConflictEdit(t)
			if created && t.cedit != nil && t == w.ed.cur() {
				// The Result pane is the working surface of this tab; put the
				// keyboard there as soon as the first load lands.
				w.focusNext = idConflictText
			}
		} else if t.cedit != nil {
			t.cedit = nil
			w.clearConflictInput()
		}
		if first {
			t.cur = -1
			if len(res.Blocks) > 0 {
				t.cur = 0
				w.scrollToBlock(t, 0)
			}
		} else if t.cur >= len(res.Blocks) {
			t.cur = len(res.Blocks) - 1
		}
		clear(t.selOld)
		clear(t.selNew)
		t.clearTextSel() // the display lines this selection indexed are gone
		t.hitQuery = "\x00"
		if t.reenterEdit {
			t.reenterEdit = false
			w.enterEdit(t)
		}
	})
}

// prepareTab derives the display lines, syntax and block maps.
func (w *Window) prepareTab(t *diffTab) {
	res := t.res
	oldLines, newLines := res.Old.Lines, res.New.Lines
	if res.Conflict != nil {
		oldLines = res.Conflict.Current.Lines
		newLines = nil
	}
	t.expanded = nil
	t.collapse = w.ws.Settings.DiffCollapse
	t.editOK = editableContent(t)
	t.prepareFilePreview()
	t.oldDisp = expandAll(oldLines)
	t.newDisp = expandAll(newLines)
	oldHighlightPath := t.src.Path
	if t.src.OldPath != "" {
		oldHighlightPath = t.src.OldPath
	}
	t.oldSyn = highlight(oldHighlightPath, t.oldDisp)
	t.newSyn = highlight(t.src.Path, t.newDisp)
	t.movedOld, t.movedNew = nil, nil
	if res.Conflict == nil && !t.src.View {
		t.movedOld, t.movedNew = diffmodel.DetectMovedLines(oldLines, newLines, res.Blocks)
	}
	t.maxCells = 0
	for _, l := range t.oldDisp {
		t.maxCells = max(t.maxCells, displayCells(l))
	}
	for _, l := range t.newDisp {
		t.maxCells = max(t.maxCells, displayCells(l))
	}
	t.oldBlk = blockMap(len(t.oldDisp), res.Blocks, true)
	t.newBlk = blockMap(len(t.newDisp), res.Blocks, false)
	// Both right-edge caches are filled here, once per load, so a repaint only
	// scales and draws them. Each is skipped while its part is off.
	s := w.ws.Settings
	t.marksOld, t.marksNew, t.marksUni = nil, nil, nil
	t.codeMap, t.codemapImg = nil, nil
	if s.DiffMarks {
		t.marksOld = buildMarks(t.oldBlk, res.Blocks)
		t.marksNew = buildMarks(t.newBlk, res.Blocks)
	}
	t.unified = t.unified[:0]
	o, n := 0, 0
	for bi, b := range res.Blocks {
		for o < min(b.OldStart, len(oldLines)) && n < min(b.NewStart, len(newLines)) {
			t.unified = append(t.unified, uline{old: o, new: n, block: -1})
			o++
			n++
		}
		for k := b.OldStart; k < min(b.OldEnd, len(oldLines)); k++ {
			t.unified = append(t.unified, uline{old: k, new: -1, block: bi})
		}
		for k := b.NewStart; k < min(b.NewEnd, len(newLines)); k++ {
			t.unified = append(t.unified, uline{old: -1, new: k, block: bi})
		}
		o, n = max(o, b.OldEnd), max(n, b.NewEnd)
	}
	for o < len(oldLines) && n < len(newLines) {
		t.unified = append(t.unified, uline{old: o, new: n, block: -1})
		o++
		n++
	}
	for ; n < len(newLines); n++ {
		t.unified = append(t.unified, uline{old: -1, new: n, block: -1})
	}
	for ; o < len(oldLines); o++ {
		t.unified = append(t.unified, uline{old: o, new: -1, block: -1})
	}
	// The unified view's selectable text, indexed like t.unified: context rows
	// appear once and copy their shared content; rows outside both files copy "".
	t.unifDisp = make([]string, len(t.unified))
	for i, u := range t.unified {
		switch {
		case u.new >= 0 && (u.old < 0 || u.block < 0):
			t.unifDisp[i] = t.newDisp[u.new]
		case u.old >= 0:
			t.unifDisp[i] = t.oldDisp[u.old]
		}
	}
	// The unified viewer's caches are collected from the interleaved rows. They
	// are built whenever their part of the right edge is on, not only while the
	// unified viewer happens to be the active mode: switching modes must not
	// need a rebuild, and a tab opened in one mode must still have them when the
	// reader switches to the other.
	if w.ws.Settings.DiffMarks {
		t.marksUni = buildMarksUnified(t)
	}
	t.rebuildFolds()
	if w.ws.Settings.DiffCodemap && t.src.View {
		// The map belongs to the file viewer, which shows one version of the
		// file, so its shape comes from that side alone.
		t.codeMap = buildCodemap(t.newDisp, t.newSyn)
	}
}

func expandAll(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = expandLine(l)
	}
	return out
}

func blockMap(n int, blocks []domain.Block, old bool) []int32 {
	m := make([]int32, n)
	for i := range m {
		m[i] = -1
	}
	for bi, b := range blocks {
		s, e := b.NewStart, b.NewEnd
		if old {
			s, e = b.OldStart, b.OldEnd
		}
		for k := s; k < min(e, n); k++ {
			m[k] = int32(bi)
		}
	}
	return m
}

// refreshTabs reloads working-tree diffs after the status changed.
func (w *Window) refreshTabs() {
	rs := w.repo()
	if rs == nil {
		return
	}
	v := &w.ed
	for i := len(v.tabs) - 1; i >= 0; i-- {
		t := v.tabs[i]
		if t.edit != nil {
			// An open editor buffer is the user's text, not the status's. A
			// save re-reads the file itself and refuses an external change;
			// Reload is the explicit way to take the new disk contents.
			continue
		}
		if t.cedit != nil && (t.cedit.saving || t.cedit.changed()) {
			// Same rule for the conflict Result pane: never reload over text
			// the user typed. A clean buffer follows the disk.
			continue
		}
		live := t.src.Working || (t.src.View && t.src.Commit == "") || (t.src.AdHoc && t.src.Commit == "")
		if !live || t.loading || !t.statusAt.Before(rs.StatusTime) {
			continue
		}
		if t.src.AdHoc {
			w.loadTab(t)
			continue
		}
		if t.src.View {
			w.loadTab(t)
			if t.annotate {
				w.loadBlame(t)
			}
			continue
		}
		if t.preview && !inArea(rs.Entries(t.src.Area), t.src.Path) {
			// The file left this area (staged, committed or rolled back):
			// a preview follows the selection, so it closes like IntelliJ's.
			w.after(func() { w.closeTabOf(t) })
			continue
		}
		w.loadTab(t)
	}
}

// ---- painting -------------------------------------------------------------------

func (w *Window) paintEditor(r ui.Rect) {
	w.island(r)
	w.refreshTabs()
	v := &w.ed
	if len(v.tabs) == 0 {
		w.paintEditorEmpty(r)
		return
	}
	tabs := splitTop(&r, tabsH)
	w.paintTabs(tabs)
	w.p.hline(r.X, r.Y, r.Width, w.pal.Border)
	r.Y++
	r.Height--
	t := v.cur()
	if t == nil {
		return
	}
	switch {
	case t.err != nil:
		w.paintCentered(r, w.t(i18n.WorkspaceErrorCannotShowDiff), w.ws.ErrorText(t.err), w.pal.Error)
	case t.res == nil:
		if t.loading {
			w.paintCentered(r, w.t(i18n.WorkspaceStateLoading), "", w.pal.TextSecond)
		}
	case t.res.Conflict != nil:
		w.paintConflict(t, r)
	case t.src.View:
		w.paintFileView(t, r)
	default:
		w.paintDiff(t, r)
	}
}

func (w *Window) paintCentered(r ui.Rect, title, body string, c ui.Color) {
	y := r.Y + r.Height*0.4
	w.p.textCenter(title, rect(r.X, y, r.Width, 22), w.uiFont, semibold, c)
	if body != "" {
		lines := w.c.WrapLines(nil, body, w.uiFont, regular, min(r.Width-40, 560), 6)
		for i, l := range lines {
			w.p.textCenter(l, rect(r.X, y+26+float32(i)*20, r.Width, 20), w.uiFont, regular, w.pal.TextSecond)
		}
	}
}

func (w *Window) paintTabs(r ui.Rect) {
	v := &w.ed
	x := r.X + 8
	for i, t := range v.tabs {
		id := scTabs.At(i)
		cid := scTabClose.At(i)
		if t.edit != nil {
			// The tab bar is painted before the file body; sync the dirty flag
			// here so this frame's title already carries the marker.
			t.edit.sync(t)
		}
		if t.cedit != nil {
			t.cedit.refresh()
		}
		name := t.title()
		tw := w.p.width(name, w.uiFont, regular)
		width := 8 + 16 + 6 + tw + 6 + 18 + 6
		tr := rect(x, r.Y+(r.Height-30)/2, width, 30)
		if right(tr) > right(r)-8 {
			break
		}
		active := i == v.active
		switch {
		case active:
			w.p.outline(tr, 6, 1, w.pal.TabSelectedBorder, w.pal.TabSelected)
		case w.hovered(id) || w.hovered(cid):
			w.p.round(tr, 6, w.pal.ToolHover)
		}
		w.p.iconIn(fileIcon(t.src.Path), rect(tr.X+8, tr.Y, 16, tr.Height))
		fg := w.statusColor(t.src.Kind)
		if !t.src.Working {
			fg = w.pal.Text
		}
		w.p.text(name, rect(tr.X+30, tr.Y, tw+2, tr.Height), w.uiFont, regular, fg)
		if t.preview {
			// IntelliJ shows the preview tab in italics; Viff underlines the
			// name faintly instead (the UI font has no italic face here).
			w.p.hline(tr.X+30, tr.Y+tr.Height-8, tw, w.pal.TextDisable)
		}
		w.c.HitWithOptions(id, tr, t.src.Path, ui.HitOptions{Role: ui.RoleTab, Selected: active, SkipFocus: true})
		w.tip(id, w.tabTip(t))
		cr := rect(right(tr)-24, tr.Y+(tr.Height-18)/2, 18, 18)
		if active || w.hovered(id) || w.hovered(cid) {
			if w.hovered(cid) {
				w.p.round(cr, 4, w.pal.ToolHover)
			}
			w.p.iconIn(icons.CloseSmall, cr)
		}
		w.c.HitWithOptions(cid, cr, w.t(i18n.WorkspaceButtonClose), ui.HitOptions{Role: ui.RoleButton, SkipFocus: true})
		if w.c.Clicked(cid) {
			i := i
			w.after(func() { w.requestCloseTab(i) })
		} else if w.c.Clicked(id) {
			i := i
			w.after(func() { v.activate(i) })
		}
		w.onDouble(id, func() { t.preview = false })
		w.onContext(id, func(x, y float32) {
			i := i
			w.openMenu(x, y, []item{
				{title: w.t(i18n.WorkspaceButtonClose), shortcut: "⌘W", run: func() { w.requestCloseTab(i) }},
				{title: w.t(i18n.WorkspaceMenuCloseOtherTabs), run: func() {
					w.confirmDiscardOtherEdits(t, func() {
						for _, o := range v.tabs {
							if o == t {
								continue
							}
							if o.edit != nil {
								w.clearEditInput()
							}
							if o.cedit != nil {
								w.clearConflictInput()
							}
							o.edit, o.cedit = nil, nil
						}
						v.tabs = []*diffTab{t}
						t.clearTextSel()
						v.active = 0
					})
				}},
				{title: w.t(i18n.WorkspaceMenuCloseAllTabs), run: func() {
					w.confirmDiscardEdits(func() {
						w.clearEditInput()
						v.reset()
					})
				}},
				sep(),
				{title: w.t(i18n.WorkspaceMenuKeepTabOpen), disabled: !t.preview, run: func() { t.preview = false }},
				{title: w.t(i18n.WorkspaceActionCopyPath), icon: icons.Copy, run: func() { w.copyText(w.repoPath(t.src.Path)) }},
			})
		})
		x = right(tr) + 4
	}
}

func (w *Window) tabTip(t *diffTab) string {
	if t.src.AdHoc {
		if t.src.ClipboardText != nil {
			left := t.src.Path
			if t.src.Commit != "" {
				left += " @ " + domain.ShortHash(t.src.Commit)
			}
			return left + " ↔ " + w.t(i18n.CompareLabelClipboard)
		}
		return t.src.OldPath + " ↔ " + t.src.Path
	}
	s := t.src.Path
	if t.src.Working {
		return s + " (" + strings.ToLower(w.areaTitle(t.src.Area)) + ")"
	}
	if t.src.Commit == "" {
		return s
	}
	return s + " @ " + domain.ShortHash(t.src.Commit)
}

// paintEditorEmpty shows the editor's empty-state hints like IntelliJ.
func (w *Window) paintEditorEmpty(r ui.Rect) {
	hints := [][2]string{
		{w.t(i18n.PaletteTitle), w.actionGlyph(actCommandPalette)},
		{w.t(i18n.WorkspaceHintProject), w.actionGlyph(actToggleProject)},
		{w.t(i18n.WorkspacePanelCommit), w.actionGlyph(actCommit)},
	}
	// The shortcut list is the only place that names Push to a user who has not
	// scrolled the toolbar, so it follows the same capability as the button.
	if w.ws.Caps.SeparatePush {
		hints = append(hints, [2]string{w.t(i18n.WorkspaceHintPush), w.actionGlyph(actPush)})
	}
	hints = append(hints,
		[2]string{w.t(i18n.WorkspaceHintUpdateProject), w.actionGlyph(actUpdateProject)},
		[2]string{w.t(i18n.WorkspaceHintBranches), "⌥⇧`"},
		[2]string{w.t(i18n.WorkspaceHintOpenFile), w.actionGlyph(actQuickOpen)},
		[2]string{w.t(i18n.WorkspaceHintDiffSelection), w.actionGlyph(actShowDiff)},
	)
	rs := w.repo()
	if len(rs.Remotes) == 0 {
		hints = [][2]string{
			{w.t(i18n.PaletteTitle), w.actionGlyph(actCommandPalette)},
			{w.t(i18n.WorkspaceHintProject), w.actionGlyph(actToggleProject)},
			{w.t(i18n.WorkspacePanelCommit), w.actionGlyph(actCommit)},
			{w.t(i18n.WorkspaceHintBranches), "⌥⇧`"},
			{w.t(i18n.WorkspaceHintOpenFile), w.actionGlyph(actQuickOpen)},
			{w.t(i18n.WorkspaceHintDiffSelection), w.actionGlyph(actShowDiff)},
		}
	}
	lineH := float32(30)
	total := float32(len(hints)) * lineH
	y := r.Y + (r.Height-total)/2 - 20
	cx := r.X + r.Width/2
	for _, h := range hints {
		lw := w.p.width(h[0], w.uiFont, regular)
		w.p.text(h[0], rect(cx-lw-6, y, lw+2, lineH), w.uiFont, regular, w.pal.TextSecond)
		w.p.text(kbdHint(h[1]), rect(cx+6, y, 200, lineH), w.uiFont, regular, w.pal.Link)
		y += lineH
	}
	w.p.textCenter(w.t(i18n.WorkspaceEmptyEditorHint), rect(r.X, y+14, r.Width, 22), w.uiSmall, regular, w.pal.TextDisable)
}

// ---- file icons ----------------------------------------------------------------

func fileIcon(p string) icons.Pair {
	base := strings.ToLower(path.Base(p))
	switch base {
	case ".gitignore", ".gitattributes", ".gitmodules":
		return icons.Gitignore
	case "dockerfile", "docker-compose.yml", "docker-compose.yaml", ".dockerignore":
		return icons.Docker
	case ".editorconfig":
		return icons.EditorConfig
	case "build.gradle", "settings.gradle", "build.gradle.kts", "settings.gradle.kts":
		return icons.Gradle
	case "manifest.mf":
		return icons.Manifest
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".java":
		return icons.Java
	case ".js", ".mjs", ".cjs", ".jsx":
		return icons.JavaScript
	case ".ts", ".tsx":
		return icons.TypeScript
	case ".json", ".jsonc", ".json5":
		return icons.Json
	case ".md", ".markdown":
		return icons.Markdown
	case ".xml", ".plist", ".iml":
		return icons.Xml
	case ".yml", ".yaml":
		return icons.Yaml
	case ".toml":
		return icons.Toml
	case ".html", ".htm":
		return icons.Html
	case ".css", ".scss", ".less":
		return icons.Css
	case ".sql":
		return icons.Sql
	case ".sh", ".bash", ".zsh", ".fish":
		return icons.Shell
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico", ".bmp":
		return icons.Image
	case ".gradle", ".kts":
		return icons.Gradle
	case ".groovy":
		return icons.Groovy
	case ".c", ".h":
		return icons.C
	case ".cpp", ".cc", ".cxx", ".hpp":
		return icons.Cpp
	case ".cs":
		return icons.Csharp
	case ".swift":
		return icons.SwiftLang
	case ".vue":
		return icons.Vue
	case ".graphql", ".gql":
		return icons.Graphql
	case ".csv", ".tsv":
		return icons.Csv
	case ".pl", ".pm":
		return icons.Perl
	case ".properties", ".ini", ".cfg", ".conf", ".env":
		return icons.Properties
	case ".patch", ".diff":
		return icons.Patch
	case ".zip", ".jar", ".tar", ".gz", ".tgz", ".7z", ".rar":
		return icons.Archive
	case ".txt", ".log", ".rst":
		return icons.Text
	case ".bin", ".exe", ".dll", ".so", ".dylib", ".class", ".o", ".a", ".pdf":
		return icons.BinaryData
	}
	return icons.Text
}

// openExternal opens a working-tree file in the configured editor.
func (w *Window) openExternal(rel string, line int) {
	rs := w.repo()
	if rs == nil {
		return
	}
	if rs.Repo.IsSSH() {
		w.ws.Notify(vapp.NoticeInfo, w.t(i18n.ChromeStatusReadOnly), w.t(i18n.WorkspaceTipReadOnly))
		return
	}
	full := path.Join(rs.Repo.Root, rel)
	if err := platform.OpenWith(w.ws.Settings.ExternalEditor, full, line); err != nil {
		w.ws.NotifyError("Cannot open "+domain.FileName(rel), err)
	}
}

func inArea(entries []domain.StatusEntry, p string) bool {
	for _, e := range entries {
		if e.Path == p {
			return true
		}
	}
	return false
}

func (w *Window) closeTabOf(t *diffTab) {
	if t.dirtyBuffer() {
		// A preview that became an editor keeps its buffer: pin it instead of
		// following the next selection.
		t.preview = false
		return
	}
	for i, o := range w.ed.tabs {
		if o == t {
			w.closeTab(i)
			return
		}
	}
}
