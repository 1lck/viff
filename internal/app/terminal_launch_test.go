package app

import (
	"slices"
	"testing"

	"viff/internal/domain"
)

func TestTerminalLaunchForWSLRepositoryOnWindows(t *testing.T) {
	for _, root := range []string{
		`\\wsl.localhost\Ubuntu-24.04\home\ada\viff`,
		`\\wsl$\Ubuntu-24.04\home\ada\viff`,
	} {
		got := terminalLaunchForRepo(domain.Repo{Root: root}, "windows")
		if got.Shell != "wsl.exe" {
			t.Fatalf("%s: Shell = %q, want wsl.exe", root, got.Shell)
		}
		wantArgs := []string{"-d", "ubuntu-24.04", "--cd", "/home/ada/viff"}
		if !slices.Equal(got.Args, wantArgs) {
			t.Fatalf("%s: Args = %v, want %v", root, got.Args, wantArgs)
		}
		if got.Dir != "" {
			t.Fatalf("%s: Dir = %q, want empty so CreateProcess avoids UNC cwd", root, got.Dir)
		}
		if got.Label != "ubuntu-24.04:/home/ada/viff" {
			t.Fatalf("%s: Label = %q", root, got.Label)
		}
	}
}

func TestTerminalLaunchForLocalAndNonWindowsRepositories(t *testing.T) {
	for _, tc := range []struct {
		root string
		goos string
	}{
		{"/Users/ada/code/viff", "darwin"},
		{`C:\Users\ada\viff`, "windows"},
		{`\\wsl.localhost\Ubuntu\home\ada\viff`, "linux"},
	} {
		got := terminalLaunchForRepo(domain.Repo{Root: tc.root}, tc.goos)
		if got.Shell != "" || got.Args != nil {
			t.Fatalf("%s (%s): unexpected custom shell: %+v", tc.root, tc.goos, got)
		}
		if got.Dir != tc.root || got.Label != tc.root {
			t.Fatalf("%s (%s): got %+v, want %q", tc.root, tc.goos, got, tc.root)
		}
	}
}
