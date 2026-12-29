package app

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"viff/internal/domain"
	"viff/internal/sshpath"
	"viff/internal/wslpath"
)

// TerminalLaunch describes how the integrated terminal starts a shell for the
// active repository without exposing path-domain details to internal/ui.
type TerminalLaunch struct {
	// Shell is the program to launch; "" selects the host OS default shell.
	Shell string
	// Args are passed to Shell; nil uses the default interactive shell flags.
	Args []string
	// Dir is the host working directory for the PTY process; "" uses the user's
	// home directory (required when launching wsl.exe or ssh so the local PTY
	// process never receives a \\wsl.localhost or ssh:// working directory).
	Dir string
	// Label is the human-readable working location shown in the terminal header.
	Label string
}

// TerminalLaunch returns the shell launch specification for the active
// repository, or the user's home directory when no repository is open.
func (w *Workspace) TerminalLaunch() TerminalLaunch {
	if w != nil && w.Repo != nil && w.Repo.Repo.Root != "" {
		return terminalLaunchForRepo(w.Repo.Repo, runtime.GOOS)
	}
	home, _ := os.UserHomeDir()
	return TerminalLaunch{Dir: home, Label: home}
}

func terminalLaunchForRepo(repo domain.Repo, goos string) TerminalLaunch {
	if target, err := sshpath.Parse(repo.Root); err == nil {
		sshBin := "ssh"
		if p, lerr := exec.LookPath("ssh"); lerr == nil && p != "" {
			sshBin = p
		}
		home, _ := os.UserHomeDir()
		return TerminalLaunch{
			Shell: sshBin,
			Args:  sshTerminalArgs(target),
			Dir:   home,
			Label: target.Display(),
		}
	}
	if goos == "windows" {
		if distro, linuxPath, ok := wslpath.Split(repo.Root); ok {
			return TerminalLaunch{
				Shell: "wsl.exe",
				Args:  []string{"-d", distro, "--cd", linuxPath},
				Dir:   "",
				Label: distro + ":" + linuxPath,
			}
		}
	}
	return TerminalLaunch{
		Dir:   repo.Root,
		Label: repo.Root,
	}
}

func sshTerminalArgs(target sshpath.Repo) []string {
	args := []string{"-t"}
	if target.Port != 0 && target.Port != 22 {
		args = append(args, "-p", strconv.Itoa(target.Port))
	}
	dest := target.Host
	if target.User != "" {
		dest = target.User + "@" + dest
	}
	remoteCmd := "cd " + posixShellQuote(target.Path) + " && exec \"${SHELL:-/bin/sh}\" -l"
	return append(args, dest, remoteCmd)
}

func posixShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
