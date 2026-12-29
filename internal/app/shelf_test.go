package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceShelveSelectiveUnshelveAndPartialStash(t *testing.T) {
	f := newFixture(t)
	f.write("tracked.txt", "base v1\n")
	f.write("second.txt", "second v1\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Initial")

	// Stage an edit + add further unstaged edit on tracked.txt, stage a brand-new
	// file staged_new.txt, and create an untracked file notes.txt.
	f.write("tracked.txt", "staged v2\n")
	f.git("add", "tracked.txt")
	f.write("tracked.txt", "worktree v3\n")

	f.write("staged_new.txt", "brand new staged\n")
	f.git("add", "staged_new.txt")

	f.write("notes.txt", "untracked note\n")
	f.write("second.txt", "second v2\n")

	f.open()

	// Shelve only tracked.txt, staged_new.txt, and notes.txt; leave second.txt modified!
	f.w.Shelve("Three-file shelf", []string{"tracked.txt", "staged_new.txt", "notes.txt"}, false)
	f.settle(func() bool { return f.idle() && len(f.w.Repo.Shelf) == 1 })

	// Verify working copy reverted shelved files while keeping second.txt dirty.
	gotTracked, err := os.ReadFile(filepath.Join(f.dir, "tracked.txt"))
	if err != nil || string(gotTracked) != "base v1\n" {
		t.Fatalf("tracked.txt after shelve = (%q, %v), want 'base v1\\n'", gotTracked, err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "staged_new.txt")); !os.IsNotExist(err) {
		t.Fatalf("staged_new.txt still exists after shelve: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("notes.txt still exists after shelve: %v", err)
	}
	gotSecond, err := os.ReadFile(filepath.Join(f.dir, "second.txt"))
	if err != nil || string(gotSecond) != "second v2\n" {
		t.Fatalf("unselected second.txt = (%q, %v), want 'second v2\\n'", gotSecond, err)
	}

	shelfID := f.w.Repo.Shelf[0].ID
	if len(f.w.Repo.Shelf[0].Files) != 3 {
		t.Fatalf("shelf files = %+v, want 3", f.w.Repo.Shelf[0].Files)
	}

	// Selective single-file Pop: unshelve & remove only notes.txt first.
	f.w.Unshelve(shelfID, []string{"notes.txt"}, true)
	f.settle(func() bool { return f.idle() && len(f.w.Repo.Shelf) == 1 && len(f.w.Repo.Shelf[0].Files) == 2 })
	gotNotes, err := os.ReadFile(filepath.Join(f.dir, "notes.txt"))
	if err != nil || string(gotNotes) != "untracked note\n" {
		t.Fatalf("notes.txt after selective unshelve = (%q, %v)", gotNotes, err)
	}

	// Pop remaining files from the shelf entry; verify two-stage tracked.txt
	// reaches final "worktree v3\n" and shelf list becomes empty.
	f.w.Unshelve(shelfID, nil, true)
	f.settle(func() bool { return f.idle() && len(f.w.Repo.Shelf) == 0 })
	gotTrackedAfter, err := os.ReadFile(filepath.Join(f.dir, "tracked.txt"))
	if err != nil || string(gotTrackedAfter) != "worktree v3\n" {
		t.Fatalf("tracked.txt after full unshelve = (%q, %v), want 'worktree v3\\n'", gotTrackedAfter, err)
	}
	gotStagedNew, err := os.ReadFile(filepath.Join(f.dir, "staged_new.txt"))
	if err != nil || string(gotStagedNew) != "brand new staged\n" {
		t.Fatalf("staged_new.txt after full unshelve = (%q, %v)", gotStagedNew, err)
	}
}
