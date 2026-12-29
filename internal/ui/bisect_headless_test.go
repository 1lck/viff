//go:build vivahead

package viffui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"viff/internal/domain"
	"viff/internal/i18n"
)

func clickIDCenter(t *testing.T, f *uiFixture, id ui.ID) {
	t.Helper()
	hit, ok := findHitByID(f.s.Snapshot().Hits, id)
	if !ok {
		t.Fatalf("missing hit for ID %v", id)
	}
	if err := f.s.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("Click(%v): %v", id, err)
	}
}

func TestHeadlessBisectWizardAndAutosquashRebase(t *testing.T) {
	f := newUIFixture(t)

	// Commit 4 deterministic linear steps on top of fixture repo; step 2 introduces bug.
	stepHashes := make([]string, 4)
	for i := range stepHashes {
		state := "healthy"
		if i >= 2 {
			state = "broken"
		}
		f.write("probe.txt", fmt.Sprintf("iter=%d\nstatus=%s\n", i, state))
		f.git("add", "probe.txt")
		f.git("commit", "-q", "-m", fmt.Sprintf("Probe step %d", i))
		stepHashes[i] = strings.TrimSpace(f.git("rev-parse", "HEAD"))
	}

	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	// 1. Open Start Bisect dialog targeting HEAD (stepHashes[3]) as Bad, type
	// stepHashes[0] as Good, and step via operation banner buttons until culprit
	// stepHashes[2] is isolated!
	f.win.openStartBisectDialog(domain.Commit{Hash: stepHashes[3], Subject: "Probe step 3"})
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)
	if f.win.dialog == nil {
		t.Fatal("expected Start Git Bisect dialog")
	}
	if err := f.s.Type(stepHashes[0]); err != nil {
		t.Fatal(err)
	}
	f.s.Settle(40*time.Millisecond, time.Second)
	clickIDCenter(t, f, idDialogOK)
	f.settle()

	if f.ws.Repo.Operation.Kind != domain.OpBisect {
		t.Fatalf("Operation.Kind = %v, want OpBisect", f.ws.Repo.Operation.Kind)
	}

	// Verify banner buttons never overflow or overlap the Commit toolbar at both
	// default LeftPanelWidth (340) and minimum LeftPanelWidth (200).
	assertBannerAboveToolbar := func(width float32) {
		f.ws.Settings.LeftPanelWidth = width
		f.win.Invalidate()
		f.s.Settle(40*time.Millisecond, time.Second)
		snap := f.s.Snapshot()
		abortHit, okA := findHitByID(snap.Hits, idCmAbort)
		refreshHit, okR := findHitByID(snap.Hits, idCmRefresh)
		if !okA || !okR {
			t.Fatalf("width=%.0f missing idCmAbort (%v) or idCmRefresh (%v)", width, okA, okR)
		}
		if abortHit.Bounds.Y+abortHit.Bounds.Height > refreshHit.Bounds.Y {
			t.Fatalf("width=%.0f bisect banner overflowed into toolbar: abort=%+v refresh=%+v", width, abortHit.Bounds, refreshHit.Bounds)
		}
	}
	assertBannerAboveToolbar(340)
	assertBannerAboveToolbar(200)
	f.ws.Settings.LeftPanelWidth = 340
	f.win.Invalidate()
	f.s.Settle(40*time.Millisecond, time.Second)

	for guard := 0; guard < 5 && f.ws.Repo.Bisect.FirstBad == ""; guard++ {
		content := f.git("show", "HEAD:probe.txt")
		if strings.Contains(content, "status=broken") {
			clickIDCenter(t, f, idCmBisectBad)
		} else {
			clickIDCenter(t, f, idCmBisectGood)
		}
		f.settle()
	}

	if f.ws.Repo.Bisect.FirstBad != stepHashes[2] {
		t.Fatalf("Bisect.FirstBad = %q, want %q", f.ws.Repo.Bisect.FirstBad, stepHashes[2])
	}

	// Verify clicking "Select in Log" on the culprit notification selects stepHashes[2] in Window.lg.sel!
	f.click(f.win.t(i18n.BisectActionShowCulprit))
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if !f.win.lg.sel[stepHashes[2]] || f.ws.Repo.DetailHash != stepHashes[2] {
		t.Fatalf("ShowCulprit did not select culprit in Log: sel=%+v detailHash=%q", f.win.lg.sel, f.ws.Repo.DetailHash)
	}

	// Switch to Simplified Chinese and verify localized banner & Log badge render cleanly, then Reset Bisect.
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		return f.s.HasText(f.win.t(i18n.BisectBadgeFirstBad))
	}, 3*time.Second); err != nil {
		t.Fatalf("missing localized FIRST BAD badge: %v; texts=%v", err, f.s.Texts())
	}

	clickIDCenter(t, f, idCmAbort)
	f.settle()
	if f.ws.Repo.Operation.Kind != domain.OpNone {
		t.Fatalf("Operation after Reset Bisect = %+v, want OpNone", f.ws.Repo.Operation)
	}

	// 2. Stage a fixup targeting Probe step 1, commit via commitAsFixup, then open
	// Autosquash Rebase and run it through idDialogOK!
	f.write("fixup_probe.txt", "folded into step 1\n")
	f.git("add", "fixup_probe.txt")
	f.ws.Refresh(false)
	f.settle()

	f.win.commitAsFixup(domain.Commit{Hash: stepHashes[1], Subject: "Probe step 1"}, false)
	f.settle()
	if subj := strings.TrimSpace(f.git("log", "-1", "--format=%s")); subj != "fixup! Probe step 1" {
		t.Fatalf("HEAD after commitAsFixup = %q, want 'fixup! Probe step 1'", subj)
	}

	f.win.openInteractiveRebaseMode(domain.Commit{Hash: stepHashes[1], Subject: "Probe step 1"}, true)
	if err := f.s.WaitFor(func(vivaapp.Snapshot) bool {
		return f.win.dialog != nil && f.s.HasText("Fixup")
	}, 5*time.Second); err != nil {
		t.Fatalf("Autosquash Rebase dialog did not open with Fixup row: %v", err)
	}
	clickIDCenter(t, f, idDialogOK)
	f.settle()

	subjects := f.git("log", "--format=%s", stepHashes[0]+"..HEAD")
	if strings.Contains(subjects, "fixup!") {
		t.Fatalf("autosquash rebase did not fold fixup! commit:\n%s", subjects)
	}
	f.assertIdle()
}
