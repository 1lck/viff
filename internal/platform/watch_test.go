package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"viff/internal/domain"
)

func TestClassify(t *testing.T) {
	repo := domain.Repo{Root: "/r", MetaDir: "/r/.git", CommonDir: "/r/.git"}
	cases := []struct {
		path           string
		relevant, meta bool
	}{
		{"/r/a.txt", true, false},
		{"/r/.git/HEAD", true, true},
		{"/r/.git/refs/heads/main", true, true},
		{"/r/.git/objects/ab/cdef", false, false},
		{"/r/.git/index.lock", false, false},
	}
	for _, c := range cases {
		r, m := classify(repo, c.path)
		if r != c.relevant || m != c.meta {
			t.Errorf("%s = %v %v", c.path, r, m)
		}
	}
}

func TestWatchReportsChangesOnce(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	cmd := exec.Command("git", "init", "-q", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	repo := domain.Repo{Root: dir, MetaDir: filepath.Join(dir, ".git"), CommonDir: filepath.Join(dir, ".git")}
	var worktree, meta atomic.Int32
	w, err := Watch(repo, func(m, _ bool) {
		if m {
			meta.Add(1)
		} else {
			worktree.Add(1)
		}
	})
	if w != nil {
		defer w.Close()
	}
	if err != nil {
		t.Skip("native watcher unavailable:", err)
	}
	time.Sleep(300 * time.Millisecond)
	// Include a 1-character root filename ("a") plus a burst of writes so both
	// minimum-size FILE_NOTIFY_INFORMATION packets and coalescing are covered.
	os.WriteFile(filepath.Join(dir, "a"), []byte("x"), 0o644)
	for i := 0; i < 50; i++ {
		os.WriteFile(filepath.Join(dir, "f"+string(rune('a'+i%26))), []byte("x"), 0o644)
	}
	// Native watchers on macOS (FSEvents), Linux (inotify) and Windows
	// (ReadDirectoryChangesW) deliver events within a second; unsupported
	// platforms use the thirty-second fallback poll.
	wait := 5 * time.Second
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		wait = 35 * time.Second
	}
	deadline := time.Now().Add(wait)
	for worktree.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if worktree.Load() == 0 {
		t.Fatal("no worktree event")
	}
	time.Sleep(600 * time.Millisecond)
	if n := worktree.Load(); n > 3 {
		t.Fatalf("burst produced %d callbacks", n)
	}
	os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/other\n"), 0o644)
	deadline = time.Now().Add(wait)
	for meta.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if meta.Load() == 0 {
		t.Fatal("no meta event")
	}
	time.Sleep(350 * time.Millisecond)

	// Newly created subdirectories must also report file writes without a restart.
	worktree.Store(0)
	sub := filepath.Join(dir, "nested", "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "created.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(wait)
	for worktree.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if worktree.Load() == 0 {
		t.Fatal("no worktree event for newly created subdirectory")
	}
	time.Sleep(350 * time.Millisecond)

	// Renaming a watched directory and recreating the original directory name
	// must continue delivering events for writes inside the recreated directory.
	renamed := filepath.Join(dir, "nested-renamed")
	if err := os.Rename(filepath.Join(dir, "nested"), renamed); err != nil {
		t.Fatal(err)
	}
	recreated := filepath.Join(dir, "nested")
	if err := os.MkdirAll(recreated, 0o755); err != nil {
		t.Fatal(err)
	}
	time.Sleep(350 * time.Millisecond)
	worktree.Store(0)
	if err := os.WriteFile(filepath.Join(recreated, "after-rename.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(wait)
	for worktree.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if worktree.Load() == 0 {
		t.Fatal("no worktree event after directory rename and recreate")
	}
}
