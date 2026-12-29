package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"viff/internal/domain"
)

func TestRepoSessionSwitchRestoresSnapshotAndEvictsBounded(t *testing.T) {
	f := newFixture(t)
	f.write("a.txt", "alpha\n")
	f.commitAll("First in A")
	f.open()

	// Create 10 sibling repositories and switch across all of them; inactive
	// sessions must never exceed maxInactiveSessions and heavy log/detail slices
	// must not remain attached to parked sessions.
	var roots []string
	roots = append(roots, f.dir)
	for i := 0; i < 10; i++ {
		dir, _ := filepath.EvalSymlinks(t.TempDir())
		roots = append(roots, dir)
		initCmdRepo(t, f, dir, fmt.Sprintf("Repo %d", i))
	}

	for _, dir := range roots[1:] {
		var openErr error
		done := false
		f.w.Open(dir, func(err error) {
			openErr = err
			done = true
		})
		f.settle(func() bool { return done && f.w.Repo != nil && f.w.Repo.StatusLoaded && !f.w.Repo.Refreshing() })
		if openErr != nil {
			t.Fatalf("Open %s: %v", dir, openErr)
		}
		if got := f.w.InactiveSessionCount(); got > maxInactiveSessions {
			t.Fatalf("InactiveSessionCount = %d, exceeds %d", got, maxInactiveSessions)
		}
		if bytes := f.w.InactiveSessionBytes(); bytes > maxInactiveSessionBytes {
			t.Fatalf("InactiveSessionBytes = %d, exceeds %d", bytes, maxInactiveSessionBytes)
		}
	}

	// Switch back to a parked repository (roots[len(roots)-2]) and verify its
	// lightweight status snapshot is available immediately upon activation.
	recent := roots[len(roots)-2]
	activated := false
	f.w.Open(recent, func(err error) {
		if err != nil {
			t.Fatalf("reopen %s: %v", recent, err)
		}
		if !f.w.Repo.StatusLoaded {
			t.Fatal("expected parked status snapshot to restore immediately on switch")
		}
		activated = true
	})
	f.settle(func() bool { return activated && !f.w.Repo.Refreshing() })

	// Removing a parked repository must evict its inactive session.
	toRemove := roots[len(roots)-3]
	before := f.w.InactiveSessionCount()
	if err := f.w.RemoveRepository(toRemove); err != nil {
		t.Fatalf("RemoveRepository: %v", err)
	}
	if after := f.w.InactiveSessionCount(); after >= before {
		t.Fatalf("InactiveSessionCount = %d after RemoveRepository, want < %d", after, before)
	}
}

func TestSelectCommitMemoizesContainingBranchesByRefsKey(t *testing.T) {
	f := newFixture(t)
	f.w.BranchQueryDebounce = 5 * time.Millisecond
	f.write("a.txt", "one\n")
	f.commitAll("One")
	h1 := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.write("a.txt", "two\n")
	f.commitAll("Two")
	h2 := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.open()

	f.w.SelectCommit(h1)
	f.settle(func() bool {
		return !f.w.Repo.DetailLoading && len(f.w.Repo.DetailBranches) > 0
	})
	want := append([]string(nil), f.w.Repo.DetailBranches...)

	f.w.SelectCommit(h2)
	f.settle(func() bool { return !f.w.Repo.DetailLoading && f.w.Repo.DetailHash == h2 })

	// Re-selecting h1 must populate DetailBranches synchronously from the
	// refsKey-scoped cache before Drain even runs.
	f.w.SelectCommit(h1)
	if len(f.w.Repo.DetailBranches) != len(want) {
		t.Fatalf("cached DetailBranches = %v, want immediate %v", f.w.Repo.DetailBranches, want)
	}
}

func BenchmarkRepoSwitch100Cycles(b *testing.B) {
	w := &Workspace{}
	const repoCount = 12
	states := make([]*RepoState, repoCount)
	for i := range states {
		root := fmt.Sprintf("/tmp/repo-%02d", i)
		states[i] = &RepoState{
			Repo:         domain.Repo{Root: root},
			rootKey:      root,
			StatusLoaded: true,
			RefsLoaded:   true,
			Status: domain.Status{
				Branch:  domain.BranchStatus{Branch: "main", Head: "abcdef1234567890"},
				Entries: []domain.StatusEntry{{Path: "pkg/main.go", Index: '.', Worktree: 'M'}},
			},
			Refs: []domain.Ref{{Name: "refs/heads/main", Short: "main", Kind: domain.RefLocal, Target: "abcdef1234567890", Current: true}},
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for cycle := 0; cycle < 100; cycle++ {
			src := states[cycle%repoCount]
			w.parkRepoSession(src)
			dst := &RepoState{Repo: src.Repo, rootKey: src.rootKey}
			w.restoreRepoSession(dst)
			w.parkRepoSession(dst)
		}
		if w.InactiveSessionCount() > maxInactiveSessions {
			b.Fatalf("sessions leaked: %d", w.InactiveSessionCount())
		}
	}
}

func initCmdRepo(t *testing.T, f *fixture, dir, msg string) {
	t.Helper()
	runGitIn(t, f, dir, "init", "-q", "-b", "main")
	runGitIn(t, f, dir, "config", "user.name", "Viff Test")
	runGitIn(t, f, dir, "config", "user.email", "test@example.com")
	runGitIn(t, f, dir, "config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte(msg+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, f, dir, "add", "-A")
	runGitIn(t, f, dir, "commit", "-q", "-m", msg)
}

func runGitIn(t *testing.T, f *fixture, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), f.env...)
	cmd.Env = append(cmd.Env, "GIT_EDITOR=true")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}
