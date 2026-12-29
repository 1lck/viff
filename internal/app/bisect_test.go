package app

import (
	"fmt"
	"strings"
	"testing"

	"viff/internal/domain"
	"viff/internal/vcs"
)

func TestBisectLifecycleAndAutosquash(t *testing.T) {
	f := newFixture(t)

	// Build 6 linear commits c[0]..c[5]; regression is introduced at c[3].
	hashes := make([]string, 6)
	badIdx := 3
	for i := range hashes {
		val := "ok"
		if i >= badIdx {
			val = "regression"
		}
		f.write("app.cfg", fmt.Sprintf("step=%d\nstate=%s\n", i, val))
		f.git("add", "-A")
		f.git("commit", "-q", "-m", fmt.Sprintf("Step %d commit", i))
		hashes[i] = strings.TrimSpace(f.git("rev-parse", "HEAD"))
	}

	f.open()

	// 0. Invalid BisectStart revision must fail closed without leaving partial BISECT_* state.
	f.w.BisectStart("nonexistent-rev-deadbeef", "")
	f.settle(func() bool { return f.idle() })
	if f.w.Repo.Operation.Kind != domain.OpNone {
		t.Fatalf("failed BisectStart left active operation: %+v", f.w.Repo.Operation)
	}

	// 1. Start bisect with c[5] bad and c[0] good, then step automatically
	// according to whether HEAD contains "state=regression" until FirstBad == hashes[3].
	f.w.BisectStart(hashes[5], hashes[0])
	f.settle(func() bool { return f.idle() && f.w.Repo.Operation.Kind == domain.OpBisect })

	for step := 0; step < 6 && f.w.Repo.Bisect.FirstBad == ""; step++ {
		if !f.w.Repo.Bisect.ReadyToStep() {
			t.Fatalf("expected Bisect.ReadyToStep() at step %d, got %+v", step, f.w.Repo.Bisect)
		}
		cfgText := f.git("show", "HEAD:app.cfg")
		verdict := domain.BisectGood
		if strings.Contains(cfgText, "state=regression") {
			verdict = domain.BisectBad
		}
		f.w.BisectMark(verdict, "")
		f.settle(func() bool { return f.idle() })
	}

	if got := f.w.Repo.Bisect.FirstBad; got != hashes[badIdx] {
		t.Fatalf("Bisect.FirstBad = %q, want hashes[%d] = %q (bisect=%+v)", got, badIdx, hashes[badIdx], f.w.Repo.Bisect)
	}
	if f.w.Repo.Bisect.Marks[hashes[0]] != domain.BisectGood || f.w.Repo.Bisect.Marks[hashes[5]] != domain.BisectBad {
		t.Fatalf("Bisect.Marks missing good/bad endpoints: %+v", f.w.Repo.Bisect.Marks)
	}

	f.w.BisectReset()
	f.settle(func() bool { return f.idle() && f.w.Repo.Operation.Kind == domain.OpNone })
	if head := strings.TrimSpace(f.git("rev-parse", "HEAD")); head != hashes[5] {
		t.Fatalf("HEAD after BisectReset = %q, want %q", head, hashes[5])
	}

	// 2. Test path-scoped CommitFixup (--fixup) and index CommitFixup (--squash)
	// followed by AutosquashOrder + InteractiveRebase!
	f.write("fix1.txt", "fix for step 1\n")
	f.write("untouched.txt", "keep unstaged\n")
	f.w.Refresh(false)
	f.settle(func() bool { return f.idle() && len(f.w.Repo.Status.Entries) >= 2 })

	f.w.CommitFixup(hashes[1], false, "", []string{"fix1.txt"}, false, false)
	f.settle(func() bool { return f.idle() })
	if subj := strings.TrimSpace(f.git("log", "-1", "--format=%s")); subj != "fixup! Step 1 commit" {
		t.Fatalf("fixup commit subject = %q, want 'fixup! Step 1 commit'", subj)
	}

	// Remove untracked untouched.txt, stage a squash change targeting Step 2 commit.
	f.write("fix2.txt", "squash for step 2\n")
	f.git("add", "fix2.txt")
	f.w.Refresh(false)
	f.settle(func() bool { return f.idle() })

	f.w.CommitFixup(hashes[2], true, "Supplemental squash rationale", nil, false, false)
	f.settle(func() bool { return f.idle() })
	if body := strings.TrimSpace(f.git("log", "-1", "--format=%B")); !strings.HasPrefix(body, "squash! Step 2 commit") || !strings.Contains(body, "Supplemental squash rationale") {
		t.Fatalf("squash commit body = %q", body)
	}

	var (
		rebaseList []vcs.RebaseCommit
		rebaseBase string
		loaded     bool
	)
	f.w.RebaseCommits(hashes[1], func(list []vcs.RebaseCommit, base string, err error) {
		if err != nil {
			t.Fatal(err)
		}
		rebaseList, rebaseBase, loaded = list, base, true
	})
	f.settle(func() bool { return loaded })

	ordered, actions, changed := AutosquashOrder(rebaseList)
	if !changed {
		t.Fatalf("expected AutosquashOrder changed=true on %+v", rebaseList)
	}
	if ordered[0].Subject != "Step 1 commit" || actions[0] != vcs.RebasePick ||
		ordered[1].Subject != "fixup! Step 1 commit" || actions[1] != vcs.RebaseFixup ||
		ordered[2].Subject != "Step 2 commit" || actions[2] != vcs.RebasePick ||
		ordered[3].Subject != "squash! Step 2 commit" || actions[3] != vcs.RebaseSquash {
		t.Fatalf("unexpected AutosquashOrder: ordered=%+v actions=%+v", ordered, actions)
	}

	steps := make([]vcs.RebaseStep, len(ordered))
	for i := range ordered {
		steps[i] = vcs.RebaseStep{Action: actions[i], Hash: ordered[i].Hash}
	}
	f.w.InteractiveRebase(rebaseBase, steps)
	f.settle(func() bool { return f.idle() })
	if f.w.Repo.Operation.Active() {
		t.Fatalf("rebase left active operation: %+v", f.w.Repo.Operation)
	}
	logSubjects := f.git("log", "--format=%s", hashes[0]+"..HEAD")
	if strings.Contains(logSubjects, "fixup!") || strings.Contains(logSubjects, "squash!") {
		t.Fatalf("autosquash rebase left fixup/squash commits in history:\n%s", logSubjects)
	}
}
