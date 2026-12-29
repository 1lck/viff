package app

import (
	"strings"
	"testing"
)

func TestWorkspaceContentHashReviewedResetsOnExternalEditAndPreservesOnStage(t *testing.T) {
	f := newFixture(t)
	f.write("a.go", "package demo\nvar A = 1\n")
	f.write("b.go", "package demo\nvar B = 1\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Initial")

	f.write("a.go", "package demo\nvar A = 2\n")
	f.write("b.go", "package demo\nvar B = 2\n")
	f.open()

	// Mark a.go as Reviewed.
	if !f.w.ToggleWorkingFileReviewed("a.go") {
		t.Fatal("expected ToggleWorkingFileReviewed(a.go) == true")
	}
	revCount, total := f.w.WorkingReviewProgress()
	if revCount != 1 || total != 2 {
		t.Fatalf("WorkingReviewProgress = (%d, %d), want (1, 2)", revCount, total)
	}
	nextEntry, _, ok := f.w.NextUnreviewedWorkingFile("")
	if !ok || nextEntry.Path != "b.go" {
		t.Fatalf("NextUnreviewedWorkingFile = (%q, %v), want b.go", nextEntry.Path, ok)
	}

	// Staging a.go without changing its content MUST preserve Reviewed status!
	f.w.StagePaths([]string{"a.go"})
	f.settle(func() bool { return f.idle() && f.w.Repo.Status.Entries[0].Staged() })
	if !f.w.IsWorkingFileReviewed("a.go") {
		t.Fatal("staging unchanged a.go should preserve its Reviewed status")
	}

	// Simulating an external AI agent modifying a.go on disk MUST automatically
	// clear its Reviewed status after Refresh!
	f.write("a.go", "package demo\nvar A = 3 // tweaked by AI\n")
	f.w.Refresh(false)
	f.settle(func() bool { return f.idle() && !f.w.IsWorkingFileReviewed("a.go") })
	revCount, total = f.w.WorkingReviewProgress()
	if revCount != 0 || total != 2 {
		t.Fatalf("after external AI edit, WorkingReviewProgress = (%d, %d), want (0, 2)", revCount, total)
	}

	// Test Review Basket & Markdown Prompt generation.
	note, err := f.w.AddReviewNote("a.go", "new", 2, 2, "var A = 3 // tweaked by AI", "Avoid magic number 3; extract a named constant.")
	if err != nil || note.ID == 0 {
		t.Fatalf("AddReviewNote = (%+v, %v)", note, err)
	}
	prompt := f.w.FormatReviewPrompt()
	if !strings.Contains(prompt, "`a.go` (L2)") || !strings.Contains(prompt, "```go\nvar A = 3 // tweaked by AI\n```") || !strings.Contains(prompt, "Avoid magic number 3") {
		t.Fatalf("unexpected FormatReviewPrompt:\n%s", prompt)
	}
	f.w.RemoveReviewNote(note.ID)
	if len(f.w.Repo.ReviewNotes) != 0 {
		t.Fatalf("expected empty basket after RemoveReviewNote, got %+v", f.w.Repo.ReviewNotes)
	}
}
