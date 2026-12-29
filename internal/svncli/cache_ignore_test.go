package svncli

import (
	"context"
	"os"
	"path/filepath"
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
