package app

import (
	"os"
	"runtime"

	"viff/internal/domain"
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
	// home directory (required when launching wsl.exe so Win32 CreateProcess
	// never receives a \\wsl.localhost UNC working directory).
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
