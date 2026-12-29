package viffui

import (
	"context"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"viff/internal/ai"
	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/ui/icons"
)

// commitView is the Commit tool window's view state.
type commitView struct {
	msg          *text.Editor
	layout       components.TextareaLayout
	amend        bool
	saved        string // the message typed before Amend loaded HEAD's
	loaded       string // HEAD's message as loaded for Amend
	signOff      bool
	noVerify     bool
	collapsed    map[string]bool
	sel          map[string]bool
	anchor       string
	cursor       string
	scroll       scroller
	rows         []changeRow
	msgH         float32
	msgCollapsed bool
	aiBusy       bool
	spotBusy     bool
	spotCancel   context.CancelFunc
	spotSeq      uint64
	aiLast       string // last generated message, so a rerun asks for other wording
	// aiRect is where the AI button was last painted. The confirmation bubble
	// opens just above it, so the anchor is the button the user actually
	// clicked rather than a fixed guess at its position.
	aiRect   ui.Rect
	spotRect ui.Rect
	// listID filters the changes tree by change list. "" shows every list,
	// which keeps the historical behavior; any other value is the selected
	// list's ID.
	listID string
}

// changeRow is one row of the staging tree.
type changeRow struct {
	key   string
	area  domain.Area
	kind  int // rowGroup, rowDir, rowFile
	dir   string
	label string
	entry domain.StatusEntry
	count int
	depth int
	// files are the selection keys a group or directory row covers. They are
	// kept even while the row is collapsed, so its checkbox can still toggle
	// files that have no row of their own.
	files []string
}

const (
	rowGroup = iota
	rowDir
	rowFile
)

// Space above the commit buttons: the scope line is always there, an optional
// warning line explains a scope that differs from the index, and Stage
// Selected adds its button. The heights are fixed so the layout can reserve
// them before the change tree is painted.
const (
	commitScopeHintH   = 20
	commitWarningHintH = 20
	commitStageButtonH = 28

	// commitToolbarH is the height of the Commit page's action toolbar.
	commitToolbarH = 34
	// commitMsgMinH is the floor the message editor keeps while the changes
	// tree still has room; a tighter dock squeezes past it (issue #101).
	commitMsgMinH = 60
	// commitAmendRowH covers the Amend row and the padding around it in the
	// bottom section; commitButtonsRowH covers the hint gap, the Commit
	// buttons and the slack below them. Together with the editor height they
	// make up the bottom section, so the dock reserve derives from them.
	commitAmendRowH   = 40
	commitButtonsRowH = 44

	// commitInlinePromptW is the hint width at which the warning and the Stage
	// Selected button share a row. Below it the warning gets its own row, so a
	// narrow Commit panel still shows both.
	commitInlinePromptW = 300
)

// commitScope is what Commit records when files are checked. A checked file is
// committed from its current working-tree content, so the checked set is the
// scope and files outside it are never included.
type commitScope struct {
	// rows are the checked file rows, after directories and groups expand.
	rows []changeRow
	// files is the number of distinct checked files. A rename is one file but
	// contributes two paths.
	files int
	// paths are the literal paths the commit records, sorted. A staged rename
	// contributes its old and new path, so both sides move together.
	paths []string
	// unstaged counts checked files whose working-tree content is not in the
	// index (modified, untracked or deleted).
	unstaged int
	// partial counts checked files with staged and unstaged changes. The
	// commit uses the working-tree version, so their staged version is not
	// kept separately.
	partial int
	// keptStaged counts staged files outside the checked set. They stay staged
	// and out of this commit.
	keptStaged int
	// blocked reports that an operation in progress forbids a partial commit
	// (merge and cherry-pick record MERGE_HEAD/CHERRY_PICK_HEAD).
	blocked bool
	// unversioned counts checked files a backend without an index cannot
	// commit yet. They stay out of the commit; when nothing else is checked,
	// committing the default scope would silently include files the user did
	// not check, so the button is disabled instead.
	unversioned int
}

// hasWarning reports whether the scope differs from the index enough to
// explain it under the scope line.
func (s commitScope) hasWarning() bool {
	return s.blocked || s.unversioned > 0 || s.partial > 0 || s.unstaged > 0 || s.keptStaged > 0
}

// commitBlocked reports that pressing Commit must not run: a merge or
// cherry-pick in progress cannot record a subset, and a selection made only of
// files the backend cannot commit would otherwise fall back to its default
// scope.
func (s commitScope) commitBlocked() bool {
	return s.blocked || (s.unversioned > 0 && s.files == 0)
}

func commitHintHeight(scope commitScope, stage bool, width float32) float32 {
	warn := scope.hasWarning()
	h := float32(commitScopeHintH)
	if warn {
		h += commitWarningHintH
	}
	if stage {
		if warn && width >= commitInlinePromptW {
			// The warning and the button share one row, which keeps the
			// changes tree from losing a row on a narrow Commit panel.
			h += commitStageButtonH - commitWarningHintH
		} else {
			h += commitStageButtonH
		}
	}
	return h
}

var areaOrder = []domain.Area{domain.AreaConflicts, domain.AreaStaged, domain.AreaUnstaged, domain.AreaUntracked}

// areaTitle names the change-tree group a file belongs to.
func (w *Window) areaTitle(a domain.Area) string {
	group := i18n.WorkspaceAreaConflicts
	switch a {
	case domain.AreaStaged:
		group = i18n.WorkspaceAreaStaged
	case domain.AreaUnstaged:
		group = i18n.WorkspaceAreaChanges
	case domain.AreaUntracked:
		group = i18n.WorkspaceAreaUntracked
	}
	return w.t(group)
}

// pluralT fills in n and picks the one or many message the way i18n.Plural
// does; Chinese repeats its single form in both keys.
func (w *Window) pluralT(n int, one, many i18n.Key, args ...any) string {
	key := many
	if n == 1 {
		key = one
	}
	return w.t(key, append([]any{n}, args...)...)
}

func (v *commitView) init() {
	v.msg = text.NewEditor("")
	v.collapsed = map[string]bool{}
	v.sel = map[string]bool{}
	v.msgH = 116
}

func (v *commitView) cancelSpotCheck() {
	if v.spotCancel != nil {
		v.spotCancel()
		v.spotCancel = nil
	}
	v.spotSeq++
	v.spotBusy = false
}

func (v *commitView) reset() {
	v.cancelSpotCheck()
	setText(v.msg, "")
	v.msg.ClearHistory()
	v.amend = false
	v.saved, v.loaded = "", ""
	clear(v.sel)
	clear(v.collapsed)
	v.anchor, v.cursor = "", ""
	v.scroll = scroller{}
	v.listID = ""
}

func rowKey(a domain.Area, p string) string { return string(rune('0'+a)) + ":" + p }

// buildRows flattens the status into tree rows.
func (w *Window) buildRows() {
	v := &w.cm
	v.rows = v.rows[:0]
	tree := w.ws.Settings.CommitTree
	// A backend without a staging area (Subversion) reports every change in
	// the unstaged column, so a "Staged" group would always be empty. Skipping
	// it keeps one list instead of a permanent dead section.
	indexable := w.ws.Caps.Index
	for _, a := range areaOrder {
		if a == domain.AreaStaged && !indexable {
			continue
		}
		entries := w.changeListEntries(a)
		if len(entries) == 0 && a != domain.AreaStaged && a != domain.AreaUnstaged {
			continue
		}
		if len(entries) == 0 && a == domain.AreaStaged {
			continue
		}
		gk := rowKey(a, "")
		v.rows = append(v.rows, changeRow{key: gk, area: a, kind: rowGroup, count: len(entries), files: entryKeys(a, entries)})
		if v.collapsed[gk] {
			continue
		}
		if !tree {
			for _, e := range entries {
				v.rows = append(v.rows, changeRow{key: rowKey(a, e.Path), area: a, kind: rowFile, entry: e, depth: 1})
			}
			continue
		}
		treeRows := buildCompactFileTree(entries, func(e domain.StatusEntry) string { return e.Path }, 1, rowKey(a, ""), v.collapsed)
		for _, r := range treeRows {
			if r.dir {
				covered := make([]string, 0, len(r.indices))
				for _, idx := range r.indices {
					covered = append(covered, rowKey(a, entries[idx].Path))
				}
				v.rows = append(v.rows, changeRow{
					key:   r.key,
					area:  a,
					kind:  rowDir,
					dir:   r.dirPath,
					label: r.label,
					count: r.count,
					depth: r.depth,
					files: covered,
				})
				continue
			}
			v.rows = append(v.rows, changeRow{
				key:   r.key,
				area:  a,
				kind:  rowFile,
				entry: r.item,
				depth: r.depth,
			})
		}
	}
}

func (w *Window) paintCommitWindow(r ui.Rect) {
	w.island(r)
	// Subversion has no stash, so its Stash tab is omitted while Shelf remains
	// available for every writable local checkout.
	tabs := []string{w.t(i18n.WorkspacePanelCommit)}
	stashTab := -1
	shelfTab := -1
	if !w.readOnly() {
		if w.ws.Caps.Stash != nil {
			stashTab = len(tabs)
			tabs = append(tabs, w.t(i18n.WorkspacePanelStash))
		}
		if !w.isSSH() {
			shelfTab = len(tabs)
			tabs = append(tabs, w.t(i18n.ShelfPanelTab))
		}
	}
	if w.readOnly() || w.commitTab < 0 || w.commitTab >= len(tabs) {
		w.commitTab = 0
	}
	content, ax := w.toolHeader(r, idBanner, tabs, w.commitTab, func(i int) { w.commitTab = i })
	ax -= actionSize
	if w.action(idHideCommit, ax, r.Y+(headerH-actionSize)/2, icons.Hide, w.t(i18n.WorkspaceActionHide)+"\t⇧⎋", actOpts{}) {
		w.after(func() { w.commitOpen = false })
	}
	ax -= actionSize + 2
	if w.action(idCommitSplitToggle, ax, r.Y+(headerH-actionSize)/2, icons.SideBySide, w.t(i18n.WorkspaceActionSplitProjectCommit), actOpts{toggled: w.projectCommitSplit()}) {
		w.after(func() { w.setProjectCommitSplit(!w.projectCommitSplit(), false) })
	}
	switch {
	case stashTab >= 0 && w.commitTab == stashTab:
		w.paintStash(content)
		return
	case shelfTab >= 0 && w.commitTab == shelfTab:
		w.paintShelf(content)
		return
	}
	rs := w.repo()
	if rs.Operation.Active() {
		content = w.paintOperationBanner(content)
	}
	// The LFS warning sits below the operation banner: an in-progress merge or
	// rebase is the more urgent state, and both clear once the effective
	// problem is resolved.
	if rs.LFS.NeedsInstall() && !w.readOnly() && !w.isSSH() {
		content = w.paintLFSBanner(content)
	}
	if rs.Repo.IsSSH() {
		content = w.paintRemoteBanner(content)
	}

	// Toolbar.
	tb := splitTop(&content, commitToolbarH)
	x, y := tb.X+8, tb.Y+(tb.Height-actionSize)/2
	if w.action(idCmRefresh, x, y, icons.Refresh, w.t(i18n.WorkspaceActionRefresh), actOpts{}) {
		w.after(w.ws.RefreshManually)
	}
	x += actionSize + 2
	sel := w.selectedEntries()
	if w.action(idCmRollback, x, y, icons.Revert, w.t(i18n.WorkspaceActionRollback)+"\t"+w.actionGlyph(actRollback), actOpts{disabled: w.readOnly() || len(w.rollbackTargets()) == 0}) {
		w.after(w.openRollback)
	}
	x += actionSize + 2
	if w.action(idCmDiff, x, y, icons.Diff, w.t(i18n.WorkspaceActionShowDiff)+"\t"+w.actionGlyph(actShowDiff), actOpts{disabled: len(sel) == 0}) {
		w.after(func() { w.openSelectedDiff(true) })
	}
	x += actionSize + 8
	w.p.vline(x-4, y+5, actionSize-10, w.pal.Separator)
	staged, _, _, _ := rs.Status.Counts()
	// Stage All follows the filter: with a list selected it stages only the
	// files that list shows, never the hidden ones.
	if w.action(idCmStage, x, y, icons.Add, w.t(i18n.WorkspaceActionStageAll), actOpts{disabled: w.readOnly() || w.stageableCount() == 0}) {
		w.after(w.stageAllVisible)
	}
	if w.cm.listID != "" {
		w.tip(idCmStage, w.t(i18n.WorkspaceActionStageAllIn, w.changeListFilterName()))
	}
	x += actionSize + 2
	if w.action(idCmUnstage, x, y, icons.Hide, w.t(i18n.WorkspaceActionUnstageAll), actOpts{disabled: w.readOnly() || staged == 0}) {
		w.after(func() { w.unstageAll() })
	}
	x += actionSize + 8
	w.p.vline(x-4, y+5, actionSize-10, w.pal.Separator)
	if w.action(idCmGroup, x, y, icons.ShowAsTree, w.t(i18n.WorkspaceActionGroupByDirectory), actOpts{toggled: w.ws.Settings.CommitTree}) {
		w.after(func() { w.ws.Settings.CommitTree = !w.ws.Settings.CommitTree; w.saveSettings() })
	}
	x += actionSize + 2
	if w.action(idCmExpand, x, y, icons.ExpandAll, w.t(i18n.WorkspaceActionExpandAll)+"\t⌘+", actOpts{}) {
		w.after(func() { clear(w.cm.collapsed) })
	}
	x += actionSize + 2
	if w.action(idCmCollapse, x, y, icons.CollapseAll, w.t(i18n.WorkspaceActionCollapseAll)+"\t⌘-", actOpts{}) {
		w.after(func() {
			for _, a := range areaOrder {
				w.cm.collapsed[rowKey(a, "")] = true
			}
		})
	}
	x += actionSize + 2
	if w.ws.Caps.Stash != nil {
		if w.action(idCmStash, x, y, icons.Shelve, w.t(i18n.WorkspaceActionStashChanges), actOpts{disabled: w.readOnly() || rs.Status.Clean()}) {
			w.after(w.openStashDialog)
		}
		x += actionSize + 2
	}
	revDone, revTotal := w.ws.WorkingReviewProgress()
	if revTotal > 0 {
		tip := w.t(i18n.ReviewActionNextUnreviewed) + " (" + w.t(i18n.ReviewProgressLabel, revDone, revTotal) + ")"
		if w.action(idCmNextUnreviewed, x, y, icons.Checked, tip, actOpts{toggled: revDone == revTotal}) {
			w.after(func() { w.openNextUnreviewedWorkingFile("") })
		}
		x += actionSize + 2
	}
	if len(rs.ReviewNotes) > 0 {
		nbLabel := w.t(i18n.ReviewBasketButton, len(rs.ReviewNotes))
		nbW := w.p.width(nbLabel, w.uiFont, regular) + 20
		rx := right(tb) - 8
		if rx-nbW > x+4 {
			if w.button(idCmReviewBasket, rect(rx-nbW, tb.Y+(tb.Height-24)/2, nbW, 24), nbLabel, btnBorderless, false) {
				w.after(w.openReviewBasketDialog)
			}
			w.tip(idCmReviewBasket, w.t(i18n.ReviewBasketTip))
		}
	}

	// Change-list bar: the active filter and how many files it shows. It also
	// states that committing is not scoped to the selected list.
	bar := splitTop(&content, w.changeListsBarHeight())
	w.paintChangeListsBar(bar)

	// Rebuild the rows here, before the hint layout reads the selection, and
	// let paintChanges reuse this table instead of building it a second time.
	w.buildRows()
	scope := w.commitScope()
	stagePaths := w.commitStagePaths(scope.rows)
	hintH := commitHintHeight(scope, len(stagePaths) > 0, content.Width-20)
	if w.readOnly() || w.cm.msgCollapsed {
		hintH = 0
	}

	// Message section and buttons at the bottom.
	v := &w.cm
	// The changes tree keeps at least ~110px (a few rows) before the message
	// area grows; a small window shrinks the message down to 60px first.
	msgH := clampF(v.msgH, commitMsgMinH, max(commitMsgMinH, content.Height-commitAmendRowH-commitButtonsRowH-hintH-110))
	if v.msgCollapsed {
		msgH = 0
	}
	bottomH := msgH + commitAmendRowH + hintH + commitButtonsRowH
	if v.msgCollapsed {
		// The message area and the commit buttons fold away with it, leaving
		// just the Amend row and the two small buttons beside it.
		bottomH = commitAmendRowH
	}
	// A short window (or a Git panel dragged tall) can leave the dock less
	// room than the fixed chrome needs. The message area keeps shrinking past
	// its usual floor so the section stays inside the dock; without this the
	// Amend row, the hint and the Commit buttons spill over the Log panel
	// below (issue #101).
	if !v.msgCollapsed && bottomH > content.Height {
		msgH = max(0, msgH-(bottomH-content.Height))
		bottomH = msgH + commitAmendRowH + hintH + commitButtonsRowH
	}
	bottomR := splitBottom(&content, bottomH)
	w.p.hline(bottomR.X, bottomR.Y, bottomR.Width, w.pal.Border)
	if !v.msgCollapsed {
		startH := msgH
		w.splitter(idSplitMessage, rect(bottomR.X, bottomR.Y-3, bottomR.Width, 6), false,
			func() { startH = msgH },
			func(d float32) { v.msgH = clampF(startH-d, commitMsgMinH, max(commitMsgMinH, content.Height+msgH-110)) }, nil)
	}
	w.paintChanges(content)
	w.paintCommitMessage(bottomR, msgH, scope, stagePaths)
}

// paintOperationBanner shows a merge/rebase/cherry-pick in progress.
func (w *Window) paintOperationBanner(r ui.Rect) ui.Rect {
	rs := w.repo()
	op := rs.Operation
	conflicts := len(rs.Entries(domain.AreaConflicts))
	title := w.t(i18n.WorkspaceBannerInProgress, op.Kind.Title())
	detail := ""
	switch op.Kind {
	case domain.OpRebase:
		if op.Onto != "" {
			detail = w.t(i18n.WorkspaceBannerRebasing, op.HeadName, domain.ShortHash(op.Onto))
		}
		if op.Total > 0 {
			detail += " (" + itoa(op.Step) + "/" + itoa(op.Total) + ")"
		}
	case domain.OpMerge:
		detail = w.t(i18n.WorkspaceBannerMerging, rs.HeadLabel())
	case domain.OpCherryPick, domain.OpRevert:
		if op.Incoming != "" {
			detail = domain.ShortHash(op.Incoming) + " " + op.IncomingSubject
		}
	case domain.OpBisect:
		bs := rs.Bisect
		switch {
		case bs.FirstBad != "":
			title = w.t(i18n.BisectBannerFoundTitle, domain.ShortHash(bs.FirstBad))
			detail = bs.FirstBadSubject
		case !bs.ReadyToStep():
			detail = w.t(i18n.BisectBannerWaiting, bs.BadCount, bs.GoodCount)
		default:
			detail = w.t(i18n.BisectBannerTesting, domain.ShortHash(rs.Status.Branch.Head), bs.GoodCount, bs.BadCount)
		}
	}
	if conflicts > 0 {
		detail = strings.TrimSpace(detail + " · " + w.pluralT(conflicts, i18n.WorkspaceCountConflictsOne, i18n.WorkspaceCountConflictsMany))
	}
	h := float32(78)
	if op.Kind == domain.OpBisect && !w.readOnly() && !w.isSSH() {
		availW := max(0, (r.Width-16)-32-8)
		rows := 1
		cx := float32(0)
		for _, lbl := range []string{
			w.t(i18n.BisectButtonGood),
			w.t(i18n.BisectButtonBad),
			w.t(i18n.BisectButtonSkip),
			w.t(i18n.BisectButtonReset),
		} {
			bw := w.buttonWidth(lbl)
			if cx > 0 && cx+bw > availW {
				rows++
				cx = 0
			}
			cx += bw + 6
		}
		h = 46 + float32(rows)*28 + 4
	}
	b := splitTop(&r, h+12)
	br := rect(b.X+8, b.Y+4, b.Width-16, h)
	bg, border := w.pal.Banner, w.pal.BannerBorder
	if conflicts > 0 {
		bg, border = w.pal.BannerWarn, w.pal.BannerWarnBorder
	}
	w.p.outline(br, 8, 1, border, bg)
	icon := icons.Info
	if conflicts > 0 {
		icon = icons.Warning
	}
	w.p.iconIn(icon, rect(br.X+8, br.Y+6, 20, 22))
	w.p.text(title, rect(br.X+32, br.Y+6, br.Width-40, 22), w.uiFont, semibold, w.pal.Text)
	w.p.text(detail, rect(br.X+32, br.Y+26, br.Width-40, 18), w.uiSmall, regular, w.pal.TextMuted)
	bx, by := br.X+32, br.Y+h-34
	if w.readOnly() || (op.Kind == domain.OpBisect && w.isSSH()) {
		return r
	}
	if op.Kind == domain.OpBisect {
		bs := rs.Bisect
		canStep := bs.ReadyToStep() && !w.ws.Busy()
		by = br.Y + 46
		place := func(bw float32) (float32, float32) {
			if bx+bw > right(br)-8 && bx > br.X+32 {
				bx = br.X + 32
				by += 28
			}
			px, py := bx, by
			bx += bw + 6
			return px, py
		}
		for _, btn := range []struct {
			id      ui.ID
			label   string
			kind    btnKind
			verdict domain.BisectVerdict
		}{
			{idCmBisectGood, w.t(i18n.BisectButtonGood), btnDefault, domain.BisectGood},
			{idCmBisectBad, w.t(i18n.BisectButtonBad), btnNormal, domain.BisectBad},
			{idCmBisectSkip, w.t(i18n.BisectButtonSkip), btnNormal, domain.BisectSkip},
		} {
			bw := w.buttonWidth(btn.label)
			px, py := place(bw)
			if w.button(btn.id, rect(px, py, bw, 26), btn.label, btn.kind, !canStep) {
				v := btn.verdict
				w.after(func() { w.ws.BisectMark(v, "") })
			}
		}
		resetLabel := w.t(i18n.BisectButtonReset)
		rw := w.buttonWidth(resetLabel)
		px, py := place(rw)
		if w.button(idCmAbort, rect(px, py, rw, 26), resetLabel, btnNormal, w.ws.Busy()) {
			w.after(w.ws.BisectReset)
		}
		return r
	}
	if op.CanContinue() {
		label := w.t(i18n.WorkspaceButtonContinue)
		bw := w.buttonWidth(label)
		if w.button(idCmContinue, rect(bx, by, bw, 26), label, btnDefault, conflicts > 0) {
			w.after(func() { w.ws.OperationAction("continue") })
		}
		if conflicts > 0 {
			w.tip(idCmContinue, w.t(i18n.WorkspaceTipResolveFirst))
		}
		bx += bw + 8
	}
	if op.CanSkip() {
		label := w.t(i18n.WorkspaceButtonSkip)
		bw := w.buttonWidth(label)
		if w.button(idCmSkip, rect(bx, by, bw, 26), label, btnNormal, false) {
			w.after(func() { w.ws.OperationAction("skip") })
		}
		bx += bw + 8
	}
	if op.CanAbort() {
		label := w.t(i18n.WorkspaceButtonAbort)
		bw := w.buttonWidth(label)
		if w.button(idCmAbort, rect(bx, by, bw, 26), label, btnNormal, false) {
			w.after(func() {
				w.confirm(w.t(i18n.WorkspaceConfirmAbort, op.Kind.Title()), w.t(i18n.WorkspaceConfirmAbortBody, strings.ToLower(op.Kind.Title())), label, func() {
					w.ws.OperationAction("abort")
				})
			})
		}
	}
	return r
}

func (w *Window) paintChanges(r ui.Rect) {
	v := &w.cm
	rs := w.repo()
	w.list(idChangesList, scChangeRows, r, w.t(i18n.WorkspacePanelChanges))
	content := float32(len(v.rows)) * rowH
	v.scroll.clamp(content+8, r.Height)
	w.onScrollIn(r, func(dx, dy float32) { v.scroll.Y += dy; v.scroll.clamp(content+8, r.Height) })
	focused := w.focused(idChangesList)
	w.onKeys(idChangesList, w.changesKey)

	if !rs.StatusLoaded {
		w.p.textCenter(w.t(i18n.WorkspaceStateLoading), r, w.uiFont, regular, w.pal.TextSecond)
		return
	}
	if rs.Status.Clean() && len(v.rows) <= 1 {
		ec := rect(r.X, r.Y+r.Height*0.3, r.Width, 22)
		w.p.textCenter(w.t(i18n.WorkspaceEmptyNoChanges), ec, w.uiFont, regular, w.pal.TextSecond)
		w.p.textCenter(w.t(i18n.WorkspaceEmptyWorkingTreeClean), rect(ec.X, ec.Y+22, ec.Width, 20), w.uiSmall, regular, w.pal.TextDisable)
		return
	}
	w.c.Clip(r)
	y := r.Y + 4 - v.scroll.Y
	for i, row := range v.rows {
		rr := rect(r.X, y, r.Width, rowH)
		y += rowH
		if bottom(rr) < r.Y || rr.Y > bottom(r) {
			continue
		}
		id := scChangeRows.At(i)
		hl := rect(rr.X+6, rr.Y, rr.Width-12, rr.Height)
		selected := v.sel[row.key]
		if selected {
			c := w.pal.SelectionInac
			if focused {
				c = w.pal.Selection
			}
			w.p.round(hl, 4, c)
		} else if w.hovered(id) || w.hovered(scChangeAction.At(i)) {
			w.p.round(hl, 4, w.pal.Hover)
		}
		x := rr.X + 10 + float32(row.depth)*fileIndent
		cbX := x
		x += 22
		switch row.kind {
		case rowGroup, rowDir:
			chev := icons.ChevronDown
			if v.collapsed[row.key] {
				chev = icons.ChevronRight
			}
			w.p.iconIn(chev, rect(x, rr.Y, 16, rowH))
			x += 20
			title := w.areaTitle(row.area)
			if row.kind == rowDir {
				w.p.iconIn(icons.Folder, rect(x, rr.Y, 16, rowH))
				x += 22
				title = row.label
				if title == "" {
					title = row.dir
				}
			}
			tw := w.p.text(title, rect(x, rr.Y, r.Width-x-40, rowH), w.uiFont, regular, w.pal.Text)
			if row.kind == rowGroup {
				w.p.text(w.pluralT(row.count, i18n.WorkspaceCountFilesOne, i18n.WorkspaceCountFilesMany), rect(x+tw+8, rr.Y, 120, rowH), w.uiFont, regular, w.pal.TextSecond)
			} else {
				w.p.text(itoa(row.count), rect(x+tw+8, rr.Y, 60, rowH), w.uiFont, regular, w.pal.TextSecond)
			}
		default:
			e := row.entry
			kind := e.KindIn(row.area)
			reviewed := !e.Conflicted() && w.ws.IsWorkingFileReviewed(e.Path)
			rightPad := float32(40)
			if reviewed {
				rightPad = 60
				w.p.iconIn(icons.GreenCheckmark, rect(right(rr)-44, rr.Y, 16, rowH))
			}
			w.p.iconIn(fileIcon(e.Path), rect(x, rr.Y, 16, rowH))
			x += 22
			name := domain.FileName(e.Path)
			fg := w.statusColor(kind)
			tw := w.p.text(name, rect(x, rr.Y, right(rr)-x-rightPad, rowH), w.uiFont, regular, fg)
			if kind == domain.ChangeDeleted {
				w.p.hline(x, rr.Y+rowH/2, tw, fg)
			}
			hint := domain.DirName(e.Path)
			if w.ws.Settings.CommitTree {
				hint = ""
			}
			if e.OrigPath != "" && (row.area == domain.AreaStaged || kind == domain.ChangeRenamed) {
				hint = "← " + e.OrigPath
			}
			if e.IsSubmodule() {
				hint = strings.TrimSpace(w.t(i18n.WorkspaceLabelSubmodule) + " " + hint)
			}
			if hint != "" {
				hx := x + tw + 8
				w.p.text(w.p.truncateMiddle(hint, w.uiFont, regular, max(0, right(rr)-hx-rightPad)), rect(hx, rr.Y, right(rr)-hx-(rightPad-4), rowH), w.uiFont, regular, w.pal.TextSecond)
			}
		}
		w.c.HitWithOptions(id, hl, w.rowLabel(row), ui.HitOptions{Role: ui.RoleOption, SkipFocus: true, Selected: selected, Expandable: row.kind != rowFile, Expanded: row.kind != rowFile && !v.collapsed[row.key]})
		// The checkbox is painted after the row's hit area, so a click on it
		// toggles the check instead of selecting the row.
		checked := v.sel[row.key]
		if row.kind != rowFile {
			checked = w.changesRowChecked(i)
		}
		if w.checkbox(scChangeChecks.At(i), cbX, rr.Y, rowH, "", checked, w.readOnly()) {
			i := i
			w.after(func() { w.toggleRowCheck(i) })
		}
		w.rowAction(i, row, hl)
		if w.c.Clicked(id) {
			i := i
			w.after(func() { w.clickRow(i) })
		}
		w.onDouble(id, func() { w.activateRow(row) })
		w.onContext(id, func(x, y float32) {
			// Checking a group or directory selects its files, not its row key.
			// Keep those checks (and any other selected files) when opening it.
			if !w.rowChecked(row) {
				clear(v.sel)
				v.sel[row.key] = true
				v.cursor, v.anchor = row.key, row.key
			}
			w.openMenu(x, y, w.changesMenu())
		})
	}
	w.c.Unclip()
	w.vbar(scLogScrollbars.At(1), r, &v.scroll, content+8)
}

func (w *Window) rowLabel(row changeRow) string {
	switch row.kind {
	case rowGroup:
		return w.areaTitle(row.area)
	case rowDir:
		if row.label != "" {
			return row.label
		}
		return row.dir
	}
	return row.entry.Path
}

// entryKeys names the selection keys of the files a group or directory row
// covers.
func entryKeys(a domain.Area, entries []domain.StatusEntry) []string {
	keys := make([]string, 0, len(entries))
	for _, e := range entries {
		keys = append(keys, rowKey(a, e.Path))
	}
	return keys
}

// toggleRowCheck flips one row's checkbox: a file toggles itself, a group takes
// every file in its area, and a directory takes only its own files. The set
// comes from the row, not from the rows below it, so a collapsed row toggles
// files that are not painted.
func (w *Window) toggleRowCheck(i int) {
	v := &w.cm
	if i < 0 || i >= len(v.rows) {
		return
	}
	row := v.rows[i]
	if row.kind == rowFile {
		if v.sel[row.key] {
			delete(v.sel, row.key)
		} else {
			v.sel[row.key] = true
		}
		return
	}
	on := !w.changesRowChecked(i)
	// A row key covers its files through selectedEntries; once the box drives
	// the choice, the file keys are the precise statement and the row key goes.
	delete(v.sel, row.key)
	for _, key := range row.files {
		if on {
			v.sel[key] = true
		} else {
			delete(v.sel, key)
		}
	}
}

// changesRowChecked reports whether the row at i has a filled checkbox.
func (w *Window) changesRowChecked(i int) bool {
	if i < 0 || i >= len(w.cm.rows) {
		return false
	}
	return w.rowChecked(w.cm.rows[i])
}

// rowChecked reports whether every file a row covers is selected, which is what
// fills a group's or directory's checkbox. It takes the row itself so a handler
// painted for one row keeps answering for it after a refresh rebuilds the rows.
func (w *Window) rowChecked(row changeRow) bool {
	if row.kind == rowFile {
		return w.cm.sel[row.key]
	}
	// A selected group or directory row already covers its files, the way a
	// row click selects them; the box must show that state too.
	if w.cm.sel[row.key] {
		return true
	}
	if len(row.files) == 0 {
		return false
	}
	for _, key := range row.files {
		if !w.cm.sel[key] {
			return false
		}
	}
	return true
}

// rowAction paints the hover +/- action at the right of a row.
func (w *Window) rowAction(i int, row changeRow, hl ui.Rect) {
	if w.readOnly() {
		return
	}
	id := scChangeAction.At(i)
	if !(w.hovered(scChangeRows.At(i)) || w.hovered(id)) {
		return
	}
	// Without an index only scheduling is left: `svn add` takes an untracked
	// file under version control, while an already-versioned file is committed
	// as it stands and `svn add` on it fails with E200009. The action is
	// hidden rather than offered and refused.
	if !w.ws.Caps.Index && row.area != domain.AreaUntracked {
		return
	}
	var pair icons.Pair
	var tip string
	switch row.area {
	case domain.AreaStaged:
		pair, tip = icons.Hide, w.t(i18n.WorkspaceMenuUnstage)
	case domain.AreaConflicts:
		return
	default:
		pair, tip = icons.Add, w.t(i18n.WorkspaceMenuStage)
	}
	if row.kind == rowGroup {
		tip = w.t(i18n.WorkspaceActionUnstageAll)
		if row.area != domain.AreaStaged {
			tip = w.t(i18n.WorkspaceActionStageAll)
		}
	}
	if w.action(id, right(hl)-24, hl.Y+1, pair, tip, actOpts{size: 22}) {
		w.after(func() {
			paths := w.rowPaths(row)
			if row.area == domain.AreaStaged {
				w.ws.UnstagePaths(paths)
			} else {
				w.ws.StagePaths(paths)
			}
		})
	}
}

// rowPaths returns the files a row stands for.
func (w *Window) rowPaths(row changeRow) []string {
	switch row.kind {
	case rowFile:
		ps := []string{row.entry.Path}
		if row.area == domain.AreaStaged && row.entry.OrigPath != "" {
			ps = append(ps, row.entry.OrigPath)
		}
		return ps
	case rowDir:
		var out []string
		for _, e := range w.changeListEntries(row.area) {
			if dirContainsPath(row.dir, e.Path) {
				out = append(out, e.Path)
				if row.area == domain.AreaStaged && e.OrigPath != "" {
					out = append(out, e.OrigPath)
				}
			}
		}
		return out
	}
	var out []string
	for _, e := range w.changeListEntries(row.area) {
		out = append(out, e.Path)
		if row.area == domain.AreaStaged && e.OrigPath != "" {
			out = append(out, e.OrigPath)
		}
	}
	return out
}

func (w *Window) statusColor(k domain.ChangeKind) ui.Color {
	switch k {
	case domain.ChangeAdded, domain.ChangeCopied:
		return w.pal.StatusAdded
	case domain.ChangeDeleted:
		return w.pal.StatusDeleted
	case domain.ChangeRenamed:
		return w.pal.StatusRenamed
	case domain.ChangeUntracked:
		return w.pal.StatusUnknown
	case domain.ChangeConflicted:
		return w.pal.StatusConflict
	case domain.ChangeIgnored:
		return w.pal.StatusIgnored
	}
	return w.pal.StatusModified
}

// clickRow selects a row (with Shift/Cmd extension) and previews its diff.
func (w *Window) clickRow(i int) {
	v := &w.cm
	if i >= len(v.rows) {
		return
	}
	row := v.rows[i]
	mods := w.mods
	switch {
	case mods&ui.ModifierShift != 0 && v.anchor != "":
		a := w.rowIndex(v.anchor)
		if a < 0 {
			a = i
		}
		lo, hi := min(a, i), max(a, i)
		clear(v.sel)
		for k := lo; k <= hi; k++ {
			v.sel[v.rows[k].key] = true
		}
	case mods&ui.ModifierMeta != 0:
		if v.sel[row.key] {
			delete(v.sel, row.key)
		} else {
			v.sel[row.key] = true
		}
		v.anchor = row.key
	default:
		if row.kind != rowFile && v.sel[row.key] && len(v.sel) == 1 {
			// A second click on a selected node toggles it, as the chevron does.
			v.collapsed[row.key] = !v.collapsed[row.key]
		}
		clear(v.sel)
		v.sel[row.key] = true
		v.anchor = row.key
	}
	v.cursor = row.key
	if row.kind == rowFile && len(v.sel) == 1 {
		w.showDiff(w.sourceFor(row), false)
	}
}

func (w *Window) rowIndex(key string) int {
	for i, r := range w.cm.rows {
		if r.key == key {
			return i
		}
	}
	return -1
}

func (w *Window) sourceFor(row changeRow) vapp.DiffSource {
	e := row.entry
	src := vapp.DiffSource{Path: e.Path, Area: row.area, Working: true, Kind: e.KindIn(row.area)}
	if row.area == domain.AreaStaged {
		src.OldPath = e.OrigPath
	}
	return src
}

func (w *Window) activateRow(row changeRow) {
	if row.kind == rowFile {
		w.showDiff(w.sourceFor(row), true)
		return
	}
	w.cm.collapsed[row.key] = !w.cm.collapsed[row.key]
}

func (w *Window) changesKey(e ui.KeyEvent) bool {
	v := &w.cm
	if len(v.rows) == 0 {
		return false
	}
	cur := w.rowIndex(v.cursor)
	move := func(to int) {
		to = max(0, min(len(v.rows)-1, to))
		row := v.rows[to]
		if e.Modifiers&ui.ModifierShift != 0 {
			v.sel[row.key] = true
		} else {
			clear(v.sel)
			v.sel[row.key] = true
			v.anchor = row.key
		}
		v.cursor = row.key
		v.scroll.reveal(float32(to)*rowH, rowH+8, w.areas[idChangesList].Height)
		if row.kind == rowFile {
			w.showDiff(w.sourceFor(row), false)
		}
	}
	switch e.Key {
	case ui.KeyDown:
		move(cur + 1)
	case ui.KeyUp:
		if cur < 0 {
			cur = len(v.rows)
		}
		move(cur - 1)
	case ui.KeyHome:
		move(0)
	case ui.KeyEnd:
		move(len(v.rows) - 1)
	case ui.KeyPageDown:
		move(cur + 15)
	case ui.KeyPageUp:
		move(cur - 15)
	case ui.KeyLeft:
		if cur >= 0 {
			row := v.rows[cur]
			if row.kind != rowFile && !v.collapsed[row.key] {
				v.collapsed[row.key] = true
			} else {
				for k := cur - 1; k >= 0; k-- {
					if v.rows[k].kind != rowFile && v.rows[k].depth < row.depth {
						move(k)
						break
					}
				}
			}
		}
	case ui.KeyRight:
		if cur >= 0 && v.rows[cur].kind != rowFile {
			row := v.rows[cur]
			if v.collapsed[row.key] {
				v.collapsed[row.key] = false
			} else if cur+1 < len(v.rows) && v.rows[cur+1].depth > row.depth {
				move(cur + 1)
			}
		}
	case ui.KeyEnter:
		if cur >= 0 {
			w.activateRow(v.rows[cur])
		}
	case ui.KeySpace:
		if !w.readOnly() {
			w.toggleStageSelection()
		}
	case ui.KeyDelete, ui.KeyBackspace:
		if !w.readOnly() && len(w.rollbackTargets()) > 0 {
			w.openRollback()
		}
	default:
		return false
	}
	return true
}

// selectedEntries returns the selected file rows (directories and groups
// expand to their files).
func (w *Window) selectedEntries() []changeRow {
	v := &w.cm
	if len(v.sel) == 0 {
		return nil
	}
	var out []changeRow
	seen := map[string]bool{}
	var entries map[string]domain.StatusEntry
	for _, row := range v.rows {
		// Collapsed nodes can hide explicitly selected files or directories.
		// Visit them even when the node itself is not selected.
		if !v.sel[row.key] && (row.kind == rowFile || !v.collapsed[row.key]) {
			continue
		}
		switch row.kind {
		case rowFile:
			if !seen[row.key] {
				seen[row.key] = true
				out = append(out, row)
			}
		default:
			// Resolve covered file keys once, so many collapsed directories do
			// not each scan the entire area's status on every paint.
			if entries == nil {
				entries = map[string]domain.StatusEntry{}
				for _, area := range areaOrder {
					for _, e := range w.changeListEntries(area) {
						entries[rowKey(area, e.Path)] = e
					}
				}
			}
			for _, k := range row.files {
				e, ok := entries[k]
				if !ok {
					continue
				}
				if !v.sel[row.key] && !v.sel[k] && !hasSelectedDirAncestor(v.sel, rowKey(row.area, ""), e.Path) {
					continue
				}
				if !seen[k] {
					seen[k] = true
					out = append(out, changeRow{key: k, area: row.area, kind: rowFile, entry: e})
				}
			}
		}
	}
	return out
}

// commitScope resolves the checked rows into the commit's range. With an
// index every checked file is recorded from its working-tree content, whether
// it is staged, unstaged, untracked or deleted; files outside the set are left
// alone. Without an index only tracked rows can be committed, which is what
// Subversion schedules.
func (w *Window) commitScope() commitScope {
	var scope commitScope
	scope.rows = w.selectedEntries()
	if len(scope.rows) == 0 {
		return scope
	}
	rs := w.repo()
	// A file with staged and unstaged changes appears in both areas; checking
	// either row commits the same file, so count and commit it once.
	entries := make(map[string]domain.StatusEntry, len(scope.rows))
	for _, row := range scope.rows {
		if row.entry.Ignored() {
			continue
		}
		if _, ok := entries[row.entry.Path]; !ok {
			entries[row.entry.Path] = row.entry
		}
	}
	paths := make(map[string]bool, len(entries))
	for path, e := range entries {
		if !w.ws.Caps.Index && e.Untracked() {
			scope.unversioned++
			continue
		}
		scope.files++
		paths[path] = true
		if e.OrigPath != "" && w.ws.Caps.Index {
			// A staged rename is one checked file whose old path is deleted
			// from the index; both sides belong to the commit.
			paths[e.OrigPath] = true
		}
		if e.Unstaged() || e.Untracked() {
			scope.unstaged++
		}
		if e.Staged() && e.Unstaged() {
			scope.partial++
		}
	}
	scope.paths = make([]string, 0, len(paths))
	for p := range paths {
		scope.paths = append(scope.paths, p)
	}
	sort.Strings(scope.paths)
	if !w.ws.Caps.Index {
		return scope
	}
	switch rs.Operation.Kind {
	case domain.OpMerge, domain.OpCherryPick:
		scope.blocked = scope.files > 0
	}
	for _, e := range rs.Entries(domain.AreaStaged) {
		if paths[e.Path] || (e.OrigPath != "" && paths[e.OrigPath]) {
			continue
		}
		scope.keptStaged++
	}
	return scope
}

// commitStagePaths returns the checked files Stage Selected may stage: rows in
// the working tree that the index can take. Staged rows, conflicts and a
// backend without an index are left out, so the action can never unstage or
// resolve anything the user did not check. Committing no longer depends on it:
// checked files are committed from the working tree either way.
func (w *Window) commitStagePaths(rows []changeRow) []string {
	if w.readOnly() || !w.ws.Caps.Index {
		return nil
	}
	return stageSelectedPaths(rows)
}

func stageSelectedPaths(rows []changeRow) []string {
	var paths []string
	seen := map[string]bool{}
	for _, row := range rows {
		if row.area != domain.AreaUnstaged && row.area != domain.AreaUntracked {
			continue
		}
		if row.entry.Ignored() || seen[row.entry.Path] {
			continue
		}
		seen[row.entry.Path] = true
		paths = append(paths, row.entry.Path)
	}
	return paths
}

func (w *Window) toggleStageSelection() {
	if w.guardReadOnly() {
		return
	}
	var stage, unstage []string
	for _, r := range w.selectedEntries() {
		switch r.area {
		case domain.AreaStaged:
			unstage = append(unstage, r.entry.Path)
			if r.entry.OrigPath != "" {
				unstage = append(unstage, r.entry.OrigPath)
			}
		case domain.AreaUnstaged, domain.AreaUntracked:
			// A modified file is already under version control where there is
			// no index, so scheduling it again would only fail.
			if !w.ws.Caps.Index && r.area == domain.AreaUnstaged {
				continue
			}
			stage = append(stage, r.entry.Path)
		case domain.AreaConflicts:
			w.markResolved(r.entry.Path)
		}
	}
	if len(stage) > 0 {
		w.ws.StagePaths(stage)
	}
	if len(unstage) > 0 {
		w.ws.UnstagePaths(unstage)
	}
}

func (w *Window) stageArea(areas ...domain.Area) {
	if w.guardReadOnly() {
		return
	}
	var paths []string
	for _, a := range areas {
		for _, e := range w.repo().Entries(a) {
			paths = append(paths, e.Path)
		}
	}
	if len(paths) > 0 {
		w.ws.StagePaths(paths)
	}
}

func (w *Window) unstageAll() {
	var paths []string
	for _, e := range w.repo().Entries(domain.AreaStaged) {
		paths = append(paths, e.Path)
		if e.OrigPath != "" {
			paths = append(paths, e.OrigPath)
		}
	}
	if len(paths) > 0 {
		w.ws.UnstagePaths(paths)
	}
}

// markResolved stages a conflicted file once it has no conflict markers.
func (w *Window) markResolved(p string) {
	w.ws.StagePaths([]string{p})
}

func (w *Window) openSelectedDiff(pin bool) {
	sel := w.selectedEntries()
	if len(sel) == 0 {
		return
	}
	w.showDiff(w.sourceFor(sel[0]), pin)
}

// rollbackTargets returns the selection's files that can be rolled back.
func (w *Window) rollbackTargets() []changeRow {
	var out []changeRow
	for _, r := range w.selectedEntries() {
		if r.area != domain.AreaConflicts {
			out = append(out, r)
		}
	}
	return out
}

func (w *Window) openRollback() {
	if w.guardReadOnly() {
		return
	}
	targets := w.rollbackTargets()
	if len(targets) == 0 {
		return
	}
	var tracked, untracked, staged []string
	for _, r := range targets {
		switch r.area {
		case domain.AreaUntracked:
			untracked = append(untracked, r.entry.Path)
		case domain.AreaStaged:
			staged = append(staged, r.entry.Path)
			if r.entry.OrigPath != "" {
				staged = append(staged, r.entry.OrigPath)
			}
		default:
			tracked = append(tracked, r.entry.Path)
		}
	}
	deleteNew := false
	files := append(append(append([]string{}, staged...), tracked...), untracked...)
	sort.Strings(files)
	w.openDialog(&dialog{
		title: w.t(i18n.WorkspaceDialogRollback), ok: w.t(i18n.WorkspaceButtonRollback), width: 520,
		body: func(f *form) {
			f.text(w.t(i18n.WorkspaceConfirmRollbackBody, w.pluralT(len(files), i18n.WorkspaceCountFilesOne, i18n.WorkspaceCountFilesMany)))
			n := min(len(files), 8)
			f.custom(float32(n)*22+4, func(r ui.Rect) {
				w.p.outline(r, 4, 1, w.pal.ControlBorder, w.pal.ControlBg)
				for i := 0; i < n; i++ {
					rr := rect(r.X+8, r.Y+2+float32(i)*22, r.Width-16, 22)
					w.p.iconIn(fileIcon(files[i]), rect(rr.X, rr.Y, 16, 22))
					w.p.text(files[i], rect(rr.X+22, rr.Y, rr.Width-22, 22), w.uiFont, regular, w.pal.Text)
				}
			})
			if len(files) > n {
				f.muted(w.t(i18n.WorkspaceLabelAndMore, len(files)-n))
			}
			f.gap(8)
			if len(untracked) > 0 {
				f.check(w.t(i18n.WorkspaceCheckDeleteUntracked, w.pluralT(len(untracked), i18n.WorkspaceCountUnversionedOne, i18n.WorkspaceCountUnversionedMany)), &deleteNew)
			}
			if len(staged) > 0 {
				f.muted(w.t(i18n.WorkspaceMutedStagedReset))
			}
		},
		onOK: func() bool {
			del := []string(nil)
			if deleteNew {
				del = untracked
			}
			if len(staged) > 0 {
				w.ws.Rollback(append(staged, tracked...), del, true)
			} else if len(tracked) > 0 || len(del) > 0 {
				w.ws.Rollback(tracked, del, false)
			}
			return true
		},
	})
}

// changesMenu is the staging tree's context menu.
func (w *Window) changesMenu() []item {
	sel := w.selectedEntries()
	if len(sel) == 0 {
		return nil
	}
	readOnly := w.readOnly()
	var stage, unstage bool
	conflict := false
	untrackedOnly := true
	for _, r := range sel {
		switch r.area {
		case domain.AreaStaged:
			unstage = true
		case domain.AreaConflicts:
			conflict = true
		default:
			stage = true
		}
		if r.area != domain.AreaUntracked {
			untrackedOnly = false
		}
	}
	first := sel[0]
	full := w.repoPath(first.entry.Path)
	items := []item{
		{title: w.t(i18n.WorkspaceActionShowDiff), icon: icons.Diff, shortcut: w.actionGlyph(actShowDiff), run: func() { w.showDiff(w.sourceFor(first), true) }},
	}
	if len(sel) == 1 && first.entry.IsSubmodule() {
		sub := first.entry.Path
		if !readOnly && !w.isSSH() {
			items = append(items, item{title: w.t(i18n.WorkspaceMenuUpdateSubmodule), icon: icons.Download, run: func() { w.ws.UpdateSubmodule(sub, true, nil) }})
		}
		items = append(items, item{title: w.t(i18n.WorkspaceMenuOpenSubmodule), icon: icons.Folder, run: func() { w.openSubmodule(sub) }})
	}
	if !readOnly {
		if stage {
			items = append(items, item{title: w.t(i18n.WorkspaceMenuStage), icon: icons.Add, shortcut: "Space", run: w.toggleStageSelection})
		}
		if unstage {
			items = append(items, item{title: w.t(i18n.WorkspaceMenuUnstage), icon: icons.Hide, shortcut: "Space", run: w.toggleStageSelection})
		}
		if conflict {
			items = append(items, item{title: w.t(i18n.WorkspaceMenuMarkResolved), icon: icons.Checked, run: func() { w.markResolved(first.entry.Path) }})
		}
		if move := w.changeListMoveItems(sel); len(move) > 0 {
			items = append(items, item{title: w.t(i18n.WorkspaceMenuMoveToChangeList), icon: icons.Changelist, sub: move})
		}
		items = append(items, item{title: w.t(i18n.WorkspaceActionRollback), icon: icons.Revert, shortcut: w.actionGlyph(actRollback), disabled: len(w.rollbackTargets()) == 0, run: w.openRollback})
		if !conflict {
			selCopy := append([]changeRow(nil), sel...)
			_, _, shelfDisplay := collectSelectedChangePaths(selCopy)
			canShelve := len(shelfDisplay) > 0
			if w.ws.Caps.Stash != nil {
				items = append(items, item{
					title:    w.t(i18n.ShelfMenuStashSelected),
					icon:     icons.Shelve,
					disabled: !canShelve,
					run:      func() { w.openStashPathsDialog(selCopy) },
				})
			}
			if !w.isSSH() {
				items = append(items, item{
					title:    w.t(i18n.ShelfMenuShelveChanges),
					icon:     icons.Shelve,
					disabled: !canShelve,
					run:      func() { w.openShelveDialog(selCopy) },
				})
			}
		}
		items = append(items, sep())
		if untrackedOnly && w.ws.Caps.Ignore != nil && !w.isSSH() {
			ignoreTitle := w.t(i18n.WorkspaceMenuAddToGitignore)
			if r := w.repo(); r != nil && r.Repo.Kind == domain.KindSVN {
				ignoreTitle = w.t(i18n.WorkspaceMenuAddToSVNIgnore)
			}
			items = append(items, item{title: ignoreTitle, icon: icons.Gitignore, run: func() { w.addToGitignore(sel) }})
		}
	}
	items = append(items,
		item{title: w.t(i18n.WorkspaceMenuShowHistory), icon: icons.History, run: func() { w.showPathHistory(first.entry.Path) }},
	)
	if !conflict {
		var revPaths []string
		allReviewed := true
		for _, r := range sel {
			if r.entry.Path != "" && !r.entry.Conflicted() {
				revPaths = append(revPaths, r.entry.Path)
				if !w.ws.IsWorkingFileReviewed(r.entry.Path) {
					allReviewed = false
				}
			}
		}
		if len(revPaths) > 0 {
			label := w.t(i18n.ReviewMenuMarkReviewed)
			targetState := true
			if allReviewed {
				label = w.t(i18n.ReviewMenuMarkUnreviewed)
				targetState = false
			}
			items = append(items, item{
				title: label,
				icon:  icons.Checked,
				run:   func() { w.ws.SetWorkingFilesReviewed(revPaths, targetState) },
			})
		}
		if revDone, _ := w.ws.WorkingReviewProgress(); revDone > 0 {
			items = append(items, item{
				title: w.t(i18n.ReviewMenuClearReviewed),
				run:   func() { w.ws.ClearWorkingReviewed() },
			})
		}
	}
	items = append(items, item{title: w.t(i18n.WorkspaceMenuAnnotate), disabled: !w.canAnnotate(first), run: func() { w.openFileView(first.entry.Path, "", true) }})
	if !readOnly && !w.isSSH() {
		items = append(items,
			item{title: w.t(i18n.WorkspaceMenuOpenInEditor), icon: icons.Edit, shortcut: "F4", run: func() { w.openExternal(first.entry.Path, 0) }},
			item{title: w.t(i18n.WorkspaceMenuRevealInFinder), icon: icons.Folder, run: func() { revealPath(full) }},
		)
	}
	items = append(items,
		sep(),
		item{title: w.t(i18n.WorkspaceActionCopyPath), icon: icons.Copy, shortcut: "⇧⌘C", run: func() { w.copyText(full) }},
		item{title: w.t(i18n.WorkspaceActionCopyRelativePath), run: func() { w.copyText(first.entry.Path) }},
	)
	patchPaths, patchStaged, canPatch := patchTargets(sel)
	items = append(items, sep(),
		item{title: w.t(i18n.WorkspaceMenuCreatePatch), icon: icons.Patch, disabled: !canPatch, run: func() { w.savePatch(patchPaths, patchStaged) }})
	return items
}

// canAnnotate reports whether blame can be opened for this row. A remote row
// has no local file to stat; the status entry already says whether it is a
// submodule, and a deleted/untracked row cannot be blamed.
func (w *Window) canAnnotate(r changeRow) bool {
	if r.area == domain.AreaUntracked || r.area == domain.AreaConflicts || r.entry.IsSubmodule() {
		return false
	}
	if w.isSSH() {
		return r.entry.KindIn(r.area) != domain.ChangeDeleted
	}
	st, err := os.Stat(w.repoPath(r.entry.Path))
	return err == nil && st.Mode().IsRegular()
}

func (w *Window) copyText(s string) {
	if err := w.setClipboardText(s); err != nil {
		w.ws.NotifyError(w.t(i18n.WorkspaceErrorCannotCopy), err)
	}
}

// setClipboardText writes text through the window's clipboard seam.
func (w *Window) setClipboardText(s string) error {
	write := w.clipboard
	if write == nil {
		write = app.SetClipboardText
	}
	return write(s)
}

// ---- message and commit buttons ------------------------------------------------

// paintCommitScope states what Commit records, warns when the scope differs
// from the index, and offers to stage exactly the checked files for users who
// prefer to keep staging fine-grained. It never changes the scope: Commit
// records the checked files from the working tree whether they are staged or
// not.
func (w *Window) paintCommitScope(r ui.Rect, scope commitScope, stagePaths []string) {
	const iconW = 20
	w.p.iconIn(icons.Info, rect(r.X, r.Y+2, 14, 14))
	hint := w.commitScopeText(scope)
	w.p.text(w.p.truncateMiddle(hint, w.uiSmall, regular, max(0, r.Width-iconW)),
		rect(r.X+iconW, r.Y, r.Width-iconW, commitScopeHintH), w.uiSmall, regular, w.pal.TextSecond)

	warning := w.commitScopeWarning(scope)
	label := w.t(i18n.WorkspaceButtonStageSelected)
	bw := w.buttonWidth(label)
	rowY := r.Y + commitScopeHintH
	drawWarning := func(x, y, width, height float32) {
		text := w.p.truncateMiddle(warning, w.uiSmall, regular, max(0, width-iconW))
		w.p.iconIn(icons.Warning, rect(x, y, 14, height))
		w.p.text(text, rect(x+iconW, y, max(0, width-iconW), height), w.uiSmall, regular, w.pal.Warning)
	}
	inline := len(stagePaths) > 0 && warning != "" && r.Width >= commitInlinePromptW
	if warning != "" {
		if inline {
			drawWarning(r.X, rowY, max(0, r.Width-bw-8), commitStageButtonH)
		} else {
			drawWarning(r.X, rowY, r.Width, commitWarningHintH)
			rowY += commitWarningHintH
		}
	}
	if len(stagePaths) > 0 {
		paths := append([]string(nil), stagePaths...)
		x := r.X
		if inline {
			x = right(r) - bw
		}
		if w.button(idCmStageSelected, rect(x, rowY, bw, commitStageButtonH), label, btnNormal, false) {
			w.after(func() { w.ws.StagePaths(paths) })
		}
	}
}

// commitScopeText is the one-line statement of the commit's range.
func (w *Window) commitScopeText(scope commitScope) string {
	switch {
	case scope.unversioned > 0 && scope.files == 0:
		return w.t(i18n.WorkspaceCommitScopeUnversioned)
	case scope.files == 0 && w.ws.Caps.Index:
		return w.t(i18n.WorkspaceCommitScopeHint)
	case scope.files == 0:
		return w.t(i18n.WorkspaceCommitScopeEveryChange)
	case w.cm.amend:
		return w.pluralT(scope.files, i18n.WorkspaceCommitScopeAmendOne, i18n.WorkspaceCommitScopeAmendMany)
	}
	return w.pluralT(scope.files, i18n.WorkspaceCommitScopeCheckedOne, i18n.WorkspaceCommitScopeCheckedMany)
}

// commitScopeWarning explains how the scope differs from the index. Checked
// files that are not staged are still committed, so the line says what is
// included; staged files outside the scope are named so their absence is not a
// surprise. The facts share one line so the changes tree keeps its height.
func (w *Window) commitScopeWarning(scope commitScope) string {
	switch {
	case scope.blocked:
		return w.t(i18n.WorkspaceCommitScopeBlocked)
	case scope.unversioned > 0 && scope.files == 0:
		return w.t(i18n.WorkspaceCommitScopeStageFirst)
	}
	var parts []string
	if scope.unversioned > 0 {
		parts = append(parts, w.pluralT(scope.unversioned, i18n.WorkspaceCommitScopeUnversionedOne, i18n.WorkspaceCommitScopeUnversionedMany))
	}
	// Staged files outside the scope come first: the tail of a middle-truncated
	// line survives, so both ends carry a fact when the panel is narrow.
	if scope.keptStaged > 0 {
		parts = append(parts, w.pluralT(scope.keptStaged, i18n.WorkspaceCommitScopeKeepStagedOne, i18n.WorkspaceCommitScopeKeepStagedMany))
	}
	if scope.partial > 0 {
		parts = append(parts, w.pluralT(scope.partial, i18n.WorkspaceCommitScopePartialOne, i18n.WorkspaceCommitScopePartialMany))
	}
	if rest := scope.unstaged - scope.partial; rest > 0 {
		one, many := i18n.WorkspaceCommitScopeUnstagedOne, i18n.WorkspaceCommitScopeUnstagedMany
		if scope.partial > 0 {
			one, many = i18n.WorkspaceCommitScopeMoreUnstagedOne, i18n.WorkspaceCommitScopeMoreUnstagedMany
		}
		parts = append(parts, w.pluralT(rest, one, many))
	}
	return strings.Join(parts, " · ")
}

func (w *Window) paintCommitMessage(r ui.Rect, msgH float32, scope commitScope, stagePaths []string) {
	v := &w.cm
	rs := w.repo()
	if w.readOnly() {
		w.paintReadOnlyCommitMessage(r)
		return
	}
	// Amend + options row. A backend that cannot rewrite a committed revision
	// (Subversion) does not offer Amend at all, so the checkbox is absent and
	// v.amend can never be set from the window.
	top := rect(r.X+10, r.Y+6, r.Width-20, 28)
	amendEndX := top.X
	if w.ws.Caps.Amend {
		amendLabel := w.t(i18n.WorkspaceCheckAmend)
		if w.checkbox(idCmAmend, top.X, top.Y, top.Height, amendLabel, v.amend, !rs.HasHead()) {
			w.after(w.toggleAmend)
		}
		amendEndX = top.X + 24 + w.p.width(amendLabel, w.uiFont, regular) + 6
	}
	aiTip := w.promptRuleTip()
	if v.aiBusy {
		aiTip = w.t(i18n.WorkspaceAIGenerating)
	}
	aiRect := rect(right(top)-actionSize*3-12, top.Y+1, actionSize, actionSize)
	v.aiRect = aiRect
	spotX := aiRect.X - actionSize - 4
	v.spotRect = ui.Rect{}
	if spotX >= amendEndX {
		spotRect := rect(spotX, top.Y+1, actionSize, actionSize)
		v.spotRect = spotRect
		spotTip := w.t(i18n.AISpotCheckTip)
		if v.spotBusy {
			spotTip = w.t(i18n.AISpotCheckRunning)
		}
		if w.action(idCmSpotCheck, spotRect.X, spotRect.Y, icons.Problems, spotTip, actOpts{disabled: v.spotBusy}) {
			w.after(w.startAISpotCheck)
		}
	}
	if w.action(idCmAI, aiRect.X, aiRect.Y, icons.Bot, aiTip, actOpts{disabled: v.aiBusy}) {
		w.after(w.generateAICommitMessage)
	}
	// The picker hangs off the right click so the Amend row keeps its three
	// buttons; a left click still generates a message.
	w.onContext(idCmAI, func(x, y float32) { w.openPromptRulesMenu(x, y) })
	chevron, chevronTip := icons.ChevronDown, w.t(i18n.WorkspaceTipCollapseMessage)
	if v.msgCollapsed {
		chevron, chevronTip = icons.ChevronUp, w.t(i18n.WorkspaceTipExpandMessage)
	}
	if w.action(idCmOptionsDropdown, right(top)-actionSize*2-6, top.Y+1, chevron, chevronTip, actOpts{}) {
		w.after(func() { v.msgCollapsed = !v.msgCollapsed })
	}
	if w.action(idCmOptions, right(top)-actionSize, top.Y+1, icons.Settings, w.t(i18n.WorkspaceTipCommitOptions), actOpts{}) {
		w.after(func() { w.openMenuBelow(rect(right(top)-200, top.Y, 200, top.Height), w.commitOptionsMenu(), 220) })
	}
	mr := rect(r.X+10, bottom(top)+4, r.Width-20, msgH)
	value := v.msg.String()
	if msgH > 0 {
		sel := v.msg.Selection()
		caret := runeToByte(value, v.msg.Caret())
		ss, se := runeToByte(value, min(sel.Start, sel.End)), runeToByte(value, max(sel.Start, sel.End))
		components.PaintTextarea(w.c, w.theme, mr, components.TextareaSnapshot{
			ID: idCmMessage, Label: w.t(i18n.WorkspaceLabelCommitMessage), Value: value, Placeholder: w.t(i18n.WorkspaceLabelCommitMessage),
			ShowCaret: true, HideEditorText: true, Layout: &v.layout,
			Caret: caret, SelectionStart: ss, SelectionEnd: se,
		})
		w.editors[idCmMessage] = v.msg
		w.onScrollIn(mr, func(dx, dy float32) { v.layout.ScrollBy(dy) })
		w.onContext(idCmMessage, func(x, y float32) {
			cur := v.msg.String()
			sel := v.msg.Selection()
			lo, hi := min(sel.Start, sel.End), max(sel.Start, sel.End)
			var items []item
			if hi > lo {
				selected := cur[runeToByte(cur, lo):runeToByte(cur, hi)]
				items = append(items, item{
					title:    w.t(i18n.ChromeMenuCopy),
					icon:     icons.Copy,
					shortcut: "⌘C",
					run:      func() { w.copyText(selected) },
				})
			}
			items = append(items,
				item{
					title:    w.t(i18n.ChromeMenuCopyCommitMessage),
					icon:     icons.Copy,
					disabled: strings.TrimSpace(cur) == "",
					run:      func() { w.copyText(cur) },
				},
				sep(),
				item{
					title:    w.t(i18n.ChromeMenuSelectAll),
					shortcut: "⌘A",
					disabled: cur == "",
					run: func() {
						v.msg.SetSelection(text.Range{Start: 0, End: utf8.RuneCountInString(cur)})
						w.focusNext = idCmMessage
					},
				},
			)
			w.openMenu(x, y, items)
		})
		w.onKeys(idCmMessage, func(e ui.KeyEvent) bool {
			if e.Key == ui.KeyEnter && e.Modifiers&ui.ModifierMeta != 0 {
				w.doCommit(false)
				return true
			}
			mv, extend := components.TextareaMovementForKey(e.Key, e.Modifiers)
			if mv == components.TextareaMoveNone || mv == components.TextareaMoveLineStart || mv == components.TextareaMoveLineEnd {
				return false
			}
			val := v.msg.String()
			nb := v.layout.Move(val, runeToByte(val, v.msg.Caret()), mv)
			v.msg.MoveTo(byteToRune(val, nb), extend)
			return true
		})
	}

	if v.msgCollapsed {
		return
	}

	// The commit scope and its warnings, plus the action that stages exactly
	// the checked files. It sits above the buttons so the range is visible
	// without hovering a tooltip.
	hintH := commitHintHeight(scope, len(stagePaths) > 0, r.Width-20)
	w.paintCommitScope(rect(r.X+10, bottom(mr)+4, r.Width-20, hintH), scope, stagePaths)

	// Buttons.
	by := bottom(mr) + hintH + 10
	committable := w.ws.CommittableCount()
	_, _, _, conflicts := rs.Status.Counts()
	empty := strings.TrimSpace(value) == ""
	can := !empty && (scope.files > 0 || committable > 0 || v.amend) && conflicts == 0 && !scope.commitBlocked()
	label := w.t(i18n.WorkspaceButtonCommit)
	if v.amend {
		label = w.t(i18n.WorkspaceButtonAmendCommit)
	}
	bw := w.buttonWidth(label)
	if w.button(idCmCommit, rect(r.X+10, by, bw, buttonH), label, btnDefault, !can) {
		w.after(func() { w.doCommit(false) })
	}
	switch {
	case conflicts > 0:
		w.tip(idCmCommit, w.t(i18n.WorkspaceTipResolveBeforeCommit))
	case scope.blocked:
		w.tip(idCmCommit, w.t(i18n.WorkspaceTipCommitScopeBlocked))
	case scope.unversioned > 0 && scope.files == 0:
		w.tip(idCmCommit, w.t(i18n.WorkspaceTipCheckedNotVersioned))
	case scope.files == 0 && committable == 0 && !v.amend:
		if w.ws.Caps.Index {
			w.tip(idCmCommit, w.t(i18n.WorkspaceTipStageToCommit))
		} else {
			w.tip(idCmCommit, w.t(i18n.WorkspaceTipNoChangesToCommit))
		}
	case empty:
		w.tip(idCmCommit, w.t(i18n.WorkspaceTipEnterMessage))
	default:
		w.tip(idCmCommit, label+"\t⌘⏎")
	}
	pl := w.t(i18n.WorkspaceButtonCommitAndPush)
	if v.amend {
		pl = w.t(i18n.WorkspaceButtonAmendCommitAndPush)
	}
	// Without a separate publish step the commit already reached the server,
	// so a second button would either repeat the commit or do nothing.
	if w.ws.Caps.SeparatePush {
		pw := w.buttonWidth(pl)
		if w.button(idCmCommitPush, rect(r.X+10+bw+10, by, pw, buttonH), pl, btnNormal, !can || len(rs.Remotes) == 0) {
			w.after(func() { w.doCommit(true) })
		}
		if len(rs.Remotes) == 0 {
			w.tip(idCmCommitPush, w.t(i18n.WorkspaceTipAddRemoteToPush))
		}
	}
}

// generateAICommitMessage asks the configured endpoint for a message and puts
// it in the box. A second run passes the previous one so the wording changes.
// A missing endpoint or a failed request is reported as a notification, which
// carries the link to the settings page instead of covering the message box.
//
// A generated message leaves the machine, so the click asks first unless the
// user turned that off in the AI button's context menu.
func (w *Window) generateAICommitMessage() {
	v := &w.cm
	if v.aiBusy {
		return
	}
	s := w.ws.Settings
	cfg := ai.Config{
		Protocol: ai.ParseProtocol(s.AIProtocol),
		Endpoint: s.AIEndpoint,
		APIKey:   s.AIKey,
		Model:    s.AIModel,
		Language: s.Language,
	}
	openSettings := vapp.NoticeAction{Title: w.t(i18n.WorkspaceAIOpenSettings), Run: func() { w.openSettingsAt(2) }}
	if !cfg.Ready() {
		w.ws.Notify(vapp.NoticeWarning, w.t(i18n.WorkspaceAINotConfigured), "", openSettings)
		return
	}
	if w.confirmAIGenerate() {
		// A modal dialog would cover the commit box the answer is about to fill,
		// so the question sits in a small bubble just above the button. Both
		// paths call the same request function, so the two behaviors cannot
		// drift apart.
		w.confirmAIAbove(v.aiRect, cfg, openSettings)
		return
	}
	w.requestAICommitMessage(cfg, openSettings)
}

// confirmAIAbove asks about one generation in a bubble over the AI button.
func (w *Window) confirmAIAbove(anchor ui.Rect, cfg ai.Config, openSettings vapp.NoticeAction) {
	items := []item{
		// The question is a statement, not a command: it has no action of its own.
		{title: w.t(i18n.WorkspaceAIConfirmAsk), label: true},
		// Cancel on the left, Generate on the right, matching the button order of
		// every other dialog. Neither carries an icon: these two are plain text
		// buttons.
		{buttons: []item{
			{title: w.t(i18n.CommonCancel)},
			{title: w.t(i18n.WorkspaceAIConfirmGenerate), run: func() {
				w.requestAICommitMessage(cfg, openSettings)
			}},
		}},
	}
	w.openMenuAbove(anchor, items, 210)
}

// requestAICommitMessage starts the request and fills the message box. It is
// reached either directly or after the confirmation.
func (w *Window) requestAICommitMessage(cfg ai.Config, openSettings vapp.NoticeAction) {
	v := &w.cm
	if v.aiBusy {
		return
	}
	v.aiBusy = true
	previous := v.aiLast
	w.ws.GenerateCommitMessage(context.Background(), cfg, previous, func(message string, err error) {
		v.aiBusy = false
		if err != nil {
			w.ws.Notify(vapp.NoticeError, w.t(i18n.WorkspaceAIGenerateFailed), err.Error(), openSettings)
			return
		}
		v.aiLast = message
		setText(v.msg, message)
	})
}

func (w *Window) commitOptionsMenu() []item {
	v := &w.cm
	return []item{
		header(w.t(i18n.WorkspaceMenuCommitChecks)),
		{title: w.t(i18n.WorkspaceCheckRunHooks), checked: !v.noVerify, run: func() { v.noVerify = !v.noVerify }},
		{title: w.t(i18n.WorkspaceCheckSignOff), checked: v.signOff, run: func() { v.signOff = !v.signOff }},
		sep(),
		{title: w.t(i18n.AISpotCheckMenu), icon: icons.Problems, disabled: v.spotBusy, run: w.startAISpotCheck},
	}
}

func (w *Window) toggleAmend() {
	v := &w.cm
	v.amend = !v.amend
	if v.amend {
		v.saved = v.msg.String()
		if strings.TrimSpace(v.saved) == "" {
			w.ws.LastMessage(func(m string) {
				if v.amend && strings.TrimSpace(v.msg.String()) == "" {
					m = strings.TrimRight(m, "\n")
					v.loaded = m
					setText(v.msg, m)
				}
			})
		}
		return
	}
	if v.msg.String() == v.loaded {
		setText(v.msg, v.saved)
	}
	v.loaded = ""
}

func (w *Window) doCommit(push bool) {
	if w.guardReadOnly() {
		return
	}
	v := &w.cm
	rs := w.repo()
	// The scope comes from the rows the view built. Rebuild them here so a
	// keyboard commit after a refresh uses the current selection rather than
	// a table that has not been painted yet.
	w.buildRows()
	scope := w.commitScope()
	committable := w.ws.CommittableCount()
	_, _, _, conflicts := rs.Status.Counts()
	msg := strings.TrimSpace(v.msg.String())
	if msg == "" || conflicts > 0 || scope.commitBlocked() {
		return
	}
	if scope.files == 0 && committable == 0 && !v.amend {
		return
	}
	if scope.partial > 0 {
		// The checked file has staged content plus newer working-tree changes.
		// Committing the working-tree version replaces its staged version, so
		// ask before doing that. The prompt names the action that was pressed,
		// and cancel leaves both the index and the message untouched.
		paths := append([]string(nil), scope.paths...)
		w.confirmCommitScope(scope.partial, paths, push, w.commitButtonLabel(push))
		return
	}
	w.commitChecked(scope.paths, push)
}

// commitButtonLabel is the label of the Commit button for the current mode, so
// a confirmation opens with the action the user actually pressed.
func (w *Window) commitButtonLabel(push bool) string {
	switch {
	case push && w.cm.amend:
		return w.t(i18n.WorkspaceButtonAmendCommitAndPush)
	case push:
		return w.t(i18n.WorkspaceButtonCommitAndPush)
	case w.cm.amend:
		return w.t(i18n.WorkspaceButtonAmendCommit)
	}
	return w.t(i18n.WorkspaceButtonCommit)
}

// confirmCommitScope asks before a commit replaces the staged version of
// checked files that have both staged and unstaged changes. The working-tree
// version is the scope; staged changes to files outside the checks are kept
// either way.
func (w *Window) confirmCommitScope(partial int, paths []string, push bool, label string) {
	w.openDialog(&dialog{
		title: w.t(i18n.WorkspaceDialogCommitScopeTitle), ok: label, width: 500,
		body: func(f *form) {
			f.text(w.pluralT(partial, i18n.WorkspaceDialogCommitScopeBodyOne, i18n.WorkspaceDialogCommitScopeBodyMany))
		},
		onOK: func() bool {
			w.commitChecked(paths, push)
			return true
		},
	})
}

// commitChecked records paths, or the backend's default scope when paths is
// empty. The message is cleared and Push opened only after the commit
// succeeded, so a failed or cancelled commit leaves the message and never
// pushes.
func (w *Window) commitChecked(paths []string, push bool) {
	v := &w.cm
	req := vapp.CommitRequest{Message: v.msg.String(), Amend: v.amend, SignOff: v.signOff, NoVerify: v.noVerify, Paths: paths}
	w.ws.Commit(req, func() {
		setText(v.msg, "")
		v.msg.ClearHistory()
		v.amend, v.saved, v.loaded = false, "", ""
		if push {
			w.openPush()
		}
	})
}

// focusCommit shows the Commit tool window and focuses the message.
func (w *Window) focusCommit() {
	w.commitOpen = true
	w.lastLeftProject = false
	if !w.projectCommitSplit() {
		w.projectOpen = false
	}
	w.commitTab = 0
	w.focusNext = idCmMessage
}

func runeToByte(s string, r int) int {
	if r <= 0 {
		return 0
	}
	n := 0
	for i := range s {
		if n == r {
			return i
		}
		n++
	}
	return len(s)
}

// paintRemoteBanner states the SSH remote mode (read-only by default, or
// session-scoped writable when unlocked) at the top of the Commit panel and
// offers one-click access to the SSH Terminal and session write lock/unlock.
func (w *Window) paintRemoteBanner(r ui.Rect) ui.Rect {
	host := w.remoteDisplayHost()
	unlocked := w.ws.RemoteWritesUnlocked()

	title := w.t(i18n.WorkspaceBannerRemoteTitle)
	body := w.t(i18n.WorkspaceBannerRemoteBody, host)
	toggleID := idCmRemoteUnlock
	toggleLabel := w.t(i18n.RemoteUnlockButton)
	toggleKind := btnNormal
	bg, border, icon := w.pal.Banner, w.pal.BannerBorder, icons.Vcs
	if unlocked {
		title = w.t(i18n.WorkspaceBannerRemoteWritableTitle)
		body = w.t(i18n.WorkspaceBannerRemoteWritableBody, host)
		toggleID = idCmRemoteLock
		toggleLabel = w.t(i18n.RemoteLockButton)
		toggleKind = btnDefault
		bg, border, icon = w.pal.BannerWarn, w.pal.BannerWarnBorder, icons.Warning
	}
	termLabel := w.t(i18n.RemoteTerminalButton)

	textW := max(60, (r.Width-16)-40)
	lines := w.c.WrapLines(nil, body, w.uiSmall, regular, textW, 3)
	availBtnW := max(0, (r.Width-16)-32-8)
	btnRows := 1
	cx := float32(0)
	for _, lbl := range []string{toggleLabel, termLabel} {
		bw := w.buttonWidth(lbl)
		if cx > 0 && cx+bw > availBtnW {
			btnRows++
			cx = 0
		}
		cx += bw + 6
	}
	bodyH := float32(len(lines)) * 16
	h := 28 + bodyH + 6 + float32(btnRows)*28 + 4

	b := splitTop(&r, h+8)
	br := rect(b.X+8, b.Y+4, b.Width-16, h)
	w.p.outline(br, 8, 1, border, bg)
	w.p.iconIn(icon, rect(br.X+8, br.Y+6, 20, 22))
	w.p.text(title, rect(br.X+32, br.Y+6, br.Width-40, 20), w.uiFont, semibold, w.pal.Text)
	for i, line := range lines {
		w.p.text(line, rect(br.X+32, br.Y+26+float32(i)*16, br.Width-40, 16), w.uiSmall, regular, w.pal.TextMuted)
	}

	bx, by := br.X+32, br.Y+28+bodyH+4
	place := func(bw float32) (float32, float32) {
		if bx+bw > right(br)-8 && bx > br.X+32 {
			bx = br.X + 32
			by += 28
		}
		px, py := bx, by
		bx += bw + 6
		return px, py
	}

	tw := w.buttonWidth(toggleLabel)
	tx, ty := place(tw)
	if w.button(toggleID, rect(tx, ty, tw, 26), toggleLabel, toggleKind, unlocked && w.ws.Busy()) {
		if unlocked {
			w.after(w.lockRemoteWrites)
		} else {
			w.after(w.confirmEnableRemoteWrites)
		}
	}

	sw := w.buttonWidth(termLabel)
	sx, sy := place(sw)
	if w.button(idCmRemoteTerm, rect(sx, sy, sw, 26), termLabel, btnNormal, false) {
		w.after(w.openTerminal)
	}
	return r
}

// paintReadOnlyCommitMessage replaces the editor and the commit buttons. A
// disabled editor would still invite typing; a short statement says where the
// change belongs instead.
func (w *Window) paintReadOnlyCommitMessage(r ui.Rect) {
	inner := rect(r.X+10, r.Y+6, r.Width-20, r.Height-12)
	w.p.text(w.t(i18n.WorkspaceRemoteCommitHint), rect(inner.X, inner.Y, inner.Width, 20), w.uiFont, semibold, w.pal.Text)
	lines := w.c.WrapLines(nil, w.t(i18n.WorkspaceRemoteCommitBody), w.uiSmall, regular, max(60, inner.Width), 4)
	for i, line := range lines {
		w.p.text(line, rect(inner.X, inner.Y+22+float32(i)*16, inner.Width, 16), w.uiSmall, regular, w.pal.TextMuted)
	}
}
