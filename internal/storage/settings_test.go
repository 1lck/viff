package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestGitSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := Load(path) // missing file: defaults
	if s.SSHCommand != "" || s.GPGProgram != "" || s.SigningKey != "" || s.SignFormat != "" || s.CommitSigning || s.CredentialHelper != "" {
		t.Fatalf("new settings should leave Git settings empty: %+v", s)
	}
	s.SSHCommand = "/usr/bin/ssh -i ~/.ssh/id_ed25519"
	s.GPGProgram = "/opt/homebrew/bin/gpg"
	s.SigningKey = "0123456789ABCDEF"
	s.SignFormat = "ssh"
	s.CommitSigning = true
	s.CredentialHelper = "osxkeychain"
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	back := Load(path)
	if back.Warning != "" {
		t.Fatalf("unexpected warning: %s", back.Warning)
	}
	if back.SSHCommand != s.SSHCommand || back.GPGProgram != s.GPGProgram ||
		back.SigningKey != s.SigningKey || back.SignFormat != s.SignFormat ||
		back.CommitSigning != s.CommitSigning || back.CredentialHelper != s.CredentialHelper {
		t.Fatalf("round trip lost values:\n got %+v\nwant %+v", back, s)
	}
}

// An old settings file has none of the Git fields. It must load with empty
// values and keep everything else, so upgrading never changes behaviour.
func TestSettingsFileWithoutGitFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := `{"version":1,"theme":"light","fontSize":14,"pullMode":"rebase","autoFetchMins":5}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Load(path)
	if s.Warning != "" {
		t.Fatalf("unexpected warning: %s", s.Warning)
	}
	if s.Theme != "light" || s.FontSize != 14 || s.PullMode != "rebase" {
		t.Fatalf("old values lost: %+v", s)
	}
	if s.SSHCommand != "" || s.GPGProgram != "" || s.SigningKey != "" || s.SignFormat != "" || s.CommitSigning || s.CredentialHelper != "" {
		t.Fatalf("Git settings should default to empty: %+v", s)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var probe map[string]any
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	if probe["theme"] != "light" || probe["pullMode"] != "rebase" {
		t.Fatalf("saved file lost old values: %s", raw)
	}
	if _, ok := probe["sshCommand"]; ok {
		t.Fatalf("empty Git settings should be omitted: %s", raw)
	}
}

// The left dock used to store one width per page. Load folds those keys into
// the one shared width: a resized page keeps the width the user chose, and an
// ambiguous file prefers the Commit width because it was the wider page, so
// upgrading never narrows it.
func TestLeftPanelWidthMigration(t *testing.T) {
	cases := []struct {
		name string
		file string
		want float32
	}{
		{"both old keys resized", `{"version":1,"commitPanelWidth":420,"projectPanelWidth":280}`, 420},
		{"only the project page resized", `{"version":1,"commitPanelWidth":340,"projectPanelWidth":480}`, 480},
		{"only the commit page resized", `{"version":1,"commitPanelWidth":400,"projectPanelWidth":300}`, 400},
		{"both at their old defaults", `{"version":1,"commitPanelWidth":340,"projectPanelWidth":300}`, DefaultLeftPanelWidth},
		{"only the commit key", `{"version":1,"commitPanelWidth":450}`, 450},
		{"only the project key", `{"version":1,"projectPanelWidth":280}`, 280},
		{"neither key", `{"version":1,"theme":"dark"}`, DefaultLeftPanelWidth},
		{"illegal old values", `{"version":1,"commitPanelWidth":80,"projectPanelWidth":0}`, DefaultLeftPanelWidth},
		{"current key wins", `{"version":1,"leftPanelWidth":410,"commitPanelWidth":450}`, 410},
		{"illegal current key falls back to the old one", `{"version":1,"leftPanelWidth":12,"commitPanelWidth":450}`, 450},
		{"illegal everywhere", `{"version":1,"leftPanelWidth":-1,"commitPanelWidth":10,"projectPanelWidth":19}`, DefaultLeftPanelWidth},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
				t.Fatal(err)
			}
			s := Load(path)
			if s.Warning != "" {
				t.Fatalf("unexpected warning: %s", s.Warning)
			}
			if s.LeftPanelWidth != tc.want {
				t.Fatalf("left panel width = %v, want %v", s.LeftPanelWidth, tc.want)
			}
		})
	}
}

// A width below the persisted minimum falls back to the default instead of
// handing the layout a panel it cannot draw.
func TestLeftPanelWidthSanitized(t *testing.T) {
	s := Defaults()
	s.LeftPanelWidth = MinLeftPanelWidth - 1
	s.sanitize()
	if s.LeftPanelWidth != DefaultLeftPanelWidth {
		t.Fatalf("below-minimum width = %v, want the default %v", s.LeftPanelWidth, DefaultLeftPanelWidth)
	}
	s.LeftPanelWidth = MinLeftPanelWidth
	s.sanitize()
	if s.LeftPanelWidth != MinLeftPanelWidth {
		t.Fatalf("minimum width was reset to %v", s.LeftPanelWidth)
	}
}

// Saving a migrated file writes only the shared width: both per-page keys are
// migration input, not a second source of truth on disk.
func TestLeftPanelWidthRoundTripWritesOnlyTheSharedKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"commitPanelWidth":420,"projectPanelWidth":300}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Load(path)
	s.LeftPanelWidth = 375 // a drag on either page writes this one field
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var probe map[string]any
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	if got, ok := probe["leftPanelWidth"].(float64); !ok || got != 375 {
		t.Fatalf("saved leftPanelWidth = %v, want 375: %s", probe["leftPanelWidth"], raw)
	}
	for _, old := range []string{"commitPanelWidth", "projectPanelWidth"} {
		if _, ok := probe[old]; ok {
			t.Fatalf("%s was written back: %s", old, raw)
		}
	}
	if back := Load(path); back.LeftPanelWidth != 375 {
		t.Fatalf("round trip = %v, want 375", back.LeftPanelWidth)
	}
}

func TestSignFormatSanitized(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"signFormat":"gpg"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Load(path).SignFormat; got != "" {
		t.Fatalf("unknown signFormat = %q, want empty", got)
	}
}

// An old settings file has no update field; the default must keep automatic
// checks on, while an explicit false must survive a round trip.
func TestAutoUpdateCheckDefaultsOnAndPersistsOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Load(path)
	if !s.AutoUpdateCheck {
		t.Fatal("old settings did not default autoUpdateCheck to true")
	}
	s.AutoUpdateCheck = false
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if back := Load(path); back.AutoUpdateCheck {
		t.Fatal("explicit autoUpdateCheck=false was not persisted")
	}
}

// An old settings file has no AI confirmation field; asking before a request
// leaves the machine must stay the default, while an explicit false must
// survive a round trip.
func TestAIConfirmGenerateDefaultsOnAndPersistsOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Load(path)
	if !s.AIConfirmGenerate {
		t.Fatal("old settings did not default aiConfirmGenerate to true")
	}
	s.AIConfirmGenerate = false
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if back := Load(path); back.AIConfirmGenerate {
		t.Fatal("explicit aiConfirmGenerate=false was not persisted")
	}
}

// An old settings file has no double-click field, and a second click on a
// branch row must not check the branch out just because the setting is new:
// the default stays off, and turning it on survives a round trip.
func TestCheckoutOnDoubleClickDefaultsOffAndPersistsOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Load(path)
	if s.CheckoutOnDoubleClick {
		t.Fatal("old settings did not default checkoutOnDoubleClick to false")
	}
	s.CheckoutOnDoubleClick = true
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if back := Load(path); !back.CheckoutOnDoubleClick {
		t.Fatal("explicit checkoutOnDoubleClick=true was not persisted")
	}
}

// EditorFont and DiffFont are family names the settings page picks from the
// system's lists. A value that could not name a family must not survive a load,
// and a usable one is kept without its surrounding spaces.
func TestFontFamiliesSanitized(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	load := func(field, value string) *Settings {
		t.Helper()
		data, err := json.Marshal(map[string]any{"version": 1, field: value})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return Load(path)
	}
	family := func(s *Settings, field string) string {
		if field == "diffFont" {
			return s.DiffFont
		}
		return s.EditorFont
	}

	for _, field := range []string{"editorFont", "diffFont"} {
		if got := family(load(field, "   "), field); got != "" {
			t.Errorf("blank %s = %q, want empty", field, got)
		}
		if got := family(load(field, strings.Repeat("x", 97)), field); got != "" {
			t.Errorf("over-long %s kept: %q", field, got)
		}
		if got := family(load(field, "  Cascadia Mono  "), field); got != "Cascadia Mono" {
			t.Errorf("%s = %q, want the trimmed name", field, got)
		}
	}
}

// An unknown language falls back to the default, English, and a known one is
// kept as written.
func TestLanguageSanitized(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	load := func(value string) *Settings {
		t.Helper()
		data, err := json.Marshal(map[string]any{"version": 1, "language": value})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return Load(path)
	}

	if got := load("").Language; got != "" {
		t.Errorf("missing language = %q, want empty, which means the default", got)
	}
	if got := load("  zh-CN  ").Language; got != "zh-CN" {
		t.Errorf("language = %q, want the trimmed zh-CN", got)
	}
	if got := load("klingon").Language; got != "" {
		t.Errorf("unknown language kept: %q", got)
	}
}

// The window position survives a round trip even when it is negative, which is
// where a display left of or above the primary one puts it.
func TestWindowPositionRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := Load(path)
	if s.Window.Positioned {
		t.Fatalf("fresh settings claim a window position: %+v", s.Window)
	}
	s.Window.X, s.Window.Y, s.Window.Positioned = -1280, 42, true
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	back := Load(path)
	if !back.Window.Positioned || back.Window.X != -1280 || back.Window.Y != 42 {
		t.Fatalf("window position lost: %+v", back.Window)
	}
}

// (0,0) is a real place on the primary display, so Positioned rather than the
// coordinates decides whether a position was saved.
func TestWindowPositionAtOriginIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := Load(path)
	s.Window.X, s.Window.Y, s.Window.Positioned = 0, 0, true
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if back := Load(path); !back.Window.Positioned {
		t.Fatalf("position at the origin was dropped: %+v", back.Window)
	}
}

// An old settings file has no skip field, so updating asks as before; an
// explicit choice is kept together with the update method it applies.
func TestSkipUpdateDialogPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"pullMode":"rebase"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Load(path)
	if s.SkipUpdateDialog {
		t.Fatal("old settings already skipped the update dialog")
	}
	s.SkipUpdateDialog = true
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if back := Load(path); !back.SkipUpdateDialog || back.PullMode != "rebase" {
		t.Fatalf("skipUpdateDialog was not kept: %+v", back)
	}
}

// The search backend follows the same rule as the language: an old file has
// none of the fields, and an unknown value means auto rather than a failure.
func TestSearchSettingsDefaultsAndSanitize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if s := Load(path); s.SearchTool != "auto" || s.RipgrepPath != "" {
		t.Fatalf("defaults = %+v", s)
	}

	s := Load(path)
	s.SearchTool = "  rg  "
	s.RipgrepPath = "  C:\\tools\\rg.exe  "
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	back := Load(path)
	if back.SearchTool != "rg" || back.RipgrepPath != `C:\tools\rg.exe` {
		t.Fatalf("round trip = %+v", back)
	}

	load := func(tool string) *Settings {
		t.Helper()
		data := []byte(`{"version":1,"searchTool":"` + tool + `"}`)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return Load(path)
	}
	if got := load("klingon").SearchTool; got != "auto" {
		t.Errorf("unknown tool = %q, want auto", got)
	}
	if got := load("git").SearchTool; got != "git" {
		t.Errorf("git = %q", got)
	}
}

// TestNormalizeTimeFormat lets an older settings file, which has no TimeFormat
// field, keep rendering 24-hour times: everything but an explicit 12-hour value
// means 24-hour.
func TestNormalizeTimeFormat(t *testing.T) {
	cases := map[string]string{
		"":        TimeFormat24Hour,
		"24h":     TimeFormat24Hour,
		"12h":     TimeFormat12Hour,
		"klingon": TimeFormat24Hour,
	}
	for in, want := range cases {
		if got := NormalizeTimeFormat(in); got != want {
			t.Errorf("NormalizeTimeFormat(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestRecentProjectsCapKeepsTheNewest pins the size of the recent list: it grew
// so a user with many repositories keeps reachable entries, but it is still a
// capped convenience list, and the newest entry must never be trimmed away.
func TestRecentProjectsCapKeepsTheNewest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := Load(path)
	for i := 0; i < MaxRecentProjects+5; i++ {
		s.AddRecent(filepath.Join(t.TempDir(), "repo-"+strings.Repeat("x", i%3)+string(rune('a'+i%26))+string(rune('a'+i/26))))
	}
	if got := len(s.Recent); got != MaxRecentProjects {
		t.Fatalf("recent list = %d entries, want %d", got, MaxRecentProjects)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	reloaded := Load(path)
	if got := len(reloaded.Recent); got != MaxRecentProjects {
		t.Errorf("reloaded recent list = %d entries, want %d", got, MaxRecentProjects)
	}
}

// The interface font size is independent of the editor font size: an older
// settings file without the key keeps the 13 px default, the two sizes round
// trip separately, and a value outside the range falls back to the default
// instead of handing the fixed chrome metrics a size they cannot hold.
func TestUIFontSizeDefaultsPersistsAndSanitizes(t *testing.T) {
	write := func(t *testing.T, body string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	t.Run("old file keeps the default", func(t *testing.T) {
		s := Load(write(t, `{"version":1,"theme":"dark","fontSize":16}`))
		if s.UIFontSize != DefaultUIFontSize {
			t.Fatalf("UIFontSize = %v, want the default %v", s.UIFontSize, DefaultUIFontSize)
		}
		if s.FontSize != 16 {
			t.Fatalf("FontSize = %v, want the stored 16", s.FontSize)
		}
	})

	t.Run("round trip keeps the two sizes apart", func(t *testing.T) {
		path := write(t, `{"version":1,"fontSize":11,"uiFontSize":17}`)
		s := Load(path)
		if s.UIFontSize != 17 || s.FontSize != 11 {
			t.Fatalf("loaded sizes = ui %v, editor %v, want 17 and 11", s.UIFontSize, s.FontSize)
		}
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		back := Load(path)
		if back.UIFontSize != 17 || back.FontSize != 11 {
			t.Fatalf("round trip = ui %v, editor %v, want 17 and 11", back.UIFontSize, back.FontSize)
		}
	})

	t.Run("out of range falls back to the default", func(t *testing.T) {
		for _, size := range []float32{0, MinUIFontSize - 1, MaxUIFontSize + 1, 40} {
			body := `{"version":1,"uiFontSize":` + strconv.FormatFloat(float64(size), 'f', -1, 32) + `}`
			if got := Load(write(t, body)).UIFontSize; got != DefaultUIFontSize {
				t.Errorf("uiFontSize %v loaded as %v, want the default %v", size, got, DefaultUIFontSize)
			}
		}
	})

	t.Run("the range ends are kept", func(t *testing.T) {
		for _, size := range []float32{MinUIFontSize, MaxUIFontSize} {
			s := Defaults()
			s.UIFontSize = size
			s.sanitize()
			if s.UIFontSize != size {
				t.Errorf("uiFontSize %v was reset to %v", size, s.UIFontSize)
			}
		}
	})
}

func TestProjectCollapseFoldersSettingDefaultsAndPersists(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacy, []byte(`{"version":1,"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if Load(legacy).ProjectCollapseFolders {
		t.Fatal("legacy settings without projectCollapseFolders should default to false")
	}

	path := filepath.Join(dir, "settings.json")
	s := Load(path)
	s.ProjectCollapseFolders = true
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if !Load(path).ProjectCollapseFolders {
		t.Fatal("projectCollapseFolders = true was not persisted")
	}
}

func TestProjectCommitSplitSettingsDefaultsAndPersists(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacy, []byte(`{"version":1,"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	gotLegacy := Load(legacy)
	if gotLegacy.ProjectCommitSplit {
		t.Fatal("legacy settings without projectCommitSplit should default to false")
	}
	if gotLegacy.ProjectSplitWidth != DefaultProjectSplitWidth {
		t.Fatalf("legacy ProjectSplitWidth = %v, want %v", gotLegacy.ProjectSplitWidth, DefaultProjectSplitWidth)
	}

	s := Defaults()
	s.ProjectSplitWidth = MinLeftPanelWidth - 1
	s.sanitize()
	if s.ProjectSplitWidth != DefaultProjectSplitWidth {
		t.Fatalf("below-minimum ProjectSplitWidth = %v, want %v", s.ProjectSplitWidth, DefaultProjectSplitWidth)
	}
	s.ProjectSplitWidth = MinLeftPanelWidth
	s.sanitize()
	if s.ProjectSplitWidth != MinLeftPanelWidth {
		t.Fatalf("minimum ProjectSplitWidth = %v, want %v", s.ProjectSplitWidth, MinLeftPanelWidth)
	}

	path := filepath.Join(dir, "settings.json")
	s = Load(path)
	s.ProjectCommitSplit = true
	s.ProjectSplitWidth = 260
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded := Load(path)
	if !reloaded.ProjectCommitSplit || reloaded.ProjectSplitWidth != 260 {
		t.Fatalf("reloaded split settings = (%v, %v), want (true, 260)", reloaded.ProjectCommitSplit, reloaded.ProjectSplitWidth)
	}
}
