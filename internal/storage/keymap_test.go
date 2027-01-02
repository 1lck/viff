package storage

import (
	"path/filepath"
	"testing"
)

func TestNormalizeKeyChordAndPreset(t *testing.T) {
	if got := NormalizeKeymapPreset(""); got != KeymapDefault {
		t.Fatalf("empty preset = %q, want %q", got, KeymapDefault)
	}
	if got := NormalizeKeymapPreset("VSCode"); got != KeymapVSCode {
		t.Fatalf("VSCode preset = %q, want %q", got, KeymapVSCode)
	}
	if got := NormalizeKeymapPreset("unknown"); got != KeymapDefault {
		t.Fatalf("unknown preset = %q, want %q", got, KeymapDefault)
	}

	valid := []struct {
		in   string
		want string
	}{
		{"primary+shift+p", "primary+shift+p"},
		{"Cmd+Shift+P", "primary+shift+p"},
		{"Ctrl+Alt+Z", "primary+alt+z"},
		{"⇧⌘P", "primary+shift+p"},
		{"⇧ ⌘ P", "primary+shift+p"},
		{"⌥⌘N", "primary+alt+n"},
		{"⌥ ⌘ N", "primary+alt+n"},
		{"⌘,", "primary+,"},
		{"⌘ ,", "primary+,"},
		{"⌃ ⌥ ⇧ P", "primary+alt+shift+p"},
		{"⇧\t⌘\tF5", "primary+shift+f5"},
		{"⌘ ⏎", "primary+enter"},
		{"⇧ F5", "shift+f5"},
		{"⌘+K", "primary+k"},
		{"⌘ + K", "primary+k"},
		{"⇧+⌘+P", "primary+shift+p"},
		{"⇧ + ⌘ + P", "primary+shift+p"},
		{"⇧⌘+P", "primary+shift+p"},
		{"primary + shift + p", "primary+shift+p"},
		{"Ctrl+`", "primary+`"},
		{"Shift+F5", "shift+f5"},
		{"F12", "f12"},
	}
	for _, tc := range valid {
		got, ok := NormalizeKeyChord(tc.in)
		if !ok || got != tc.want {
			t.Errorf("NormalizeKeyChord(%q) = (%q, %v), want (%q, true)", tc.in, got, ok, tc.want)
		}
	}

	invalid := []string{
		"",
		"p",
		"Shift+P",
		"⇧ P",
		"Alt+K",
		"Cmd+C",
		"⌘ C",
		"Ctrl+V",
		"Cmd+X",
		"Cmd+A",
		"Cmd+Z",
		"Cmd+S",
		"Cmd+W",
		"F13",
		"+",
		"++",
		"Cmd++",
		"+primary+k",
		"primary++k",
		"primary+k+",
		"primary+ +k",
		"+⌘+K",
		"⌘++K",
		"⌘+K+",
		"⌘+",
		"⌘ +",
		"⇧⌘++P",
		"+⇧⌘P",
		"⇧⌘P+",
		"⇧ ⌘ + + P",
		"⇧ ⌘",
		"⌘ Shift P",
		"Cmd+UnknownKey",
	}
	for _, in := range invalid {
		if got, ok := NormalizeKeyChord(in); ok {
			t.Errorf("NormalizeKeyChord(%q) = (%q, true), want rejected", in, got)
		}
	}
}

func TestSettingsKeymapPersistenceAndSanitize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	s := Load(path)
	s.KeymapPreset = "vscode"
	s.Keybindings = map[string]string{
		"commit":          "Cmd+Shift+M",
		"fetch":           "F5",
		"unknown_action":  "Cmd+Shift+U",
		"quick_open":      "p",     // rejected: no primary modifier
		"rollback":        "Cmd+C", // rejected: reserved clipboard chord
		"command_palette": "⇧⌘P",
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	reloaded := Load(path)
	if reloaded.KeymapPreset != KeymapVSCode {
		t.Fatalf("KeymapPreset = %q, want %q", reloaded.KeymapPreset, KeymapVSCode)
	}
	if len(reloaded.Keybindings) != 3 {
		t.Fatalf("sanitized Keybindings = %+v, want 3 valid entries", reloaded.Keybindings)
	}
	if reloaded.Keybindings["commit"] != "primary+shift+m" {
		t.Fatalf("commit binding = %q", reloaded.Keybindings["commit"])
	}
	if reloaded.Keybindings["fetch"] != "f5" {
		t.Fatalf("fetch binding = %q", reloaded.Keybindings["fetch"])
	}
	if reloaded.Keybindings["command_palette"] != "primary+shift+p" {
		t.Fatalf("command_palette binding = %q", reloaded.Keybindings["command_palette"])
	}
}
