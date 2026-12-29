//go:build vivahead

package viffui

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"

	"viff/internal/i18n"
	"viff/internal/storage"
)

func TestPaletteFuzzyFilterAndPrefixes(t *testing.T) {
	entries := []paletteEntry{
		{kind: paletteKindCommand, category: "Git", title: "Focus Commit Panel", keywords: "commit stage"},
		{kind: paletteKindBranch, category: "Branch", title: "Checkout Branch: feature/search", keywords: "checkout switch branch feature/search"},
		{kind: paletteKindRepo, category: "Workspace", title: "Switch Repository: backend-api", keywords: "repository project switch backend-api"},
		{kind: paletteKindWorktree, category: "Worktree", title: "Open Worktree: hotfix", keywords: "worktree open hotfix"},
	}

	if got := filterPaletteEntries(entries, ">"); len(got) != 1 || got[0] != 0 {
		t.Fatalf("'>' prefix = %v, want [0]", got)
	}
	if got := filterPaletteEntries(entries, "@search"); len(got) != 1 || got[0] != 1 {
		t.Fatalf("'@search' = %v, want [1]", got)
	}
	if got := filterPaletteEntries(entries, "/"); len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("'/' prefix = %v, want [2 3]", got)
	}
	// Subsequence abbreviation ("fcp" -> "Focus Commit Panel").
	if got := filterPaletteEntries(entries, "fcp"); len(got) == 0 || got[0] != 0 {
		t.Fatalf("'fcp' fuzzy subsequence = %v, want 0 first", got)
	}
}

func TestHeadlessCommandPaletteAndCustomKeymap(t *testing.T) {
	f := newUIFixture(t)
	f.git("branch", "feat/palette-target")
	f.start(1440, 900)

	// 0. Command Palette works directly on the Welcome screen (before any repo is open).
	if err := f.s.Keys("cmd+shift+p"); err != nil {
		t.Fatalf("welcome cmd+shift+p: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	if f.win.dialog == nil || !f.s.HasText("Command Palette") {
		t.Fatalf("Command Palette did not open on Welcome screen, texts=%v", f.s.Texts())
	}
	f.win.closeDialog()
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, time.Second)

	f.win.openRepo(f.dir)
	f.settle()

	// 1. Open Command Palette via ⇧⌘P (cmd+shift+p) and check out feat/palette-target via @ prefix.
	if err := f.s.Keys("cmd+shift+p"); err != nil {
		t.Fatalf("cmd+shift+p: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	if f.win.dialog == nil || !f.s.HasText("Command Palette") {
		t.Fatalf("Command Palette did not open, texts=%v", f.s.Texts())
	}

	setText(f.win.editors[idPaletteInput], "@checkout feat/palette-target")
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)
	if !f.s.HasText("Checkout Branch: feat/palette-target") {
		t.Fatalf("expected Checkout Branch: feat/palette-target in palette, texts=%v", f.s.Texts())
	}
	if err := f.s.Keys("enter"); err != nil {
		t.Fatalf("enter in palette: %v", err)
	}
	if err := f.s.WaitFor(func(app.Snapshot) bool {
		return f.ws.Repo != nil && f.ws.Repo.CurrentBranch() == "feat/palette-target"
	}, 5*time.Second); err != nil {
		t.Fatalf("palette branch checkout did not complete: %v (branch=%q)", err, f.ws.Repo.CurrentBranch())
	}
	f.settle()

	// 2. Switch theme via Command Palette, then jump to Settings → Keymap from Command Palette.
	if err := f.s.Keys("cmd+shift+p"); err != nil {
		t.Fatalf("cmd+shift+p: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	setText(f.win.editors[idPaletteInput], ">Islands Light")
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)
	clickHitID(t, f, scPaletteRows.At(0))
	f.s.Settle(30*time.Millisecond, time.Second)
	if f.ws.Settings.Theme != "light" {
		t.Fatalf("Theme = %q, want light", f.ws.Settings.Theme)
	}

	if err := f.s.Keys("cmd+shift+p"); err != nil {
		t.Fatalf("cmd+shift+p: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	setText(f.win.editors[idPaletteInput], ">Configure Keymap")
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)
	clickHitID(t, f, scPaletteRows.At(0))
	f.s.Settle(40*time.Millisecond, time.Second)
	if f.win.dialog == nil || !f.s.HasText("Keymap preset:") {
		t.Fatalf("expected Settings → Keymap page open, texts=%v", f.s.Texts())
	}

	// 3. Switch preset to VS Code and verify ⌘P opens Quick Open!
	f.click("Default (IntelliJ)")
	f.s.Settle(30*time.Millisecond, time.Second)
	f.click("VS Code")
	f.s.Settle(30*time.Millisecond, time.Second)
	clickHitID(t, f, idDialogOK)
	f.s.Settle(30*time.Millisecond, time.Second)
	if f.ws.Settings.KeymapPreset != storage.KeymapVSCode {
		t.Fatalf("KeymapPreset = %q, want %q", f.ws.Settings.KeymapPreset, storage.KeymapVSCode)
	}

	if err := f.s.Keys("cmd+p"); err != nil {
		t.Fatalf("cmd+p in VS Code preset: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	if f.win.dialog == nil || f.win.dialog.title != f.win.t(i18n.SearchTitle) {
		t.Fatalf("expected Quick Open dialog on cmd+p under VS Code preset, dialog=%+v", f.win.dialog)
	}
	f.win.closeDialog()
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, time.Second)

	// 4. Record custom shortcut in Settings → Keymap: test Esc cancel, conflict guard, and custom chord execution.
	f.win.openSettingsAt(3)
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)

	// Index 3 in keymapCatalog is actQuickOpen.
	quickIdx := 3
	if keymapCatalog[quickIdx].action != actQuickOpen {
		t.Fatalf("keymapCatalog[%d] = %s, want %s", quickIdx, keymapCatalog[quickIdx].action, actQuickOpen)
	}

	// Pressing Esc while recording cancels capture WITHOUT closing Settings.
	clickHitID(t, f, scKeymapRecord.At(quickIdx))
	f.s.Settle(20*time.Millisecond, time.Second)
	if !f.s.HasText("Press keys…") {
		t.Fatalf("expected recording prompt, texts=%v", f.s.Texts())
	}
	if err := f.s.Keys("escape"); err != nil {
		t.Fatalf("escape while recording: %v", err)
	}
	f.s.Settle(20*time.Millisecond, time.Second)
	if f.win.dialog == nil || f.s.HasText("Press keys…") {
		t.Fatalf("Escape should cancel recording while keeping Settings open, dialog=%v", f.win.dialog)
	}

	// Recording a conflicting chord (cmd+o == Open Repository) flags conflict and disables OK.
	clickHitID(t, f, scKeymapRecord.At(quickIdx))
	f.s.Settle(20*time.Millisecond, time.Second)
	if err := f.s.Keys("cmd+o"); err != nil {
		t.Fatalf("cmd+o conflict capture: %v", err)
	}
	f.s.Settle(20*time.Millisecond, time.Second)
	if f.win.dialog == nil || f.win.dialog.okDisabled == nil || !f.win.dialog.okDisabled() {
		t.Fatal("expected OK disabled when duplicate shortcut conflict exists")
	}

	// Recording a unique chord (f5) tests function-key bindings while a text editor is focused,
	// and Backspace resets it back to preset before saving cmd+shift+y.
	clickHitID(t, f, scKeymapRecord.At(quickIdx))
	f.s.Settle(20*time.Millisecond, time.Second)
	if err := f.s.Keys("f5"); err != nil {
		t.Fatalf("f5 capture: %v", err)
	}
	f.s.Settle(20*time.Millisecond, time.Second)
	clickHitID(t, f, idDialogOK)
	f.s.Settle(30*time.Millisecond, time.Second)
	if got := f.ws.Settings.Keybindings[string(actQuickOpen)]; got != "f5" {
		t.Fatalf("persisted quick_open binding = %q, want f5", got)
	}
	// Focus Commit message editor (idCmMessage) and press F5: must still open Quick Open!
	f.win.focusCommit()
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, time.Second)
	if err := f.s.Keys("f5"); err != nil {
		t.Fatalf("f5 invoke from focused editor: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	if f.win.dialog == nil || f.win.dialog.title != f.win.t(i18n.SearchTitle) {
		t.Fatalf("F5 binding did not open Quick Open while editor focused, dialog=%+v", f.win.dialog)
	}
	f.win.closeDialog()

	// Re-open Keymap, test Backspace reset to VS Code preset, then record cmd+shift+y.
	f.win.openSettingsAt(3)
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)
	clickHitID(t, f, scKeymapRecord.At(quickIdx))
	f.s.Settle(20*time.Millisecond, time.Second)
	if err := f.s.Keys("backspace"); err != nil {
		t.Fatalf("backspace reset while recording: %v", err)
	}
	f.s.Settle(20*time.Millisecond, time.Second)

	clickHitID(t, f, scKeymapRecord.At(quickIdx))
	f.s.Settle(20*time.Millisecond, time.Second)
	if err := f.s.Keys("cmd+shift+y"); err != nil {
		t.Fatalf("cmd+shift+y custom capture: %v", err)
	}
	f.s.Settle(20*time.Millisecond, time.Second)
	if f.win.dialog.okDisabled() {
		t.Fatal("expected OK enabled after resolving shortcut conflict")
	}
	clickHitID(t, f, idDialogOK)
	f.s.Settle(30*time.Millisecond, time.Second)
	if got := f.ws.Settings.Keybindings[string(actQuickOpen)]; got != "primary+shift+y" {
		t.Fatalf("persisted quick_open binding = %q, want primary+shift+y", got)
	}

	if err := f.s.Keys("cmd+shift+y"); err != nil {
		t.Fatalf("cmd+shift+y invoke: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	if f.win.dialog == nil || f.win.dialog.title != f.win.t(i18n.SearchTitle) {
		t.Fatalf("custom shortcut cmd+shift+y did not open Quick Open, dialog=%+v", f.win.dialog)
	}
	f.win.closeDialog()

	// Verify Show Local Shelf Panel from Command Palette clears projectOpen in single-dock mode,
	// and active-tab Select for Compare sets markedComparePath.
	f.win.toggleProject()
	f.win.Invalidate()
	f.s.Settle(20*time.Millisecond, time.Second)
	if !f.win.projectOpen {
		t.Fatal("expected projectOpen = true before Shelf palette command")
	}
	if err := f.s.Keys("cmd+shift+p"); err != nil {
		t.Fatalf("cmd+shift+p: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	setText(f.win.editors[idPaletteInput], ">Show Local Shelf Panel")
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)
	clickHitID(t, f, scPaletteRows.At(0))
	f.s.Settle(30*time.Millisecond, time.Second)
	if !f.win.commitOpen || f.win.projectOpen {
		t.Fatalf("expected single-dock Shelf switch to clear projectOpen, commitOpen=%v projectOpen=%v", f.win.commitOpen, f.win.projectOpen)
	}

	f.win.openRepoFile("README.md", true)
	f.settleTab()
	if err := f.s.Keys("cmd+shift+p"); err != nil {
		t.Fatalf("cmd+shift+p: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	setText(f.win.editors[idPaletteInput], ">Select for Compare")
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)
	clickHitID(t, f, scPaletteRows.At(0))
	f.s.Settle(30*time.Millisecond, time.Second)
	if f.win.markedComparePath != "README.md" {
		t.Fatalf("markedComparePath = %q, want README.md", f.win.markedComparePath)
	}

	// 5. Verify zh-CN localization of Command Palette.
	f.win.setPaletteTheme("dark")
	f.win.setPaletteLanguage("zh-CN")
	f.win.Invalidate()
	f.s.Settle(30*time.Millisecond, time.Second)
	if err := f.s.Keys("cmd+shift+p"); err != nil {
		t.Fatalf("cmd+shift+p in zh-CN: %v", err)
	}
	f.s.Settle(30*time.Millisecond, time.Second)
	if !f.s.HasText("命令面板") {
		t.Fatalf("expected zh-CN Command Palette title, texts=%v", f.s.Texts())
	}
	f.win.closeDialog()
	f.win.setPaletteLanguage("en")
	f.win.Invalidate()
	f.settle()

	// 6. Verify macOS terminal leaves Control-only chords to the PTY while Linux/Windows intercept Control primary chords.
	f.ws.Settings.KeymapPreset = storage.KeymapVSCode // Toggle Terminal = primary+`
	if f.win.terminalInterceptChordForOS(ui.KeyEvent{Modifiers: ui.ModifierControl, Text: "`"}, "darwin") {
		t.Fatal("macOS terminal must not hijack Control-only chord without Command")
	}
	if !f.win.terminalInterceptChordForOS(ui.KeyEvent{Modifiers: ui.ModifierControl, Text: "`"}, "linux") {
		t.Fatal("Linux terminal must intercept Ctrl+` Toggle Terminal chord")
	}
	f.win.stopTerminals()
	f.win.termOpen = false
	f.win.Invalidate()
	f.settle()

	f.assertIdle()
}
