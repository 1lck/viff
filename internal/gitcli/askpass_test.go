package gitcli

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func runFakeSSH(args []string) int {
	askpass := os.Getenv("SSH_ASKPASS")
	if askpass == "" {
		os.Stderr.WriteString("git@example.com: Permission denied (publickey).\n")
		return 255
	}
	if req := os.Getenv("SSH_ASKPASS_REQUIRE"); strings.EqualFold(req, "never") {
		os.Stderr.WriteString("git@example.com: Permission denied (publickey).\n")
		return 255
	}
	if os.Getenv("DISPLAY") == "" && !strings.EqualFold(os.Getenv("SSH_ASKPASS_REQUIRE"), "force") {
		os.Stderr.WriteString("git@example.com: Permission denied (publickey).\n")
		return 255
	}

	cmd := exec.Command(askpass, "Enter passphrase for key '/tmp/id_ed25519':")
	out, err := cmd.Output()
	if err != nil {
		os.Stderr.WriteString("git@example.com: Permission denied (publickey).\n")
		return 255
	}
	got := strings.TrimRight(string(out), "\r\n")
	want := os.Getenv("VIFF_FAKE_SSH_PASSPHRASE")
	if got != want {
		os.Stderr.WriteString("git@example.com: Permission denied (publickey).\n")
		return 255
	}

	repo := os.Getenv("VIFF_FAKE_SSH_REPO")
	remoteCmd := ""
	if len(args) > 0 {
		remoteCmd = args[len(args)-1]
	}
	sub := "git-upload-pack"
	if strings.Contains(remoteCmd, "receive-pack") {
		sub = "git-receive-pack"
	}
	gitExe := os.Getenv("VIFF_FAKE_SSH_GIT")
	if gitExe == "" {
		gitExe = "git"
	}
	// Run "git receive-pack <repo>" / "git upload-pack <repo>" connected to
	// Git's stdin/stdout so real pack negotiation runs over the fake SSH pipe.
	gitSub := strings.TrimPrefix(sub, "git-")
	g := exec.Command(gitExe, gitSub, repo)
	g.Stdin = os.Stdin
	g.Stdout = os.Stdout
	g.Stderr = os.Stderr
	if err := g.Run(); err != nil {
		return 1
	}
	return 0
}

func TestClassifyAskpassMode(t *testing.T) {
	cases := []struct {
		prompt    string
		promptEnv string
		want      AskpassMode
	}{
		{prompt: "Enter passphrase for key '/Users/u/.ssh/id_ed25519':", want: AskpassSecret},
		{prompt: "user@host's password:", want: AskpassSecret},
		{prompt: "Are you sure you want to continue connecting (yes/no/[fingerprint])?", want: AskpassConfirm},
		{prompt: "Trust key [yes/no]?", want: AskpassConfirm},
		{prompt: "Any prompt", promptEnv: "confirm", want: AskpassConfirm},
		{prompt: "Notice text", promptEnv: "none", want: AskpassInfo},
	}
	for _, tc := range cases {
		if got := classifyAskpassMode(tc.prompt, tc.promptEnv); got != tc.want {
			t.Errorf("classifyAskpassMode(%q, %q) = %v, want %v", tc.prompt, tc.promptEnv, got, tc.want)
		}
	}
}

func TestAskpassProtocolSecretConfirmInfoAndTokenAuth(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	srv, err := startAskpassServer(ctx, func(_ context.Context, req AskpassRequest) (AskpassResponse, error) {
		calls.Add(1)
		switch req.Mode {
		case AskpassSecret:
			return AskpassResponse{Value: "pass\r\nword", Confirmed: true}, nil
		case AskpassConfirm:
			return AskpassResponse{Confirmed: true}, nil
		case AskpassInfo:
			return AskpassResponse{Confirmed: true}, nil
		default:
			return AskpassResponse{}, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	runWithEnv := func(promptEnv string, args ...string) (int, string) {
		var out bytes.Buffer
		env := map[string]string{
			envAskpassAddr:       srv.Addr(),
			envAskpassToken:      srv.Token(),
			"SSH_ASKPASS_PROMPT": promptEnv,
		}
		code := runAskpassHelper(args, func(k string) string { return env[k] }, &out)
		return code, out.String()
	}

	if code, out := runWithEnv("", "Enter passphrase for key:"); code != 0 || out != "password\n" {
		t.Fatalf("secret = (%d, %q), want (0, %q)", code, out, "password\n")
	}
	if code, out := runWithEnv("confirm", "Continue connecting?"); code != 0 || out != "yes\n" {
		t.Fatalf("confirm = (%d, %q), want (0, %q)", code, out, "yes\n")
	}
	if code, out := runWithEnv("none", "FYI"); code != 0 || out != "" {
		t.Fatalf("info = (%d, %q), want (0, %q)", code, out, "")
	}
	if calls.Load() != 3 {
		t.Fatalf("calls = %d, want 3", calls.Load())
	}

	// Wrong token must be rejected without invoking handler.
	var badOut bytes.Buffer
	code := runAskpassHelper([]string{"prompt"}, func(k string) string {
		if k == envAskpassAddr {
			return srv.Addr()
		}
		if k == envAskpassToken {
			return "wrong-token"
		}
		return ""
	}, &badOut)
	if code == 0 || badOut.Len() != 0 {
		t.Fatalf("wrong token = (%d, %q), want non-zero with empty output", code, badOut.String())
	}
	if calls.Load() != 3 {
		t.Fatalf("wrong token invoked handler: calls = %d", calls.Load())
	}

	// Oversized/bad raw JSON must not reach handler either.
	conn, err := net.DialTimeout("tcp", srv.Addr(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte("not-json\n"))
	_ = conn.Close()
	if calls.Load() != 3 {
		t.Fatalf("invalid json invoked handler: calls = %d", calls.Load())
	}
}

func TestAskpassCancelSuppressesRetriesWithinCommand(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	srv, err := startAskpassServer(ctx, func(_ context.Context, _ AskpassRequest) (AskpassResponse, error) {
		calls.Add(1)
		return AskpassResponse{Confirmed: false}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	getenv := func(k string) string {
		if k == envAskpassAddr {
			return srv.Addr()
		}
		if k == envAskpassToken {
			return srv.Token()
		}
		return ""
	}
	var out bytes.Buffer
	if code := runAskpassHelper([]string{"passphrase:"}, getenv, &out); code == 0 {
		t.Fatal("first cancelled attempt returned 0")
	}
	if code := runAskpassHelper([]string{"passphrase:"}, getenv, &out); code == 0 {
		t.Fatal("second attempt after cancel returned 0")
	}
	if calls.Load() != 1 {
		t.Fatalf("handler called %d times after user cancel, want 1", calls.Load())
	}
}

func TestAskpassContextCancelUnblocksHandler(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	entered := make(chan struct{})
	srv, err := startAskpassServer(ctx, func(hctx context.Context, _ AskpassRequest) (AskpassResponse, error) {
		close(entered)
		<-hctx.Done()
		return AskpassResponse{}, hctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan int, 1)
	go func() {
		var out bytes.Buffer
		done <- runAskpassHelper([]string{"passphrase:"}, func(k string) string {
			if k == envAskpassAddr {
				return srv.Addr()
			}
			if k == envAskpassToken {
				return srv.Token()
			}
			return ""
		}, &out)
	}()

	<-entered
	cancel()
	srv.Close()

	select {
	case code := <-done:
		if code == 0 {
			t.Fatal("cancelled helper exited 0")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("helper did not unblock after context cancellation")
	}
}

func TestAskpassEnvInjectionRules(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if !shouldInjectAskpass([]string{"PATH=/usr/bin"}, "") {
		t.Fatal("expected askpass injection when SSH_ASKPASS is unset")
	}
	if shouldInjectAskpass([]string{"SSH_ASKPASS_REQUIRE=never"}, "") {
		t.Fatal("expected SSH_ASKPASS_REQUIRE=never to disable injection")
	}
	if shouldInjectAskpass([]string{"SSH_ASKPASS=" + exe}, "") {
		t.Fatal("expected existing executable SSH_ASKPASS to be respected")
	}
	if !shouldInjectAskpass([]string{"SSH_ASKPASS=" + filepath.Join(t.TempDir(), "missing-askpass")}, "") {
		t.Fatal("expected broken SSH_ASKPASS path to fall back to Viff askpass")
	}
}

func TestCommandInjectsAskpassOnlyWhenOptedIn(t *testing.T) {
	gitExe, err := (&Runner{}).git()
	if err != nil {
		t.Skip("git is not installed")
	}
	_ = gitExe

	r := &Runner{
		AskpassProgram: "/tmp/viff-askpass-test",
		Askpass: func(context.Context, AskpassRequest) (AskpassResponse, error) {
			return AskpassResponse{Value: "secret", Confirmed: true}, nil
		},
	}

	cmdNo, cleanupNo, err := r.command(context.Background(), t.TempDir(), []string{"status"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanupNo()
	if _, ok := envLookup(cmdNo.Env, envAskpassToken); ok {
		t.Fatal("command without WithAskpass injected VIFF_ASKPASS_TOKEN")
	}

	cmdYes, cleanupYes, err := r.command(WithAskpass(context.Background()), t.TempDir(), []string{"push"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanupYes()

	if got, _ := envLookup(cmdYes.Env, "SSH_ASKPASS"); got != "/tmp/viff-askpass-test" {
		t.Fatalf("SSH_ASKPASS = %q, want /tmp/viff-askpass-test", got)
	}
	if got, _ := envLookup(cmdYes.Env, "SSH_ASKPASS_REQUIRE"); got != "force" {
		t.Fatalf("SSH_ASKPASS_REQUIRE = %q, want force", got)
	}
	if got, _ := envLookup(cmdYes.Env, envAskpassAddr); got == "" {
		t.Fatal("VIFF_ASKPASS_ADDR missing")
	}
	if got, _ := envLookup(cmdYes.Env, envAskpassToken); len(got) != 64 {
		t.Fatalf("VIFF_ASKPASS_TOKEN len = %d, want 64 hex chars", len(got))
	}
	if got, _ := envLookup(cmdYes.Env, "DISPLAY"); got == "" {
		t.Fatal("DISPLAY should be non-empty fallback")
	}

	// Verify cleanup closes the loopback server.
	addr, _ := envLookup(cmdYes.Env, envAskpassAddr)
	cleanupYes()
	if conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		_ = conn.Close()
		t.Fatal("askpass server still listening after cleanup")
	}
}

func TestPushWithPassphraseProtectedSSHKeyEndToEnd(t *testing.T) {
	tr := newTestRepo(t)
	remote, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "init", "-q", "--bare", "-b", "main", remote)
	cmd.Env = append(os.Environ(), tr.r.Env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v\n%s", err, out)
	}

	tr.write("README.md", "hello\n")
	tr.commitAll("init")
	tr.git("remote", "add", "origin", "ssh://git@example.com/repo.git")

	testExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	gitExe, err := tr.r.git()
	if err != nil {
		t.Fatal(err)
	}
	// Copy test binary to fake-ssh name without spaces so GIT_SSH_COMMAND
	// runs cleanly across all platforms including Windows.
	fakeSSH := testBinaryCopy(t, t.TempDir(), "fake-ssh")
	if runtime.GOOS == "windows" {
		fakeSSH = filepath.ToSlash(fakeSSH)
	}

	baseEnv := append([]string(nil), tr.r.Env...)
	baseEnv = append(baseEnv,
		"VIFF_GIT_STUB=fake-ssh",
		"VIFF_FAKE_SSH_REPO="+remote,
		"VIFF_FAKE_SSH_GIT="+gitExe,
		"VIFF_FAKE_SSH_PASSPHRASE=s3cr3t-pass",
		"GIT_SSH_COMMAND="+fakeSSH,
	)

	var prompted string
	r := &Runner{
		Env:            baseEnv,
		AskpassProgram: testExe,
		Askpass: func(_ context.Context, req AskpassRequest) (AskpassResponse, error) {
			prompted = req.Prompt
			return AskpassResponse{Value: "s3cr3t-pass", Confirmed: true}, nil
		},
	}

	// Without WithAskpass, push must fail with ErrAuth and never prompt.
	_, err = r.Push(context.Background(), tr.repo, PushOptions{Remote: "origin", Branch: "main"}, nil)
	if KindOf(err) != ErrAuth {
		t.Fatalf("push without WithAskpass = %v (kind=%v), want ErrAuth", err, KindOf(err))
	}
	if prompted != "" {
		t.Fatalf("unexpected prompt without WithAskpass: %q", prompted)
	}

	// Cancelling the prompt must fail with ErrAuth.
	r.SetAskpass(func(context.Context, AskpassRequest) (AskpassResponse, error) {
		return AskpassResponse{Confirmed: false}, nil
	})
	_, err = r.Push(WithAskpass(context.Background()), tr.repo, PushOptions{Remote: "origin", Branch: "main"}, nil)
	if KindOf(err) != ErrAuth {
		var ge *Error
		if errors.As(err, &ge) {
			t.Logf("cancelled push stderr=%q stdout=%q exit=%d", ge.Stderr, ge.Stdout, ge.ExitCode)
		}
		t.Fatalf("cancelled push = %v (kind=%v), want ErrAuth", err, KindOf(err))
	}

	// Supplying the right passphrase must push the branch to the bare remote.
	r.SetAskpass(func(_ context.Context, req AskpassRequest) (AskpassResponse, error) {
		prompted = req.Prompt
		return AskpassResponse{Value: "s3cr3t-pass", Confirmed: true}, nil
	})
	if _, err := r.Push(WithAskpass(context.Background()), tr.repo, PushOptions{Remote: "origin", Branch: "main"}, nil); err != nil {
		t.Fatalf("push with askpass failed: %v", err)
	}
	if !strings.Contains(prompted, "passphrase") {
		t.Fatalf("prompt = %q, want passphrase prompt", prompted)
	}

	check := exec.Command("git", "--git-dir", remote, "rev-parse", "--verify", "refs/heads/main")
	check.Env = append(os.Environ(), tr.r.Env...)
	if out, err := check.CombinedOutput(); err != nil {
		t.Fatalf("remote main branch missing after push: %v\n%s", err, out)
	}
}
