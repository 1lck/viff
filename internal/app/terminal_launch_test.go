package app

import (
	"path/filepath"
	"slices"
	"strings"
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

func TestTerminalLaunchForSSHRepository(t *testing.T) {
	got := terminalLaunchForRepo(domain.Repo{Root: "ssh://ada@dev.example:2222/srv/my app's repo"}, "darwin")
	if base := strings.TrimSuffix(strings.ToLower(filepath.Base(got.Shell)), ".exe"); base != "ssh" {
		t.Fatalf("Shell = %q, want ssh binary", got.Shell)
	}
	wantArgs := []string{"-t", "-p", "2222", "ada@dev.example", `cd '/srv/my app'\''s repo' && exec "${SHELL:-/bin/sh}" -l`}
	if !slices.Equal(got.Args, wantArgs) {
		t.Fatalf("Args = %#v, want %#v", got.Args, wantArgs)
	}
	if got.Label != "ssh://ada@dev.example:2222/srv/my app's repo" {
		t.Fatalf("Label = %q", got.Label)
	}

	defPort := terminalLaunchForRepo(domain.Repo{Root: "ssh://ada@dev.example/srv/app"}, "darwin")
	if defPort.Label != "ada@dev.example:/srv/app" {
		t.Fatalf("default-port Label = %q", defPort.Label)
	}

	ipv6 := terminalLaunchForRepo(domain.Repo{Root: "ssh://me@[::1]:2200/srv/app"}, "linux")
	wantIPv6 := []string{"-t", "-p", "2200", "me@::1", `cd '/srv/app' && exec "${SHELL:-/bin/sh}" -l`}
	if !slices.Equal(ipv6.Args, wantIPv6) {
		t.Fatalf("IPv6 Args = %#v, want %#v", ipv6.Args, wantIPv6)
	}
}
