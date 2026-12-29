package viffui

import (
	"strings"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"viff/internal/domain"
	"viff/internal/i18n"
)

// paintBisectBadge draws a compact GOOD / BAD / SKIP / FIRST BAD pill on a Log
// commit row during an active git bisect session and returns the width consumed.
func (w *Window) paintBisectBadge(bs domain.BisectStatus, hash string, x, y float32) float32 {
	if !bs.Active || hash == "" {
		return 0
	}
	var (
		label string
		bg    ui.Color
		fg    ui.Color
	)
	switch {
	case bs.FirstBad == hash:
		label = w.t(i18n.BisectBadgeFirstBad)
		bg, fg = w.pal.Error.WithAlpha(0.22), w.pal.Error
	case bs.Marks[hash] == domain.BisectBad:
		label = w.t(i18n.BisectBadgeBad)
		bg, fg = w.pal.Error.WithAlpha(0.16), w.pal.Error
	case bs.Marks[hash] == domain.BisectGood:
		label = w.t(i18n.BisectBadgeGood)
		bg, fg = w.pal.Success.WithAlpha(0.16), w.pal.Success
	case bs.Marks[hash] == domain.BisectSkip:
		label = w.t(i18n.BisectBadgeSkip)
		bg, fg = w.pal.Warning.WithAlpha(0.16), w.pal.Warning
	default:
		return 0
	}
	bw := w.p.width(label, w.uiTiny, semibold) + 12
	br := rect(x, y+(logRowH-16)/2, bw, 16)
	w.p.round(br, 4, bg)
	w.p.textCenter(label, br, w.uiTiny, semibold, fg)
	return bw + 6
}

// openStartBisectDialog starts a git bisect session from a selected Bad commit
// and an optional known-Good commit/tag/branch.
func (w *Window) openStartBisectDialog(badCommit domain.Commit) {
	if w.guardReadOnly() {
		return
	}
	badEd := text.NewEditor(badCommit.Hash)
	goodEd := text.NewEditor("")

	validRev := func(s string) bool {
		s = strings.TrimSpace(s)
		return s != "" && !strings.HasPrefix(s, "-")
	}

	w.openDialog(&dialog{
		title: w.t(i18n.BisectDialogTitle),
		ok:    w.t(i18n.BisectDialogOK),
		width: 580,
		body: func(f *form) {
			f.labelW = 128
			f.field(w.t(i18n.BisectDialogBadField), badEd, "HEAD", false)
			goodID := f.field(w.t(i18n.BisectDialogGoodField), goodEd, w.t(i18n.BisectDialogGoodPlaceholder), false)
			if !w.dialog.focused {
				w.dialog.focus = goodID
			}
			f.gap(6)
			f.muted(w.t(i18n.BisectDialogHint))
		},
		okDisabled: func() bool {
			bad := strings.TrimSpace(badEd.String())
			good := strings.TrimSpace(goodEd.String())
			if !validRev(bad) {
				return true
			}
			if good != "" && (strings.HasPrefix(good, "-") || good == bad) {
				return true
			}
			return false
		},
		onOK: func() bool {
			w.ws.BisectStart(strings.TrimSpace(badEd.String()), strings.TrimSpace(goodEd.String()))
			return true
		},
	})
}

func (w *Window) canCommitFixup() bool {
	rs := w.repo()
	if rs == nil || w.readOnly() || rs.Operation.Active() {
		return false
	}
	_, _, _, conflicts := rs.Status.Counts()
	if conflicts > 0 {
		return false
	}
	w.buildRows()
	scope := w.commitScope()
	return !scope.commitBlocked() && (scope.files > 0 || w.ws.CommittableCount() > 0)
}

func (w *Window) commitAsFixup(target domain.Commit, squash bool) {
	if w.guardReadOnly() || !w.canCommitFixup() {
		return
	}
	w.buildRows()
	scope := w.commitScope()
	paths := append([]string(nil), scope.paths...)

	proceed := func() {
		if !squash {
			w.ws.CommitFixup(target.Hash, false, "", paths, w.cm.signOff, w.cm.noVerify)
			return
		}
		w.openSquashTargetCommitDialog(target, paths)
	}

	if scope.partial > 0 {
		okLabel := w.t(i18n.FixupMenuCommitFixup, domain.ShortHash(target.Hash))
		if squash {
			okLabel = w.t(i18n.FixupSquashDialogOK)
		}
		w.openDialog(&dialog{
			title: w.t(i18n.WorkspaceDialogCommitScopeTitle), ok: okLabel, width: 500,
			body: func(f *form) {
				f.text(w.pluralT(scope.partial, i18n.WorkspaceDialogCommitScopeBodyOne, i18n.WorkspaceDialogCommitScopeBodyMany))
			},
			onOK: func() bool {
				proceed()
				return true
			},
		})
		return
	}
	proceed()
}

func (w *Window) openSquashTargetCommitDialog(target domain.Commit, paths []string) {
	extraField := &textareaField{
		ed:          text.NewEditor(""),
		label:       w.t(i18n.FixupSquashDialogLabel),
		placeholder: "",
	}
	short := domain.ShortHash(target.Hash)
	w.openDialog(&dialog{
		title:    w.t(i18n.FixupSquashDialogTitle, short),
		ok:       w.t(i18n.FixupSquashDialogOK),
		textarea: idSquashExtraText,
		focus:    idSquashExtraText,
		width:    580,
		body: func(f *form) {
			f.custom(116, func(r ui.Rect) { extraField.paint(w, idSquashExtraText, r) })
			f.gap(8)
			f.muted(w.t(i18n.FixupSquashDialogHint, target.Subject))
		},
		onOK: func() bool {
			w.ws.CommitFixup(target.Hash, true, extraField.ed.String(), paths, w.cm.signOff, w.cm.noVerify)
			return true
		},
	})
}
