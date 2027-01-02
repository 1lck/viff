package storage

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Built-in keymap presets. KeymapDefault preserves Viff's IntelliJ-style
// shortcuts and is implied when an older settings file omits keymapPreset.
const (
	KeymapDefault = "default"
	KeymapVSCode  = "vscode"

	// MaxKeybindings bounds persisted per-action overrides in settings.json.
	MaxKeybindings = 64
)

var validKeymapActions = []string{
	"command_palette",
	"settings",
	"open_repo",
	"quick_open",
	"find_in_files",
	"commit",
	"push",
	"update_project",
	"fetch",
	"refresh",
	"show_diff",
	"new_branch",
	"rollback",
	"toggle_project",
	"toggle_commit",
	"toggle_git",
	"toggle_terminal",
}

// IsValidKeymapAction reports whether action names a customizable shortcut slot.
func IsValidKeymapAction(action string) bool {
	return slices.Contains(validKeymapActions, strings.TrimSpace(action))
}

// NormalizeKeymapPreset maps unknown or empty preset names to KeymapDefault.
func NormalizeKeymapPreset(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), KeymapVSCode) {
		return KeymapVSCode
	}
	return KeymapDefault
}

// IsReservedKeyChord reports whether canonical chord is reserved for core text
// editing, clipboard, undo, save, or tab close and therefore cannot be rebound.
func IsReservedKeyChord(canonical string) bool {
	switch canonical {
	case "primary+c", "primary+v", "primary+x", "primary+a", "primary+z", "primary+s", "primary+w":
		return true
	default:
		return false
	}
}

// NormalizeKeyChord parses a portable shortcut string (such as
// "primary+shift+p", "Cmd+Shift+P", "Ctrl+Alt+Z", "⇧⌘P", or "F5") into its
// canonical storage form ("[primary+][alt+][shift+]<key>"). Chords without the
// primary modifier are rejected unless the key is F1..F12 so typing in text
// editors can never be shadowed by a single-character shortcut.
func NormalizeKeyChord(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 {
		return "", false
	}

	var primary, alt, shift bool
	var consumedGlyph bool
	// Expand leading macOS modifier glyphs (allowing whitespace between glyphs
	// and the trailing key) so "⇧⌘P", "⇧ ⌘ P", and "⌥ ⌘ N" normalize cleanly.
	for len(s) > 0 {
		r, w := utf8.DecodeRuneInString(s)
		switch r {
		case '⌘', '⌃':
			primary = true
			consumedGlyph = true
			s = s[w:]
			continue
		case '⌥':
			alt = true
			consumedGlyph = true
			s = s[w:]
			continue
		case '⇧':
			shift = true
			consumedGlyph = true
			s = s[w:]
			continue
		}
		if consumedGlyph && unicode.IsSpace(r) {
			s = s[w:]
			continue
		}
		break
	}
	if consumedGlyph && strings.HasPrefix(s, "+") {
		s = s[1:]
	}

	var keyToken string
	parts := strings.Split(s, "+")
	for _, part := range parts {
		tok := strings.ToLower(strings.TrimSpace(part))
		if tok == "" {
			return "", false
		}
		switch tok {
		case "primary", "cmd", "command", "meta", "ctrl", "control", "⌘", "⌃":
			primary = true
		case "alt", "opt", "option", "⌥":
			alt = true
		case "shift", "⇧":
			shift = true
		default:
			if keyToken != "" {
				return "", false
			}
			keyToken = tok
		}
	}

	key, isFuncKey, ok := normalizeKeyToken(keyToken)
	if !ok {
		return "", false
	}
	if !primary && !isFuncKey {
		return "", false
	}

	var b strings.Builder
	if primary {
		b.WriteString("primary+")
	}
	if alt {
		b.WriteString("alt+")
	}
	if shift {
		b.WriteString("shift+")
	}
	b.WriteString(key)
	canonical := b.String()
	if IsReservedKeyChord(canonical) {
		return "", false
	}
	return canonical, true
}

func normalizeKeyToken(tok string) (key string, isFuncKey bool, ok bool) {
	switch tok {
	case "":
		return "", false, false
	case "enter", "return", "⏎", "↩":
		return "enter", false, true
	}
	if strings.HasPrefix(tok, "f") && len(tok) >= 2 && len(tok) <= 3 {
		if n, err := strconv.Atoi(tok[1:]); err == nil && n >= 1 && n <= 12 {
			return "f" + strconv.Itoa(n), true, true
		}
	}
	if len(tok) == 1 {
		ch := tok[0]
		switch {
		case ch >= 'a' && ch <= 'z':
			return tok, false, true
		case ch >= '0' && ch <= '9':
			return tok, false, true
		case strings.ContainsRune(",./;'[]-=`", rune(ch)):
			return tok, false, true
		}
	}
	return "", false, false
}

func sanitizeKeybindings(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, min(len(in), MaxKeybindings))
	for rawAction, rawChord := range in {
		if len(out) >= MaxKeybindings {
			break
		}
		action := strings.TrimSpace(rawAction)
		if !IsValidKeymapAction(action) {
			continue
		}
		chord, ok := NormalizeKeyChord(rawChord)
		if !ok {
			continue
		}
		out[action] = chord
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
