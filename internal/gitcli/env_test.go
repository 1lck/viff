package gitcli

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestWithoutAmbientEditors(t *testing.T) {
	in := []string{
		"PATH=/usr/bin",
		"GIT_EDITOR=false",
		"GIT_SEQUENCE_EDITOR=false",
		"VISUAL=vim",
		"EDITOR=nano",
		"HOME=/tmp/home",
	}
	got := withoutAmbientEditors(in)
	want := []string{"PATH=/usr/bin", "HOME=/tmp/home"}
	if !slices.Equal(got, want) {
		t.Fatalf("withoutAmbientEditors = %v, want %v", got, want)
	}
}

func TestRewordSucceedsDespiteAmbientFalseEditor(t *testing.T) {
	tr := newTestRepo(t)
	tr.write("a.txt", "one\n")
	tr.commitAll("First")
	tr.write("a.txt", "two\n")
	tr.commitAll("Second")

	head := strings.TrimSpace(tr.git("rev-parse", "HEAD"))
	if _, err := tr.r.RewordCommit(context.Background(), tr.repo, head, "Reworded second"); err != nil {
		t.Fatalf("RewordCommit failed under ambient environment: %v", err)
	}
	detail, err := tr.r.CommitDetail(context.Background(), tr.repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Subject != "Reworded second" {
		t.Fatalf("Subject = %q, want %q", detail.Subject, "Reworded second")
	}
}
