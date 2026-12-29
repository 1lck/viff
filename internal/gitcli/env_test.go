package gitcli

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestWithoutAmbientEditors(t *testing.T) {
	in := []string{
		"PATH=/usr/bin",
		"GIT_EDITOR=false",
		"Git_Editor=vim",
		"GIT_SEQUENCE_EDITOR=false",
		"git_sequence_editor=code --wait",
		"VISUAL=vim",
		"Visual=emacs",
		"EDITOR=nano",
		"Editor=notepad.exe",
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
	tr.r.baseEnv = func() []string {
		return append(os.Environ(),
			"GIT_EDITOR=false",
			"GIT_SEQUENCE_EDITOR=false",
			"VISUAL=false",
			"EDITOR=false",
		)
	}
	tr.write("a.txt", "one\n")
	tr.commitAll("First")
	tr.write("a.txt", "two\n")
	tr.commitAll("Second")

	head := strings.TrimSpace(tr.git("rev-parse", "HEAD"))
	if _, err := tr.r.RewordCommit(context.Background(), tr.repo, head, "Reworded second"); err != nil {
		t.Fatalf("RewordCommit failed under ambient GIT_EDITOR=false: %v", err)
	}
	detail, err := tr.r.CommitDetail(context.Background(), tr.repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Subject != "Reworded second" {
		t.Fatalf("Subject = %q, want %q", detail.Subject, "Reworded second")
	}
}
