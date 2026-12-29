package app

import (
	"slices"
	"testing"

	"viff/internal/domain"
)

func TestTerminalLaunchForWSLRepositoryOnWindows(t *testing.T) {
	repo := domain.Repo{Root: `\\wsl.localhost\Ubuntu-24.04\home\ada\viff`}
	got := terminalLaunchForRepo(repo, "windows")
	if got.Shell != "wsl.exe" {
		t.Fatalf("Shell = %q, want wsl.exe", got.Shell)
	}
	wantArgs := []string{"-d", "ubuntu-24.04", "--cd", "/home/ada/viff"}
	if !slices.Equal(got.Args, wantArgs) {
		t.Fatalf("Args = %v, want %v", got.Args, wantArgs)
	}
	if got.Dir != "" {
		t.Fatalf("Dir = %q, want empty so CreateProcess avoids UNC cwd", got.Dir)
	}
	if got.Label != "ubuntu-24.04:/home/ada/viff" {
		t.Fatalf("Label = %q", got.Label)
	}
}

func TestTerminalLaunchForLocalRepository(t *testing.T) {
	repo := domain.Repo{Root: "/Users/ada/code/viff"}
	got := terminalLaunchForRepo(repo, "darwin")
	if got.Shell != "" || got.Args != nil {
		t.Fatalf("unexpected custom shell for local repo: %+v", got)
	}
	if got.Dir != repo.Root || got.Label != repo.Root {
		t.Fatalf("got %+v, want %q", got, repo.Root)
	}
}
