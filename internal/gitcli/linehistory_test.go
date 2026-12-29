package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"viff/internal/vcs"
)

func TestLineHistoryFollowsShiftsRenamesAndWorkingTreeOffsets(t *testing.T) {
	tr := newTestRepo(t)
	ctx := context.Background()

	// Commit 1: original file under old name.
	tr.write("calc.go", strings.Join([]string{
		"package calc",
		"",
		"func Add(a, b int) int {",
		"\treturn a + b",
		"}",
		"",
	}, "\n"))
	tr.commitAll("Create calc.Add")

	// Commit 2: prepend lines above Add and evolve Add's body (including a
	// comment starting with "-- a/bogus.go" that becomes "--- a/bogus.go" when
	// deleted, verifying parsePatchPaths stops at "@@ ").
	tr.write("calc.go", strings.Join([]string{
		"package calc",
		"",
		"// Header doc line 1",
		"// Header doc line 2",
		"",
		"func Add(a, b int) int {",
		"-- a/bogus.go",
		"\treturn a + b",
		"}",
		"",
	}, "\n"))
	tr.commitAll("Add bogus marker line")

	tr.write("calc.go", strings.Join([]string{
		"package calc",
		"",
		"// Header doc line 1",
		"// Header doc line 2",
		"",
		"func Add(a, b int) int {",
		"\tsum := a + b",
		"\treturn sum",
		"}",
		"",
	}, "\n"))
	tr.commitAll("Refactor Add with sum variable")

	// Enable diff.mnemonicPrefix and diff.noprefix in repo config to ensure
	// LineHistory forces a/ and b/ prefixes and still recovers pre-rename paths.
	tr.git("config", "diff.mnemonicPrefix", "true")
	tr.git("config", "diff.noprefix", "true")

	// Commit 3: rename calc.go -> math/add.go without changing Add.
	if err := os.MkdirAll(filepath.Join(tr.dir, "math"), 0o755); err != nil {
		t.Fatal(err)
	}
	tr.git("mv", "calc.go", "math/add.go")
	tr.commitAll("Move calc.go to math/add.go")

	// Uncommitted working-tree edit: insert 4 lines at the top of math/add.go,
	// shifting Add down to lines 10..13, plus add a brand-new uncommitted helper
	// at lines 15..17.
	tr.write("math/add.go", strings.Join([]string{
		"package calc",
		"",
		"// Uncommitted banner 1",
		"// Uncommitted banner 2",
		"// Uncommitted banner 3",
		"// Uncommitted banner 4",
		"// Header doc line 1",
		"// Header doc line 2",
		"",
		"func Add(a, b int) int {",
		"\tsum := a + b",
		"\treturn sum",
		"}",
		"",
		"func UncommittedSub(a, b int) int {",
		"\treturn a - b",
		"}",
		"",
	}, "\n"))

	repo := tr.repo

	// Query working-tree lines 10..13 (Add in the shifted working copy): should
	// map back to HEAD lines 6..9 and trace back through Refactor Add -> Create calc.Add.
	entries, err := tr.r.LineHistory(ctx, repo, vcs.RevWorktree, "math/add.go", 10, 13, 50)
	if err != nil {
		t.Fatalf("LineHistory on shifted worktree failed: %v", err)
	}
	if len(entries) < 2 {
		t.Fatalf("got %d entries, want at least 2: %+v", len(entries), entries)
	}
	if entries[0].Commit.Subject != "Refactor Add with sum variable" {
		t.Fatalf("entries[0].Subject = %q, want Refactor Add with sum variable", entries[0].Commit.Subject)
	}
	if entries[0].Path != "calc.go" {
		t.Fatalf("entries[0].Path = %q, want pre-rename 'calc.go'", entries[0].Path)
	}
	last := entries[len(entries)-1]
	if last.Commit.Subject != "Create calc.Add" {
		t.Fatalf("oldest entry Subject = %q, want Create calc.Add", last.Commit.Subject)
	}
	if !strings.Contains(entries[0].Patch, "sum := a + b") {
		t.Fatalf("entries[0].Patch missing expected hunk:\n%s", entries[0].Patch)
	}

	// Query purely uncommitted lines 15..17: should return empty slice cleanly,
	// not a fatal Git line-count error.
	uncommittedEntries, err := tr.r.LineHistory(ctx, repo, vcs.RevWorktree, "math/add.go", 15, 17, 50)
	if err != nil {
		t.Fatalf("LineHistory on uncommitted lines returned error: %v", err)
	}
	if len(uncommittedEntries) != 0 {
		t.Fatalf("expected 0 entries for purely uncommitted lines, got %d", len(uncommittedEntries))
	}
}

func TestOpenLogPickaxeLiteralAndRegex(t *testing.T) {
	tr := newTestRepo(t)
	ctx := context.Background()

	tr.write("feature.go", "package f\nconst MagicToken = \"ALPHA_TOKEN_77\"\n")
	tr.commitAll("Initial alpha constant")

	tr.write("unrelated.go", "package f\nvar Other = 1\n")
	tr.commitAll("Mention ALPHA_TOKEN_77 only in commit message")

	tr.write("feature.go", "package f\nconst MagicToken = \"BETA_TOKEN_99\"\n")
	tr.commitAll("Rotate token")

	repo := tr.repo

	// PickaxeLiteral (-S) for ALPHA_TOKEN_77 must match commits 1 and 3 (where
	// the literal was added and later removed in diff content), NOT commit 2
	// (which only mentioned it in the commit message!).
	lr, err := tr.r.OpenLog(ctx, repo, LogFilter{
		Text:    "ALPHA_TOKEN_77",
		Pickaxe: vcs.PickaxeLiteral,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lr.Close()
	commits, _, err := lr.Next(20)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 {
		t.Fatalf("PickaxeLiteral commits = %+v, want 2 commits", commits)
	}
	if commits[0].Subject != "Rotate token" || commits[1].Subject != "Initial alpha constant" {
		t.Fatalf("unexpected PickaxeLiteral subjects: %q, %q", commits[0].Subject, commits[1].Subject)
	}

	// PickaxeRegex (-G) for `(ALPHA|BETA)_TOKEN_[0-9]+` also matches commits 1 and 3.
	lrRegex, err := tr.r.OpenLog(ctx, repo, LogFilter{
		Text:    `(ALPHA|BETA)_TOKEN_[0-9]+`,
		Pickaxe: vcs.PickaxeRegex,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer lrRegex.Close()
	regexCommits, _, err := lrRegex.Next(20)
	if err != nil {
		t.Fatal(err)
	}
	if len(regexCommits) != 2 {
		t.Fatalf("PickaxeRegex commits = %+v, want 2 commits", regexCommits)
	}
}
