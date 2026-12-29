package viffui

import (
	"path/filepath"

	vapp "viff/internal/app"
	"viff/internal/i18n"
	"viff/internal/sshpath"
)

// readOnly reports that the active repository is opened over SSH and currently
// locked against Git writes. The same flag disables Git write actions and
// labels the window, so a control cannot be active while the application layer
// would refuse it.
func (w *Window) readOnly() bool { return w.ws.ReadOnly() }

// isSSH reports whether the active repository is opened over SSH, regardless of
// whether session-scoped Git writes are unlocked. Features that write directly
// to local disk, invoke local helper binaries, or launch the local desktop file
// manager/external editor check isSSH() rather than readOnly().
func (w *Window) isSSH() bool {
	rs := w.repo()
	return rs != nil && rs.Repo.IsSSH()
}

func (w *Window) remoteDisplayHost() string {
	rs := w.repo()
	if rs == nil {
		return ""
	}
	if target, err := sshpath.Parse(rs.Repo.Root); err == nil {
		return target.Display()
	}
	return rs.Repo.Root
}

func (w *Window) confirmEnableRemoteWrites() {
	rs := w.repo()
	if rs == nil || !rs.Repo.IsSSH() {
		return
	}
	targetRoot := rs.Repo.Root
	host := w.remoteDisplayHost()
	w.confirm(
		w.t(i18n.RemoteUnlockDialogTitle),
		w.t(i18n.RemoteUnlockDialogBody, host),
		w.t(i18n.RemoteUnlockConfirm),
		func() {
			if cur := w.repo(); cur == nil || cur.Repo.Root != targetRoot {
				return
			}
			w.ws.SetRemoteWrites(true)
			w.ws.Notify(vapp.NoticeInfo, w.t(i18n.RemoteNoticeUnlocked), host)
		},
	)
}

func (w *Window) lockRemoteWrites() {
	if !w.isSSH() || !w.ws.RemoteWritesUnlocked() {
		return
	}
	host := w.remoteDisplayHost()
	if !w.ws.SetRemoteWrites(false) {
		w.ws.Notify(vapp.NoticeWarning, w.t(i18n.ChromeStatusRemoteWritable), w.ws.ErrorText(vapp.ErrRepositoryBusy))
		return
	}
	w.ws.Notify(vapp.NoticeInfo, w.t(i18n.RemoteNoticeLocked), host)
}

func (w *Window) toggleRemoteWrites() {
	if !w.isSSH() {
		return
	}
	if w.ws.RemoteWritesUnlocked() {
		w.lockRemoteWrites()
		return
	}
	w.confirmEnableRemoteWrites()
}

// repoPath is the copy-friendly absolute location of a repository-relative
// path: a local path or user@host:/path for an SSH repository.
func (w *Window) repoPath(rel string) string {
	rs := w.repo()
	if rs == nil {
		return rel
	}
	if rs.Repo.IsSSH() {
		return sshpath.DisplayPath(rs.Repo.Root, rel)
	}
	return filepath.Join(rs.Repo.Root, filepath.FromSlash(rel))
}

// repoRootLabel is the secondary line for a repository: the home-shortened
// path locally, user@host:path for a remote one.
func repoRootLabel(root string) string {
	if sshpath.Is(root) {
		return sshpath.Display(root)
	}
	return shortenHome(root)
}

// repoRootName is the short name shown in lists and badges. filepath.Base also
// works for a URL, but Name keeps the employee path segment for a server root.
func repoRootName(root string) string {
	if sshpath.Is(root) {
		return sshpath.Name(root)
	}
	return filepath.Base(root)
}

// repoRootHint is the full identity shown in a tooltip.
func repoRootHint(root string) string {
	if sshpath.Is(root) {
		return sshpath.Display(root) + "\n" + root
	}
	return root
}

// guardReadOnly is the common refusal for a write dialog that a shortcut or a
// menu could still reach. Returning true means the caller must stop; the
// notification says where the change belongs.
func (w *Window) guardReadOnly() bool {
	if !w.readOnly() {
		return false
	}
	w.ws.Notify(vapp.NoticeInfo, w.t(i18n.ChromeStatusReadOnly), w.t(i18n.WorkspaceTipReadOnly))
	return true
}
