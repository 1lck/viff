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

	// Paths containing glob characters (e.g. Next.js/SvelteKit dynamic route
	// folders `[id]`) must be escaped literally and hidden from git status.
	routeRel := "src/routes/[id]/draft.ts"
	tr.write(routeRel, "export const x = 1;\n")
	if err := tr.r.AddIgnore(context.Background(), tr.repo, []string{routeRel}); err != nil {
		t.Fatalf("AddIgnore glob path: %v", err)
	}
	st, err := tr.r.Status(context.Background(), tr.repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range st.Entries {
		if e.Path == routeRel && !e.Ignored() {
			t.Fatalf("expected %q to be ignored by git status, got entry %+v", routeRel, e)
		}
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
