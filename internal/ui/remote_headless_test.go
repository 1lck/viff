//go:build vivahead

package viffui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/gitcli"
	"viff/internal/sshpath"
)

// uiLocalSSH maps the remote identity to the fixture checkout. The window,
// the application layer and the real Git adapter all run; only ssh is
// replaced, so this test exercises the read-only path on every platform.
type uiLocalSSH struct {
	dir string
	env []string
}

func (l *uiLocalSSH) Command(ctx context.Context, _ sshpath.Repo, _ string, args []string) (*exec.Cmd, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", l.dir}, args...)...)
	cmd.Env = append(os.Environ(), l.env...)
	return cmd, nil
}

func (l *uiLocalSSH) ReadFile(_ context.Context, _ domain.Repo, rel string) (gitcli.Content, error) {
	full := filepath.Join(l.dir, filepath.FromSlash(rel))
	st, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return gitcli.Content{}, nil
		}
		return gitcli.Content{}, err
	}
	if st.IsDir() {
		return gitcli.Content{Exists: true, Submodule: true}, nil
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return gitcli.Content{}, err
	}
	return gitcli.Content{Exists: true, Data: data, Size: st.Size(), Mode: "100644"}, nil
}

func (l *uiLocalSSH) Operation(context.Context, domain.Repo) (domain.Operation, error) {
	return domain.Operation{}, nil
}

func (l *uiLocalSSH) IndexRevision(_ context.Context, _ domain.Repo, _ string) (string, error) {
	st, err := os.Stat(filepath.Join(l.dir, ".git", "index"))
	if os.IsNotExist(err) {
		return "missing", nil
	}
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(st.ModTime().UnixNano(), 10), nil
}

// TestRemoteRepositoryReadOnly opens a repository through the SSH path with
// the system ssh replaced by a local transport, then checks what the window
// promises: status, refs, a readable file, no editor and no write.
func TestRemoteRepositoryReadOnly(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	tr := &uiLocalSSH{dir: f.dir, env: f.env}
	runner := &gitcli.Runner{Env: f.env, SSH: tr}
	f.ws.Git = runner
	f.ws.Caps = vapp.CapabilitiesOf(runner)
	root, err := sshpath.URLOf("ssh://test@example/", f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.win.openRepo(root)
	f.settle()

	rs := f.ws.Repo
	if rs == nil || !rs.Repo.IsSSH() || !f.win.readOnly() {
		t.Fatalf("repository is not read-only: %+v", rs)
	}
	if len(rs.Status.Entries) == 0 {
		t.Fatal("remote status is empty")
	}
	if len(rs.Refs) == 0 {
		t.Fatal("remote refs are empty")
	}
	if !f.s.HasText("SSH · read-only") {
		t.Fatal("status bar does not show the read-only SSH badge")
	}
	f.win.openRemote()
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, 2*time.Second)
	if !f.s.HasText("Open Remote Repository") || !f.s.HasText("Read-only over SSH.") {
		t.Fatal("remote dialog did not show its title and read-only note")
	}
	f.win.closeDialog()
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, 2*time.Second)
	if len(f.ws.Settings.Recent) == 0 || f.ws.Settings.Recent[0].Path != rs.Repo.Root {
		t.Fatalf("recent = %+v", f.ws.Settings.Recent)
	}

	f.win.openFileView("README.md", "", false)
	f.settleTab()
	tab := f.win.ed.cur()
	if tab == nil || tab.res == nil || !tab.res.New.Content.Exists {
		t.Fatalf("remote file did not load: %+v", tab)
	}
	if !strings.Contains(string(tab.res.New.Content.Data), "Viff demo") {
		t.Fatalf("remote file content = %q", tab.res.New.Content.Data)
	}
	if f.win.canEdit(tab) {
		t.Fatal("the editor is offered on a read-only remote file")
	}

	called := false
	f.ws.Run("Test remote write", func(context.Context, domain.Repo, func(string)) error {
		called = true
		return nil
	}, vapp.RunOptions{})
	f.s.Settle(30*time.Millisecond, 2*time.Second)
	if called {
		t.Fatal("a write ran on a read-only remote repository")
	}

	if !remoteURLValid("dev", "/srv/app") {
		t.Fatal("a valid remote host/path was rejected")
	}
	if remoteURLValid("dev", "relative") || remoteURLValid("-bad", "/srv/app") {
		t.Fatal("invalid remote fields were accepted")
	}
	f.assertIdle()
}

func TestRemoteRepositorySessionWritesAndTerminalLaunch(t *testing.T) {
	f := newUIFixture(t)
	f.start(1440, 900)
	tr := &uiLocalSSH{dir: f.dir, env: f.env}
	runner := &gitcli.Runner{Env: f.env, SSH: tr}
	f.ws.Git = runner
	f.ws.Caps = vapp.CapabilitiesOf(runner)
	root, err := sshpath.URLOf("ssh://test@example:2222/", f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.win.openRepo(root)
	f.settle()

	// 1. Built-in TerminalLaunch routes to ssh -t at the remote repository path even while read-only.
	launch := f.ws.TerminalLaunch()
	if base := strings.TrimSuffix(strings.ToLower(filepath.Base(launch.Shell)), ".exe"); base != "ssh" || len(launch.Args) < 4 || launch.Args[0] != "-t" {
		t.Fatalf("unexpected SSH TerminalLaunch: %+v", launch)
	}
	if !f.s.HasText("Enable Writes…") || !f.s.HasText("SSH Terminal") {
		t.Fatalf("remote banner missing unlock/terminal buttons, texts=%v", f.s.Texts())
	}

	// 2. Unlock remote Git writes for this session via the confirmation dialog.
	hit, ok := findHitByID(f.s.Snapshot().Hits, idCmRemoteUnlock)
	if !ok {
		t.Fatal("missing idCmRemoteUnlock button")
	}
	if err := f.s.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("click unlock: %v", err)
	}
	f.s.Settle(30*time.Millisecond, 2*time.Second)
	if f.win.dialog == nil || !f.s.HasText("Enable Remote Git Writes") {
		t.Fatalf("expected Enable Remote Git Writes confirmation dialog, texts=%v", f.s.Texts())
	}
	okHit, ok := findHitByID(f.s.Snapshot().Hits, idDialogOK)
	if !ok {
		t.Fatal("missing idDialogOK in unlock confirmation")
	}
	if err := f.s.Click(okHit.Bounds.X+okHit.Bounds.Width/2, okHit.Bounds.Y+okHit.Bounds.Height/2); err != nil {
		t.Fatalf("confirm unlock: %v", err)
	}
	f.settle()

	if f.win.readOnly() || !f.ws.RemoteWritesUnlocked() {
		t.Fatal("expected remote writes unlocked after confirmation")
	}
	if !f.s.HasText("SSH · writable") || !f.s.HasText("Lock Read-Only") {
		t.Fatalf("expected writable status badge and Lock Read-Only button, texts=%v", f.s.Texts())
	}
	if f.s.HasText("Shelf") {
		t.Fatal("local-disk Shelf tab should remain hidden on SSH repositories even when Git writes are unlocked")
	}

	// Local-disk in-app file editor must stay disabled even when Git writes are unlocked.
	f.win.openFileView("README.md", "", false)
	f.settleTab()
	if f.win.canEdit(f.win.ed.cur()) {
		t.Fatal("local-disk file editor should remain disabled on SSH repositories")
	}

	// 3. Stage All and commit over the unlocked SSH transport!
	stageHit, ok := findHitByID(f.s.Snapshot().Hits, idCmStage)
	if !ok {
		t.Fatal("missing idCmStage button")
	}
	if err := f.s.Click(stageHit.Bounds.X+stageHit.Bounds.Width/2, stageHit.Bounds.Y+stageHit.Bounds.Height/2); err != nil {
		t.Fatalf("click stage all: %v", err)
	}
	f.settle()

	setText(f.win.cm.msg, "feat(remote): commit over unlocked ssh session")
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, time.Second)
	cmHit, ok := findHitByID(f.s.Snapshot().Hits, idCmCommit)
	if !ok {
		t.Fatal("missing idCmCommit button")
	}
	if err := f.s.Click(cmHit.Bounds.X+cmHit.Bounds.Width/2, cmHit.Bounds.Y+cmHit.Bounds.Height/2); err != nil {
		t.Fatalf("click commit: %v", err)
	}
	f.settle()
	if got := strings.TrimSpace(f.git("log", "-1", "--format=%s")); got != "feat(remote): commit over unlocked ssh session" {
		t.Fatalf("remote HEAD subject = %q", got)
	}

	// 4. Verify zh-CN & narrow 200px Commit dock layout, then lock back to read-only.
	f.ws.Settings.Language = "zh-CN"
	f.win.applyLanguage()
	f.ws.Settings.LeftPanelWidth = 200
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)
	if !f.s.HasText("SSH · 可写") || !f.s.HasText("恢复只读") {
		t.Fatalf("expected zh-CN writable labels, texts=%v", f.s.Texts())
	}
	lockHit, ok := findHitByID(f.s.Snapshot().Hits, idCmRemoteLock)
	if !ok {
		t.Fatal("missing idCmRemoteLock at 200px")
	}
	if err := f.s.Click(lockHit.Bounds.X+lockHit.Bounds.Width/2, lockHit.Bounds.Y+lockHit.Bounds.Height/2); err != nil {
		t.Fatalf("click lock: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	if !f.win.readOnly() || !f.s.HasText("SSH · 只读") {
		t.Fatalf("expected repository locked back to read-only, texts=%v", f.s.Texts())
	}

	// 5. Unlocking again and reopening/switching repositories automatically resets to read-only.
	f.ws.SetRemoteWrites(true)
	if f.win.readOnly() {
		t.Fatal("expected unlocked before reopen")
	}
	f.ws.Settings.Language = "en"
	f.win.applyLanguage()
	f.ws.Settings.LeftPanelWidth = 340
	f.win.openRepo(root)
	f.settle()
	if !f.win.readOnly() || f.ws.RemoteWritesUnlocked() {
		t.Fatal("reopening SSH repository did not reset session write unlock back to read-only")
	}

	f.assertIdle()
}
