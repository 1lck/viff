package gitcli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"viff/internal/domain"
	"viff/internal/process"
	"viff/internal/sshpath"
)

type sshMuxEntry struct {
	target   sshpath.Repo
	sockPath string
}

// SSHTransport is the seam between Viff and a repository that lives on
// another machine. Production leaves Runner.SSH nil and uses the system ssh;
// tests replace it with a transport that runs the same command locally, so the
// transport-independent layers are exercised on every platform without a
// network or an SSH server.
type SSHTransport interface {
	// Command builds the local process that runs Git on the server. remoteDir
	// is the absolute path Git must treat as the working directory.
	Command(ctx context.Context, target sshpath.Repo, remoteDir string, args []string) (*exec.Cmd, error)
	// ReadFile reads one working-tree file, bounded by ContentLimit.
	ReadFile(ctx context.Context, repo domain.Repo, rel string) (Content, error)
	// IndexRevision reads metadata for Git's resolved index path.
	IndexRevision(ctx context.Context, repo domain.Repo, absolutePath string) (string, error)
	// Operation rebuilds the in-progress operation from the server's Git
	// directory.
	Operation(ctx context.Context, repo domain.Repo) (domain.Operation, error)
}

// sshTransport runs commands through the system ssh.
type sshTransport struct{ r *Runner }

func (r *Runner) ssh() SSHTransport {
	if r.SSH != nil {
		return r.SSH
	}
	return sshTransport{r: r}
}

// Command builds the ssh process for one Git command. The remote shell joins
// the arguments, so every value is quoted; the local process starts ssh
// directly and never goes through a shell.
func (t sshTransport) Command(ctx context.Context, target sshpath.Repo, remoteDir string, args []string) (*exec.Cmd, error) {
	return t.r.sshCommand(ctx, target, remoteGitCommand(remoteDir, args))
}

// remoteGitCommand is the command string ssh hands to the remote login shell.
// It is a fixed env prefix plus git and its quoted arguments; the only
// variable parts are quoted with shellQuote (the same POSIX quoting the
// interactive-rebase editor uses).
func remoteGitCommand(remoteDir string, args []string) string {
	parts := []string{
		"env",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_EDITOR=true",
		"EDITOR=true",
		"GIT_OPTIONAL_LOCKS=0",
		"LC_ALL=C",
		"LANGUAGE=C",
		"git",
		"-C", shellQuote(remoteDir),
	}
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	return strings.Join(parts, " ")
}

// sshCommand builds the local ssh process. BatchMode makes a missing key, a
// passphrase or an unknown host fail instead of waiting on a prompt the GUI
// cannot show; StrictHostKeyChecking is deliberately left at the user's
// configured value so Viff never silently trusts a host.
func (r *Runner) sshCommand(ctx context.Context, target sshpath.Repo, remote string) (*exec.Cmd, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	binary, err := exec.LookPath("ssh")
	if err != nil {
		return nil, &Error{Kind: ErrNoSSH, Args: []string{"ssh"}, Err: err}
	}
	cmd := exec.CommandContext(ctx, binary, r.sshCommandArgs(target, remote)...)
	process.HideConsoleWindow(cmd)
	// Keep ssh's own diagnostics in English so the error classification does
	// not depend on the user's locale. The remote Git environment is set by
	// remoteGitCommand instead.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

// ReadFile reads one working-tree file through a small POSIX script. The
// script runs with the path as $1 (never interpolated into the script text),
// reports a one-line header and then the bytes; metadata and content are
// separated by the header so a binary file stays binary.
func (t sshTransport) ReadFile(ctx context.Context, repo domain.Repo, rel string) (Content, error) {
	path, err := sshpath.AbsPath(repo.Root, rel)
	if err != nil {
		return Content{}, err
	}
	out, err := t.r.runRemoteScript(ctx, repo, remoteFileScript(path), path)
	if err != nil {
		return Content{}, err
	}
	return parseRemoteContent(rel, out)
}

// Linux and BSD stat use different switches. An atomic Git index replacement
// changes the device/inode tuple even when size and timestamp coincide.
const remoteIndexRevisionScript = `p=$1
if [ ! -e "$p" ]; then printf 'missing\n'; exit 0; fi
LC_ALL=C stat -L -c '%d:%i:%s:%y:%z' "$p" 2>/dev/null ||
LC_ALL=C stat -L -f '%d:%i:%z:%m:%c' "$p"`

func (t sshTransport) IndexRevision(ctx context.Context, repo domain.Repo, absolutePath string) (string, error) {
	out, err := t.r.runRemoteScript(ctx, repo, remoteIndexRevisionScript, absolutePath)
	if err != nil {
		return "", err
	}
	if len(out) == 0 {
		return "", fmt.Errorf("server returned no Git index revision")
	}
	return string(out), nil
}

// remoteFileScript is the POSIX sh program used for one working-tree read.
// -c is not POSIX but is supported by GNU, BSD and BusyBox head; the servers
// this feature targets are Linux and macOS.
func remoteFileScript(path string) string {
	limit := strconv.FormatInt(ContentLimit, 10)
	return `p=$1
if [ -L "$p" ]; then printf 'L\n'; readlink "$p"; exit 0; fi
if [ -d "$p" ]; then printf 'D\n'; exit 0; fi
if [ ! -e "$p" ]; then printf 'M\n'; exit 0; fi
if [ ! -f "$p" ]; then printf 'O\n'; exit 0; fi
m=100644
[ -x "$p" ] && m=100755
s=$(wc -c < "$p" | tr -d ' ')
[ -n "$s" ] || exit 1
printf 'F %s %s\n' "$s" "$m"
if [ "$s" -gt ` + limit + ` ]; then
	head -c 8000 "$p"
else
	cat "$p"
fi`
}

// parseRemoteContent turns the script's header plus bytes into a Content. It
// mirrors readWorktree: a missing path is absent, a directory is a submodule
// entry, a symlink carries its target, and a file larger than ContentLimit is
// too large and only contributes the first bytes for binary detection.
func parseRemoteContent(rel string, out []byte) (Content, error) {
	nl := bytes.IndexByte(out, '\n')
	if nl < 0 {
		return Content{}, fmt.Errorf("read %s on the server: the reply has no header", rel)
	}
	header := string(out[:nl])
	body := out[nl+1:]
	fields := strings.Fields(header)
	if len(fields) == 0 {
		return Content{}, fmt.Errorf("read %s on the server: empty reply header", rel)
	}
	switch fields[0] {
	case "M":
		return Content{}, nil
	case "D":
		return Content{Exists: true, Mode: "160000", Submodule: true}, nil
	case "O":
		return Content{Exists: true}, nil
	case "L":
		target := strings.TrimSuffix(string(body), "\n")
		return Content{Exists: true, Symlink: true, Mode: "120000", Size: int64(len(target)), Data: []byte(target)}, nil
	case "F":
		if len(fields) < 3 {
			return Content{}, fmt.Errorf("read %s on the server: malformed file header %q", rel, header)
		}
		size, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || size < 0 {
			return Content{}, fmt.Errorf("read %s on the server: bad size in %q", rel, header)
		}
		c := Content{Exists: true, Size: size, Mode: fields[2], TooLarge: size > ContentLimit}
		if c.TooLarge {
			// The preview is binary detection only, like the local reader; the
			// body must not be mistaken for the file's contents.
			c.Binary = isBinary(body)
			return c, nil
		}
		c.Data = body
		if int64(len(c.Data)) < size {
			return Content{}, fmt.Errorf("read %s on the server: got %d of %d bytes", rel, len(c.Data), size)
		}
		if int64(len(c.Data)) > size {
			c.Data = c.Data[:size]
		}
		c.Binary = isBinary(c.Data)
		return c, nil
	default:
		return Content{}, fmt.Errorf("read %s on the server: unknown reply %q", rel, header)
	}
}

// Operation rebuilds merge/rebase/cherry-pick state with one remote script.
// A local repository reads the same files directly; this is the remote half.
func (t sshTransport) Operation(ctx context.Context, repo domain.Repo) (domain.Operation, error) {
	dir, err := sshpath.GitPath(repo.MetaDir)
	if err != nil {
		return domain.Operation{}, err
	}
	out, err := t.r.runRemoteScript(ctx, repo, remoteOperationScript(), dir)
	if err != nil {
		return domain.Operation{}, err
	}
	op, err := parseRemoteOperation(out)
	if err != nil {
		return domain.Operation{}, err
	}
	if op.Incoming != "" && op.Kind != domain.OpBisect && safeObjectID(op.Incoming) {
		if out, err := t.r.Run(ctx, repo.Root, "log", "-1", "--format=%s", op.Incoming, "--"); err == nil {
			op.IncomingSubject = strings.TrimSpace(string(out))
		}
	}
	return op, nil
}

// remoteOperationScript prints nine existence flags and fourteen file values,
// each followed by NUL. The order is part of the parser; the files are the
// same ones the local Operation reads.
func remoteOperationScript() string {
	return `d=$1
has() { if [ -e "$d/$1" ]; then printf '1\0'; else printf '0\0'; fi; }
val() { if [ -f "$d/$1" ]; then cat "$d/$1"; fi; printf '\0'; }
has rebase-merge
has rebase-apply
has rebase-apply/applying
has MERGE_HEAD
has CHERRY_PICK_HEAD
has REVERT_HEAD
has BISECT_LOG
has rebase-merge/interactive
has REBASE_HEAD
val rebase-merge/head-name
val rebase-merge/onto
val rebase-merge/msgnum
val rebase-merge/end
val rebase-merge/stopped-sha
val rebase-apply/head-name
val rebase-apply/onto
val rebase-apply/next
val rebase-apply/last
val MERGE_HEAD
val MERGE_MSG
val CHERRY_PICK_HEAD
val REVERT_HEAD
val REBASE_HEAD`
}

func parseRemoteOperation(out []byte) (domain.Operation, error) {
	fields := bytes.Split(out, []byte{0})
	const nFlags, nValues = 9, 14
	if len(fields) < nFlags+nValues {
		return domain.Operation{}, fmt.Errorf("read the remote operation state: got %d fields, want %d", len(fields), nFlags+nValues)
	}
	flag := func(i int) bool { return len(fields[i]) == 1 && fields[i][0] == '1' }
	value := func(i int) string { return strings.TrimSpace(string(fields[nFlags+i])) }
	var op domain.Operation
	switch {
	case flag(0):
		op.Kind = domain.OpRebase
		op.HeadName = strings.TrimPrefix(value(0), "refs/heads/")
		op.Onto = value(1)
		op.Step, _ = strconv.Atoi(value(2))
		op.Total, _ = strconv.Atoi(value(3))
		op.Interactive = flag(7)
		op.Incoming = value(4)
		if h := value(13); h != "" {
			op.Incoming = h
		}
	case flag(1):
		if flag(2) {
			op.Kind = domain.OpApplyMailbox
		} else {
			op.Kind = domain.OpRebase
			op.HeadName = strings.TrimPrefix(value(5), "refs/heads/")
			op.Onto = value(6)
		}
		op.Step, _ = strconv.Atoi(value(7))
		op.Total, _ = strconv.Atoi(value(8))
		op.Incoming = value(13)
	case flag(3):
		op.Kind = domain.OpMerge
		heads := strings.Fields(value(9))
		if len(heads) > 0 {
			op.Incoming = heads[0]
		}
		op.MergeMessage = value(10)
	case flag(4):
		op.Kind = domain.OpCherryPick
		op.Incoming = value(11)
		op.MergeMessage = value(10)
	case flag(5):
		op.Kind = domain.OpRevert
		op.Incoming = value(12)
		op.MergeMessage = value(10)
	case flag(6):
		op.Kind = domain.OpBisect
	}
	// The values array is indexed by position, not by file name; a rebase
	// record keeps its incoming in stopped-sha (or REBASE_HEAD), while the
	// merge message is only meaningful for merge/pick/revert.
	switch op.Kind {
	case domain.OpApplyMailbox:
		op.Incoming = value(13)
	case domain.OpBisect:
		op.MergeMessage = ""
	}
	return op, nil
}

// runRemoteScript runs a POSIX sh program on the server. The program is
// static; its arguments are quoted individually, so a path with spaces,
// quotes or non-ASCII bytes stays one argument.
func (r *Runner) runRemoteScript(ctx context.Context, repo domain.Repo, script string, args ...string) ([]byte, error) {
	target, err := sshpath.Parse(repo.Root)
	if err != nil {
		return nil, err
	}
	parts := []string{"sh", "-c", shellQuote(script), "sh"}
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	cmd, err := r.sshCommand(ctx, target, strings.Join(parts, " "))
	if err != nil {
		return nil, err
	}
	var stdout bytes.Buffer
	stderr := &limitedBuffer{limit: stderrLimit}
	cmd.Stdout = &stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), r.wrap(ctx, repo.Root, []string{"sh", "-c"}, err, stderr.buf.String(), stdout.String())
	}
	return stdout.Bytes(), nil
}

// remoteReadCommand is the allowlist of Git commands a read-only remote
// repository may run. It is deliberately conservative: a command missing here
// fails closed instead of mutating the server. Only read-only commands and
// their read-only argument shapes are accepted.
func remoteReadCommand(args []string) bool {
	// These options write on the server or hand data to a pager/filter. None
	// of the read commands Viff runs need them, so reject them before looking
	// at the subcommand.
	for _, a := range args {
		switch a {
		case "--output", "-O", "--open-files-in-pager", "--filters", "--ext-diff", "--textconv":
			return false
		}
		if strings.HasPrefix(a, "--output=") || strings.HasPrefix(a, "--open-files-in-pager=") ||
			strings.HasPrefix(a, "--filters=") || strings.HasPrefix(a, "-O") {
			return false
		}
	}
	sub, rest, ok := gitSubcommand(args)
	if !ok {
		return false
	}
	if sub == "--version" || sub == "version" {
		return true
	}
	switch sub {
	case "status", "log", "show", "diff", "cat-file", "rev-parse", "rev-list",
		"for-each-ref", "show-ref", "merge-base", "blame", "ls-files", "ls-tree",
		"grep", "describe", "check-ref-format", "count-objects", "diff-tree",
		"diff-index", "check-ignore", "check-attr", "name-rev", "shortlog", "var":
		return true
	case "symbolic-ref":
		for _, a := range rest {
			if a == "-d" || a == "--delete" || a == "-m" || a == "--message" {
				return false
			}
		}
		return countPositionals(rest) <= 1
	case "branch":
		return readOnlyBranch(rest)
	case "tag":
		return readOnlyTag(rest)
	case "stash":
		return len(rest) > 0 && (rest[0] == "list" || rest[0] == "show")
	case "remote":
		if len(rest) == 0 {
			return true
		}
		if len(rest) == 1 && (rest[0] == "-v" || rest[0] == "--verbose") {
			return true
		}
		switch rest[0] {
		case "show", "get-url":
			return true
		}
		return false
	case "config":
		return readOnlyConfig(rest)
	case "worktree":
		return len(rest) > 0 && rest[0] == "list"
	case "submodule":
		return len(rest) > 0 && rest[0] == "status"
	case "lfs":
		if len(rest) == 0 {
			return false
		}
		switch rest[0] {
		case "version", "ls-files", "env":
			return true
		}
		return false
	case "reflog":
		return len(rest) > 0 && (rest[0] == "show" || rest[0] == "exists")
	case "hash-object":
		for _, a := range rest {
			if a == "-w" || a == "--write" {
				return false
			}
		}
		return true
	}
	return false
}

func gitSubcommand(args []string) (string, []string, bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--version":
			return "--version", nil, true
		case a == "-c" || a == "-C" || a == "--git-dir" || a == "--work-tree" || a == "--exec-path" || a == "--namespace":
			i++
		case strings.HasPrefix(a, "-c") && len(a) > 2:
		case strings.HasPrefix(a, "-C") && len(a) > 2:
		case strings.HasPrefix(a, "--git-dir="), strings.HasPrefix(a, "--work-tree="):
		case strings.HasPrefix(a, "-"):
			// A global flag without a value (-p, --no-pager, ...).
		default:
			return a, args[i+1:], true
		}
	}
	return "", nil, false
}

func countPositionals(args []string) int {
	n := 0
	for _, a := range args {
		if !strings.HasPrefix(a, "-") && a != "" {
			n++
		}
	}
	return n
}

func readOnlyBranch(rest []string) bool {
	if len(rest) == 0 {
		return true
	}
	read := false
	for _, a := range rest {
		switch a {
		case "-l", "--list", "--show-current", "--contains", "--no-contains",
			"--merged", "--no-merged", "--points-at", "--format", "-a", "-r",
			"-v", "-vv", "--verbose":
			read = true
		case "-d", "-D", "-m", "-M", "-c", "-C", "-f", "--delete", "--move",
			"--copy", "--force", "--set-upstream-to", "-u", "--unset-upstream",
			"--edit-description", "--track", "--no-track", "--orphan":
			return false
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		if !read {
			return false
		}
	}
	return read
}

func readOnlyTag(rest []string) bool {
	if len(rest) == 0 {
		return true
	}
	read := false
	for _, a := range rest {
		switch a {
		case "-l", "--list", "-n", "--contains", "--merged", "--no-merged",
			"--points-at", "--format", "-v", "--verify":
			read = true
		case "-d", "--delete", "-a", "--annotate", "-s", "--sign", "-f",
			"--force", "-m", "--message", "-F", "--file", "-u", "--local-user",
			"--cleanup", "--create-reflog":
			return false
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		if !read {
			return false
		}
	}
	return read
}

func readOnlyConfig(rest []string) bool {
	read := false
	for _, a := range rest {
		switch a {
		case "--get", "--get-all", "--get-regexp", "--list", "-l":
			read = true
		case "--add", "--replace-all", "--unset", "--unset-all", "--rename-section",
			"--remove-section", "--edit", "-e", "--set":
			return false
		}
	}
	return read
}

// sshArgs is the local ssh argv. OpenSSH does not accept the URL's bracketed
// IPv6 spelling as a destination: it treats "[::1]" as a DNS name. The host
// therefore goes in raw ("::1") and only the URL/display spelling keeps
// brackets. Keeping the argv in one place also makes it testable.
func sshArgs(target sshpath.Repo, remote string) []string {
	host := target.Host
	if target.User != "" {
		host = target.User + "@" + host
	}
	args := []string{
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
	}
	if target.Port != 0 && target.Port != 22 {
		args = append(args, "-p", strconv.Itoa(target.Port))
	}
	return append(args, host, remote)
}

func (r *Runner) sshCommandArgs(target sshpath.Repo, remote string) []string {
	mux := r.sshControlArgs(target)
	if len(mux) == 0 {
		return sshArgs(target, remote)
	}
	base := sshArgs(target, remote)
	// Insert ControlMaster options right after "-T" and before host/remote.
	out := make([]string, 0, len(base)+len(mux))
	out = append(out, base[0])
	out = append(out, mux...)
	out = append(out, base[1:]...)
	return out
}

func sshAuthorityKey(target sshpath.Repo) string {
	port := target.Port
	if port == 22 {
		port = 0
	}
	h := sha256.New()
	_, _ = h.Write([]byte(target.User))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.ToLower(target.Host)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strconv.Itoa(port)))
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:6])
}

// maxUnixControlSocketLen keeps ControlPath + OpenSSH's 17-byte ".XXXXXXXXXXXX"
// temporary suffix strictly below macOS/BSD sockaddr_un.sun_path (104 bytes).
const maxUnixControlSocketLen = 84

func (r *Runner) sshControlArgs(target sshpath.Repo) []string {
	if r == nil || runtime.GOOS == "windows" || r.DisableSSHMultiplexing {
		return nil
	}
	r.sshMuxMu.Lock()
	defer r.sshMuxMu.Unlock()
	if r.sshMuxClosed {
		return nil
	}

	if r.sshMuxDir == "" {
		baseTmp := os.TempDir()
		if len(baseTmp) > 36 {
			if st, err := os.Stat("/tmp"); err == nil && st.IsDir() {
				baseTmp = "/tmp"
			}
		}
		dir, err := os.MkdirTemp(baseTmp, "viff-ssh-")
		if err != nil {
			return nil
		}
		_ = os.Chmod(dir, 0o700)
		r.sshMuxDir = dir
	}
	key := sshAuthorityKey(target)
	sockPath := filepath.Join(r.sshMuxDir, key+".sock")
	if len(sockPath) > maxUnixControlSocketLen {
		return nil
	}
	if r.sshMuxSockets == nil {
		r.sshMuxSockets = make(map[string]sshMuxEntry)
	}
	r.sshMuxSockets[key] = sshMuxEntry{target: target, sockPath: sockPath}
	return []string{
		"-o", "ControlMaster=auto",
		"-o", "ControlPersist=60",
		"-o", "ControlPath=" + sockPath,
	}
}

func stopSSHMasterSocket(entry sshMuxEntry) {
	if entry.sockPath == "" {
		return
	}
	if _, err := os.Stat(entry.sockPath); err == nil {
		if binary, lerr := exec.LookPath("ssh"); lerr == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
			host := entry.target.Host
			if entry.target.User != "" {
				host = entry.target.User + "@" + host
			}
			args := []string{"-O", "exit", "-o", "ControlPath=" + entry.sockPath}
			if entry.target.Port != 0 && entry.target.Port != 22 {
				args = append(args, "-p", strconv.Itoa(entry.target.Port))
			}
			args = append(args, host)
			cmd := exec.CommandContext(ctx, binary, args...)
			process.HideConsoleWindow(cmd)
			cmd.WaitDelay = time.Second
			_ = cmd.Run()
			cancel()
		}
		_ = os.Remove(entry.sockPath)
	}
}

// CloseSSH closes any pooled Unix ControlMaster socket for root's authority.
func (r *Runner) CloseSSH(root string) {
	if r == nil {
		return
	}
	target, err := sshpath.Parse(root)
	if err != nil {
		return
	}
	key := sshAuthorityKey(target)
	r.sshMuxMu.Lock()
	entry, ok := r.sshMuxSockets[key]
	if ok {
		delete(r.sshMuxSockets, key)
	}
	r.sshMuxMu.Unlock()
	if ok {
		stopSSHMasterSocket(entry)
	}
}

// CloseAllSSH terminates all pooled Unix ControlMaster sockets and removes the
// private socket directory.
func (r *Runner) CloseAllSSH() {
	if r == nil {
		return
	}
	r.sshMuxMu.Lock()
	r.sshMuxClosed = true
	entries := make([]sshMuxEntry, 0, len(r.sshMuxSockets))
	for _, e := range r.sshMuxSockets {
		entries = append(entries, e)
	}
	r.sshMuxSockets = nil
	dir := r.sshMuxDir
	r.sshMuxDir = ""
	r.sshMuxMu.Unlock()

	for _, e := range entries {
		stopSSHMasterSocket(e)
	}
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

// SetRemoteWritesAllowed enables or locks session-scoped Git writes for an
// ssh:// repository identity. Reopening or closing the repository resets it.
func (r *Runner) SetRemoteWritesAllowed(root string, allowed bool) {
	if r == nil {
		return
	}
	norm, ok := sshpath.Normalize(root)
	if !ok {
		return
	}
	r.sshWriteMu.Lock()
	if allowed {
		if r.sshWrites == nil {
			r.sshWrites = make(map[string]bool)
		}
		r.sshWrites[norm] = true
	} else {
		delete(r.sshWrites, norm)
	}
	r.sshWriteMu.Unlock()
}

// RemoteWritesAllowed reports whether Git writes are currently unlocked for root.
func (r *Runner) RemoteWritesAllowed(root string) bool {
	if r == nil {
		return false
	}
	norm, ok := sshpath.Normalize(root)
	if !ok {
		return false
	}
	r.sshWriteMu.RLock()
	allowed := r.sshWrites[norm]
	r.sshWriteMu.RUnlock()
	return allowed
}

func (r *Runner) checkRemoteWrite(repo domain.Repo, what string) error {
	if !repo.IsSSH() || r.RemoteWritesAllowed(repo.Root) {
		return nil
	}
	return readOnlyRemote(repo, what)
}

// remoteWriteCommand is the second-tier allowlist consulted only after the user
// explicitly unlocks remote writes for the active SSH session. Interactive
// editors, local-helper operations (rebase -i, worktree/submodule mutations),
// and external pager/diff-filter flags remain forbidden.
func remoteWriteCommand(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		switch a {
		case "--output", "-O", "--open-files-in-pager", "--filters", "--ext-diff", "--textconv", "-i", "--interactive":
			return false
		}
		if strings.HasPrefix(a, "--output=") || strings.HasPrefix(a, "--open-files-in-pager=") ||
			strings.HasPrefix(a, "--filters=") || strings.HasPrefix(a, "-O") ||
			strings.HasPrefix(a, "--interactive=") {
			return false
		}
	}
	sub, rest, ok := gitSubcommand(args)
	if !ok {
		return false
	}
	switch sub {
	case "add", "restore", "fetch", "pull", "push", "switch", "checkout",
		"branch", "tag", "stash", "apply", "reset", "cherry-pick", "revert":
		return true
	case "commit":
		nonInteractive := false
		for _, a := range rest {
			if a == "--" {
				break
			}
			if a == "-e" || a == "--edit" {
				return false
			}
			if a == "--file=-" || a == "--no-edit" {
				nonInteractive = true
			}
		}
		return nonInteractive
	case "merge":
		return slices.Contains(rest, "--no-edit") || slices.Contains(rest, "--abort") ||
			(slices.Contains(rest, "--continue") && slices.Contains(args, "core.editor=true"))
	case "rebase":
		for _, a := range rest {
			if a == "-x" || a == "--exec" || strings.HasPrefix(a, "--exec=") {
				return false
			}
		}
		if slices.Contains(rest, "--abort") || slices.Contains(rest, "--skip") {
			return true
		}
		return slices.Contains(args, "core.editor=true")
	case "am":
		return slices.Contains(rest, "--abort") || slices.Contains(rest, "--skip") ||
			(slices.Contains(rest, "--continue") && slices.Contains(args, "core.editor=true"))
	case "remote":
		return len(rest) >= 2 && (rest[0] == "add" || rest[0] == "remove" || rest[0] == "rename" || rest[0] == "set-url")
	case "rm":
		return slices.Contains(rest, "--cached")
	case "clean":
		if !slices.Contains(rest, "-f") || slices.Contains(rest, "-x") || slices.Contains(rest, "-X") {
			return false
		}
		sepIdx := slices.Index(rest, "--")
		return sepIdx >= 0 && sepIdx+1 < len(rest) && rest[sepIdx+1] != ""
	}
	return false
}

// readOnlyRemote refuses a write on an SSH repository before any local file
// or process is touched. The command allowlist catches the process boundary;
// this catches the methods that prepare local temporary files first.
func readOnlyRemote(repo domain.Repo, what string) error {
	if !repo.IsSSH() {
		return nil
	}
	return &Error{Kind: ErrReadOnlyRemote, Args: []string{what}, Stderr: "remote repositories are read-only in Viff"}
}
