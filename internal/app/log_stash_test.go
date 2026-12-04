package app

import (
	"strings"
	"testing"
)

func (f *fixture) stashHashes() []string {
	return strings.Fields(f.git("stash", "list", "--format=%H"))
}

func (f *fixture) logSubjects() []string {
	var out []string
	for _, c := range f.w.Repo.Log.Commits {
		out = append(out, c.Subject)
	}
	return out
}

func TestLogShowsStashAboveItsBase(t *testing.T) {
	f := newFixture(t)
	f.write("a.txt", "base\n")
	f.commitAll("Base")
	base := f.head()
	f.write("a.txt", "first\n")
	f.git("stash", "push", "-q", "-m", "first stash")
	f.write("b.txt", "b\n")
	f.commitAll("Second")
	second := f.head()
	f.write("b.txt", "second\n")
	f.git("stash", "push", "-q", "-m", "second stash")
	f.open()

	l := &f.w.Repo.Log
	want := []string{"On main: second stash", "Second", "On main: first stash", "Base"}
	if got := f.logSubjects(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("log = %q, want %q", got, want)
	}
	for i, wantBase := range map[int]string{0: second, 2: base} {
		c := l.Commits[i]
		s, ok := l.Stash(c.Hash)
		if !ok || s.Base != wantBase || len(c.Parents) != 1 || c.Parents[0] != wantBase {
			t.Fatalf("row %d: stash %+v %v, parents %v, want base %s", i, s, ok, c.Parents, wantBase)
		}
	}
	if _, ok := l.Stash(second); ok {
		t.Fatal("a commit row reports a stash")
	}
	for i := 1; i < len(l.Rows); i++ {
		assertGraphJoint(t, l.Rows[i-1], l.Rows[i])
	}

	// A filtered log lists matching commits only, never stashes.
	f.w.SetLogFilter(LogFilter{Author: "Viff"})
	f.settle(func() bool { return f.idle() && f.w.Repo.Log.Done })
	if got := f.logSubjects(); strings.Join(got, "|") != "Second|Base" {
		t.Fatalf("filtered log = %q", got)
	}
	f.w.SetLogFilter(LogFilter{})
	f.settle(func() bool { return f.idle() && f.w.Repo.Log.Done && len(f.w.Repo.Log.Commits) == 4 })

	// Dropping a stash that is not on top leaves refs/stash where it was; the
	// log still has to lose the row.
	f.git("stash", "drop", "-q", "stash@{1}")
	f.sync()
	if got := f.logSubjects(); strings.Join(got, "|") != "On main: second stash|Second|Base" {
		t.Fatalf("log after external drop = %q", got)
	}
}

func TestStashCommandsFollowTheHash(t *testing.T) {
	f := newFixture(t)
	f.write("a.txt", "base\n")
	f.commitAll("Base")
	for _, s := range []string{"one", "two", "three"} {
		f.write("a.txt", s+"\n")
		f.git("stash", "push", "-q", "-m", s)
	}
	f.open()
	hashes := f.stashHashes() // three, two, one
	picked := f.w.Repo.Stashes[1]
	if picked.Hash != hashes[1] || picked.Ref != "stash@{1}" {
		t.Fatalf("picked = %+v", picked)
	}

	// Another tool drops the top entry, so the "two" the view still calls
	// stash@{1} is now stash@{0}, and stash@{1} is "one".
	f.git("stash", "drop", "-q", "stash@{0}")
	f.runCommand(func() { f.w.StashDrop(picked) })
	if got := f.stashHashes(); len(got) != 1 || got[0] != hashes[2] {
		t.Fatalf("stash after drop = %v, want only %s", got, hashes[2])
	}

	// The picked entry is gone now: every command refuses instead of acting on
	// whatever sits at its old position.
	for name, run := range map[string]func(){
		"apply":  func() { f.w.StashApply(picked, false, false) },
		"pop":    func() { f.w.StashApply(picked, true, false) },
		"drop":   func() { f.w.StashDrop(picked) },
		"branch": func() { f.w.StashBranch(picked, "from-stash") },
	} {
		n := len(f.w.Notifications)
		f.runCommand(run)
		if len(f.errorsSince(n)) == 0 {
			t.Fatalf("%s of a gone stash raised no error", name)
		}
		if got := f.stashHashes(); len(got) != 1 || got[0] != hashes[2] {
			t.Fatalf("%s changed the stash: %v", name, got)
		}
		if st := f.git("status", "--porcelain"); st != "" {
			t.Fatalf("%s touched the working tree: %q", name, st)
		}
	}
	if f.gitMayFailOK("rev-parse", "--verify", "-q", "refs/heads/from-stash") {
		t.Fatal("branch created from a gone stash")
	}
}

func (f *fixture) gitMayFailOK(args ...string) bool {
	_, err := f.gitMayFail(args...)
	return err == nil
}
