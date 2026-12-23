package app

import (
	"path/filepath"
	"strings"
	"testing"

	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/storage"
)

func TestMatchingRemoteBranch(t *testing.T) {
	refs := []domain.Ref{
		{Name: "refs/remotes/origin/feat", Short: "origin/feat", Kind: domain.RefRemote},
		{Name: "refs/remotes/upstream/feat", Short: "upstream/feat", Kind: domain.RefRemote},
		{Name: "refs/remotes/mirror/only-mirror", Short: "mirror/only-mirror", Kind: domain.RefRemote},
		{Name: "refs/remotes/alpha/ambig", Short: "alpha/ambig", Kind: domain.RefRemote},
		{Name: "refs/remotes/beta/ambig", Short: "beta/ambig", Kind: domain.RefRemote},
	}

	cases := []struct {
		name   string
		local  domain.Ref
		want   string
		wantOK bool
	}{
		{
			name:   "non-local ref ignored",
			local:  domain.Ref{Name: "refs/remotes/origin/feat", Short: "origin/feat", Kind: domain.RefRemote},
			wantOK: false,
		},
		{
			name:   "live upstream wins over origin",
			local:  domain.Ref{Name: "refs/heads/feat", Short: "feat", Kind: domain.RefLocal, Upstream: "upstream/feat"},
			want:   "upstream/feat",
			wantOK: true,
		},
		{
			name:   "gone upstream falls back to origin",
			local:  domain.Ref{Name: "refs/heads/feat", Short: "feat", Kind: domain.RefLocal, Upstream: "upstream/feat", Gone: true},
			want:   "origin/feat",
			wantOK: true,
		},
		{
			name:   "no upstream prefers origin",
			local:  domain.Ref{Name: "refs/heads/feat", Short: "feat", Kind: domain.RefLocal},
			want:   "origin/feat",
			wantOK: true,
		},
		{
			name:   "single non-origin remote match",
			local:  domain.Ref{Name: "refs/heads/only-mirror", Short: "only-mirror", Kind: domain.RefLocal},
			want:   "mirror/only-mirror",
			wantOK: true,
		},
		{
			name:   "ambiguous non-origin remotes return false",
			local:  domain.Ref{Name: "refs/heads/ambig", Short: "ambig", Kind: domain.RefLocal},
			wantOK: false,
		},
		{
			name:   "local-only branch returns false",
			local:  domain.Ref{Name: "refs/heads/local-only", Short: "local-only", Kind: domain.RefLocal},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := matchingRemoteBranch(refs, tc.local)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (got %+v)", ok, tc.wantOK, got)
			}
			if ok && got.Short != tc.want {
				t.Fatalf("match = %q, want %q", got.Short, tc.want)
			}
		})
	}
}

func TestDeleteBranchRemotePromptActions(t *testing.T) {
	f := newFixture(t)
	remote := filepath.Join(t.TempDir(), "origin.git")
	f.git("init", "-q", "--bare", "-b", "main", remote)
	f.git("remote", "add", "origin", remote)
	f.write("a.txt", "a\n")
	f.git("add", "a.txt")
	f.git("commit", "-q", "-m", "init")
	f.git("push", "-q", "-u", "origin", "main")

	// Branch with tracked remote.
	f.git("checkout", "-q", "-b", "feature/tracked")
	f.git("push", "-q", "-u", "origin", "feature/tracked")
	f.git("checkout", "-q", "main")

	// Local-only branch.
	f.git("checkout", "-q", "-b", "feature/local-only")
	f.git("checkout", "-q", "main")

	f.open()

	var trackedRef, localOnlyRef domain.Ref
	for _, r := range f.w.Repo.Refs {
		if r.Kind == domain.RefLocal && r.Short == "feature/tracked" {
			trackedRef = r
		}
		if r.Kind == domain.RefLocal && r.Short == "feature/local-only" {
			localOnlyRef = r
		}
	}
	if trackedRef.Name == "" || localOnlyRef.Name == "" {
		t.Fatalf("missing test branches in refs: %+v", f.w.Repo.Refs)
	}

	// Tracked branch offers Restore and Delete Remote Branch; callback receives remote ref.
	var confirmed domain.Ref
	f.w.ConfirmDeleteRemoteBranch = func(r domain.Ref) { confirmed = r }
	f.w.Notifications = nil
	f.w.DeleteBranch(trackedRef, false)
	f.settle(func() bool { return !f.w.Busy() && len(f.w.Notifications) > 0 })

	if len(f.w.Notifications) != 1 {
		t.Fatalf("notifications = %+v, want 1", f.w.Notifications)
	}
	actions := f.w.Notifications[0].Actions
	if len(actions) != 2 {
		t.Fatalf("tracked branch actions = %+v, want 2 (Restore + Delete Remote Branch)", actions)
	}
	if want := f.w.tr(i18n.AppActionDeleteRemoteBranch); actions[1].Title != want {
		t.Fatalf("second action title = %q, want %q", actions[1].Title, want)
	}
	actions[1].Run()
	if confirmed.Short != "origin/feature/tracked" {
		t.Fatalf("ConfirmDeleteRemoteBranch got %+v, want origin/feature/tracked", confirmed)
	}

	// Local-only branch offers only Restore.
	f.w.Notifications = nil
	f.w.DeleteBranch(localOnlyRef, false)
	f.settle(func() bool { return !f.w.Busy() && len(f.w.Notifications) > 0 })

	if len(f.w.Notifications) != 1 {
		t.Fatalf("notifications = %+v, want 1", f.w.Notifications)
	}
	if len(f.w.Notifications[0].Actions) != 1 {
		t.Fatalf("local-only branch actions = %+v, want 1 (Restore only)", f.w.Notifications[0].Actions)
	}
	if got := strings.TrimSpace(f.git("branch", "--list", "feature/local-only")); got != "" {
		t.Fatalf("local-only branch still exists: %q", got)
	}

	// Read-only (SSH) workspace never offers Delete Remote Branch even when a remote ref matches.
	origRoot := f.w.Repo.Repo.Root
	f.w.Repo.Repo.Root = "ssh://example/repo"
	if !f.w.ReadOnly() {
		t.Fatal("expected workspace to report ReadOnly for SSH repo")
	}
	f.w.Notifications = nil
	f.w.DeleteBranch(trackedRef, false)
	f.settle(func() bool { return !f.w.Busy() && len(f.w.Notifications) > 0 })
	if len(f.w.Notifications) != 1 || len(f.w.Notifications[0].Actions) != 0 {
		t.Fatalf("read-only DeleteBranch notifications = %+v, want read-only info with no actions", f.w.Notifications)
	}
	f.w.Repo.Repo.Root = origRoot
	s := storage.Defaults()
	if s.BranchesTree {
		t.Fatal("BranchesTree should default to false")
	}
}
