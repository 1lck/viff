package gitcli

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	envAskpassAddr  = "VIFF_ASKPASS_ADDR"
	envAskpassToken = "VIFF_ASKPASS_TOKEN"
)

// AskpassMode classifies the interactive prompt OpenSSH or Git passes to
// SSH_ASKPASS or GIT_ASKPASS.
type AskpassMode uint8

const (
	// AskpassSecret requests a passphrase or password and masks the input.
	AskpassSecret AskpassMode = iota
	// AskpassConfirm requests a yes/no confirmation such as a host key check.
	AskpassConfirm
	// AskpassInfo displays an informational notice without input.
	AskpassInfo
	// AskpassText requests non-secret text input such as an HTTP(S) username.
	AskpassText
)

// AskpassRequest describes one prompt from a running SSH/Git helper.
type AskpassRequest struct {
	Prompt string
	Mode   AskpassMode
}

// AskpassResponse carries the user's reply back to the helper.
type AskpassResponse struct {
	Value     string
	Confirmed bool
}

// AskpassHandler handles interactive prompts from SSH_ASKPASS during an
// explicitly opted-in Git command. Returning a nil error with Confirmed == false
// cancels the prompt and suppresses further prompts for the same command.
type AskpassHandler func(ctx context.Context, req AskpassRequest) (AskpassResponse, error)

type askpassCtxKey struct{}

// WithAskpass marks ctx so commands started with it may prompt via
// Runner.Askpass when SSH/Git needs a passphrase or confirmation. Background
// refreshes and auto-fetch leave this unset so they stay non-interactive.
func WithAskpass(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, askpassCtxKey{}, true)
}

// AskpassEnabled reports whether ctx opted into interactive SSH_ASKPASS
// prompts via WithAskpass.
func AskpassEnabled(ctx context.Context) bool {
	return askpassAllowed(ctx)
}

func askpassAllowed(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	allowed, _ := ctx.Value(askpassCtxKey{}).(bool)
	return allowed
}

// IsAskpassHelper reports whether this process was invoked by SSH/Git as
// Viff's SSH_ASKPASS helper.
func IsAskpassHelper() bool {
	return os.Getenv(envAskpassAddr) != "" && os.Getenv(envAskpassToken) != ""
}

// RunAskpassHelper executes the SSH_ASKPASS client protocol against the
// loopback server identified by VIFF_ASKPASS_ADDR and VIFF_ASKPASS_TOKEN.
func RunAskpassHelper(args []string) int {
	return runAskpassHelper(args, os.Getenv, os.Stdout)
}

type askpassWireReq struct {
	Token  string      `json:"token"`
	Prompt string      `json:"prompt"`
	Mode   AskpassMode `json:"mode"`
}

type askpassWireResp struct {
	OK    bool   `json:"ok"`
	Value string `json:"value,omitempty"`
}

func runAskpassHelper(args []string, getenv func(string) string, out io.Writer) int {
	addr := getenv(envAskpassAddr)
	token := getenv(envAskpassToken)
	if addr == "" || token == "" {
		return 1
	}
	prompt := strings.TrimSpace(strings.Join(args, " "))
	mode := classifyAskpassMode(prompt, getenv("SSH_ASKPASS_PROMPT"))

	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return 1
	}
	defer conn.Close()

	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	reqBytes, err := json.Marshal(askpassWireReq{
		Token:  token,
		Prompt: prompt,
		Mode:   mode,
	})
	if err != nil {
		return 1
	}
	if _, err := conn.Write(append(reqBytes, '\n')); err != nil {
		return 1
	}
	// Clear deadlines while waiting on user interaction; server Close or
	// cancellation tears down the connection and unblocks Read.
	_ = conn.SetDeadline(time.Time{})

	line, err := bufio.NewReader(io.LimitReader(conn, 64<<10)).ReadBytes('\n')
	if err != nil {
		return 1
	}
	var resp askpassWireResp
	if err := json.Unmarshal(line, &resp); err != nil || !resp.OK {
		return 1
	}

	switch mode {
	case AskpassConfirm:
		if _, err := io.WriteString(out, "yes\n"); err != nil {
			return 1
		}
	case AskpassInfo:
		return 0
	case AskpassText, AskpassSecret:
		val := strings.NewReplacer("\r", "", "\n", "").Replace(resp.Value)
		if _, err := io.WriteString(out, val+"\n"); err != nil {
			return 1
		}
	}
	return 0
}

func classifyAskpassMode(prompt, promptEnv string) AskpassMode {
	switch {
	case strings.EqualFold(promptEnv, "confirm"):
		return AskpassConfirm
	case strings.EqualFold(promptEnv, "none"):
		return AskpassInfo
	case looksLikeConfirmPrompt(prompt):
		return AskpassConfirm
	case looksLikeUsernamePrompt(prompt):
		return AskpassText
	default:
		return AskpassSecret
	}
}

func looksLikeConfirmPrompt(prompt string) bool {
	s := strings.ToLower(prompt)
	return strings.Contains(s, "(yes/no") ||
		strings.Contains(s, "[yes/no]") ||
		strings.Contains(s, "continue connecting")
}

func looksLikeUsernamePrompt(prompt string) bool {
	s := strings.ToLower(strings.TrimSpace(prompt))
	if s == "" {
		return false
	}
	// Never unmask a prompt that mentions any secret term.
	for _, secretWord := range []string{"password", "passphrase", "token", "secret", "pin"} {
		if strings.Contains(s, secretWord) {
			return false
		}
	}
	return strings.HasPrefix(s, "username for ") ||
		s == "username" ||
		s == "username:" ||
		strings.HasPrefix(s, "user name") ||
		s == "login" ||
		s == "login:"
}

// askpassServer serves one-command SSH_ASKPASS requests over loopback TCP
// with a per-command random bearer token.
type askpassServer struct {
	ln        net.Listener
	token     string
	handler   AskpassHandler
	cancel    context.CancelFunc
	stopAfter func() bool
	cancelled atomic.Bool
	closeOnce sync.Once
	wg        sync.WaitGroup
}

func startAskpassServer(ctx context.Context, handler AskpassHandler) (*askpassServer, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	srvCtx, cancel := context.WithCancel(ctx)
	s := &askpassServer{
		ln:      ln,
		token:   hex.EncodeToString(raw[:]),
		handler: handler,
		cancel:  cancel,
	}
	s.stopAfter = context.AfterFunc(srvCtx, func() {
		_ = ln.Close()
	})
	s.wg.Add(1)
	go s.serve(srvCtx)
	return s, nil
}

func (s *askpassServer) Addr() string  { return s.ln.Addr().String() }
func (s *askpassServer) Token() string { return s.token }

func (s *askpassServer) Close() {
	s.closeOnce.Do(func() {
		s.cancel()
		s.stopAfter()
		_ = s.ln.Close()
		s.wg.Wait()
	})
}

func (s *askpassServer) serve(ctx context.Context) {
	defer s.wg.Done()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.handleConn(ctx, conn)
	}
}

func (s *askpassServer) handleConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := bufio.NewReader(io.LimitReader(conn, 64<<10)).ReadBytes('\n')
	if err != nil {
		return
	}
	var req askpassWireReq
	if err := json.Unmarshal(line, &req); err != nil {
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.Token), []byte(s.token)) != 1 {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	if s.cancelled.Load() {
		writeAskpassResp(conn, askpassWireResp{OK: false})
		return
	}

	resp, herr := s.handler(ctx, AskpassRequest{
		Prompt: req.Prompt,
		Mode:   req.Mode,
	})
	if herr != nil || !resp.Confirmed {
		if herr == nil && !resp.Confirmed {
			s.cancelled.Store(true)
		}
		writeAskpassResp(conn, askpassWireResp{OK: false})
		return
	}
	writeAskpassResp(conn, askpassWireResp{OK: true, Value: resp.Value})
}

func writeAskpassResp(conn net.Conn, resp askpassWireResp) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, _ = conn.Write(append(data, '\n'))
}

func (r *Runner) attachAskpass(ctx context.Context, cmd *exec.Cmd, handler AskpassHandler) func() {
	injectSSH := shouldInjectSSHAskpass(cmd.Env, r.AskpassProgram)
	injectGit := shouldInjectGitAskpass(cmd.Env, r.AskpassProgram)
	if !injectSSH && !injectGit {
		return func() {}
	}
	exe := r.AskpassProgram
	if exe == "" {
		p, err := os.Executable()
		if err != nil || p == "" {
			return func() {}
		}
		exe = filepath.Clean(p)
	}
	srv, err := startAskpassServer(ctx, handler)
	if err != nil {
		return func() {}
	}
	cmd.Env = append(cmd.Env,
		envAskpassAddr+"="+srv.Addr(),
		envAskpassToken+"="+srv.Token(),
	)
	if injectSSH {
		cmd.Env = append(cmd.Env,
			"SSH_ASKPASS="+exe,
			"SSH_ASKPASS_REQUIRE=force",
		)
		if disp, ok := envLookup(cmd.Env, "DISPLAY"); !ok || disp == "" {
			// OpenSSH versions older than 8.4 only invoke SSH_ASKPASS when DISPLAY
			// is non-empty; keep any existing X11 DISPLAY untouched on Linux.
			cmd.Env = append(cmd.Env, "DISPLAY=viff:0")
		}
	}
	if injectGit {
		// Git checks GIT_ASKPASS before GIT_TERMINAL_PROMPT=0, allowing
		// interactive HTTP(S) prompts when credential helpers cannot supply one.
		cmd.Env = append(cmd.Env, "GIT_ASKPASS="+exe)
	}
	return srv.Close
}

func shouldInjectSSHAskpass(env []string, overrideExe string) bool {
	if req, ok := envLookup(env, "SSH_ASKPASS_REQUIRE"); ok && strings.EqualFold(req, "never") {
		return false
	}
	if overrideExe != "" {
		return true
	}
	if existing, ok := envLookup(env, "SSH_ASKPASS"); ok && existing != "" {
		if askpassExecutableExists(existing) {
			return false
		}
	}
	return true
}

func shouldInjectGitAskpass(env []string, overrideExe string) bool {
	if overrideExe != "" {
		return true
	}
	if existing, ok := envLookup(env, "GIT_ASKPASS"); ok && existing != "" {
		if askpassExecutableExists(existing) {
			return false
		}
	}
	return true
}

func askpassExecutableExists(path string) bool {
	if strings.ContainsRune(path, '/') || strings.ContainsRune(path, '\\') {
		st, err := os.Stat(path)
		return err == nil && !st.IsDir()
	}
	_, err := exec.LookPath(path)
	return err == nil
}

func envLookup(env []string, key string) (string, bool) {
	var val string
	var found bool
	for _, entry := range env {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if envKeyEqual(k, key) {
			val = v
			found = true
		}
	}
	return val, found
}

func envKeyEqual(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
