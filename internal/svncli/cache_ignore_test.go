package svncli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"viff/internal/domain"
	"viff/internal/vcs"
)

func TestSVNDiskLogCachePrunesAndServesOfflineStaleFallback(t *testing.T) {
	cacheDir := t.TempDir()
	r := &Runner{
		Path:     filepath.Join(t.TempDir(), "missing-svn-binary"),
		CacheDir: cacheDir,
	}
	repo := domain.Repo{
		Root:     filepath.Join(t.TempDir(), "wc"),
		Kind:     domain.KindSVN,
		UUID:     "uuid-1234",
		URL:      "https://svn.example.invalid/repos/demo/trunk",
		RepoRoot: "https://svn.example.invalid/repos/demo",
	}
	fetched := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	seed := []domain.Commit{
		{Hash: "12", Author: "ada", Subject: "Cached revision twelve", CommitTime: fetched},
		{Hash: "11", Author: "ada", Subject: "Cached revision eleven", CommitTime: fetched.Add(-time.Hour)},
	}
	r.writeDiskLogCache(repo, "||", seed, fetched)

	reader, err := r.OpenLog(context.Background(), repo, vcs.LogFilter{})
	if err != nil {
		t.Fatalf("OpenLog should fall back to persisted disk cache when offline: %v", err)
	}
	defer reader.Close()
	sr, ok := reader.(vcs.StaleLogReader)
	if !ok {
		t.Fatal("LogReader does not implement vcs.StaleLogReader")
	}
	stale, staleAt := sr.Stale()
	if !stale || !staleAt.Equal(fetched) {
		t.Fatalf("Stale() = (%v, %v), want (true, %v)", stale, staleAt, fetched)
	}
	commits, done, err := reader.Next(10)
	if err != nil || !done || len(commits) != 2 || commits[0].Hash != "12" {
		t.Fatalf("Next = (%+v, %v, %v)", commits, done, err)
	}

	// Write 12 distinct cache files and verify pruning keeps at most maxPersistedSVNFiles.
	for i := 0; i < 12; i++ {
		r.writeDiskLogCache(repo, "filter-"+string(rune('a'+i)), seed, fetched)
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > maxPersistedSVNFiles {
		t.Fatalf("cache files = %d, want <= %d", len(entries), maxPersistedSVNFiles)
	}
}

func TestSVNSanitizeIgnorePath(t *testing.T) {
	got, err := sanitizeSVNIgnorePath(`build\temp.out`)
	if err != nil || got != "build/temp.out" {
		t.Fatalf("sanitizeSVNIgnorePath = (%q, %v)", got, err)
	}
	for _, bad := range []string{"../x", "a/../b", ".svn/entries", "bad\nline"} {
		if _, err := sanitizeSVNIgnorePath(bad); err == nil {
			t.Fatalf("accepted invalid svn:ignore path %q", bad)
		}
	}
}

func TestSVNInMemoryCacheMarksStaleWhenServerGoesOfflineWithinTTL(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stub used for fake svn binary")
	}
	tmp := t.TempDir()
	flagOffline := filepath.Join(tmp, "offline")
	fakeSVN := filepath.Join(tmp, "fake-svn.sh")
	script := `#!/bin/sh
if [ -f "` + flagOffline + `" ]; then
  echo "svn: E170013: Unable to connect to a repository" >&2
  exit 1
fi
case "$*" in
  *"--show-item revision"*)
    echo "7"
    exit 0
    ;;
  *"log --xml"*)
    cat <<'XML'
<?xml version="1.0" encoding="UTF-8"?>
<log>
  <logentry revision="7">
    <author>ada</author>
    <date>2026-12-29T10:00:00.000000Z</date>
    <msg>Live revision seven</msg>
  </logentry>
</log>
XML
    exit 0
    ;;
esac
exit 1
`
	if err := os.WriteFile(fakeSVN, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &Runner{Path: fakeSVN, CacheDir: filepath.Join(tmp, "cache")}
	wc := filepath.Join(tmp, "wc")
	if err := os.MkdirAll(wc, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := domain.Repo{
		Root:     wc,
		Kind:     domain.KindSVN,
		UUID:     "uuid-live-offline",
		URL:      "https://svn.example.invalid/repos/demo/trunk",
		RepoRoot: "https://svn.example.invalid/repos/demo",
	}
	defer invalidateLog(repo)

	// 1. Live OpenLog succeeds with Stale == false.
	lr1, err := r.OpenLog(context.Background(), repo, vcs.LogFilter{})
	if err != nil {
		t.Fatalf("live OpenLog: %v", err)
	}
	defer lr1.Close()
	if stale, _ := lr1.(vcs.StaleLogReader).Stale(); stale {
		t.Fatal("live OpenLog unexpectedly marked stale")
	}

	// 2. Server immediately goes unreachable (well within 2-minute historyTTL):
	// next OpenLog must probe headRevision, detect the failure, and mark Stale == true.
	if err := os.WriteFile(flagOffline, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	lr2, err := r.OpenLog(context.Background(), repo, vcs.LogFilter{})
	if err != nil {
		t.Fatalf("offline OpenLog within TTL should serve cached commits: %v", err)
	}
	defer lr2.Close()
	stale, staleAt := lr2.(vcs.StaleLogReader).Stale()
	if !stale || staleAt.IsZero() {
		t.Fatalf("offline OpenLog within TTL returned Stale=(%v, %v), want (true, non-zero)", stale, staleAt)
	}
	commits, _, err := lr2.Next(10)
	if err != nil || len(commits) != 1 || commits[0].Hash != "7" {
		t.Fatalf("cached commits = (%+v, %v), want r7", commits, err)
	}
}

func TestSVNAddIgnoreIntegration(t *testing.T) {
	f := newFullFixture(t)
	ctx := f.ctx()

	var failedCmds []string
	f.r.SetCommandLog(func(_ string, args []string, _ time.Duration, err error) {
		if err != nil {
			failedCmds = append(failedCmds, args[0])
		}
	})

	// Create versioned subdirectory containing '@' to verify peg-revision safety,
	// plus dash-prefixed untracked files in both root and subdirectory.
	atDir := filepath.Join(f.wc, "assets@2x")
	if err := os.MkdirAll(atDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.Run(ctx, f.wc, "add", "--", "assets@2x@"); err != nil {
		t.Fatalf("svn add assets@2x: %v", err)
	}
	if _, err := f.r.Commit(ctx, f.repo, vcs.CommitOptions{Message: "Add assets@2x dir"}); err != nil {
		t.Fatalf("svn commit assets@2x: %v", err)
	}

	if err := os.WriteFile(filepath.Join(f.wc, "-draft.tmp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(atDir, "cache.bin"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := f.r.AddIgnore(ctx, f.repo, []string{"-draft.tmp", "assets@2x/cache.bin", "-draft.tmp"}); err != nil {
		t.Fatalf("AddIgnore: %v", err)
	}
	if len(failedCmds) != 0 {
		t.Fatalf("AddIgnore emitted failed svn commands on unset svn:ignore: %v", failedCmds)
	}

	st, err := f.r.Status(ctx, f.repo)
	if err != nil {
		t.Fatalf("Status after AddIgnore: %v", err)
	}
	sawDirPropMod := false
	for _, e := range st.Entries {
		if e.Path == "-draft.tmp" || e.Path == "assets@2x/cache.bin" {
			t.Fatalf("ignored file %q still reported in svn status: %+v", e.Path, e)
		}
		if e.Path == "assets@2x" && e.Props == 'M' {
			sawDirPropMod = true
		}
	}
	if !sawDirPropMod {
		t.Fatalf("expected assets@2x directory to show Props=='M' in status, got %+v", st.Entries)
	}
}
