//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
)

func TestLogStashRow(t *testing.T) {
	const subject = "On main: WIP on store length"
	f := newUIFixture(t)
	f.git("stash", "push", "-q", "-m", "WIP on store length", "--", "internal/store/store.go")
	hash := strings.TrimSpace(f.git("rev-parse", "stash@{0}"))
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.start(1280, 800)
	f.win.openRepo(f.dir)
	f.settle()

	l := &f.ws.Repo.Log
	i, ok := l.IndexOf(hash)
	if !ok || i+1 >= len(l.Commits) || l.Commits[i+1].Hash != head {
		t.Fatalf("stash row %d %v is not right above HEAD", i, ok)
	}
	for _, theme := range []string{"light", "dark"} {
		f.ws.Settings.Theme = theme
		f.win.applyTheme()
		f.win.Invalidate()
		f.settle()
		if !f.s.HasText("stash@{0}") || !f.s.HasText(subject) {
			t.Fatalf("%s theme: stash row not painted; texts: %s", theme, strings.Join(f.s.Texts(), " | "))
		}
	}
	f.snap("60-log-stash-row")

	// The row's menu is the stash menu, and it acts on that one row even when
	// commits were selected before.
	f.win.lg.sel = map[string]bool{head: true}
	f.s.Driver().SetClipboard("")
	if err := f.s.RightClickLabel(subject); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if len(f.win.lg.sel) != 1 || !f.win.lg.sel[hash] {
		t.Fatalf("selection = %v, want only the stash", f.win.lg.sel)
	}
	if !f.s.HasText("Pop Stash") || f.s.HasText("Cherry-Pick") {
		t.Fatalf("not the stash menu; texts: %s", strings.Join(f.s.Texts(), " | "))
	}
	f.snap("61-log-stash-menu")
	f.click("Copy Stash Name")
	if got := f.s.Driver().Clipboard(); got != "stash@{0}" {
		t.Fatalf("clipboard = %q", got)
	}

	// A commit row keeps the commit menu.
	if err := f.s.RightClickLabel("Log the listen address"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if f.s.HasText("Copy Stash Name") || !f.s.HasText("Cherry-Pick") {
		t.Fatalf("commit row lost its menu; texts: %s", strings.Join(f.s.Texts(), " | "))
	}
	f.s.Keys("escape")
	f.settle()

	if err := f.s.RightClickLabel(subject); err != nil {
		t.Fatal(err)
	}
	f.settle()
	f.click("Drop…")
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.win.dialog != nil && f.win.dialog.title == "Drop Stash"
	}, 10*time.Second); err != nil {
		t.Fatalf("drop dialog: %+v", f.win.dialog)
	}
	f.settle()
	if err := f.s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		_, ok := f.ws.Repo.Log.IndexOf(hash)
		return len(f.ws.Repo.Stashes) == 0 && !ok && f.ws.Repo.Log.Done
	}, 15*time.Second); err != nil {
		t.Fatalf("stash still listed: stashes=%d", len(f.ws.Repo.Stashes))
	}
	if out := strings.TrimSpace(f.git("stash", "list")); out != "" {
		t.Fatalf("git stash list = %q", out)
	}
	f.settle()
	if f.s.HasText(subject) {
		t.Fatal("stash row still painted after drop")
	}
	f.assertIdle()
}
