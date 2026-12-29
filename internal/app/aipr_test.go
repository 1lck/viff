package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"viff/internal/ai"
	"viff/internal/vcs"
)

func TestGeneratePRDescriptionUsesMergeBaseAndOmitsLockFiles(t *testing.T) {
	f := newFixture(t)
	f.write("service.go", "package svc\n\nfunc Run() int { return 1 }\n")
	f.write("go.sum", "example.com/a v1.0.0 h1:111\n")
	f.commitAll("initial main")

	// Create feature branch with 2 commits + lockfile noise.
	f.git("checkout", "-q", "-b", "feat/pr-desc")
	f.write("service.go", "package svc\n\nfunc Run() int { return 2 }\n")
	f.write("go.sum", "example.com/a v1.1.0 h1:222\n")
	f.commitAll("feat: return 2 from Run")
	f.write("helper.go", "package svc\n\nfunc Helper() string { return \"ok\" }\n")
	f.commitAll("feat: add Helper")

	// Advance main independently so base and head diverge: GeneratePRDescription
	// must diff against merge-base(main, feat/pr-desc) rather than main's new tip!
	f.git("checkout", "-q", "main")
	f.write("unrelated_main.go", "package svc\n\nconst MainOnly = true\n")
	f.commitAll("chore: main diverged commit")
	f.git("checkout", "-q", "feat/pr-desc")

	f.open()

	srv, _, user := aiRuleEndpoint(t, "TITLE: feat(svc): update Run and add Helper\n\n## Summary\n- Update Run return value and introduce Helper.")
	var got PRDescriptionResult
	var gotErr error
	done := false
	f.w.GeneratePRDescription(context.Background(), ai.Config{
		Protocol: ai.ProtocolOpenAI,
		Endpoint: srv.URL,
		Model:    "test-model",
	}, "main", "feat/pr-desc", func(res PRDescriptionResult, err error) {
		got, gotErr, done = res, err, true
	})
	f.settle(func() bool { return done })

	if gotErr != nil {
		t.Fatalf("GeneratePRDescription: %v", gotErr)
	}
	if got.CommitCount != 2 || got.FileCount != 2 {
		t.Fatalf("counts = commits:%d files:%d, want 2 and 2", got.CommitCount, got.FileCount)
	}
	if got.Draft.Title != "feat(svc): update Run and add Helper" || !strings.Contains(got.Draft.Body, "## Summary") {
		t.Fatalf("draft = %+v", got.Draft)
	}
	// Verify merge-base diff: unrelated_main.go from diverged main and go.sum must NOT leak into prompt!
	if strings.Contains(*user, "unrelated_main.go") || strings.Contains(*user, "MainOnly") {
		t.Fatalf("diverged main commit leaked into three-dot PR diff:\n%s", *user)
	}
	if strings.Contains(*user, "go.sum") || strings.Contains(*user, "h1:222") {
		t.Fatalf("lock file leaked into PR description prompt:\n%s", *user)
	}
	for _, want := range []string{"feat: return 2 from Run", "feat: add Helper", "+func Helper()"} {
		if !strings.Contains(*user, want) {
			t.Fatalf("PR prompt missing %q:\n%s", want, *user)
		}
	}
}

func TestSpotCheckChangesHonorsCheckedStagedAndWorkingScopes(t *testing.T) {
	f := newFixture(t)
	f.write("staged.go", "package p\n\nfunc A() {}\n")
	f.write("checked.go", "package p\n\nfunc B() {}\n")
	f.commitAll("base")
	f.open()

	f.write("staged.go", "package p\n\nfunc A() { println(\"staged-only\") }\n")
	f.git("add", "staged.go")
	f.write("checked.go", "package p\n\nfunc B() { println(\"checked-unstaged\") }\n")
	f.write("new_untracked.go", "package p\n\nconst Token = \"TODO-check\"\n")
	f.write("package-lock.json", "{\"lockfileVersion\":3}\n")
	f.sync()

	srv, _, user := aiRuleEndpoint(t, "- `checked.go`: remove debug println before committing.")

	// 1. Explicit checkedPaths scope inspects checked working-tree + untracked files (not unchecked staged.go).
	var res SpotCheckResult
	var spotErr error
	done := false
	f.w.SpotCheckChanges(context.Background(), ai.Config{
		Protocol: ai.ProtocolOpenAI,
		Endpoint: srv.URL,
		Model:    "test-model",
	}, []string{"checked.go", "new_untracked.go", "package-lock.json"}, func(r SpotCheckResult, err error) {
		res, spotErr, done = r, err, true
	})
	f.settle(func() bool { return done })
	if spotErr != nil {
		t.Fatalf("SpotCheckChanges(checked): %v", spotErr)
	}
	if res.Scope != SpotScopeChecked || res.FileCount != 2 {
		t.Fatalf("checked scope = %+v, want checked/2", res)
	}
	if !strings.Contains(*user, "checked-unstaged") || !strings.Contains(*user, "TODO-check") {
		t.Fatalf("checked prompt missing checked or untracked diff:\n%s", *user)
	}
	if strings.Contains(*user, "staged-only") || strings.Contains(*user, "package-lock.json") {
		t.Fatalf("unchecked staged file or lockfile leaked into checked spot check:\n%s", *user)
	}

	// 2. Empty checkedPaths prefers staged changes when staged > 0.
	done = false
	f.w.SpotCheckChanges(context.Background(), ai.Config{
		Protocol: ai.ProtocolOpenAI,
		Endpoint: srv.URL,
		Model:    "test-model",
	}, nil, func(r SpotCheckResult, err error) {
		res, spotErr, done = r, err, true
	})
	f.settle(func() bool { return done })
	if spotErr != nil || res.Scope != SpotScopeStaged || res.FileCount != 1 {
		t.Fatalf("staged scope = %+v, err=%v", res, spotErr)
	}
	if !strings.Contains(*user, "staged-only") || strings.Contains(*user, "checked-unstaged") {
		t.Fatalf("staged prompt unexpected content:\n%s", *user)
	}
}

func TestFormatBoundedUnifiedDiffPreservesUTF8Boundary(t *testing.T) {
	oldC := vcs.Content{Exists: true, Data: []byte("line0\n"), Size: 6, Mode: "100644"}
	newC := vcs.Content{Exists: true, Data: []byte("line0\n+" + strings.Repeat("中文边界测试", 40) + "\n"), Mode: "100644"}
	newC.Size = int64(len(newC.Data))

	for limit := 60; limit <= 95; limit++ {
		out := formatBoundedUnifiedDiff("a.go", "a.go", oldC, newC, limit)
		if !utf8.ValidString(out) {
			t.Fatalf("limit %d produced invalid UTF-8: %q", limit, out)
		}
	}
}

func TestSpotCheckSkipsNetworkWhenOnlyBinaryChangesExist(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	f := newFixture(t)
	f.write("README.md", "base\n")
	f.commitAll("initial")
	f.open()

	if err := os.WriteFile(filepath.Join(f.dir, "blob.bin"), []byte{0x00, 0x01, 0x02, 0xff}, 0o644); err != nil {
		t.Fatal(err)
	}
	f.sync()

	var spotErr error
	done := false
	f.w.SpotCheckChanges(context.Background(), ai.Config{
		Protocol: ai.ProtocolOpenAI,
		Endpoint: srv.URL,
		Model:    "test-model",
	}, nil, func(_ SpotCheckResult, err error) {
		spotErr, done = err, true
	})
	f.settle(func() bool { return done })
	if !errors.Is(spotErr, ErrNoSpotCheckChanges) {
		t.Fatalf("err = %v, want ErrNoSpotCheckChanges", spotErr)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests for binary-only scope, got %d", hits.Load())
	}
}
