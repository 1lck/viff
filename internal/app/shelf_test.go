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

func TestWorkspaceShelveGlobPathRenameCollisionAndOverwriteGuard(t *testing.T) {
	f := newFixture(t)
	routePath := "routes/[id]/page.tsx"
	f.write(routePath, "export default function Page() { return 1 }\n")
	f.write("old_name.txt", "original body\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Seed route and rename source")

	// 1. Modify tracked path with bracket pathspec characters, stage rename
	// old_name.txt -> new_name.txt, AND place a brand-new untracked file at old_name.txt!
	f.write(routePath, "export default function Page() { return 2 }\n")
	f.git("mv", "old_name.txt", "new_name.txt")
	f.write("old_name.txt", "replacement untracked at old path\n")
	f.open()

	// Shelving new_name.txt + routePath must automatically include old_name.txt
	// so old_name.txt's untracked replacement is preserved rather than clobbered.
	f.w.Shelve("Bracket and rename collision", []string{routePath, "new_name.txt"}, false)
	f.settle(func() bool { return f.idle() && len(f.w.Repo.Shelf) == 1 })

	gotRoute, err := os.ReadFile(filepath.Join(f.dir, filepath.FromSlash(routePath)))
	if err != nil || string(gotRoute) != "export default function Page() { return 1 }\n" {
		t.Fatalf("routePath after shelve = (%q, %v)", gotRoute, err)
	}
	gotOldAfterShelve, err := os.ReadFile(filepath.Join(f.dir, "old_name.txt"))
	if err != nil || string(gotOldAfterShelve) != "original body\n" {
		t.Fatalf("old_name.txt after shelve = (%q, %v), want HEAD 'original body\\n'", gotOldAfterShelve, err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "new_name.txt")); !os.IsNotExist(err) {
		t.Fatalf("new_name.txt still exists after shelve: %v", err)
	}

	// Unshelving applies the tracked rename first (vacating old_name.txt -> new_name.txt)
	// and then restores the replacement untracked old_name.txt!
	shelfID := f.w.Repo.Shelf[0].ID
	f.w.Unshelve(shelfID, nil, false)
	f.settle(func() bool { return f.idle() })

	gotRouteRestored, err := os.ReadFile(filepath.Join(f.dir, filepath.FromSlash(routePath)))
	if err != nil || string(gotRouteRestored) != "export default function Page() { return 2 }\n" {
		t.Fatalf("routePath after unshelve = (%q, %v)", gotRouteRestored, err)
	}
	gotNewName, err := os.ReadFile(filepath.Join(f.dir, "new_name.txt"))
	if err != nil || string(gotNewName) != "original body\n" {
		t.Fatalf("new_name.txt after unshelve = (%q, %v)", gotNewName, err)
	}
	gotOldReplacement, err := os.ReadFile(filepath.Join(f.dir, "old_name.txt"))
	if err != nil || string(gotOldReplacement) != "replacement untracked at old path\n" {
		t.Fatalf("old_name.txt replacement after unshelve = (%q, %v)", gotOldReplacement, err)
	}

	// 2. Overwrite guard: modify untracked old_name.txt on disk and attempt
	// selective unshelve of old_name.txt -> must refuse without overwriting!
	f.write("old_name.txt", "different local edits\n")
	prevNotices := len(f.w.Notifications)
	f.w.Unshelve(shelfID, []string{"old_name.txt"}, true)
	f.settle(func() bool { return f.idle() && len(f.w.Notifications) > prevNotices })
	gotProtected, err := os.ReadFile(filepath.Join(f.dir, "old_name.txt"))
	if err != nil || string(gotProtected) != "different local edits\n" {
		t.Fatalf("overwrite guard failed; old_name.txt = (%q, %v)", gotProtected, err)
	}
}
