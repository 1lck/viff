//go:build vivahead

package viffui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"viff/internal/i18n"
)

func clickHitCenter(t *testing.T, f *uiFixture, id ui.ID) {
	t.Helper()
	hit, ok := findHitByID(f.s.Snapshot().Hits, id)
	if !ok {
		t.Fatalf("missing hit for ID %v", id)
	}
	if err := f.s.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("Click(%v): %v", id, err)
	}
}

func TestHeadlessWorktreeCockpitAndMultiRepoSync(t *testing.T) {
	f := newUIFixture(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	t.Cleanup(func() { removeUITree(t, root) })

	// Bare remote A for f.dir (Repo A).
	remoteA := filepath.Join(root, "remote-a.git")
	runGitAt(t, f, root, "init", "-q", "--bare", "-b", "main", remoteA)
	f.git("remote", "set-url", "origin", remoteA)
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Repo A base")
	f.git("push", "-q", "-u", "origin", "main")

	// Linked worktree wt-agent on Repo A with 1 committed file + 1 dirty file.
	wtDir := filepath.Join(root, "wt-agent")
	f.git("worktree", "add", "-q", "-b", "feat/agent-cockpit", wtDir, "main")
	if err := os.WriteFile(filepath.Join(wtDir, "cockpit.txt"), []byte("from agent worktree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitAt(t, f, wtDir, "add", "-A")
	runGitAt(t, f, wtDir, "commit", "-q", "-m", "Agent cockpit commit")
	if err := os.WriteFile(filepath.Join(wtDir, "scratch.txt"), []byte("dirty work\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Independent Repo B + bare remote B with 1 unpushed outgoing commit.
	remoteB := filepath.Join(root, "remote-b.git")
	repoB := filepath.Join(root, "repo-b")
	if err := os.MkdirAll(repoB, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitAt(t, f, root, "init", "-q", "--bare", "-b", "main", remoteB)
	runGitAt(t, f, repoB, "init", "-q", "-b", "main")
	runGitAt(t, f, repoB, "config", "user.name", "Viff Test")
	runGitAt(t, f, repoB, "config", "user.email", "test@example.com")
	runGitAt(t, f, repoB, "config", "commit.gpgsign", "false")
	runGitAt(t, f, repoB, "remote", "add", "origin", remoteB)
	if err := os.WriteFile(filepath.Join(repoB, "service.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitAt(t, f, repoB, "add", "-A")
	runGitAt(t, f, repoB, "commit", "-q", "-m", "Repo B init")
	runGitAt(t, f, repoB, "push", "-q", "-u", "origin", "main")
	if err := os.WriteFile(filepath.Join(repoB, "service.txt"), []byte("v2 outgoing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitAt(t, f, repoB, "add", "-A")
	runGitAt(t, f, repoB, "commit", "-q", "-m", "Repo B v2")

	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	added := false
	f.ws.AddRepository(repoB, func(err error) {
		if err != nil {
			t.Fatal(err)
		}
		added = true
	})
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool { return added && !f.ws.Busy() }, 5*time.Second); err != nil {
		t.Fatal(err)
	}

	// 1. Open Worktrees Cockpit: verify live "1 dirty" & "↑1" pills appear on
	// wt-agent, select wt-agent, and merge it into current branch ("main")!
	f.win.openWorktrees()
	f.win.Invalidate()
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		return f.s.HasText("1 dirty") && f.s.HasText("↑1")
	}, 5*time.Second); err != nil {
		t.Fatalf("Worktree cockpit insights did not load: %v; texts=%v", err, f.s.Texts())
	}
	clickHitCenter(t, f, scWorktreeRows.At(1))
	f.s.Settle(40*time.Millisecond, time.Second)

	// Verify Compare… opens Compare Commits showing cockpit.txt, then return and Merge into Current…
	clickHitCenter(t, f, idWorktreeCompare)
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool { return f.s.HasText("cockpit.txt") }, 5*time.Second); err != nil {
		t.Fatalf("Worktree Compare did not show cockpit.txt: %v", err)
	}
	f.win.closeDialog()
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)

	f.win.openWorktrees()
	f.win.Invalidate()
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		_, ok := findHitByID(f.s.Snapshot().Hits, scWorktreeRows.At(1))
		return ok
	}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	clickHitCenter(t, f, scWorktreeRows.At(1))
	f.s.Settle(40*time.Millisecond, time.Second)
	clickHitCenter(t, f, idWorktreeMerge)
	f.s.Settle(40*time.Millisecond, time.Second)
	if f.win.dialog == nil || f.win.dialog.title != f.win.t(i18n.WorktreeMergeConfirmTitle) {
		t.Fatalf("expected Merge Worktree confirmation dialog, got %+v", f.win.dialog)
	}
	f.click(f.win.t(i18n.WorktreeMergeConfirmOK))
	f.settle()

	// Merging wt-agent into Repo A's main makes Repo A ALSO 1 commit ahead of origin/main!
	if got := strings.TrimSpace(f.git("log", "-1", "--format=%s")); got != "Agent cockpit commit" {
		t.Fatalf("Repo A HEAD after worktree merge = %q, want 'Agent cockpit commit'", got)
	}

	// 2. Switch UI to Simplified Chinese, open Repositories Overview, verify
	// ↑1 badges and Push All… ("批量推送…") pushes both Repo A and Repo B!
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.openRepositories()
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		return f.s.HasText("2 repositories in the workspace") && f.s.HasText("↑1") && f.s.HasText(f.win.t(i18n.MultiSyncPushAll))
	}, 5*time.Second); err != nil {
		t.Fatalf("Repositories overview missing ↑1 or Push All button: %v; texts=%v", err, f.s.Texts())
	}

	clickHitCenter(t, f, idRepositoriesPushAll)
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		return f.s.HasText("repo-b") && f.s.HasText(f.win.t(i18n.MultiSyncPushOK, 2))
	}, 5*time.Second); err != nil {
		t.Fatalf("Push Workspace Repositories dialog did not list 2 candidates: %v; texts=%v", err, f.s.Texts())
	}
	clickHitCenter(t, f, idDialogOK)
	f.settle()

	if msgA := strings.TrimSpace(runGitOutAt(t, f, remoteA, "log", "-1", "--format=%s", "main")); msgA != "Agent cockpit commit" {
		t.Fatalf("remoteA tip after Push All = %q, want 'Agent cockpit commit'", msgA)
	}
	if msgB := strings.TrimSpace(runGitOutAt(t, f, remoteB, "log", "-1", "--format=%s", "main")); msgB != "Repo B v2" {
		t.Fatalf("remoteB tip after Push All = %q, want 'Repo B v2'", msgB)
	}
	f.assertIdle()
}

func runGitAt(t *testing.T, f *uiFixture, dir string, args ...string) {
	t.Helper()
	_ = runGitOutAt(t, f, dir, args...)
}

func runGitOutAt(t *testing.T, f *uiFixture, dir string, args ...string) string {
	t.Helper()
	return f.gitIn(dir, args...)
}
