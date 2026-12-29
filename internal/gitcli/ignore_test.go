package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"viff/internal/domain"
)

func TestAddIgnoreAppendsDeduplicatesAndRejectsTraversal(t *testing.T) {
	tr := newTestRepo(t)
	if err := os.WriteFile(filepath.Join(tr.dir, ".gitignore"), []byte("/existing.log"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := tr.r.AddIgnore(context.Background(), tr.repo, []string{"existing.log", "build/out.bin", "build/out.bin"}); err != nil {
		t.Fatalf("AddIgnore: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(tr.dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	want := "/existing.log\n/build/out.bin\n"
	if string(got) != want {
		t.Fatalf(".gitignore = %q, want %q", string(got), want)
	}

	for _, bad := range []string{"../escape", "sub/../escape", ".git/config", "a\nb"} {
		if err := tr.r.AddIgnore(context.Background(), tr.repo, []string{bad}); err == nil {
			t.Fatalf("AddIgnore accepted invalid path %q", bad)
		}
	}

	sshRepo := domain.Repo{Root: "ssh://dev/srv/app"}
	if err := tr.r.AddIgnore(context.Background(), sshRepo, []string{"a.txt"}); KindOf(err) != ErrReadOnlyRemote {
		t.Fatalf("SSH repo err = %v, want ErrReadOnlyRemote", err)
	}
}
