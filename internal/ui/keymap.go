package viffui

import (
	"maps"
	"runtime"
	"strings"

	"github.com/vivaui/viva/ui"

	"viff/internal/i18n"
	"viff/internal/storage"
)

// KeyAction identifies a user-customizable keyboard shortcut slot.
type KeyAction string

const (
	actCommandPalette KeyAction = "command_palette"
	actSettings       KeyAction = "settings"
	actOpenRepo       KeyAction = "open_repo"
	actQuickOpen      KeyAction = "quick_open"
	actFindInFiles    KeyAction = "find_in_files"
	actCommit         KeyAction = "commit"
	actPush           KeyAction = "push"
	actUpdateProject  KeyAction = "update_project"
	actFetch          KeyAction = "fetch"
	actRefresh        KeyAction = "refresh"
	actShowDiff       KeyAction = "show_diff"
	actNewBranch      KeyAction = "new_branch"
	actRollback       KeyAction = "rollback"
	actToggleProject  KeyAction = "toggle_project"
	actToggleCommit   KeyAction = "toggle_commit"
	actToggleGit      KeyAction = "toggle_git"
	actToggleTerminal KeyAction = "toggle_terminal"
)

type keymapSpec struct {
	action       KeyAction
	labelKey     i18n.Key
	defaultChord string
	vscodeChord  string
	global       bool // available on Welcome screen without an open repository
}

var keymapCatalog = []keymapSpec{
	{actCommandPalette, i18n.KeymapActCommandPalette, "primary+shift+p", "primary+shift+p", true},
	{actSettings, i18n.KeymapActSettings, "primary+,", "primary+,", true},
	{actOpenRepo, i18n.KeymapActOpenRepo, "primary+o", "primary+o", true},
	{actQuickOpen, i18n.KeymapActQuickOpen, "primary+shift+o", "primary+p", false},
	{actFindInFiles, i18n.KeymapActFindInFiles, "primary+shift+f", "primary+shift+f", false},
	{actCommit, i18n.KeymapActCommit, "primary+k", "primary+shift+g", false},
	{actPush, i18n.KeymapActPush, "primary+shift+k", "primary+alt+p", false},
	{actUpdateProject, i18n.KeymapActUpdateProject, "primary+t", "primary+shift+u", false},
	{actFetch, i18n.KeymapActFetch, "primary+shift+t", "primary+alt+f", false},
	{actRefresh, i18n.KeymapActRefresh, "primary+r", "primary+r", false},
	{actShowDiff, i18n.KeymapActShowDiff, "primary+d", "primary+d", false},
	{actNewBranch, i18n.KeymapActNewBranch, "primary+alt+n", "primary+alt+n", false},
	{actRollback, i18n.KeymapActRollback, "primary+alt+z", "primary+alt+z", false},
	{actToggleProject, i18n.KeymapActToggleProject, "primary+1", "primary+b", false},
	{actToggleCommit, i18n.KeymapActToggleCommit, "primary+0", "primary+0", false},
	{actToggleGit, i18n.KeymapActToggleGit, "primary+9", "primary+shift+h", false},
	{actToggleTerminal, i18n.KeymapActToggleTerminal, "primary+alt+t", "primary+`", false},
}

func presetChordFor(preset string, act KeyAction) string {
	norm := storage.NormalizeKeymapPreset(preset)
	for _, spec := range keymapCatalog {
		if spec.action == act {
			if norm == storage.KeymapVSCode {
				return spec.vscodeChord
			}
			return spec.defaultChord
		}
	}
	return ""
}

func effectiveChordFrom(preset string, overrides map[string]string, act KeyAction) string {
	if len(overrides) > 0 {
		if raw, ok := overrides[string(act)]; ok {
			if norm, valid := storage.NormalizeKeyChord(raw); valid {
				return norm
			}
		}
	}
	return presetChordFor(preset, act)
}

func (w *Window) effectiveChord(act KeyAction) string {
	if w == nil || w.ws == nil || w.ws.Settings == nil {
		return presetChordFor(storage.KeymapDefault, act)
	}
	return effectiveChordFrom(w.ws.Settings.KeymapPreset, w.ws.Settings.Keybindings, act)
}

// chordToGlyph renders a canonical chord ("primary+shift+p", "f5") into the
// macOS symbol notation that kbdHint translates per platform.
func chordToGlyph(chord string) string {
	if chord == "" {
		return ""
	}
	var primary, alt, shift bool
	var key string
	for _, part := range strings.Split(chord, "+") {
		switch part {
		case "primary":
			primary = true
		case "alt":
			alt = true
		case "shift":
			shift = true
		default:
			key = part
		}
	}
	if key == "" {
		return ""
	}
	var b strings.Builder
	if alt {
		b.WriteRune('⌥')
	}
	if shift {
		b.WriteRune('⇧')
	}
	if primary {
		b.WriteRune('⌘')
	}
	switch key {
	case "enter":
		b.WriteRune('⏎')
	default:
		b.WriteString(strings.ToUpper(key))
	}
	return b.String()
}

// actionGlyph returns the macOS-style shortcut glyph passed to menu items and
// action tooltips (which themselves apply kbdHint).
func (w *Window) actionGlyph(act KeyAction) string {
	return chordToGlyph(w.effectiveChord(act))
}

// actionDisplay returns the platform-formatted shortcut text for direct canvas
// drawing (e.g. "⇧⌘P" on macOS, "Ctrl+Shift+P" on Windows and Linux).
func (w *Window) actionDisplay(act KeyAction) string {
	return kbdHint(w.actionGlyph(act))
}

// chordFromKeyEvent converts a live key press into a canonical chord string.
func chordFromKeyEvent(e ui.KeyEvent) (string, bool) {
	if e.Release {
		return "", false
	}
	primary := e.Modifiers&ui.ModifierMeta != 0 || e.Modifiers&ui.ModifierControl != 0
	alt := e.Modifiers&ui.ModifierAlt != 0
	shift := e.Modifiers&ui.ModifierShift != 0

	key := keyTokenFromEvent(e)
	if key == "" {
		return "", false
	}
	var parts []string
	if primary {
		parts = append(parts, "primary")
	}
	if alt {
		parts = append(parts, "alt")
	}
	if shift {
		parts = append(parts, "shift")
	}
	parts = append(parts, key)
	return storage.NormalizeKeyChord(strings.Join(parts, "+"))
}

func keyTokenFromEvent(e ui.KeyEvent) string {
	switch e.Key {
	case ui.KeyEnter:
		return "enter"
	case ui.KeyF1:
		return "f1"
	case ui.KeyF2:
		return "f2"
	case ui.KeyF3:
		return "f3"
	case ui.KeyF4:
		return "f4"
	case ui.KeyF5:
		return "f5"
	case ui.KeyF6:
		return "f6"
	case ui.KeyF7:
		return "f7"
	case ui.KeyF8:
		return "f8"
	case ui.KeyF9:
		return "f9"
	case ui.KeyF10:
		return "f10"
	case ui.KeyF11:
		return "f11"
	case ui.KeyF12:
		return "f12"
	}
	ch := keyChar(e)
	if len(ch) == 1 {
		switch ch[0] {
		case '!':
			return "1"
		case '@':
			return "2"
		case '#':
			return "3"
		case '$':
			return "4"
		case '%':
			return "5"
		case '^':
			return "6"
		case '&':
			return "7"
		case '*':
			return "8"
		case '(':
			return "9"
		case ')':
			return "0"
		case '<':
			return ","
		case '>':
			return "."
		case '?':
			return "/"
		case ':':
			return ";"
		case '"':
			return "'"
		case '{':
			return "["
		case '}':
			return "]"
		case '_':
			return "-"
		case '+':
			return "="
		case '~':
			return "`"
		}
		return ch
	}
	return ""
}

func isBareModifierPress(e ui.KeyEvent) bool {
	if e.Text != "" || e.Typed != "" {
		return false
	}
	switch e.Key {
	case ui.KeyEscape, ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter, ui.KeyTab, ui.KeySpace,
		ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown,
		ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6,
		ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12:
		return false
	}
	return e.Modifiers != 0
}

func (w *Window) isChordBound(chord string) bool {
	for _, spec := range keymapCatalog {
		if w.effectiveChord(spec.action) == chord {
			return true
		}
	}
	return false
}

// terminalInterceptChord handles global application chords that must remain
// reachable even while the integrated terminal owns keyboard focus (Command
// Palette and Toggle Terminal).
func (w *Window) terminalInterceptChord(e ui.KeyEvent) bool {
	if w.dialog != nil || len(w.popups) > 0 || e.Release {
		return false
	}
	return w.terminalInterceptChordForOS(e, runtime.GOOS)
}

func (w *Window) terminalInterceptChordForOS(e ui.KeyEvent, goos string) bool {
	if goos == "darwin" && e.Modifiers&ui.ModifierControl != 0 && e.Modifiers&ui.ModifierMeta == 0 {
		return false
	}
	chord, ok := chordFromKeyEvent(e)
	if !ok {
		return false
	}
	if chord == w.effectiveChord(actCommandPalette) || (chord == "primary+shift+a" && !w.isChordBound("primary+shift+a")) {
		w.openCommandPalette()
		return true
	}
	if chord == w.effectiveChord(actToggleTerminal) {
		w.toggleTerminal()
		return true
	}
	return false
}

func (w *Window) matchAndRunKeymap(e ui.KeyEvent) bool {
	chord, ok := chordFromKeyEvent(e)
	if !ok {
		return false
	}
	repoOpen := w.ws != nil && w.ws.Repo != nil
	boundToAny := false
	for _, spec := range keymapCatalog {
		if w.effectiveChord(spec.action) != chord {
			continue
		}
		boundToAny = true
		if !repoOpen && !spec.global {
			return false
		}
		return w.runKeyAction(spec.action)
	}
	// Preserve IntelliJ's Find Action chord (⇧⌘A / Ctrl+Shift+A) as a secondary
	// alias for Command Palette whenever nothing else claimed it.
	if !boundToAny && chord == "primary+shift+a" {
		w.openCommandPalette()
		return true
	}
	return false
}

func (w *Window) runKeyAction(act KeyAction) bool {
	switch act {
	case actCommandPalette:
		w.openCommandPalette()
		return true
	case actSettings:
		w.openSettings()
		return true
	case actOpenRepo:
		w.chooseRepoNow()
		return true
	}
	rs := w.repo()
	if rs == nil {
		return false
	}
	switch act {
	case actQuickOpen:
		w.openQuickOpen()
		return true
	case actFindInFiles:
		w.openFindInFiles()
		return true
	case actCommit:
		if w.readOnly() {
			return false
		}
		w.focusCommit()
		return true
	case actPush:
		if w.readOnly() || !w.ws.Caps.SeparatePush || !rs.HasHead() {
			return false
		}
		w.openPush()
		return true
	case actUpdateProject:
		if w.readOnly() || len(rs.Remotes) == 0 {
			return false
		}
		w.openUpdate()
		return true
	case actFetch:
		if w.readOnly() || !w.ws.Caps.SeparatePush || len(rs.Remotes) == 0 || w.ws.Busy() {
			return false
		}
		w.ws.Fetch(false)
		return true
	case actRefresh:
		w.ws.RefreshManually()
		return true
	case actShowDiff:
		w.showDiffForFocus()
		return true
	case actNewBranch:
		if w.readOnly() || !rs.HasHead() || !w.canWriteBranches() {
			return false
		}
		w.openNewBranch("", rs.HeadLabel())
		return true
	case actRollback:
		if w.readOnly() || len(w.rollbackTargets()) == 0 {
			return false
		}
		w.openRollback()
		return true
	case actToggleProject:
		w.toggleProject()
		return true
	case actToggleCommit:
		w.toggleCommit()
		return true
	case actToggleGit:
		w.toggleGitWindow()
		return true
	case actToggleTerminal:
		w.toggleTerminal()
		return true
	}
	return false
}

// ---- Settings → Keymap draft ------------------------------------------------

type keymapSettingsDraft struct {
	preset      string
	overrides   map[string]string
	recording   KeyAction
	invalidHint bool
}

func newKeymapSettingsDraft(s *storage.Settings) *keymapSettingsDraft {
	overrides := make(map[string]string, len(s.Keybindings))
	for k, v := range s.Keybindings {
		if storage.IsValidKeymapAction(k) {
			if norm, ok := storage.NormalizeKeyChord(v); ok {
				overrides[k] = norm
			}
		}
	}
	return &keymapSettingsDraft{
		preset:    storage.NormalizeKeymapPreset(s.KeymapPreset),
		overrides: overrides,
	}
}

func (d *keymapSettingsDraft) effective(act KeyAction) string {
	return effectiveChordFrom(d.preset, d.overrides, act)
}

func (d *keymapSettingsDraft) isCustomized(act KeyAction) bool {
	cur, ok := d.overrides[string(act)]
	return ok && cur != presetChordFor(d.preset, act)
}

func (d *keymapSettingsDraft) conflictChord() (string, map[KeyAction]bool) {
	seen := make(map[string]KeyAction, len(keymapCatalog))
	conflicts := make(map[KeyAction]bool)
	firstDup := ""
	for _, spec := range keymapCatalog {
		ch := d.effective(spec.action)
		if ch == "" {
			continue
		}
		if prev, exists := seen[ch]; exists {
			conflicts[prev] = true
			conflicts[spec.action] = true
			if firstDup == "" {
				firstDup = ch
			}
		} else {
			seen[ch] = spec.action
		}
	}
	return firstDup, conflicts
}

func (d *keymapSettingsDraft) hasConflict() bool {
	dup, _ := d.conflictChord()
	return dup != ""
}

func (d *keymapSettingsDraft) handleKey(w *Window, e ui.KeyEvent) bool {
	if d.recording == "" || e.Release {
		return false
	}
	if isBareModifierPress(e) {
		return true
	}
	switch e.Key {
	case ui.KeyEscape:
		d.recording = ""
		d.invalidHint = false
		w.Invalidate()
		return true
	case ui.KeyBackspace, ui.KeyDelete:
		if e.Modifiers == 0 {
			delete(d.overrides, string(d.recording))
			d.recording = ""
			d.invalidHint = false
			w.Invalidate()
			return true
		}
	}
	chord, ok := chordFromKeyEvent(e)
	if !ok {
		d.invalidHint = true
		w.Invalidate()
		return true
	}
	d.invalidHint = false
	target := d.recording
	d.recording = ""
	if chord == presetChordFor(d.preset, target) {
		delete(d.overrides, string(target))
	} else {
		d.overrides[string(target)] = chord
	}
	w.Invalidate()
	return true
}

func (d *keymapSettingsDraft) commit(s *storage.Settings) {
	if storage.NormalizeKeymapPreset(d.preset) == storage.KeymapVSCode {
		s.KeymapPreset = storage.KeymapVSCode
	} else {
		s.KeymapPreset = ""
	}
	clean := make(map[string]string, len(d.overrides))
	for act, ch := range d.overrides {
		if norm, ok := storage.NormalizeKeyChord(ch); ok && norm != presetChordFor(d.preset, KeyAction(act)) {
			clean[act] = norm
		}
	}
	if len(clean) == 0 {
		s.Keybindings = nil
	} else {
		s.Keybindings = maps.Clone(clean)
	}
}

func (d *keymapSettingsDraft) paint(w *Window, f *form) {
	presetTitles := map[string]string{
		storage.KeymapDefault: w.t(i18n.SettingsKeymapPresetDefault),
		storage.KeymapVSCode:  w.t(i18n.SettingsKeymapPresetVSCode),
	}
	f.combo(w.t(i18n.SettingsKeymapPresetLabel), presetTitles[d.preset], func() []item {
		return []item{
			{title: presetTitles[storage.KeymapDefault], checked: d.preset == storage.KeymapDefault, run: func() {
				d.preset = storage.KeymapDefault
				d.recording = ""
				d.invalidHint = false
			}},
			{title: presetTitles[storage.KeymapVSCode], checked: d.preset == storage.KeymapVSCode, run: func() {
				d.preset = storage.KeymapVSCode
				d.recording = ""
				d.invalidHint = false
			}},
		}
	})

	f.custom(30, func(r ui.Rect) {
		resetAllLabel := w.t(i18n.SettingsKeymapResetAll)
		bw := w.buttonWidth(resetAllLabel)
		hasAny := len(d.overrides) > 0
		if w.button(idKeymapResetAll, rect(r.X+f.labelW, r.Y+1, bw, 26), resetAllLabel, btnNormal, !hasAny) {
			w.after(func() {
				clear(d.overrides)
				d.recording = ""
				d.invalidHint = false
			})
		}
	})

	f.muted(w.t(i18n.SettingsKeymapHint))
	if d.invalidHint {
		f.message(w.t(i18n.SettingsKeymapInvalidChord), w.pal.Warning)
	}
	dupChord, conflicts := d.conflictChord()
	if dupChord != "" {
		f.message(w.t(i18n.SettingsKeymapConflict, kbdHint(chordToGlyph(dupChord))), w.pal.Error)
	}
	f.gap(6)

	const rowStep = float32(30)
	listH := float32(len(keymapCatalog))*rowStep + 8
	f.custom(listH, func(box ui.Rect) {
		w.p.outline(box, 6, 1, w.pal.ControlBorder, w.pal.ControlBg)
		inner := inset(box, 6, 4)
		for i, spec := range keymapCatalog {
			spec := spec
			ry := inner.Y + float32(i)*rowStep
			rr := rect(inner.X, ry, inner.Width, rowStep)
			if i > 0 {
				w.p.hline(rr.X+4, rr.Y, rr.Width-8, w.pal.Separator)
			}
			isRec := d.recording == spec.action
			isConflict := conflicts[spec.action]
			isCustom := d.isCustomized(spec.action)
			if isRec {
				w.p.round(inset(rr, 1, 1), 4, w.pal.SelectedSoft)
			}

			recLabel := w.t(i18n.SettingsKeymapRecord)
			recKind := btnNormal
			if isRec {
				recLabel = w.t(i18n.SettingsKeymapRecording)
				recKind = btnDefault
			}
			recW := w.buttonWidth(recLabel)
			resetLabel := w.t(i18n.SettingsKeymapReset)
			resetW := w.buttonWidth(resetLabel)

			rx := right(rr) - 4
			if isCustom {
				rx -= resetW
				if w.button(scKeymapReset.At(i), rect(rx, rr.Y+2, resetW, 26), resetLabel, btnBorderless, false) {
					act := spec.action
					w.after(func() {
						delete(d.overrides, string(act))
						if d.recording == act {
							d.recording = ""
						}
						d.invalidHint = false
					})
				}
				rx -= 6
			}
			rx -= recW
			recID := scKeymapRecord.At(i)
			if w.button(recID, rect(rx, rr.Y+2, recW, 26), recLabel, recKind, false) {
				act := spec.action
				w.after(func() {
					if d.recording == act {
						d.recording = ""
					} else {
						d.recording = act
						w.focusNext = recID
					}
					d.invalidHint = false
				})
			}
			if isRec {
				w.onKeys(recID, func(e ui.KeyEvent) bool {
					return d.handleKey(w, e)
				})
			}

			chordLabel := kbdHint(chordToGlyph(d.effective(spec.action)))
			cw := w.p.width(chordLabel, w.uiSmall, semibold) + 14
			pillR := rect(rx-8-cw, rr.Y+4, cw, 22)
			pillBorder := w.pal.ControlBorder
			pillFG := w.pal.Text
			if isConflict {
				pillBorder = w.pal.Error
				pillFG = w.pal.Error
			}
			w.p.outline(pillR, 4, 1, pillBorder, w.pal.Island)
			w.p.textCenter(chordLabel, pillR, w.uiSmall, semibold, pillFG)

			titleMaxW := max(60, pillR.X-rr.X-16)
			label := w.t(spec.labelKey)
			tw := w.p.text(label, rect(rr.X+8, rr.Y, titleMaxW, rowStep), w.uiFont, regular, w.pal.Text)
			if isCustom {
				tag := "(" + w.t(i18n.SettingsKeymapCustomized) + ")"
				tagX := rr.X + 8 + tw + 6
				if tagX+40 < pillR.X {
					w.p.text(tag, rect(tagX, rr.Y, pillR.X-tagX-4, rowStep), w.uiSmall, regular, w.pal.Link)
				}
			}
		}
	})
}
