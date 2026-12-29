package viffui

import (
	"github.com/vivaui/viva/app"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
)

func (w *Window) getClipboardText() (string, error) {
	read := w.clipboardText
	if read == nil {
		read = app.ClipboardText
	}
	return read()
}

// compareFileWithClipboard opens a pinned read-only diff tab comparing path (at
// commit, or the working tree when commit == "") against the current clipboard.
func (w *Window) compareFileWithClipboard(path, commit string) {
	if path == "" {
		return
	}
	clip, err := w.getClipboardText()
	if err != nil {
		w.ws.NotifyError(w.t(i18n.CompareMenuClipboard), err)
		return
	}
	if clip == "" {
		w.ws.Notify(vapp.NoticeInfo, w.t(i18n.CompareNoticeClipboardEmpty), "")
		return
	}
	clipCopy := clip
	title := domain.FileName(path) + " ↔ " + w.t(i18n.CompareLabelClipboard)
	w.showDiff(vapp.DiffSource{
		Path:          path,
		Commit:        commit,
		AdHoc:         true,
		AdHocTitle:    title,
		ClipboardText: &clipCopy,
	}, true)
}

// selectFileForCompare remembers path in the active window so the user can
// right-click a second file in the Project tree and compare the two directly.
func (w *Window) selectFileForCompare(path string) {
	if path == "" {
		return
	}
	w.markedComparePath = path
	w.ws.Notify(vapp.NoticeInfo, w.t(i18n.CompareNoticeSelected, domain.FileName(path)), "")
}

// compareTwoFiles opens a pinned read-only diff tab comparing oldPath and
// newPath in the active working tree.
func (w *Window) compareTwoFiles(oldPath, newPath string) {
	if oldPath == "" || newPath == "" || oldPath == newPath {
		return
	}
	title := domain.FileName(oldPath) + " ↔ " + domain.FileName(newPath)
	w.showDiff(vapp.DiffSource{
		OldPath:    oldPath,
		Path:       newPath,
		AdHoc:      true,
		AdHocTitle: title,
	}, true)
}
