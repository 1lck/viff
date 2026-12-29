package gitcli

import (
	"context"
	"errors"
	"os/exec"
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

	res, err := r.SearchContent(context.Background(), wslRepo, "needle", SearchOptions{Tool: SearchAuto})
	if err != nil {
		t.Fatalf("SearchContent WSL auto: %v", err)
	}
	if res.Tool != SearchRipgrep || len(res.Hits) != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Hits[0].Path != "pkg/main.go" || res.Hits[0].Line != 12 || res.Hits[0].Text != "// wsl needle" {
		t.Fatalf("unexpected hit: %+v", res.Hits[0])
	}
	if len(launchedProgram) == 0 || launchedProgram[0] != "rg" {
		t.Fatalf("launchedProgram = %v, want rg ...", launchedProgram)
	}

	// Explicit ripgrep mode returns ErrRipgrepMissing when the distro lacks rg.
	r.wslRgProbe = func(context.Context, string) bool { return false }
	_, err = r.SearchContent(context.Background(), wslRepo, "needle", SearchOptions{Tool: SearchRipgrep})
	if !errors.Is(err, ErrRipgrepMissing) {
		t.Fatalf("err = %v, want ErrRipgrepMissing", err)
	}
}
