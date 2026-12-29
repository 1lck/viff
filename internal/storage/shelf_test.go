package storage

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
)

func TestShelfStoreDiskRoundTripSelectiveRemoveAndQuotas(t *testing.T) {
	dir := t.TempDir()
	store := NewShelfStore(dir)
	repoKey := "/tmp/fake-repo-a"

	sum, err := store.SaveEntry(repoKey, "WIP feature", []ShelfFile{
		{Path: "a.go", Kind: "M", Patch: []byte("diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-old\n+new\n")},
		{Path: "notes.txt", Kind: "A", Untracked: true, Raw: []byte("hello shelf\n")},
	})
	if err != nil {
		t.Fatalf("SaveEntry: %v", err)
	}
	if sum.Title != "WIP feature" || len(sum.Files) != 2 {
		t.Fatalf("Summary = %+v", sum)
	}

	loaded, err := store.LoadEntry(repoKey, sum.ID)
	if err != nil {
		t.Fatalf("LoadEntry: %v", err)
	}
	if len(loaded.Files) != 2 || string(loaded.Files[1].Raw) != "hello shelf\n" {
		t.Fatalf("loaded = %+v", loaded)
	}
	if preview := loaded.Files[1].PreviewText(); preview == "" {
		t.Fatal("expected non-empty PreviewText for untracked file")
	}

	// Remove one file selectively; the remaining file stays on the shelf.
	if err := store.RemoveFiles(repoKey, sum.ID, []string{"a.go"}); err != nil {
		t.Fatalf("RemoveFiles(a.go): %v", err)
	}
	afterOne, err := store.LoadEntry(repoKey, sum.ID)
	if err != nil || len(afterOne.Files) != 1 || afterOne.Files[0].Path != "notes.txt" {
		t.Fatalf("after removing a.go: (%+v, %v)", afterOne, err)
	}

	// Removing the last file deletes the shelf entry completely.
	if err := store.RemoveFiles(repoKey, sum.ID, []string{"notes.txt"}); err != nil {
		t.Fatalf("RemoveFiles(notes.txt): %v", err)
	}
	list, err := store.List(repoKey)
	if err != nil || len(list) != 0 {
		t.Fatalf("List after removing all files = (%+v, %v), want empty", list, err)
	}

	// Enforce MaxShelfEntryBytes quota.
	oversized := bytes.Repeat([]byte("x"), MaxShelfEntryBytes+1)
	if _, err := store.SaveEntry(repoKey, "Huge", []ShelfFile{{Path: "big.bin", Kind: "A", Untracked: true, Raw: oversized}}); !errors.Is(err, ErrShelfTooLarge) {
		t.Fatalf("oversized SaveEntry err = %v, want ErrShelfTooLarge", err)
	}

	// Enforce MaxShelfEntriesPerRepo pruning.
	for i := 0; i < MaxShelfEntriesPerRepo+5; i++ {
		if _, err := store.SaveEntry(repoKey, fmt.Sprintf("Entry %d", i), []ShelfFile{
			{Path: "f.txt", Kind: "A", Untracked: true, Raw: []byte("ok")},
		}); err != nil {
			t.Fatal(err)
		}
	}
	capped, err := store.List(repoKey)
	if err != nil || len(capped) != MaxShelfEntriesPerRepo {
		t.Fatalf("List count = (%d, %v), want %d", len(capped), err, MaxShelfEntriesPerRepo)
	}
}
