package app

import (
	"testing"

	"viff/internal/domain"
	"viff/internal/vcs"
)

func TestWorkspaceLineHistoryAndPickaxe(t *testing.T) {
	f := newFixture(t)
	f.write("app.go", "package app\n\nfunc Key() string {\n\treturn \"SECRET_KEY_V1\"\n}\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Add Key v1")

	f.write("note.txt", "doc\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Mention SECRET_KEY_V1 in message only")

	f.write("app.go", "package app\n\nfunc Key() string {\n\treturn \"SECRET_KEY_V2\"\n}\n")
	f.git("add", "-A")
	f.git("commit", "-q", "-m", "Update Key v2")

	f.open()

	var (
		gotEntries []domain.LineHistoryEntry
		gotErr     error
		called     bool
	)
	f.w.LineHistory(vcs.RevWorktree, "app.go", 3, 5, func(list []domain.LineHistoryEntry, err error) {
		gotEntries, gotErr, called = list, err, true
	})
	f.settle(func() bool { return called })
	if gotErr != nil {
		t.Fatalf("LineHistory error: %v", gotErr)
	}
	if len(gotEntries) != 2 {
		t.Fatalf("LineHistory entries = %+v, want 2 commits", gotEntries)
	}
	if gotEntries[0].Commit.Subject != "Update Key v2" || gotEntries[1].Commit.Subject != "Add Key v1" {
		t.Fatalf("unexpected LineHistory subjects: %q, %q", gotEntries[0].Commit.Subject, gotEntries[1].Commit.Subject)
	}

	// Pickaxe filter in Workspace.SetLogFilter excludes message-only hits.
	f.w.SetLogFilter(LogFilter{Text: "SECRET_KEY_V1", Pickaxe: PickaxeLiteral})
	f.settle(func() bool { return f.idle() && f.w.Repo.Log.Done })
	if len(f.w.Repo.Log.Commits) != 2 {
		t.Fatalf("PickaxeLiteral commits = %+v, want 2", f.w.Repo.Log.Commits)
	}
}
