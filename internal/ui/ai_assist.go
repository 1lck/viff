package viffui

import (
	"context"
	"errors"
	"strings"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"viff/internal/ai"
	vapp "viff/internal/app"
	"viff/internal/i18n"
)

func (w *Window) currentAIConfig() (ai.Config, vapp.NoticeAction) {
	s := w.ws.Settings
	cfg := ai.Config{
		Protocol: ai.ParseProtocol(s.AIProtocol),
		Endpoint: s.AIEndpoint,
		APIKey:   s.AIKey,
		Model:    s.AIModel,
		Language: s.Language,
	}
	openSettings := vapp.NoticeAction{
		Title: w.t(i18n.WorkspaceAIOpenSettings),
		Run:   func() { w.openSettingsAt(2) },
	}
	return cfg, openSettings
}

// openPRDescriptionDialog opens the interactive Pull Request description
// generator for preferredHead (defaulting to the active branch). Requests never
// fire automatically on open; clicking Generate checks endpoint configuration
// and honors AIConfirmGenerate before contacting the user's configured model.
func (w *Window) openPRDescriptionDialog(preferredHead string) {
	if w.repo() == nil {
		return
	}
	defBase, defHead := w.ws.DefaultPRBranches(preferredHead)
	baseEd := text.NewEditor(defBase)
	headEd := text.NewEditor(defHead)
	titleEd := text.NewEditor("")
	bodyField := &textareaField{
		ed:          text.NewEditor(""),
		label:       w.t(i18n.AIPRFieldBody),
		placeholder: w.t(i18n.AIPRPlaceholderBody),
	}

	var (
		dlg          *dialog
		generating   bool
		hasGenerated bool
		awaitConfirm bool
		statsLine    string
		cancelReq    context.CancelFunc
		closed       bool
		reqSeq       uint64
	)

	stopInFlight := func() {
		if cancelReq != nil {
			cancelReq()
			cancelReq = nil
		}
		generating = false
	}

	validateRefs := func() (string, string, bool) {
		baseRef := strings.TrimSpace(baseEd.String())
		headRef := strings.TrimSpace(headEd.String())
		if baseRef == "" || headRef == "" || baseRef == headRef {
			awaitConfirm = false
			if dlg != nil {
				dlg.err = w.t(i18n.AIPRErrorBranchesRequired)
			}
			w.Invalidate()
			return "", "", false
		}
		if strings.HasPrefix(baseRef, "-") || strings.HasPrefix(headRef, "-") {
			awaitConfirm = false
			if dlg != nil {
				dlg.err = w.t(i18n.AIPRErrorInvalidRevision)
			}
			w.Invalidate()
			return "", "", false
		}
		return baseRef, headRef, true
	}

	runGenerate := func() {
		cfg, openSettings := w.currentAIConfig()
		if !cfg.Ready() {
			awaitConfirm = false
			if dlg != nil {
				dlg.err = w.t(i18n.WorkspaceAINotConfigured)
			}
			w.ws.Notify(vapp.NoticeWarning, w.t(i18n.WorkspaceAINotConfigured), "", openSettings)
			w.Invalidate()
			return
		}
		baseRef, headRef, ok := validateRefs()
		if !ok {
			return
		}
		stopInFlight()
		if dlg != nil {
			dlg.err = ""
		}
		awaitConfirm = false
		generating = true
		reqSeq++
		seq := reqSeq
		ctx, cancel := context.WithCancel(context.Background())
		cancelReq = cancel
		w.Invalidate()

		w.ws.GeneratePRDescription(ctx, cfg, baseRef, headRef, func(res vapp.PRDescriptionResult, err error) {
			if closed || seq != reqSeq || (w.dialog != dlg && w.suspendedDialog != dlg) {
				return
			}
			generating = false
			cancelReq = nil
			if errors.Is(err, context.Canceled) {
				w.Invalidate()
				return
			}
			if err != nil {
				dlg.err = err.Error()
				w.Invalidate()
				return
			}
			hasGenerated = true
			statsLine = w.t(i18n.AIPRStatsSummary, res.CommitCount, res.FileCount, res.BaseRef, res.HeadRef)
			setText(titleEd, res.Draft.Title)
			setText(bodyField.ed, res.Draft.Body)
			w.Invalidate()
		})
	}

	onClickGenerate := func() {
		if generating {
			return
		}
		cfg, openSettings := w.currentAIConfig()
		if !cfg.Ready() {
			awaitConfirm = false
			if dlg != nil {
				dlg.err = w.t(i18n.WorkspaceAINotConfigured)
			}
			w.ws.Notify(vapp.NoticeWarning, w.t(i18n.WorkspaceAINotConfigured), "", openSettings)
			w.Invalidate()
			return
		}
		if _, _, ok := validateRefs(); !ok {
			return
		}
		if w.confirmAIGenerate() {
			awaitConfirm = true
			if dlg != nil {
				dlg.err = ""
			}
			w.Invalidate()
			return
		}
		runGenerate()
	}

	formatMarkdown := func() string {
		title := strings.TrimSpace(titleEd.String())
		body := strings.TrimSpace(bodyField.ed.String())
		switch {
		case title != "" && body != "":
			return "# " + title + "\n\n" + body + "\n"
		case title != "":
			return "# " + title + "\n"
		default:
			return body
		}
	}

	dlg = &dialog{
		title:    w.t(i18n.AIPRDialogTitle),
		ok:       w.t(i18n.AIPRButtonCopyAll),
		cancel:   w.t(i18n.WorkspaceButtonClose),
		extra:    w.t(i18n.AIPRButtonCopyTitle),
		focus:    idAIPRGenerate,
		textarea: idAIPRBody,
		width:    720,
		okDisabled: func() bool {
			return strings.TrimSpace(titleEd.String()) == "" && strings.TrimSpace(bodyField.ed.String()) == ""
		},
		extraDisabled: func() bool {
			return strings.TrimSpace(titleEd.String()) == ""
		},
		onExtra: func() {
			if t := strings.TrimSpace(titleEd.String()); t != "" {
				w.copyText(t)
				w.ws.Notify(vapp.NoticeInfo, w.t(i18n.AIPRNoticeCopied), t)
			}
		},
		onCancel: func() {
			closed = true
			stopInFlight()
		},
		onOK: func() bool {
			md := formatMarkdown()
			if strings.TrimSpace(md) == "" {
				return false
			}
			closed = true
			stopInFlight()
			w.copyText(md)
			w.ws.Notify(vapp.NoticeInfo, w.t(i18n.AIPRNoticeCopied), "")
			return true
		},
		body: func(f *form) {
			f.labelW = 165
			f.field(w.t(i18n.AIPRFieldBase), baseEd, "main", strings.TrimSpace(baseEd.String()) == "")
			f.field(w.t(i18n.AIPRFieldHead), headEd, "HEAD", strings.TrimSpace(headEd.String()) == "")
			f.labelW = 0

			// Action bar: Generate / Regenerate + summary line.
			f.custom(32, func(r ui.Rect) {
				genLabel := w.t(i18n.AIPRButtonGenerate)
				if generating {
					genLabel = w.t(i18n.AIPRButtonGenerating)
				} else if hasGenerated {
					genLabel = w.t(i18n.AIPRButtonRegenerate)
				}
				bw := w.buttonWidth(genLabel)
				if w.button(idAIPRGenerate, rect(r.X, r.Y+2, bw, buttonH), genLabel, btnDefault, generating) {
					w.after(onClickGenerate)
				}
				if statsLine != "" {
					sx := r.X + bw + 12
					if sx < right(r)-20 {
						w.p.text(statsLine, rect(sx, r.Y, right(r)-sx, r.Height), w.uiSmall, regular, w.pal.TextSecond)
					}
				}
			})

			if awaitConfirm && !generating {
				f.gap(8)
				prompt := w.t(i18n.AIPRConfirmPrompt, strings.TrimSpace(baseEd.String()), strings.TrimSpace(headEd.String()))
				lines := w.c.WrapLines(nil, prompt, w.uiSmall, regular, f.rowW()-24, 3)
				bannerH := float32(len(lines))*18 + 46
				f.custom(bannerH, func(br ui.Rect) {
					w.p.outline(br, 6, 1, w.pal.BannerBorder, w.pal.Banner)
					for i, line := range lines {
						w.p.text(line, rect(br.X+12, br.Y+8+float32(i)*18, br.Width-24, 18), w.uiSmall, regular, w.pal.Text)
					}
					by := bottom(br) - buttonH - 6
					okLbl := w.t(i18n.AIPRConfirmButton)
					okW := w.buttonWidth(okLbl)
					cancelLbl := w.t(i18n.CommonCancel)
					cancelW := w.buttonWidth(cancelLbl)
					okX := right(br) - 10 - okW
					cancelX := okX - 8 - cancelW
					if w.button(idAIPRConfirmCancel, rect(cancelX, by, cancelW, buttonH), cancelLbl, btnNormal, false) {
						w.after(func() { awaitConfirm = false })
					}
					if w.button(idAIPRConfirmOK, rect(okX, by, okW, buttonH), okLbl, btnDefault, false) {
						w.after(runGenerate)
					}
				})
			}

			f.gap(8)
			f.field(w.t(i18n.AIPRFieldTitle), titleEd, w.t(i18n.AIPRPlaceholderTitle), false)
			f.custom(200, func(r ui.Rect) { bodyField.paint(w, idAIPRBody, r) })
		},
	}
	w.openDialog(dlg)
}

// startAISpotCheck triggers an advisory AI pre-commit review of the current
// commit scope (checked files if any are checked, otherwise staged or
// working-tree changes), honoring AIConfirmGenerate before sending diffs.
func (w *Window) startAISpotCheck() {
	v := &w.cm
	if v.spotBusy || w.repo() == nil {
		return
	}
	cfg, openSettings := w.currentAIConfig()
	if !cfg.Ready() {
		w.ws.Notify(vapp.NoticeWarning, w.t(i18n.WorkspaceAINotConfigured), "", openSettings)
		return
	}
	w.buildRows()
	scope := w.commitScope()
	checked := append([]string(nil), scope.paths...)

	if w.confirmAIGenerate() && v.spotRect.Width > 0 {
		items := []item{
			{title: w.t(i18n.AISpotCheckConfirmAsk), label: true},
			{buttons: []item{
				{title: w.t(i18n.CommonCancel)},
				{title: w.t(i18n.AISpotCheckConfirmRun), run: func() {
					w.requestAISpotCheck(cfg, checked, openSettings)
				}},
			}},
		}
		w.openMenuAbove(v.spotRect, items, 240)
		return
	}
	if w.confirmAIGenerate() {
		w.confirm(w.t(i18n.AISpotCheckDialogTitle), w.t(i18n.AISpotCheckConfirmAsk), w.t(i18n.AISpotCheckConfirmRun), func() {
			w.requestAISpotCheck(cfg, checked, openSettings)
		})
		return
	}
	w.requestAISpotCheck(cfg, checked, openSettings)
}

func (w *Window) requestAISpotCheck(cfg ai.Config, checkedPaths []string, openSettings vapp.NoticeAction) {
	v := &w.cm
	if v.spotBusy || w.repo() == nil {
		return
	}
	v.cancelSpotCheck()
	ctx, cancel := context.WithCancel(context.Background())
	v.spotCancel = cancel
	v.spotBusy = true
	seq := v.spotSeq
	w.Invalidate()
	w.ws.SpotCheckChanges(ctx, cfg, checkedPaths, func(res vapp.SpotCheckResult, err error) {
		if seq != v.spotSeq {
			return
		}
		v.spotCancel = nil
		v.spotBusy = false
		if errors.Is(err, context.Canceled) {
			w.Invalidate()
			return
		}
		if err != nil {
			msg := err.Error()
			if errors.Is(err, vapp.ErrNoSpotCheckChanges) {
				msg = w.t(i18n.AISpotCheckErrorNoChanges)
			}
			w.ws.Notify(vapp.NoticeError, w.t(i18n.AISpotCheckGenerateFailed), msg, openSettings)
			w.Invalidate()
			return
		}
		w.openSpotCheckResultDialog(res)
		w.Invalidate()
	})
}

func (w *Window) openSpotCheckResultDialog(res vapp.SpotCheckResult) {
	scroll := &scroller{}
	scopeSummary := w.t(i18n.AISpotCheckScopeWorking, res.FileCount)
	switch res.Scope {
	case vapp.SpotScopeChecked:
		scopeSummary = w.t(i18n.AISpotCheckScopeChecked, res.FileCount)
	case vapp.SpotScopeStaged:
		scopeSummary = w.t(i18n.AISpotCheckScopeStaged, res.FileCount)
	}

	w.openDialog(&dialog{
		title:    w.t(i18n.AISpotCheckDialogTitle),
		ok:       w.t(i18n.WorkspaceButtonClose),
		noCancel: true,
		extra:    w.t(i18n.AISpotCheckCopyFindings),
		width:    660,
		onExtra: func() {
			w.copyText(res.Findings)
			w.ws.Notify(vapp.NoticeInfo, w.t(i18n.AISpotCheckNoticeCopied), "")
		},
		body: func(f *form) {
			f.bold(scopeSummary)
			f.muted(w.t(i18n.AISpotCheckNonBlocking))
			f.gap(6)
			f.custom(260, func(box ui.Rect) {
				w.p.outline(box, 6, 1, w.pal.ControlBorder, w.pal.Island)
				inner := inset(box, 10, 8)
				if inner.Width <= 0 || inner.Height <= 0 {
					return
				}
				var wrapped []string
				for _, para := range strings.Split(res.Findings, "\n") {
					if strings.TrimSpace(para) == "" {
						wrapped = append(wrapped, "")
						continue
					}
					lines := w.c.WrapLines(nil, para, w.uiFont, regular, max(80, inner.Width-14), 64)
					wrapped = append(wrapped, lines...)
				}
				const rowStep = float32(20)
				contentH := float32(len(wrapped))*rowStep + 8
				scroll.clamp(contentH, inner.Height)
				w.onScrollIn(box, func(dx, dy float32) {
					scroll.Y += dy
					scroll.clamp(contentH, inner.Height)
				})
				w.c.Clip(inner)
				first := max(0, int(scroll.Y/rowStep))
				last := min(len(wrapped), int((scroll.Y+inner.Height)/rowStep)+2)
				for i := first; i < last; i++ {
					y := inner.Y + float32(i)*rowStep - scroll.Y
					w.p.text(wrapped[i], rect(inner.X, y, inner.Width-10, rowStep), w.uiFont, regular, w.pal.Text)
				}
				w.c.Unclip()
				w.vbar(idAISpotCheckScroll, rect(box.X+1, inner.Y, box.Width-2, inner.Height), scroll, contentH)
			})
		},
	})
}
