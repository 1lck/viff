package viffui

import (
	"strings"

	"github.com/vivaui/viva/text"

	vapp "viff/internal/app"
	"viff/internal/gitcli"
	"viff/internal/i18n"
)

// syncAskpassDialog opens or dismisses the modal SSH_ASKPASS dialog on the UI
// thread to match the workspace's active prompt.
func (w *Window) syncAskpassDialog() {
	p := w.ws.PendingAskpass()
	if p == nil {
		if w.askpassID != 0 {
			w.askpassID = 0
			w.dialog = w.suspendedDialog
			w.suspendedDialog = nil
		}
		return
	}
	if w.askpassID == p.ID {
		return
	}
	if w.dialog != nil && w.askpassID == 0 {
		w.suspendedDialog = w.dialog
	}
	w.askpassID = p.ID

	switch p.Mode {
	case gitcli.AskpassConfirm:
		w.openAskpassConfirm(p)
	case gitcli.AskpassInfo:
		w.openAskpassInfo(p)
	case gitcli.AskpassText:
		w.openAskpassText(p)
	default:
		w.openAskpassSecret(p)
	}
}

func (w *Window) restoreAfterAskpass() {
	w.askpassID = 0
	if w.suspendedDialog == nil {
		return
	}
	// submitDialog and closeDialog clear w.dialog right after onOK/onCancel
	// return, so restore the suspended dialog in the deferred pass. Keep
	// w.suspendedDialog intact until then: a sequential prompt (such as HTTPS
	// Username followed immediately by Password) runs syncAskpassDialog before
	// runDeferred on the next wake and must not drop the original dialog.
	w.after(func() {
		if w.askpassID != 0 {
			return
		}
		if w.dialog == nil && w.suspendedDialog != nil {
			w.dialog = w.suspendedDialog
		}
		w.suspendedDialog = nil
	})
}

func isGitHTTPPrompt(prompt string) bool {
	s := strings.ToLower(strings.TrimSpace(prompt))
	return strings.Contains(s, "http://") ||
		strings.Contains(s, "https://") ||
		strings.HasPrefix(s, "password for ")
}

func (w *Window) openAskpassText(p *vapp.AskpassPrompt) {
	ed := text.NewEditor("")
	resolved := false
	prompt := strings.TrimSpace(p.Prompt)
	w.openDialog(&dialog{
		title: w.t(i18n.AskpassTitleGitAuth),
		width: 480,
		body: func(f *form) {
			f.labelW = 96
			if prompt != "" {
				f.text(prompt)
				f.gap(4)
			}
			id := f.field(
				w.t(i18n.AskpassLabelUsername),
				ed,
				w.t(i18n.AskpassPlaceholderUsername),
				false,
			)
			if !w.dialog.focused {
				w.dialog.focus = id
			}
			f.muted(w.t(i18n.AskpassHintCredentialsNoSave))
		},
		okDisabled: func() bool { return strings.TrimSpace(ed.String()) == "" },
		onOK: func() bool {
			val := strings.TrimSpace(ed.String())
			setText(ed, "")
			resolved = true
			w.restoreAfterAskpass()
			w.ws.ResolveAskpass(p.ID, val, true)
			return true
		},
		onCancel: func() {
			setText(ed, "")
			if !resolved {
				resolved = true
				w.restoreAfterAskpass()
				w.ws.ResolveAskpass(p.ID, "", false)
			}
		},
	})
}

func (w *Window) openAskpassSecret(p *vapp.AskpassPrompt) {
	ed := text.NewEditor("")
	shown := false
	resolved := false
	prompt := strings.TrimSpace(p.Prompt)
	title := w.t(i18n.AskpassTitleAuth)
	label := w.t(i18n.AskpassLabelPassword)
	placeholder := w.t(i18n.AskpassPlaceholder)
	showTip := w.t(i18n.AskpassShowSecret)
	hint := w.t(i18n.AskpassHintNoSave)
	if isGitHTTPPrompt(prompt) {
		title = w.t(i18n.AskpassTitleGitAuth)
		placeholder = w.t(i18n.AskpassPlaceholderPassword)
		showTip = w.t(i18n.AskpassShowPassword)
		hint = w.t(i18n.AskpassHintCredentialsNoSave)
	} else if strings.Contains(strings.ToLower(prompt), "passphrase") {
		label = w.t(i18n.AskpassLabelPassphrase)
	}
	w.openDialog(&dialog{
		title: title,
		width: 480,
		body: func(f *form) {
			f.labelW = 96
			if prompt != "" {
				f.text(prompt)
				f.gap(4)
			}
			id := f.secretFieldWithID(
				idAskpassEye,
				label,
				ed,
				&shown,
				placeholder,
				showTip,
				!shown,
			)
			if !w.dialog.focused {
				w.dialog.focus = id
			}
			f.muted(hint)
		},
		okDisabled: func() bool { return ed.String() == "" },
		onOK: func() bool {
			val := ed.String()
			setText(ed, "")
			resolved = true
			w.restoreAfterAskpass()
			w.ws.ResolveAskpass(p.ID, val, true)
			return true
		},
		onCancel: func() {
			setText(ed, "")
			if !resolved {
				resolved = true
				w.restoreAfterAskpass()
				w.ws.ResolveAskpass(p.ID, "", false)
			}
		},
	})
}

func (w *Window) openAskpassConfirm(p *vapp.AskpassPrompt) {
	resolved := false
	prompt := strings.TrimSpace(p.Prompt)
	w.openDialog(&dialog{
		title: w.t(i18n.AskpassTitleConfirm),
		ok:    w.t(i18n.AskpassContinue),
		width: 500,
		body: func(f *form) {
			if prompt != "" {
				f.text(prompt)
			}
		},
		onOK: func() bool {
			resolved = true
			w.restoreAfterAskpass()
			w.ws.ResolveAskpass(p.ID, "", true)
			return true
		},
		onCancel: func() {
			if !resolved {
				resolved = true
				w.restoreAfterAskpass()
				w.ws.ResolveAskpass(p.ID, "", false)
			}
		},
	})
}

func (w *Window) openAskpassInfo(p *vapp.AskpassPrompt) {
	resolved := false
	prompt := strings.TrimSpace(p.Prompt)
	w.openDialog(&dialog{
		title:    w.t(i18n.AskpassTitleNotice),
		noCancel: true,
		width:    460,
		body: func(f *form) {
			if prompt != "" {
				f.text(prompt)
			}
		},
		onOK: func() bool {
			resolved = true
			w.restoreAfterAskpass()
			w.ws.ResolveAskpass(p.ID, "", true)
			return true
		},
		onCancel: func() {
			if !resolved {
				resolved = true
				w.restoreAfterAskpass()
				w.ws.ResolveAskpass(p.ID, "", false)
			}
		},
	})
}
