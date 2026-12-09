//go:build vivahead

package viffui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"viff/internal/storage"
)

// TestProjectCommitSplitViewAndRepoSync verifies enabling side-by-side Project
// and Commit view renders both columns without overlap, updates Commit when
// switching workspace repositories in Project, persists independent column
// widths, keeps shortcuts independent, and restores exclusive dock on disable.
func TestProjectCommitSplitViewAndRepoSync(t *testing.T) {
	f := newUIFixture(t)

	repoB := filepath.Join(filepath.Dir(f.dir), "repo-split-b")
	makeDiscoverableRepo(t, f, repoB)
	if err := os.WriteFile(filepath.Join(repoB, "repo-b-pending.txt"), []byte("pending in B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repoARoot := canonicalRootNoFatal(f.dir)
	repoBRoot := canonicalRootNoFatal(repoB)

	f.start(1440, 900)
	f.win.openRepo(repoB)
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.ws.Repo != nil && f.ws.Repo.StatusLoaded && canonicalRootNoFatal(f.ws.ActiveRoot) == repoBRoot
	}, 15*time.Second); err != nil {
		t.Fatalf("did not open repoB: %v", err)
	}
	f.win.openRepo(f.dir)
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.ws.Repo != nil && f.ws.Repo.StatusLoaded && canonicalRootNoFatal(f.ws.ActiveRoot) == repoARoot
	}, 15*time.Second); err != nil {
		t.Fatalf("did not open primary repo: %v", err)
	}
	f.settle()

	// Default mode keeps left dock exclusive on Commit.
	if f.ws.Settings.ProjectCommitSplit || !f.win.commitOpen || f.win.projectOpen {
		t.Fatalf("unexpected default dock state: split=%v commit=%v project=%v",
			f.ws.Settings.ProjectCommitSplit, f.win.commitOpen, f.win.projectOpen)
	}

	// Click the Commit header split toggle to show Project + Commit side by side.
	toggleHit, ok := findHitByID(f.s.Snapshot().Hits, idCommitSplitToggle)
	if !ok {
		t.Fatal("Commit header split toggle hit not found")
	}
	if err := f.s.Click(toggleHit.Bounds.X+toggleHit.Bounds.Width/2, toggleHit.Bounds.Y+toggleHit.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.ws.Settings.ProjectCommitSplit && f.win.projectOpen && f.win.commitOpen && f.win.fm.loaded
	}, 10*time.Second); err != nil {
		t.Fatalf("split view did not open both panels: %v", err)
	}
	f.settle()

	projSplitX := leftDockSplitterX(t, f, idSplitProject)
	commitSplitX := leftDockSplitterX(t, f, idSplitCommit)
	if projSplitX >= commitSplitX-leftPanelMinWidth {
		t.Fatalf("Project splitter (%v) did not leave room before Commit splitter (%v)", projSplitX, commitSplitX)
	}
	projListHit, ok := findHitByID(f.s.Snapshot().Hits, idProjectList)
	if !ok {
		t.Fatal("idProjectList hit missing in split view")
	}
	changesListHit, ok := findHitByID(f.s.Snapshot().Hits, idChangesList)
	if !ok {
		t.Fatal("idChangesList hit missing in split view")
	}
	if projListHit.Bounds.X+projListHit.Bounds.Width > changesListHit.Bounds.X {
		t.Fatalf("Project (%+v) overlaps Commit (%+v)", projListHit.Bounds, changesListHit.Bounds)
	}
	if _, ok := findHitByID(f.s.Snapshot().Hits, idProjectSplitToggle); !ok {
		t.Fatal("Project header split toggle hit missing in split view")
	}

	// Click repo-split-b in Project; Commit updates while both panels stay visible.
	if err := f.s.ClickLabel("repo-split-b"); err != nil {
		t.Fatalf("click repo-split-b: %v\nrows: %+v", err, f.win.fm.rows)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.ws.Repo != nil && f.ws.Repo.StatusLoaded &&
			canonicalRootNoFatal(f.ws.ActiveRoot) == repoBRoot &&
			f.win.fm.loaded && f.win.fm.activeRoot == repoBRoot &&
			f.s.HasText("repo-b-pending.txt")
	}, 15*time.Second); err != nil {
		t.Fatalf("Commit panel did not sync to switched repo in split view: %v", err)
	}
	if !f.win.projectOpen || !f.win.commitOpen {
		t.Fatalf("switching repo hid one split column: project=%v commit=%v", f.win.projectOpen, f.win.commitOpen)
	}

	// Drag Project splitter without moving Commit width.
	origCommitW := f.ws.Settings.LeftPanelWidth
	dragLeftDockSplitter(t, f, idSplitProject, 40)
	if want := storage.DefaultProjectSplitWidth + 40; f.ws.Settings.ProjectSplitWidth < want-2 || f.ws.Settings.ProjectSplitWidth > want+2 {
		t.Fatalf("ProjectSplitWidth after drag = %v, want ~%v", f.ws.Settings.ProjectSplitWidth, want)
	}
	if f.ws.Settings.LeftPanelWidth != origCommitW {
		t.Fatalf("dragging Project splitter changed Commit width: %v -> %v", origCommitW, f.ws.Settings.LeftPanelWidth)
	}

	// Toggling Commit shortcut hides only Commit while Project stays open, then restores both.
	if err := f.s.Keys("cmd+0"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.win.projectOpen && !f.win.commitOpen
	}, 5*time.Second); err != nil {
		t.Fatalf("cmd+0 in split mode did not keep Project open: %v", err)
	}
	if err := f.s.Keys("cmd+0"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.win.projectOpen && f.win.commitOpen
	}, 5*time.Second); err != nil {
		t.Fatalf("cmd+0 did not reopen Commit alongside Project: %v", err)
	}
	f.settle()

	// Clicking Project header split toggle turns split off and keeps Project open exclusively.
	projToggleHit, ok := findHitByID(f.s.Snapshot().Hits, idProjectSplitToggle)
	if !ok {
		t.Fatal("Project split toggle hit missing")
	}
	if err := f.s.Click(projToggleHit.Bounds.X+projToggleHit.Bounds.Width/2, projToggleHit.Bounds.Y+projToggleHit.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return !f.ws.Settings.ProjectCommitSplit && f.win.projectOpen && !f.win.commitOpen
	}, 5*time.Second); err != nil {
		t.Fatalf("disabling split from Project did not restore exclusive Project view: %v", err)
	}
	f.assertIdle()
}

// TestProjectCommitSplitNarrowFallbackAndSettings covers narrow-window fallback
// to single-column dock and enabling split view via Settings -> General -> Behavior.
func TestProjectCommitSplitNarrowFallbackAndSettings(t *testing.T) {
	f := newUIFixture(t)
	f.ws.Settings.ProjectCommitSplit = true
	if startup := New(f.ws); !startup.projectOpen || !startup.commitOpen {
		t.Fatalf("New() with ProjectCommitSplit=true = (project=%v, commit=%v), want (true, true)", startup.projectOpen, startup.commitOpen)
	}
	// Restore workspace hooks to the fixture window after probing startup flags.
	f.ws.ConfirmCheckout = f.win.confirmStashCheckout
	f.ws.OpenGitSettings = func() { f.win.openSettingsAt(1) }
	f.win.setProjectCommitSplit(true, false)
	f.start(900, 700)
	f.win.openRepo(f.dir)
	// Opening Notifications alongside the 900px minimum window width drops
	// available main area below 2*leftPanelMinWidth + 2*islandGap + leftPanelEditorMin,
	// triggering the single-column fallback so the editor is not starved.
	f.win.notifyOpen = true
	f.win.Invalidate()
	f.settle()

	if !f.win.projectOpen || !f.win.commitOpen {
		t.Fatalf("expected split initial open flags on startup, got project=%v commit=%v", f.win.projectOpen, f.win.commitOpen)
	}
	_, hasProjSplit := findHitByID(f.s.Snapshot().Hits, idSplitProject)
	_, hasCommitSplit := findHitByID(f.s.Snapshot().Hits, idSplitCommit)
	if hasProjSplit || !hasCommitSplit {
		t.Fatalf("narrow fallback should show Commit exclusively first, got proj=%v commit=%v", hasProjSplit, hasCommitSplit)
	}
	projStripe, _ := findHitByID(f.s.Snapshot().Hits, idStripeProject)
	commitStripe, _ := findHitByID(f.s.Snapshot().Hits, idStripeCommit)
	if projStripe.Checked || !commitStripe.Checked {
		t.Fatalf("narrow stripe checked = (project=%v, commit=%v), want (false, true)", projStripe.Checked, commitStripe.Checked)
	}

	// Single shortcut cmd+1 switches to Project in narrow fallback without closing either column.
	if err := f.s.Keys("cmd+1"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		_, p := findHitByID(f.s.Snapshot().Hits, idSplitProject)
		_, c := findHitByID(f.s.Snapshot().Hits, idSplitCommit)
		return p && !c && f.win.fm.loaded
	}, 5*time.Second); err != nil {
		t.Fatalf("single cmd+1 did not switch narrow fallback to Project: %v", err)
	}
	if !f.win.projectOpen || !f.win.commitOpen {
		t.Fatalf("narrow switch closed a column: project=%v commit=%v", f.win.projectOpen, f.win.commitOpen)
	}
	projStripe, _ = findHitByID(f.s.Snapshot().Hits, idStripeProject)
	commitStripe, _ = findHitByID(f.s.Snapshot().Hits, idStripeCommit)
	if !projStripe.Checked || commitStripe.Checked {
		t.Fatalf("narrow stripe checked after cmd+1 = (project=%v, commit=%v), want (true, false)", projStripe.Checked, commitStripe.Checked)
	}

	// Single shortcut cmd+0 switches directly back to Commit.
	if err := f.s.Keys("cmd+0"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		_, p := findHitByID(f.s.Snapshot().Hits, idSplitProject)
		_, c := findHitByID(f.s.Snapshot().Hits, idSplitCommit)
		return !p && c
	}, 5*time.Second); err != nil {
		t.Fatalf("single cmd+0 did not switch narrow fallback back to Commit: %v", err)
	}

	// Disable split and close notifications, resize to wide viewport, then enable via Settings dialog OK.
	f.win.notifyOpen = false
	f.ws.Settings.ProjectCommitSplit = false
	f.win.applyProjectCommitSplitWindowState(false, false)
	f.win.Invalidate()
	f.settle()
	if err := f.s.Resize(1440, 900); err != nil {
		t.Fatal(err)
	}
	f.settle()

	f.win.openSettings()
	f.win.Invalidate()
	f.settle()
	if area, ok := f.win.areas[idDialogBar]; ok && area.Height > 0 {
		for i := 0; i < 40; i++ {
			if err := f.s.Scroll(ui.ScrollEvent{
				X: area.X + area.Width/2, Y: area.Y + area.Height/2, DeltaY: 200,
			}); err != nil {
				t.Fatalf("scroll settings: %v", err)
			}
		}
		f.s.Settle(80*time.Millisecond, time.Second)
	}
	f.click("Show Project and Commit panels side by side")
	f.settle()
	f.click("OK")
	f.settle()

	if !f.ws.Settings.ProjectCommitSplit || !f.win.projectOpen || !f.win.commitOpen {
		t.Fatalf("Settings OK did not enable split view: setting=%v project=%v commit=%v",
			f.ws.Settings.ProjectCommitSplit, f.win.projectOpen, f.win.commitOpen)
	}
	if _, ok := findHitByID(f.s.Snapshot().Hits, idSplitProject); !ok {
		t.Fatal("idSplitProject missing after enabling split via Settings")
	}
	if _, ok := findHitByID(f.s.Snapshot().Hits, idSplitCommit); !ok {
		t.Fatal("idSplitCommit missing after enabling split via Settings")
	}
	f.assertIdle()
}
