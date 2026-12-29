package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"viff/internal/vcs"
)

func TestInspectWorktreesAndMultiRepoBatchSync(t *testing.T) {
	f := newFixture(t)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	t.Cleanup(func() {
		f.w.Close()
		removeTree(t, root)
	})

	// Set up bare remote 1 for f.dir (Repo A) and seed initial commit + push.
	remoteA := filepath.Join(root, "remote-a.git")
	f.git("remote", "add", "origin", remoteA)
	runGitInEnv(t, f.env, root, "init", "-q", "--bare", "-b", "main", remoteA)
	f.write("a.txt", "repo A v1\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Repo A init")
	f.git("push", "-q", "-u", "origin", "main")

	// Create a linked worktree wt-feature on Repo A with 1 new commit + 1 dirty file.
	wtDir := filepath.Join(root, "wt-feature")
	f.git("worktree", "add", "-q", "-b", "feat/agent-1", wtDir, "main")
	if err := os.WriteFile(filepath.Join(wtDir, "agent.txt"), []byte("committed by agent\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitInEnv(t, f.env, wtDir, "add", "-A")
	runGitInEnv(t, f.env, wtDir, "commit", "-q", "-m", "Agent worktree commit")
	if err := os.WriteFile(filepath.Join(wtDir, "wip.txt"), []byte("dirty untracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Set up second independent repository Repo B + bare remote B.
	remoteB := filepath.Join(root, "remote-b.git")
	repoB := filepath.Join(root, "repo-b")
	if err := os.MkdirAll(repoB, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitInEnv(t, f.env, root, "init", "-q", "--bare", "-b", "main", remoteB)
	runGitInEnv(t, f.env, repoB, "init", "-q", "-b", "main")
	runGitInEnv(t, f.env, repoB, "config", "user.name", "Viff Test")
	runGitInEnv(t, f.env, repoB, "config", "user.email", "test@example.com")
	runGitInEnv(t, f.env, repoB, "config", "commit.gpgsign", "false")
	runGitInEnv(t, f.env, repoB, "remote", "add", "origin", remoteB)
	if err := os.WriteFile(filepath.Join(repoB, "b.txt"), []byte("repo B v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitInEnv(t, f.env, repoB, "add", "-A")
	runGitInEnv(t, f.env, repoB, "commit", "-q", "-m", "Repo B init")
	runGitInEnv(t, f.env, repoB, "push", "-q", "-u", "origin", "main")

	// Open Repo A and add Repo B to Workspace.
	f.open()
	var addErr error
	added := false
	f.w.AddRepository(repoB, func(err error) { addErr, added = err, true })
	f.settle(func() bool { return added })
	if addErr != nil {
		t.Fatalf("AddRepository(repoB): %v", addErr)
	}

	// 1. Verify InspectWorktrees detects 1 ahead commit and 1 dirty file on wtDir.
	var insights map[string]WorktreeInsight
	inspected := false
	f.w.InspectWorktrees(func(m map[string]WorktreeInsight) {
		insights, inspected = m, true
	})
	f.settle(func() bool { return inspected })
	var ins WorktreeInsight
	var ok bool
	for k, v := range insights {
		if samePath(k, wtDir) {
			ins, ok = v, true
			break
		}
	}
	if !ok {
		t.Fatalf("missing insight for %s in %+v", wtDir, insights)
	}
	if ins.Ahead != 1 || ins.Behind != 0 || ins.DirtyCount != 1 {
		t.Fatalf("WorktreeInsight = %+v, want Ahead=1 Behind=0 DirtyCount=1", ins)
	}

	// 2. Make 1 unpushed commit in Repo A AND 1 unpushed commit in Repo B; verify
	// LoadPushCandidates finds both and PushRepositories pushes both to their remotes!
	f.write("a.txt", "repo A v2\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Repo A outgoing")
	if err := os.WriteFile(filepath.Join(repoB, "b.txt"), []byte("repo B v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitInEnv(t, f.env, repoB, "add", "-A")
	runGitInEnv(t, f.env, repoB, "commit", "-q", "-m", "Repo B outgoing")

	var cands []PushCandidate
	loadedCands := false
	f.w.LoadPushCandidates(func(list []PushCandidate, err error) {
		if err != nil {
			t.Fatal(err)
		}
		cands, loadedCands = list, true
	})
	f.settle(func() bool { return loadedCands })
	if len(cands) != 2 {
		t.Fatalf("LoadPushCandidates = %+v, want 2 outgoing repos", cands)
	}

	var pushRes []MultiRepoResult
	pushed := false
	f.w.PushRepositories(cands, false, func(res []MultiRepoResult) {
		pushRes, pushed = res, true
	})
	f.settle(func() bool { return pushed && f.idle() })
	for _, r := range pushRes {
		if r.Err != nil || r.Skipped {
			t.Fatalf("PushRepositories result failed/skipped: %+v", r)
		}
	}

	// Verify both bare remotes received the outgoing commits.
	if msgA := strings.TrimSpace(runGitInEnv(t, f.env, remoteA, "log", "-1", "--format=%s", "main")); msgA != "Repo A outgoing" {
		t.Fatalf("remoteA tip = %q, want 'Repo A outgoing'", msgA)
	}
	if msgB := strings.TrimSpace(runGitInEnv(t, f.env, remoteB, "log", "-1", "--format=%s", "main")); msgB != "Repo B outgoing" {
		t.Fatalf("remoteB tip = %q, want 'Repo B outgoing'", msgB)
	}

	// Verify PushRepositories rejects a stale candidate if the checked-out branch changed externally,
	// OR if an external commit advanced HEAD on the same branch!
	staleHead := strings.TrimSpace(runGitInEnv(t, f.env, repoB, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(repoB, "b.txt"), []byte("repo B unreviewed external edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitInEnv(t, f.env, repoB, "add", "-A")
	runGitInEnv(t, f.env, repoB, "commit", "-q", "-m", "External commit on main")
	var headStaleRes []MultiRepoResult
	headStaleDone := false
	f.w.PushRepositories([]PushCandidate{{Root: repoB, Branch: "main", Head: staleHead, Remote: "origin", RemoteBranch: "main"}}, false, func(res []MultiRepoResult) {
		headStaleRes, headStaleDone = res, true
	})
	f.settle(func() bool { return headStaleDone && f.idle() })
	if len(headStaleRes) != 1 || !errors.Is(headStaleRes[0].Err, ErrStale) {
		t.Fatalf("stale HEAD PushRepositories = %+v, want ErrStale", headStaleRes)
	}
	runGitInEnv(t, f.env, repoB, "reset", "-q", "--hard", staleHead)

	runGitInEnv(t, f.env, repoB, "checkout", "-q", "-b", "scratch")
	var staleRes []MultiRepoResult
	staleDone := false
	f.w.PushRepositories([]PushCandidate{{Root: repoB, Branch: "main", Head: staleHead, Remote: "origin", RemoteBranch: "main"}}, false, func(res []MultiRepoResult) {
		staleRes, staleDone = res, true
	})
	f.settle(func() bool { return staleDone && f.idle() })
	if len(staleRes) != 1 || !errors.Is(staleRes[0].Err, ErrStale) {
		t.Fatalf("stale branch PushRepositories = %+v, want ErrStale", staleRes)
	}
	runGitInEnv(t, f.env, repoB, "checkout", "-q", "main")

	// 3. Test FetchAllRepositories and UpdateAllRepositories when remoteB advances.
	cloneB2 := filepath.Join(root, "clone-b2")
	runGitInEnv(t, f.env, root, "clone", "-q", remoteB, cloneB2)
	runGitInEnv(t, f.env, cloneB2, "config", "user.name", "Peer")
	runGitInEnv(t, f.env, cloneB2, "config", "user.email", "peer@example.com")
	runGitInEnv(t, f.env, cloneB2, "config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(cloneB2, "b.txt"), []byte("repo B v3 from peer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitInEnv(t, f.env, cloneB2, "add", "-A")
	runGitInEnv(t, f.env, cloneB2, "commit", "-q", "-m", "Peer commit on B")
	runGitInEnv(t, f.env, cloneB2, "push", "-q", "origin", "main")

	fetched := false
	f.w.FetchAllRepositories(func(res []MultiRepoResult) {
		for _, r := range res {
			if r.Err != nil {
				t.Errorf("FetchAll err: %+v", r)
			}
		}
		fetched = true
	})
	f.settle(func() bool { return fetched && f.idle() })

	updated := false
	f.w.UpdateAllRepositories(vcs.PullFastForwardOnly, func(res []MultiRepoResult) {
		for _, r := range res {
			if r.Err != nil {
				t.Errorf("UpdateAll err: %+v", r)
			}
		}
		updated = true
	})
	f.settle(func() bool { return updated && f.idle() })

	gotB, err := os.ReadFile(filepath.Join(repoB, "b.txt"))
	if err != nil || string(gotB) != "repo B v3 from peer\n" {
		t.Fatalf("repoB/b.txt after UpdateAll = (%q, %v), want 'repo B v3 from peer\\n'", gotB, err)
	}
}

func runGitInEnv(t *testing.T, env []string, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), env...), "GIT_EDITOR=true")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git in %s %v: %v\n%s", dir, args, err, out)
	}
	return string(out)
}
