//go:build vivahead

package viffui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"viff/internal/i18n"
)

func TestHeadlessPartialStashAndLocalShelf(t *testing.T) {
	f := newUIFixture(t)
	f.commit("Baseline before shelf test", "2026-10-13T09:00:00")
	f.write("main.go", mainV2+"\n// partial stash target\n")
	f.write("config.json", "{\n  \"name\": \"shelf-demo\"\n}\n")
	f.write("scratch.txt", "local shelf untracked\n")

	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()

	// 1. Partial path stash: stash ONLY main.go, leaving config.json and scratch.txt dirty.
	f.ws.StashPushPaths("Only main.go", false, false, []string{"main.go"})
	f.settle()
	if len(f.ws.Repo.Stashes) != 1 || !strings.Contains(f.ws.Repo.Stashes[0].Message, "Only main.go") {
		t.Fatalf("expected 1 partial stash entry, got %+v", f.ws.Repo.Stashes)
	}
	gotMain, err := os.ReadFile(filepath.Join(f.dir, "main.go"))
	if err != nil || strings.Contains(string(gotMain), "partial stash target") {
		t.Fatalf("main.go was not reverted by partial stash: %q", gotMain)
	}
	gotCfg, err := os.ReadFile(filepath.Join(f.dir, "config.json"))
	if err != nil || !strings.Contains(string(gotCfg), "shelf-demo") {
		t.Fatalf("config.json should remain modified after stashing main.go: %q", gotCfg)
	}

	// 2. Local Shelf: shelve config.json + scratch.txt, verify working tree is clean,
	// switch Commit panel to Shelf tab, inspect both English & Chinese labels, and
	// selectively unshelve scratch.txt then pop config.json.
	f.ws.Shelve("Config and scratch shelf", []string{"config.json", "scratch.txt"}, false)
	f.settle()
	if !f.ws.Repo.Status.Clean() {
		t.Fatalf("expected clean working tree after shelving remaining files, got %+v", f.ws.Repo.Status.Entries)
	}
	if len(f.ws.Repo.Shelf) != 1 || len(f.ws.Repo.Shelf[0].Files) != 2 {
		t.Fatalf("Shelf entries = %+v, want 1 entry with 2 files", f.ws.Repo.Shelf)
	}

	// Switch to Shelf tab via Commit tool window header.
	f.click(f.win.t(i18n.ShelfPanelTab))
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if !f.s.HasText("Config and scratch shelf") {
		t.Fatalf("Shelf tab missing entry title: %s", strings.Join(f.s.Texts(), " | "))
	}

	// Click scratch.txt in Shelf files list to open patch preview dialog.
	f.click("scratch.txt")
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if f.win.dialog == nil || !strings.Contains(strings.Join(f.s.Texts(), " | "), "+local shelf untracked") {
		t.Fatalf("Shelf patch preview missing untracked content: %s", strings.Join(f.s.Texts(), " | "))
	}
	f.s.Keys("escape")
	f.s.Settle(40*time.Millisecond, time.Second)

	// Switch UI language to Simplified Chinese and verify Shelf tab renders cleanly.
	f.ws.Settings.Language = string(i18n.ZHCN)
	f.win.applyLanguage()
	f.win.Invalidate()
	f.s.Settle(60*time.Millisecond, 2*time.Second)
	if !f.s.HasText("暂存架") {
		t.Fatalf("Chinese Shelf tab title missing: %s", strings.Join(f.s.Texts(), " | "))
	}
	if !f.s.HasText("共 2 个文件（Config and scratch shelf）") {
		t.Fatalf("Chinese Shelf files header corrupted or missing: %s", strings.Join(f.s.Texts(), " | "))
	}

	// Selective single-file pop of scratch.txt, then full pop of remaining config.json.
	shelfID := f.ws.Repo.Shelf[0].ID
	f.ws.Unshelve(shelfID, []string{"scratch.txt"}, true)
	f.settle()
	if len(f.ws.Repo.Shelf) != 1 || len(f.ws.Repo.Shelf[0].Files) != 1 {
		t.Fatalf("expected 1 file left on shelf after selective pop, got %+v", f.ws.Repo.Shelf)
	}
	f.ws.Unshelve(shelfID, nil, true)
	f.settle()
	if len(f.ws.Repo.Shelf) != 0 {
		t.Fatalf("expected empty shelf after popping remaining file, got %+v", f.ws.Repo.Shelf)
	}
	restoredCfg, err := os.ReadFile(filepath.Join(f.dir, "config.json"))
	if err != nil || !strings.Contains(string(restoredCfg), "shelf-demo") {
		t.Fatalf("config.json not restored after unshelve: %q", restoredCfg)
	}
	f.assertIdle()
}
