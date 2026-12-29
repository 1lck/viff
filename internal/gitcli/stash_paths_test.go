package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestStashPushPathsLeavesUnselectedFilesIntact(t *testing.T) {
	tr := newTestRepo(t)
	ctx := context.Background()

	tr.write("keep.txt", "keep v1\n")
	tr.write("stash_me.txt", "stash v1\n")
	tr.commitAll("Baseline")

	// Modify both tracked files and add two untracked files (including a path
	// with brackets and spaces to verify --literal-pathspecs + NUL stdin).
	tr.write("keep.txt", "keep v2\n")
	tr.write("stash_me.txt", "stash v2\n")
	tr.write("keep_untracked.txt", "stay here\n")
	specialPath := "routes/[id]/draft note.txt"
	tr.write(specialPath, "shelve untracked\n")

	if err := tr.r.StashPushPaths(ctx, tr.repo, "partial wip", true, false, []string{"stash_me.txt", specialPath}); err != nil {
		t.Fatalf("StashPushPaths: %v", err)
	}

	// Selected files were reverted/removed from working tree.
	gotStashed, err := os.ReadFile(filepath.Join(tr.dir, "stash_me.txt"))
	if err != nil || string(gotStashed) != "stash v1\n" {
		t.Fatalf("stash_me.txt = (%q, %v), want reverted 'stash v1\\n'", gotStashed, err)
	}
	if _, err := os.Stat(filepath.Join(tr.dir, filepath.FromSlash(specialPath))); !os.IsNotExist(err) {
		t.Fatalf("expected %q to be stashed away, stat err = %v", specialPath, err)
	}

	// Unselected tracked and untracked files remain untouched in working tree.
	gotKeep, err := os.ReadFile(filepath.Join(tr.dir, "keep.txt"))
	if err != nil || string(gotKeep) != "keep v2\n" {
		t.Fatalf("keep.txt = (%q, %v), want 'keep v2\\n'", gotKeep, err)
	}
	gotKeepUntracked, err := os.ReadFile(filepath.Join(tr.dir, "keep_untracked.txt"))
	if err != nil || string(gotKeepUntracked) != "stay here\n" {
		t.Fatalf("keep_untracked.txt = (%q, %v), want 'stay here\\n'", gotKeepUntracked, err)
	}

	stashes, err := tr.r.Stashes(ctx, tr.repo)
	if err != nil || len(stashes) != 1 {
		t.Fatalf("Stashes = (%+v, %v), want 1 entry", stashes, err)
	}
}
