//go:build vivahead

package viffui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"viff/internal/i18n"
)

func clickAIHit(t *testing.T, f *uiFixture, id ui.ID) {
	t.Helper()
	hit, ok := findHitByID(f.s.Snapshot().Hits, id)
	if !ok {
		t.Fatalf("missing hit for %v", id)
	}
	if err := f.s.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("click %v: %v", id, err)
	}
}

func TestHeadlessAIPRDescriptionAndPreCommitSpotCheck(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(raw, &req)
		sys := ""
		for _, m := range req.Messages {
			if m.Role == "system" {
				sys = m.Content
			}
		}
		ans := "TITLE: feat(auth): add token validation helper\n\n## Summary\n- Add `ValidateToken` for incoming requests.\n\n## Verification\n- Run `go test ./...`."
		if strings.Contains(sys, "pre-commit code reviewer") {
			ans = "- `auth.go`: leftover debug `println(\"debug-token\")` before returning."
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":`+strconv.Quote(ans)+`}}]}`)
	}))
	defer srv.Close()

	f := newUIFixture(t)
	// Create a feature branch ahead of main plus working-tree edits for Spot Check.
	f.git("checkout", "-q", "-b", "feat/auth-helper")
	f.write("auth.go", "package main\n\nfunc ValidateToken(tok string) bool {\n\treturn tok != \"\"\n}\n")
	f.git("add", "auth.go")
	f.git("commit", "-q", "-m", "feat(auth): add ValidateToken")

	// Uncommitted working-tree edit with a debug print for Spot Check.
	f.write("auth.go", "package main\n\nfunc ValidateToken(tok string) bool {\n\tprintln(\"debug-token\")\n\treturn tok != \"\"\n}\n")

	f.start(1440, 900)
	f.ws.Settings.AIProtocol = "openai-completions"
	f.ws.Settings.AIEndpoint = srv.URL
	f.ws.Settings.AIModel = "local-mock-model"
	f.ws.Settings.AIConfirmGenerate = true
	f.win.openRepo(f.dir)
	f.settle()

	// 1. Open Generate PR Description… from the Branch popup!
	f.click("Branch: feat/auth-helper")
	if !f.s.HasText("Generate PR Description…") {
		t.Fatalf("expected Generate PR Description… in Branch popup, texts=%v", f.s.Texts())
	}
	f.click("Generate PR Description…")
	f.s.Settle(40*time.Millisecond, time.Second)
	if f.win.dialog == nil || !f.s.HasText("Generate Pull Request Description") {
		t.Fatalf("expected PR description dialog open, texts=%v", f.s.Texts())
	}

	// Because AIConfirmGenerate is true, clicking Generate first opens the inline confirmation banner WITHOUT calling the server!
	clickAIHit(t, f, idAIPRGenerate)
	f.s.Settle(40*time.Millisecond, time.Second)
	if got := calls.Load(); got != 0 {
		t.Fatalf("expected 0 HTTP calls before privacy confirmation, got %d", got)
	}
	if !f.s.HasText("Confirm & Generate") {
		t.Fatalf("expected inline privacy confirmation banner, texts=%v", f.s.Texts())
	}

	// Confirming sends the local httptest request and populates Title & Markdown Body!
	clickAIHit(t, f, idAIPRConfirmOK)
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.s.HasText("Regenerate")
	}, 5*time.Second); err != nil {
		t.Fatalf("PR description generation did not finish: %v\ntexts=%v", err, f.s.Texts())
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 HTTP call after confirmation, got %d", got)
	}

	// Click Copy Markdown (idDialogOK) and verify clipboard holds the formatted Markdown PR draft.
	clickAIHit(t, f, idDialogOK)
	f.s.Settle(40*time.Millisecond, time.Second)
	clip := f.s.Driver().Clipboard()
	if !strings.Contains(clip, "# feat(auth): add token validation helper") || !strings.Contains(clip, "## Summary") {
		t.Fatalf("unexpected copied PR Markdown:\n%s", clip)
	}

	// 2. Pre-Commit Diff Spot Check in Commit panel (honoring AIConfirmGenerate bubble, advisory & non-blocking!).
	clickAIHit(t, f, idCmSpotCheck)
	f.s.Settle(40*time.Millisecond, time.Second)
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected Spot Check to wait for AIConfirmGenerate confirmation, calls=%d", got)
	}
	f.click("Spot Check")
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.win.dialog != nil && f.s.HasText("Pre-Commit Spot Check")
	}, 5*time.Second); err != nil {
		t.Fatalf("Spot Check dialog did not appear: %v\ntexts=%v", err, f.s.Texts())
	}
	if !f.s.HasText("Inspected 4 working-tree file(s)") {
		t.Fatalf("expected working-tree scope summary in Spot Check dialog, texts=%v", f.s.Texts())
	}
	clickAIHit(t, f, idDialogExtra) // Copy Findings
	f.s.Settle(40*time.Millisecond, time.Second)
	if !strings.Contains(f.s.Driver().Clipboard(), "debug-token") {
		t.Fatalf("expected Spot Check findings on clipboard, got %q", f.s.Driver().Clipboard())
	}
	clickAIHit(t, f, idDialogOK) // Close
	f.s.Settle(40*time.Millisecond, time.Second)

	// 3. Verify zh-CN localization, branch validation errors, & narrow Commit dock (200px) non-overlap safety.
	f.ws.Settings.LeftPanelWidth = 200
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	if spotHit, ok := findHitByID(f.s.Snapshot().Hits, idCmSpotCheck); ok {
		if amendHit, aok := findHitByID(f.s.Snapshot().Hits, idCmAmend); aok {
			if spotHit.Bounds.X < amendHit.Bounds.X+amendHit.Bounds.Width {
				t.Fatalf("EN 200px: idCmSpotCheck (%+v) overlaps idCmAmend (%+v)", spotHit.Bounds, amendHit.Bounds)
			}
		}
	}

	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	if spotHit, ok := findHitByID(f.s.Snapshot().Hits, idCmSpotCheck); ok {
		if amendHit, aok := findHitByID(f.s.Snapshot().Hits, idCmAmend); aok {
			if spotHit.Bounds.X < amendHit.Bounds.X+amendHit.Bounds.Width {
				t.Fatalf("ZH-CN 200px: idCmSpotCheck (%+v) overlaps idCmAmend (%+v)", spotHit.Bounds, amendHit.Bounds)
			}
		}
	}

	f.ws.Settings.LeftPanelWidth = 340
	f.win.openPRDescriptionDialog("main")
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	if !f.s.HasText("生成合并请求（PR）描述") {
		t.Fatalf("expected zh-CN PR dialog title, texts=%v", f.s.Texts())
	}
	// Set Base == Head ("main" == "main"): must fail localized validation BEFORE opening confirmation banner.
	setText(f.win.editors[scDialogFields.At(0)], "main")
	setText(f.win.editors[scDialogFields.At(1)], "main")
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, time.Second)
	beforeCalls := calls.Load()
	clickAIHit(t, f, idAIPRGenerate)
	f.s.Settle(40*time.Millisecond, time.Second)
	if f.s.HasText("确认并生成") {
		t.Fatalf("confirmation banner opened despite invalid identical base/head, texts=%v", f.s.Texts())
	}
	wantZH := i18n.New(i18n.ZHCN).T(i18n.AIPRErrorBranchesRequired)
	if f.win.dialog == nil || f.win.dialog.err != wantZH {
		t.Fatalf("expected zh-CN validation error %q, got %v", wantZH, f.win.dialog)
	}
	// Leading-dash revision ("-bad") must also fail with localized AIPRErrorInvalidRevision.
	setText(f.win.editors[scDialogFields.At(0)], "-bad")
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, time.Second)
	clickAIHit(t, f, idAIPRGenerate)
	f.s.Settle(40*time.Millisecond, time.Second)
	wantDashZH := i18n.New(i18n.ZHCN).T(i18n.AIPRErrorInvalidRevision)
	if f.win.dialog == nil || f.win.dialog.err != wantDashZH {
		t.Fatalf("expected zh-CN invalid revision error %q, got %v", wantDashZH, f.win.dialog)
	}
	if calls.Load() != beforeCalls {
		t.Fatalf("unexpected HTTP call on invalid branch inputs")
	}
	f.win.closeDialog()
	f.ws.Settings.Language = string(i18n.EN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.settle()

	// 4. Closing repository while Spot Check is in flight cancels context and clears spotBusy.
	started := make(chan struct{})
	release := make(chan struct{})
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer slowSrv.Close()
	defer close(release)

	f.ws.Settings.AIEndpoint = slowSrv.URL
	f.ws.Settings.AIConfirmGenerate = false
	f.win.startAISpotCheck()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("slow SpotCheck server never received request")
	}
	if !f.win.cm.spotBusy {
		t.Fatal("expected spotBusy while request is in flight")
	}
	f.ws.Close()
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	if f.win.cm.spotBusy || f.win.cm.spotCancel != nil {
		t.Fatalf("expected spotBusy cleared after closing repository, spotBusy=%v", f.win.cm.spotBusy)
	}
	f.win.openRepo(f.dir)
	f.settle()
	if f.win.cm.spotBusy {
		t.Fatal("spotBusy wedged after reopening repository")
	}

	f.assertIdle()
}
