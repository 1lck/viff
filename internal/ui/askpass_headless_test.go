//go:build vivahead

package viffui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"viff/internal/gitcli"
)

func findHitByID(hits []ui.Hit, id ui.ID) (ui.Hit, bool) {
	for _, h := range hits {
		if h.ID == id {
			return h, true
		}
	}
	return ui.Hit{}, false
}

func snapshotContainsText(snap app.Snapshot, sub string) bool {
	for _, t := range snap.Texts {
		if strings.Contains(t.Value, sub) {
			return true
		}
	}
	return false
}

func TestAskpassSecretDialogDarkAndLight(t *testing.T) {
	for _, tc := range []struct {
		name string
		dark bool
	}{
		{name: "dark", dark: true},
		{name: "light", dark: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUIFixture(t)
			if tc.dark {
				f.ws.Settings.Theme = "dark"
				f.win.pal = DarkPalette()
			} else {
				f.ws.Settings.Theme = "light"
				f.win.pal = LightPalette()
			}
			f.win.theme = f.win.pal.viewTheme()
			f.start(1000, 680)
			f.win.openRepo(f.dir)
			f.settle()

			runner := f.ws.Git.(*gitcli.Runner)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			resCh := make(chan gitcli.AskpassResponse, 1)
			errCh := make(chan error, 1)
			go func() {
				resp, err := runner.Askpass(ctx, gitcli.AskpassRequest{
					Prompt: "Enter passphrase for key '/Users/ada/.ssh/id_ed25519':",
					Mode:   gitcli.AskpassSecret,
				})
				resCh <- resp
				errCh <- err
			}()

			if err := f.s.WaitFor(func(snap app.Snapshot) bool {
				return f.win.dialog != nil && f.win.askpassID != 0 && snapshotContainsText(snap, "SSH Authentication")
			}, 10*time.Second); err != nil {
				t.Fatalf("askpass dialog did not appear: %v", err)
			}
			f.s.Settle(40*time.Millisecond, time.Second)

			// Verify Hit.Secure drops the password value while masked.
			if err := f.s.Type("s3cr3t"); err != nil {
				t.Fatal(err)
			}
			f.s.Settle(40*time.Millisecond, time.Second)
			f.snap("01-masked")

			snap := f.s.Snapshot()
			fieldHit, ok := findHitByID(snap.Hits, scDialogFields.At(0))
			if !ok {
				t.Fatal("password field hit missing")
			}
			if !fieldHit.Secure {
				t.Fatal("expected Secure=true on masked passphrase field")
			}
			if fieldHit.Value != "" {
				t.Fatalf("secure field exposed value %q in hit tree", fieldHit.Value)
			}

			// Toggle eye icon to reveal and mask again.
			eyeHit, ok := findHitByID(snap.Hits, idAskpassEye)
			if !ok {
				t.Fatal("eye toggle hit missing")
			}
			if err := f.s.Click(eyeHit.Bounds.X+eyeHit.Bounds.Width/2, eyeHit.Bounds.Y+eyeHit.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			f.s.Settle(40*time.Millisecond, time.Second)
			f.snap("02-revealed")

			snap = f.s.Snapshot()
			fieldHit, _ = findHitByID(snap.Hits, scDialogFields.At(0))
			if fieldHit.Secure || fieldHit.Value != "s3cr3t" {
				t.Fatalf("revealed field = (secure=%v, value=%q), want (false, s3cr3t)", fieldHit.Secure, fieldHit.Value)
			}
			eyeHit, _ = findHitByID(snap.Hits, idAskpassEye)
			if err := f.s.Click(eyeHit.Bounds.X+eyeHit.Bounds.Width/2, eyeHit.Bounds.Y+eyeHit.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			f.s.Settle(40*time.Millisecond, time.Second)

			// Submit with Enter key and confirm response + cleanup.
			if err := f.s.Keys("enter"); err != nil {
				t.Fatal(err)
			}
			if err := <-errCh; err != nil {
				t.Fatalf("askpass error: %v", err)
			}
			resp := <-resCh
			if !resp.Confirmed || resp.Value != "s3cr3t" {
				t.Fatalf("resp = %+v, want confirmed s3cr3t", resp)
			}
			if err := f.s.WaitFor(func(app.Snapshot) bool {
				return f.win.dialog == nil && f.win.askpassID == 0
			}, 5*time.Second); err != nil {
				t.Fatalf("dialog did not close after submit: %v", err)
			}
			f.assertIdle()
		})
	}
}

func TestAskpassCancelConfirmAndSuspendedDialog(t *testing.T) {
	f := newUIFixture(t)
	f.start(1000, 680)
	f.win.openRepo(f.dir)
	f.settle()

	// Open another dialog first (Settings) to verify it is suspended while
	// askpass prompts and restored afterwards.
	f.win.openSettings()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if f.win.dialog == nil || !f.s.HasText("Settings") {
		t.Fatal("settings dialog did not open")
	}

	runner := f.ws.Git.(*gitcli.Runner)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan gitcli.AskpassResponse, 1)
	errCh := make(chan error, 1)
	go func() {
		resp, err := runner.Askpass(ctx, gitcli.AskpassRequest{
			Prompt: "The authenticity of host 'github.com' can't be established.\nAre you sure you want to continue connecting (yes/no/[fingerprint])?",
			Mode:   gitcli.AskpassConfirm,
		})
		resCh <- resp
		errCh <- err
	}()

	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.askpassID != 0 && snapshotContainsText(snap, "SSH Host Verification")
	}, 10*time.Second); err != nil {
		t.Fatalf("confirm dialog did not appear: %v", err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.snap("01-confirm")
	if !f.s.HasText("Continue") || !f.s.HasText("github.com") {
		t.Fatalf("confirm dialog missing expected content: %v", f.s.Texts())
	}

	// Cancel with Escape and confirm original dialog returns.
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("askpass error: %v", err)
	}
	resp := <-resCh
	if resp.Confirmed {
		t.Fatal("expected Confirmed=false on Escape")
	}
	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.askpassID == 0 && f.win.dialog != nil && snapshotContainsText(snap, "Settings")
	}, 5*time.Second); err != nil {
		t.Fatalf("previous dialog was not restored: %v", err)
	}
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)

	// Cancellation of background task closes the askpass dialog automatically.
	taskCtx, taskCancel := context.WithCancel(context.Background())
	go func() {
		_, err := runner.Askpass(taskCtx, gitcli.AskpassRequest{
			Prompt: "Enter passphrase:",
			Mode:   gitcli.AskpassSecret,
		})
		errCh <- err
	}()
	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.askpassID != 0 && snapshotContainsText(snap, "SSH Authentication")
	}, 10*time.Second); err != nil {
		t.Fatalf("askpass dialog did not appear: %v", err)
	}
	taskCancel()
	if err := <-errCh; err == nil {
		t.Fatal("expected context cancel error")
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.win.askpassID == 0 && f.win.dialog == nil
	}, 5*time.Second); err != nil {
		t.Fatalf("askpass dialog remained open after task cancellation: %v", err)
	}
	f.assertIdle()
}

func TestAskpassHTTPSUsernameAndPasswordFlow(t *testing.T) {
	f := newUIFixture(t)
	f.start(1280, 800)

	runner := f.ws.Git.(*gitcli.Runner)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan gitcli.AskpassResponse, 1)
	errCh := make(chan error, 1)

	// 1. HTTPS username prompt renders plaintext field under "Git Authentication".
	go func() {
		resp, err := runner.Askpass(ctx, gitcli.AskpassRequest{
			Prompt: "Username for 'https://git.corp.local':",
			Mode:   gitcli.AskpassText,
		})
		resCh <- resp
		errCh <- err
	}()

	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.askpassID != 0 && snapshotContainsText(snap, "Git Authentication") && snapshotContainsText(snap, "Username")
	}, 10*time.Second); err != nil {
		t.Fatalf("username askpass dialog did not appear: %v", err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)

	if err := f.s.Type("alice"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	snap := f.s.Snapshot()
	userHit, ok := findHitByID(snap.Hits, scDialogFields.At(0))
	if !ok {
		t.Fatal("username field hit missing")
	}
	if userHit.Secure || userHit.Value != "alice" {
		t.Fatalf("username field = (secure=%v, value=%q), want (false, alice)", userHit.Secure, userHit.Value)
	}
	f.snap("01-https-username")
	if err := f.s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("username askpass error: %v", err)
	}
	resp := <-resCh
	if !resp.Confirmed || resp.Value != "alice" {
		t.Fatalf("username resp = %+v, want confirmed alice", resp)
	}

	// 2. HTTPS password prompt renders masked field under "Git Authentication".
	go func() {
		resp, err := runner.Askpass(ctx, gitcli.AskpassRequest{
			Prompt: "Password for 'https://alice@git.corp.local':",
			Mode:   gitcli.AskpassSecret,
		})
		resCh <- resp
		errCh <- err
	}()

	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.askpassID != 0 && snapshotContainsText(snap, "Git Authentication") && snapshotContainsText(snap, "Password")
	}, 10*time.Second); err != nil {
		t.Fatalf("password askpass dialog did not appear: %v", err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)

	if err := f.s.Type("s3cr3t-token"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	snap = f.s.Snapshot()
	passHit, ok := findHitByID(snap.Hits, scDialogFields.At(0))
	if !ok {
		t.Fatal("password field hit missing")
	}
	if !passHit.Secure || passHit.Value != "" {
		t.Fatalf("password field = (secure=%v, value=%q), want (true, empty)", passHit.Secure, passHit.Value)
	}
	f.snap("02-https-password")
	if err := f.s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("password askpass error: %v", err)
	}
	resp = <-resCh
	if !resp.Confirmed || resp.Value != "s3cr3t-token" {
		t.Fatalf("password resp = %+v, want confirmed s3cr3t-token", resp)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.win.dialog == nil && f.win.askpassID == 0
	}, 5*time.Second); err != nil {
		t.Fatalf("askpass dialog did not close: %v", err)
	}

	// 3. Git ErrAuth notification includes "Git Settings…" action that opens Settings → Git.
	f.ws.NotifyError("Clone failed", &gitcli.Error{
		Kind:   gitcli.ErrAuth,
		Stderr: "fatal: Authentication failed for 'https://git.corp.local/repo.git/'",
	})
	f.win.Invalidate()
	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return snapshotContainsText(snap, "Git Settings…")
	}, 5*time.Second); err != nil {
		t.Fatalf("auth notification did not show Git Settings… action: %v", err)
	}
	f.click("Git Settings…")
	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.dialog != nil && snapshotContainsText(snap, "Settings") && snapshotContainsText(snap, "Credential helper:")
	}, 5*time.Second); err != nil {
		t.Fatalf("clicking Git Settings… did not open Git settings page: %v", err)
	}
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.assertIdle()
}

func TestAskpassSequentialHTTPSPreservesSuspendedDialog(t *testing.T) {
	f := newUIFixture(t)
	f.start(1000, 680)
	f.win.openRepo(f.dir)
	f.settle()

	// Keep another modal dialog open (mirrors Add Submodule / Submodules staying
	// open across an HTTPS Username -> Password prompt sequence).
	f.win.openSettings()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if f.win.dialog == nil || !f.s.HasText("Settings") {
		t.Fatal("settings dialog did not open")
	}

	runner := f.ws.Git.(*gitcli.Runner)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resCh := make(chan gitcli.AskpassResponse, 1)
	errCh := make(chan error, 1)

	// Start the sequential Username -> Password flow in a background goroutine
	// so Password arrives immediately after Username resolves, racing before the
	// deferred restore runs on the next wake.
	go func() {
		r1, err := runner.Askpass(ctx, gitcli.AskpassRequest{
			Prompt: "Username for 'https://git.corp.local':",
			Mode:   gitcli.AskpassText,
		})
		if err != nil || !r1.Confirmed {
			resCh <- r1
			errCh <- err
			return
		}
		r2, err := runner.Askpass(ctx, gitcli.AskpassRequest{
			Prompt: "Password for 'https://alice@git.corp.local':",
			Mode:   gitcli.AskpassSecret,
		})
		if err != nil || !r2.Confirmed {
			resCh <- r2
			errCh <- err
			return
		}
		resCh <- gitcli.AskpassResponse{Value: r1.Value + ":" + r2.Value, Confirmed: true}
		errCh <- nil
	}()

	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.askpassID != 0 && snapshotContainsText(snap, "Git Authentication") && snapshotContainsText(snap, "Username")
	}, 10*time.Second); err != nil {
		t.Fatalf("username dialog did not appear: %v", err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	if err := f.s.Type("alice"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)

	// Click the OK button to trigger submitDialog via runDeferred.
	okHit, ok := findHitByID(f.s.Snapshot().Hits, idDialogOK)
	if !ok {
		t.Fatal("askpass OK button hit missing")
	}
	if err := f.s.Click(okHit.Bounds.X+okHit.Bounds.Width/2, okHit.Bounds.Y+okHit.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}

	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.askpassID != 0 && snapshotContainsText(snap, "Git Authentication") && snapshotContainsText(snap, "Password")
	}, 10*time.Second); err != nil {
		t.Fatalf("password dialog did not appear: %v", err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	if err := f.s.Type("s3cr3t"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	if err := f.s.Keys("enter"); err != nil {
		t.Fatal(err)
	}

	if err := <-errCh; err != nil {
		t.Fatalf("sequential askpass error: %v", err)
	}
	resp := <-resCh
	if !resp.Confirmed || resp.Value != "alice:s3cr3t" {
		t.Fatalf("sequential askpass resp = %+v, want alice:s3cr3t", resp)
	}

	if err := f.s.WaitFor(func(snap app.Snapshot) bool {
		return f.win.askpassID == 0 && f.win.dialog != nil && snapshotContainsText(snap, "Settings")
	}, 5*time.Second); err != nil {
		t.Fatalf("suspended Settings dialog was lost across sequential HTTPS prompts: %v", err)
	}
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	f.assertIdle()
}
