package app

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"viff/internal/domain"
	"viff/internal/gitcli"
	"viff/internal/storage"
)

func TestWorkspaceAskpassPromptResolveAndCancel(t *testing.T) {
	f := newFixture(t)
	f.write("a.txt", "one\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "init")
	f.open()

	runner := f.w.Git.(*gitcli.Runner)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Opt-in context delivers prompt through PendingAskpass and ResolveAskpass.
	resCh := make(chan gitcli.AskpassResponse, 1)
	errCh := make(chan error, 1)
	go func() {
		resp, err := runner.Askpass(gitcli.WithAskpass(ctx), gitcli.AskpassRequest{
			Prompt: "Enter passphrase for key '/tmp/id_ed25519':",
			Mode:   gitcli.AskpassSecret,
		})
		resCh <- resp
		errCh <- err
	}()

	f.settle(func() bool { return f.w.PendingAskpass() != nil })
	p := f.w.PendingAskpass()
	if p == nil || p.Mode != gitcli.AskpassSecret {
		t.Fatalf("PendingAskpass = %+v, want AskpassSecret", p)
	}

	f.w.ResolveAskpass(p.ID, "my-passphrase", true)
	if err := <-errCh; err != nil {
		t.Fatalf("askpass err = %v", err)
	}
	resp := <-resCh
	if !resp.Confirmed || resp.Value != "my-passphrase" {
		t.Fatalf("resp = %+v, want confirmed my-passphrase", resp)
	}
	if f.w.PendingAskpass() != nil {
		t.Fatal("PendingAskpass still non-nil after ResolveAskpass")
	}

	// Task cancellation drops the queued prompt and unblocks handleAskpass.
	taskCtx, taskCancel := context.WithCancel(context.Background())
	go func() {
		_, err := runner.Askpass(taskCtx, gitcli.AskpassRequest{Prompt: "Password:", Mode: gitcli.AskpassSecret})
		errCh <- err
	}()
	f.settle(func() bool { return f.w.PendingAskpass() != nil })
	taskCancel()
	if err := <-errCh; err == nil {
		t.Fatal("expected error after context cancel")
	}
	f.settle(func() bool { return f.w.PendingAskpass() == nil })
}

func TestWorkspaceAskpassEnabledForManualFetchOnly(t *testing.T) {
	f := newFixture(t)
	remote, _ := filepath.EvalSymlinks(t.TempDir())
	cmd := exec.Command("git", "init", "-q", "--bare", "-b", "main", remote)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v\n%s", err, out)
	}
	f.write("a.txt", "one\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "init")
	f.git("remote", "add", "origin", remote)
	f.git("push", "-q", "-u", "origin", "main")
	f.open()

	runner := f.w.Git.(*gitcli.Runner)
	if runner.Askpass == nil {
		t.Fatal("NewWorkspace did not wire runner.Askpass")
	}

	// Verify RunOptions.Askpass wiring: quiet background fetch leaves ctx
	// non-interactive, while manual RunOptions{Askpass: true} enables it.
	probe := &askpassContextSpy{Git: f.w.Git}
	f.w.Git = probe

	f.w.Fetch(true)
	f.settle(func() bool { return !f.w.Busy() && !f.w.Pending() })
	if probe.lastCtx == nil {
		t.Fatal("quiet fetch did not call Git.Fetch")
	}
	if gitcli.AskpassEnabled(probe.lastCtx) {
		t.Fatal("quiet background fetch must not opt in to askpass")
	}

	f.w.Fetch(false)
	f.settle(func() bool { return !f.w.Busy() && !f.w.Pending() })
	if !gitcli.AskpassEnabled(probe.lastCtx) {
		t.Fatal("manual fetch must opt in to askpass")
	}
}

type askpassContextSpy struct {
	Git
	lastCtx context.Context
}

func (s *askpassContextSpy) Fetch(ctx context.Context, repo domain.Repo, remote string, prune bool, progress func(string)) error {
	s.lastCtx = ctx
	return s.Git.Fetch(ctx, repo, remote, prune, progress)
}

func TestWorkspaceCancelTaskDropsPendingAskpass(t *testing.T) {
	f := newFixture(t)
	f.write("a.txt", "one\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "init")
	f.open()

	runner := f.w.Git.(*gitcli.Runner)
	done := make(chan error, 1)
	f.w.Run("AskpassTask", func(ctx context.Context, _ domain.Repo, _ func(string)) error {
		_, err := runner.Askpass(ctx, gitcli.AskpassRequest{
			Prompt: "Enter passphrase:",
			Mode:   gitcli.AskpassSecret,
		})
		done <- err
		return err
	}, RunOptions{Askpass: true})

	f.settle(func() bool { return f.w.PendingAskpass() != nil && len(f.w.Tasks) > 0 })
	f.w.CancelTask(f.w.Tasks[0].ID)

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected error after CancelTask")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("CancelTask did not unblock handleAskpass")
	}
	f.settle(func() bool { return !f.w.Busy() && !f.w.Pending() && f.w.PendingAskpass() == nil })
}

func TestWorkspaceDisposeUnblocksPendingAskpass(t *testing.T) {
	w := NewWorkspace(&gitcli.Runner{}, storage.Defaults(), nil)
	runner := w.Git.(*gitcli.Runner)

	done := make(chan error, 1)
	go func() {
		_, err := runner.Askpass(context.Background(), gitcli.AskpassRequest{
			Prompt: "Enter passphrase:",
			Mode:   gitcli.AskpassSecret,
		})
		done <- err
	}()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		w.Drain()
		if w.PendingAskpass() != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if w.PendingAskpass() == nil {
		t.Fatal("askpass prompt did not queue")
	}

	w.Dispose()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected error when workspace disposes")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Dispose did not unblock handleAskpass")
	}
}

func TestWorkspaceNotifyErrorAuthOffersGitSettingsAction(t *testing.T) {
	w := NewWorkspace(&gitcli.Runner{}, storage.Defaults(), nil)
	opened := 0
	w.OpenGitSettings = func() { opened++ }

	w.NotifyError("Clone failed", &gitcli.Error{Kind: gitcli.ErrAuth, Stderr: "fatal: Authentication failed"})
	if len(w.Notifications) != 1 {
		t.Fatalf("notifications = %d, want 1", len(w.Notifications))
	}
	n := w.Notifications[0]
	if len(n.Actions) != 1 || n.Actions[0].Title != "Git Settings…" {
		t.Fatalf("auth notification actions = %+v, want Git Settings…", n.Actions)
	}
	n.Actions[0].Run()
	if opened != 1 {
		t.Fatalf("OpenGitSettings called %d times, want 1", opened)
	}

	// Non-auth errors and SVN auth errors must not offer Git Settings.
	w.NotifyError("Failed", &gitcli.Error{Kind: gitcli.ErrLocked, Stderr: "index.lock"})
	w.NotifyError("SVN failed", &gitcli.Error{Tool: "svn", Kind: gitcli.ErrAuth, Stderr: "svn: E170001: Authorization failed"})
	if len(w.Notifications) != 3 {
		t.Fatalf("notifications = %d, want 3", len(w.Notifications))
	}
	if len(w.Notifications[1].Actions) != 0 {
		t.Fatalf("non-auth notification got unexpected actions: %+v", w.Notifications[1].Actions)
	}
	if len(w.Notifications[2].Actions) != 0 {
		t.Fatalf("svn auth notification got unexpected actions: %+v", w.Notifications[2].Actions)
	}
}
