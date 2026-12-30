package gitcli

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"testing"

	"viff/internal/domain"
)

func TestSearchContentWSLUsesDistroRipgrepAndRejectsWhenMissing(t *testing.T) {
	wslRepo := domain.Repo{Root: `\\wsl.localhost\ubuntu\home\ada\proj`}
	const jsonStream = `{"type":"match","data":{"path":{"text":"./pkg/main.go"},"lines":{"text":"// wsl needle\n"},"line_number":12}}` + "\n"

	var launchedProgram []string
	r := &Runner{
		wslRgProbe: func(_ context.Context, distro string) bool {
			return distro == "ubuntu"
		},
		wslRgCmd: func(ctx context.Context, _ string, program []string) (*exec.Cmd, error) {
			launchedProgram = append([]string(nil), program...)
			return exec.CommandContext(ctx, "sh", "-c", "printf '%s' \"$1\"", "sh", jsonStream), nil
		},
	}

	trickyQuery := "--flag $(uname) `id` 'quote'"
	res, err := r.SearchContent(context.Background(), wslRepo, trickyQuery, SearchOptions{Tool: SearchAuto})
	if err != nil {
		t.Fatalf("SearchContent WSL auto: %v", err)
	}
	if res.Tool != SearchRipgrep || len(res.Hits) != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Hits[0].Path != "pkg/main.go" || res.Hits[0].Line != 12 || res.Hits[0].Text != "// wsl needle" {
		t.Fatalf("unexpected hit: %+v", res.Hits[0])
	}
	if !slices.Contains(launchedProgram, trickyQuery) || launchedProgram[0] != "rg" {
		t.Fatalf("launchedProgram = %v, want literal trickyQuery in rg argv", launchedProgram)
	}

	// Explicit ripgrep mode returns ErrRipgrepMissing when the distro lacks rg.
	r.wslRgProbe = func(context.Context, string) bool { return false }
	_, err = r.SearchContent(context.Background(), wslRepo, "needle", SearchOptions{Tool: SearchRipgrep})
	if !errors.Is(err, ErrRipgrepMissing) {
		t.Fatalf("err = %v, want ErrRipgrepMissing", err)
	}
}

func TestSearchContentWSLCancelDuringProbeAndExitOneStderr(t *testing.T) {
	wslRepo := domain.Repo{Root: `\\wsl.localhost\ubuntu\home\ada\proj`}

	// Cancellation during probe stops immediately without falling back or
	// misreporting ErrRipgrepMissing.
	ctx, cancel := context.WithCancel(context.Background())
	gitAttempted := false
	r := &Runner{
		wslRgProbe: func(context.Context, string) bool {
			cancel()
			return false
		},
	}
	if _, err := r.SearchContent(ctx, wslRepo, "needle", SearchOptions{Tool: SearchRipgrep}); !errors.Is(err, context.Canceled) {
		t.Fatalf("SearchRipgrep cancelled probe err = %v, want context.Canceled", err)
	}
	if _, err := r.SearchContent(ctx, wslRepo, "needle", SearchOptions{Tool: SearchAuto}); !errors.Is(err, context.Canceled) {
		t.Fatalf("SearchAuto cancelled probe err = %v, want context.Canceled (gitAttempted=%v)", err, gitAttempted)
	}

	// Exit code 1 with wsl.exe execvpe diagnostic on stderr must NOT be treated
	// as 0 matches; it invalidates wslRgReady and surfaces ErrRipgrepMissing.
	r2 := &Runner{
		wslRgReady: map[string]bool{"ubuntu": true},
		wslRgProbe: func(context.Context, string) bool { return true },
		wslRgCmd: func(c context.Context, _ string, _ []string) (*exec.Cmd, error) {
			return exec.CommandContext(c, "sh", "-c", "echo '<3>WSL (9) ERROR: CreateProcessCommon:640: execvpe(rg) failed: No such file or directory' >&2; exit 1"), nil
		},
	}
	_, err := r2.SearchContent(context.Background(), wslRepo, "needle", SearchOptions{Tool: SearchRipgrep})
	if !errors.Is(err, ErrRipgrepMissing) {
		t.Fatalf("exit 1 with execvpe stderr = %v, want ErrRipgrepMissing", err)
	}
	if r2.wslRgReady["ubuntu"] {
		t.Fatal("wslRgReady[ubuntu] remained cached after execvpe failure")
	}

	// In SearchAuto, when wslRgProbe is false, SearchContent falls through to
	// searchGit (which returns ErrNoWSL on non-Windows and uses the isolated
	// wslProbe seam on Windows so tests never touch a real host WSL distro).
	gitProbed := false
	r3 := &Runner{
		wslRgProbe: func(context.Context, string) bool { return false },
		wslProbe: func(_ context.Context, distro string) error {
			gitProbed = true
			return &Error{Kind: ErrNoDistro, Err: errors.New("isolated test missing distro " + distro)}
		},
	}
	_, err = r3.SearchContent(context.Background(), wslRepo, "needle", SearchOptions{Tool: SearchAuto})
	if err == nil || (KindOf(err) != ErrNoWSL && KindOf(err) != ErrNoDistro) {
		t.Fatalf("SearchAuto fallback error kind = %v (%v, gitProbed=%v), want WSL transport kind", KindOf(err), err, gitProbed)
	}
	if got := classifyWSLError("There is no distribution with the supplied name.\r\n"); got != ErrNoDistro {
		t.Fatalf("classifyWSLError inbox missing distro = %v, want ErrNoDistro", got)
	}
}
