//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestLogRebaseOntoCommitContextMenu(t *testing.T) {
	f := newUIFixture(t)
	// newUIFixture seeds staged and unstaged local edits; clear them so git
	// rebase can replay commits without hitting a dirty-worktree refusal.
	f.git("reset", "--hard", "-q")
	f.git("clean", "-fdq")

	// Build a diverged history: main advances with commitB while topic-rebase
	// branches from the initial commit with commitF.
	f.git("checkout", "-q", "-b", "topic-rebase")
	f.write("feature.txt", "feature work\n")
	f.git("add", "feature.txt")
	f.gitDated("2026-11-02T10:00:00", "commit", "-q", "-m", "Feature commit F")
	featureOrig := strings.TrimSpace(f.git("rev-parse", "HEAD"))

	f.git("checkout", "-q", "main")
	f.write("main.txt", "main work\n")
	f.git("add", "main.txt")
	f.gitDated("2026-11-02T11:00:00", "commit", "-q", "-m", "Main commit B")
	mainCommit := strings.TrimSpace(f.git("rev-parse", "HEAD"))

	f.git("checkout", "-q", "topic-rebase")

	f.start(1280, 800)
	f.win.openRepo(f.dir)
	f.settle()

	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.s.HasText("Feature commit F") && f.s.HasText("Main commit B")
	}, 10*time.Second); err != nil {
		t.Fatalf("commits did not appear in log: %v", err)
	}

	// Right-clicking HEAD commit F shows the rebase action disabled.
	if err := f.s.RightClickLabel("Feature commit F"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	headRebase, ok := findMenuItem(f.s.Snapshot().Hits, "Rebase 'topic-rebase' onto This Commit")
	if !ok {
		t.Fatalf("rebase menu item missing on HEAD commit; texts: %v", f.s.Texts())
	}
	if !headRebase.Disabled {
		t.Fatal("rebase onto current HEAD commit should be disabled")
	}
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	f.settle()

	// Right-clicking Main commit B enables "Rebase 'topic-rebase' onto This Commit".
	if err := f.s.RightClickLabel("Main commit B"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	targetRebase, ok := findMenuItem(f.s.Snapshot().Hits, "Rebase 'topic-rebase' onto This Commit")
	if !ok {
		t.Fatalf("rebase menu item missing on target commit; texts: %v", f.s.Texts())
	}
	if targetRebase.Disabled {
		t.Fatal("rebase onto Main commit B should be enabled")
	}
	f.click("Rebase 'topic-rebase' onto This Commit")

	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return !f.ws.Busy() && f.ws.Repo != nil &&
			f.ws.Repo.Status.Branch.Head != "" &&
			f.ws.Repo.Status.Branch.Head != featureOrig
	}, 10*time.Second); err != nil {
		t.Fatalf("rebase did not complete: %v", err)
	}
	f.settle()

	if got := strings.TrimSpace(f.git("rev-parse", "--abbrev-ref", "HEAD")); got != "topic-rebase" {
		t.Fatalf("branch after rebase = %q, want topic-rebase", got)
	}
	if got := strings.TrimSpace(f.git("rev-parse", "HEAD^")); got != mainCommit {
		t.Fatalf("HEAD^ after rebase = %q, want %q (Main commit B)", got, mainCommit)
	}

	// Detached HEAD disables the entry with the generic label.
	f.git("checkout", "-q", "--detach", "HEAD")
	f.ws.RefreshManually()
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.ws.Repo != nil && f.ws.Repo.Status.Branch.Detached
	}, 10*time.Second); err != nil {
		t.Fatalf("detached HEAD state not reflected: %v", err)
	}
	f.settle()

	if err := f.s.RightClickLabel("Main commit B"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	detachedItem, ok := findMenuItem(f.s.Snapshot().Hits, "Rebase Current Branch onto This Commit")
	if !ok {
		t.Fatalf("generic rebase menu item missing on detached HEAD; texts: %v", f.s.Texts())
	}
	if !detachedItem.Disabled {
		t.Fatal("rebase item should be disabled on detached HEAD")
	}
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.assertIdle()
}

func findMenuItem(hits []ui.Hit, label string) (ui.Hit, bool) {
	for _, h := range hits {
		if h.Role == ui.RoleMenuItem && h.Label == label {
			return h, true
		}
	}
	return ui.Hit{}, false
}
