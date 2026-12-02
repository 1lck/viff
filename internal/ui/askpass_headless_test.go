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
