//go:build vivahead

package viffui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"

	"viff/internal/i18n"
)

func TestHeadlessLogStaleBadgeAndAddIgnore(t *testing.T) {
	f := newUIFixture(t)
	f.commit("Baseline commit", "2026-10-13T09:00:00")
	f.write("temp.tmp", "scratch\n")
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	// AddIgnore through Workspace removes the untracked file from Changes and
	// writes /temp.tmp to .gitignore.
	f.ws.AddIgnore([]string{"temp.tmp"})
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.ws.Repo != nil && !f.ws.Busy() && !f.ws.Pending() && !f.ws.Repo.Refreshing() &&
			len(f.ws.Repo.Status.Entries) == 1 && f.ws.Repo.Status.Entries[0].Path == ".gitignore"
	}, 10*time.Second); err != nil {
		t.Fatalf("AddIgnore did not refresh untracked list: %v", err)
	}
	gi, err := os.ReadFile(filepath.Join(f.dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gi) != "/temp.tmp\n" {
		t.Fatalf(".gitignore = %q, want /temp.tmp\\n", string(gi))
	}

	// Simulate an offline stale history snapshot at minimum window width (900px)
	// and verify both English and Chinese warning strips remain visible without
	// being clipped out by filter chips or triggering idle repaint loops.
	f.s.Resize(900, 640)
	f.ws.Repo.Log.Stale = true
	f.ws.Repo.Log.StaleAt = time.Date(2026, 12, 29, 9, 30, 0, 0, time.UTC)
	f.win.gitOpen = true
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)

	joined := strings.Join(f.s.Texts(), " | ")
	if !strings.Contains(joined, "Offline cache (stale)") {
		t.Fatalf("English stale warning missing at narrow width: %s", joined)
	}

	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	joinedZH := strings.Join(f.s.Texts(), " | ")
	if !strings.Contains(joinedZH, "离线缓存（可能过期）") {
		t.Fatalf("Chinese stale badge missing from log toolbar: %s", joinedZH)
	}
	f.assertIdle()
}
