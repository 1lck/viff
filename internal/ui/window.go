package viffui

import (
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	"viff/assets/branding"
	vapp "viff/internal/app"
	"viff/internal/i18n"
	"viff/internal/platform"
	"viff/internal/sshpath"
	"viff/internal/storage"
)

// Window is a repository window: it owns view state (selection, scroll,
// open panels) and reads everything else from the workspace.
type Window struct {
	ws  *vapp.Workspace
	inv app.Invalidator
	// deferred holds work scheduled by after(); see runDeferred.
	deferred []func()
	paints   int
	painting bool
	// codemapSeq identifies each rasterized code map, so the renderer can tell
	// one uploaded bitmap from the next.
	codemapSeq uint64
	pal        *Palette
	theme      ui.Theme
	// Interface text sizes, derived from the UI font size setting by
	// applyFont. Paint passes them to text calls instead of a fixed size, so
	// the chrome follows the setting while the diff and the console keep the
	// editor font size.
	uiFont  float32
	uiSmall float32
	uiTiny  float32
	p       pen
	c       *ui.Canvas
	size    ui.Size
	mono    ui.MonoFace
	// tr speaks the language the settings chose.
	tr *i18n.Translator
	// native is the window the application opened; nil in headless runs.
	native        *app.Window
	windows       *Windows
	secondary     bool // only the startup window remembers its desktop frame
	openDirectory func(app.OpenDirectoryOptions) (string, error)
	// openURL opens a web link in the system browser. Tests replace it to assert
	// which address an action would open without starting a browser.
	openURL func(string) error
	// clipboard writes text to the system clipboard. It is Viva's clipboard in
	// the application; headless tests replace it so a copy never touches the
	// real one.
	clipboard     func(string) error
	clipboardText func() (string, error)

	// markedComparePath holds the repository-relative path selected via "Select
	// for Compare" in the Project tree; cleared when the active repository changes.
	markedComparePath string

	// Registries rebuilt by every paint; event handlers read the latest.
	scrolls  []scrollRegion
	menus    map[ui.ID]func(x, y float32)
	doubles  map[ui.ID]func()
	drags    map[ui.ID]func(e dragEvent)
	keys     map[ui.ID]func(e ui.KeyEvent) bool
	lists    []listFocus
	tips     map[ui.ID]string
	editors  map[ui.ID]*text.Editor
	inputs   map[ui.ID]*app.TextInput
	areas    map[ui.ID]ui.Rect
	modalTop int // scroll regions below this index are covered by a modal
	// codemapLast is the viewport mask the map painted last, so the handle's
	// position can be asserted without recomputing the rule in a test.
	codemapLast codemapHandle

	drag      *dragState
	mouse     ui.Point
	mods      ui.Modifiers
	focusNext ui.ID
	tipID     ui.ID
	tipSince  time.Duration
	tipAt     ui.Point
	tipArea   ui.Rect // optional bounds within the hovered hit; rebuilt each paint

	popups          []*popup // menu stack: popups[0] is the root, later ones are submenus
	dialog          *dialog
	askpassID       uint64
	suspendedDialog *dialog

	// Panels.
	commitOpen        bool
	projectOpen       bool
	lastLeftProject   bool
	leftSplitFallback bool
	gitOpen           bool
	termOpen          bool
	notifyOpen        bool
	commitTab         int // 0 = Commit, 1 = Stash
	gitTab            int // 0 = Log, 1 = Console, 2 = Reflog

	cm  commitView
	fm  filesView
	ed  editorView
	lg  logView
	st  stashView
	sh  shelfView
	rf  reflogView
	con consoleView
	wel welcomeView
	nt  noticeView
	// terms holds one shell per terminal tab, in tab order; termIdx is the
	// visible one, and termSeq is the last tab number handed out. Numbers are
	// not reused after a tab closes, so a tab keeps its name while it lives.
	terms   []*terminalView
	termIdx int
	termSeq int

	favPtr                map[string]*bool
	pendingRebase         string
	pendingRepositoryFile *repositoryOpenTarget
	// diagDesc is the description the user typed when a problem recording was
	// started; the diagnostics issue template repeats it.
	diagDesc string

	lastGen      uint64
	lastRoot     string
	commitDrafts map[string]string
	// lfsWarnedGen is the last repository generation warned about a missing
	// git-lfs, so the notification appears once per opened repository.
	lfsWarnedGen uint64
	saveTimer    *time.Timer
	saveAt       time.Time
	fetchDue     atomic.Bool
	fetchStop    chan struct{}
	// pendingCrash receives the previous-crash path from any goroutine; the
	// UI thread shows the notice on the next wake so startup never blocks on
	// scanning the crash directory.
	pendingCrash atomic.Pointer[string]
	started      time.Duration
}

type scrollRegion struct {
	r  ui.Rect
	fn func(dx, dy float32)
}

type listFocus struct {
	scope ui.Scope
	id    ui.ID
}

// dragEvent is a press-move-release sequence on a registered drag target.
type dragEvent struct {
	Phase          int // 0 begin, 1 move, 2 end
	X, Y           float32
	StartX, StartY float32
	Mods           ui.Modifiers
}

type dragState struct {
	id     ui.ID
	fn     func(e dragEvent)
	sx, sy float32
}

const (
	dragBegin = iota
	dragMove
	dragEnd
)

// New creates the window for a workspace. The caller sets the invalidate
// hook of the workspace to w.Invalidate.
func New(ws *vapp.Workspace) *Window {
	split := ws != nil && ws.Settings != nil && ws.Settings.ProjectCommitSplit
	w := &Window{ws: ws, commitOpen: true, projectOpen: split, gitOpen: true, openURL: platform.OpenURL, openDirectory: app.OpenDirectory}
	ws.ConfirmCheckout = w.confirmStashCheckout
	ws.ConfirmDeleteRemoteBranch = w.confirmDeleteRemoteBranch
	ws.OpenGitSettings = func() { w.openSettingsAt(1) }
	ws.ShowCommitInLog = w.showInLog
	w.applyFont()
	w.applyLanguage()
	w.applyTheme()
	w.cm.init()
	w.fm.init()
	w.lg.init()
	w.wel.init()
	w.st.sel = -1
	w.sh.reset()
	return w
}

// Invalidate requests a repaint from any goroutine.
func (w *Window) Invalidate() { w.inv.Invalidate() }

func (w *Window) applyTheme() {
	dark := true
	switch w.ws.Settings.Theme {
	case "light":
		dark = false
	case "system":
		dark = systemDark()
	}
	if dark {
		w.pal = DarkPalette()
	} else {
		w.pal = LightPalette()
	}
	w.theme = w.pal.viewTheme(w.uiFont, w.uiSmall)
}

// windowControlsStyle is the look of the minimize, maximize and close buttons
// Viva draws on the custom titlebar. Every color comes from the palette, so the
// buttons stay legible in both themes and follow a theme switch mid-session.
func (w *Window) windowControlsStyle() app.WindowControlsStyle {
	p := w.pal
	return app.WindowControlsStyle{
		// The glyph sits on the frame strip, so it uses the same ink the toolbar
		// text does: black on the light frame, near-white on the dark one.
		Foreground: p.Text,
		Hover:      p.ToolHover,
		Pressed:    p.ToolPressed,
		// Close keeps Viva's own red and white glyph. Those two are constants, not
		// derived from the clear color, so the captured-at-creation bug above does
		// not reach them; p.Error cannot stand in for the fill, because it is the
		// pale red meant to read as text on a dark background, and white on it
		// drops to 2.6:1.
		// Viva's own names are English; the interface language decides these.
		Minimize:  w.t(i18n.ChromeA11yMinimize),
		Maximize:  w.t(i18n.ChromeA11yMaximize),
		Restore:   w.t(i18n.ChromeA11yRestore),
		CloseName: w.t(i18n.ChromeA11yCloseWindow),
	}
}

// applyFont gives the chosen family and size to every window's interface text
// through Viva's process-wide interface font and, when the system also lists
// that family as fixed-pitch, to the diffs and the console. An empty EditorFont
// hands both back to their defaults. The size scales only the chrome text: the
// diff and the console keep the editor font size, and the layout metrics (rows,
// headers, icons) stay fixed, which is why the setting has a narrow range.
//
// SetInterfaceFontFamily only shapes text drawn after the call, so a caller
// that changed the setting requests a repaint afterwards.
func (w *Window) applyFont() {
	size := w.ws.Settings.UIFontSize
	if size < storage.MinUIFontSize || size > storage.MaxUIFontSize {
		// A settings object built by hand can skip sanitize; painting a zero
		// size would draw nothing at all.
		size = storage.DefaultUIFontSize
	}
	w.uiFont = size
	// The small and tiny sizes keep the gaps they had at the default body size,
	// so headings, hints and badges stay a step below the body text.
	w.uiSmall = size - (defaultFontUI - defaultFontSmall)
	w.uiTiny = size - (defaultFontUI - defaultFontTiny)

	name := strings.TrimSpace(w.ws.Settings.EditorFont)
	app.SetInterfaceFontFamily(name)

	// Only macOS currently registers the bundled face. Asking DirectWrite for
	// an uninstalled family can select a proportional fallback, breaking the
	// fixed-cell layout of diffs and the console. Use the platform's actual
	// monospace default elsewhere (Consolas on Windows).
	w.mono = ui.MonoSystem
	if runtime.GOOS == "darwin" {
		w.mono = ui.MonoFamily(platform.EditorFontFamily)
	}
	// The diff face has its own setting. When it is empty, a family the system
	// also lists as fixed-pitch doubles for it.
	if diff := strings.TrimSpace(w.ws.Settings.DiffFont); diff != "" {
		w.mono = ui.MonoFamily(diff)
	} else if name != "" && fixedPitch(name) {
		w.mono = ui.MonoFamily(name)
	}
}

// fixedPitch reports whether the system lists name among its fixed-pitch
// families, which is what the cell grid of diffs and the console needs.
func fixedPitch(name string) bool {
	for _, f := range app.MonospaceFamilies() {
		if f == name {
			return true
		}
	}
	return false
}

// applyLanguage builds the translator for the language the settings chose. An
// empty value means English, so an older settings file keeps its old text.
func (w *Window) applyLanguage() {
	w.tr = i18n.New(i18n.Parse(w.ws.Settings.Language))
}

// t translates key into the interface language.
func (w *Window) t(key i18n.Key, args ...any) string {
	if w.tr == nil {
		return i18n.New(i18n.Default).T(key, args...)
	}
	return w.tr.T(key, args...)
}

// Config is the Viva window configuration.
func (w *Window) Config() app.Config {
	s := w.ws.Settings
	width, height := s.Window.Width, s.Window.Height
	if width < 900 {
		width = 1440
	}
	if height < 600 {
		height = 900
	}
	cfg := app.Config{
		Title:          "Viff",
		Class:          "viff",
		Icon:           branding.Icon,
		Width:          width,
		Height:         height,
		MinWidth:       900,
		MinHeight:      560,
		Tree:           &tree,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: toolbarH,
		ClearColor:     app.Color{Red: float64(w.pal.Frame.Red), Green: float64(w.pal.Frame.Green), Blue: float64(w.pal.Frame.Blue), Alpha: 1},
		// Viva derives the window buttons' ink from ClearColor when no style is
		// given, and it captures that color when the window is created. A window
		// opened in the dark theme and then switched to the light one kept light
		// glyphs on a light titlebar, which is unreadable. This callback runs at
		// every paint, so the buttons follow the current palette instead.
		WindowControls: w.windowControlsStyle,
		Paint:          w.Paint,
		OnPointer:      w.onPointer,
		OnKey:          w.onKey,
		OnShortcut:     w.onShortcut,
		OnScroll:       w.onScroll,
		OnFileDrop:     w.onFileDrop,
		OnResize:       w.onResize,
		OnFrameChange:  w.onFrameChange,
		TextInput:      w.textInput,
		Invalidator:    &w.inv,
		OnWake:         w.onWake,
		OnClosed:       w.onClosed,
		OnCloseRequest: w.onCloseRequest,
	}
	// Origin reopens the window where it was left, including on a second
	// display: Viva places the content area there, keeps it on a connected
	// screen, and falls back to the main screen when the saved position
	// matches none. Without a saved frame the system picks the spot.
	if !w.secondary && s.Window.Positioned {
		cfg.Origin = &ui.Point{X: float32(s.Window.X), Y: float32(s.Window.Y)}
	}
	return cfg
}

func (w *Window) onWake() {
	wasInstalling := w.ws.Update.Phase == vapp.UpdateInstalling
	w.ws.Drain()
	w.syncAskpassDialog()
	w.warnLFSSetup()
	w.pumpTerminal()
	if w.ws.ConsumeUpdatePrompt() {
		w.openUpdateDialog()
	}
	if w.windows != nil && w.ws.Update.ShouldQuit {
		w.windows.quit()
		return
	}
	if w.installingUpdate() {
		return
	}
	if wasInstalling && w.windows != nil {
		w.windows.invalidate()
	}
	w.runDeferred()
	w.runDue()
}

// Start opens a repository (or shows the welcome screen for "") and starts
// background fetching.
func (w *Window) Start(dir string) {
	if dir != "" {
		w.openRepo(dir)
	}
	w.startAutoFetch()
	if !w.secondary && w.ws.Settings.AutoUpdateCheck {
		w.ws.CheckForUpdates(false)
	}
	if w.ws.Settings.Warning != "" {
		w.ws.Notify(vapp.NoticeWarning, "Settings", w.ws.Settings.Warning)
	}
}

// SetCrashNotice queues the previous-crash notice from any goroutine; the
// notice is shown on the UI thread on the next wake.
func (w *Window) SetCrashNotice(crash string) {
	w.pendingCrash.Store(&crash)
	w.Invalidate()
}

// ShowCrashNotice tells the user the previous run ended unexpectedly and
// offers the problem-reporting entry points. crashPath is the crash file found
// at startup (it may be empty); main calls this after Start when the
// observability crash detector reports a previous crash.
func (w *Window) ShowCrashNotice(crashPath string) {
	body := "The previous session ended unexpectedly."
	if crashPath != "" {
		body += " A crash report was saved to:\n" + crashPath
	} else {
		body += " A crash report is in the log folder."
	}
	body += "\n\nReporting the problem helps fix it."
	w.ws.Notify(vapp.NoticeWarning, "Viff closed unexpectedly last time", body,
		vapp.NoticeAction{Title: "Report a Problem…", Run: w.openReportProblem},
		vapp.NoticeAction{Title: "Open Log Folder", Run: w.openLogFolder})
}

// onCloseRequest keeps the window open while an editor buffer has unsaved
// text. Before this, closing the window was the one common exit that discarded
// an edit silently.
func (w *Window) onCloseRequest(allow func()) {
	// Keep the installation status visible while the updater prepares to
	// either quit all windows for replacement or restore them on failure.
	if w.installingUpdate() {
		return
	}
	if w.dirtyEdit() == nil {
		allow()
		return
	}
	w.confirmDiscardEdits(allow)
	// The native close request is not a paint; the confirmation needs one.
	w.Invalidate()
}

func (w *Window) onClosed() {
	w.cm.cancelSpotCheck()
	w.dismissDialogs()
	w.lg.multi.stop()
	w.stopTerminals()
	w.flushSettings()
	w.stopAutoFetch()
	w.ws.Dispose()
	if w.windows != nil {
		w.windows.closed(w)
	}
}

func (w *Window) onResize(size ui.Size) {
	if !w.secondary {
		w.ws.Settings.Window.Width = int(size.Width)
		w.ws.Settings.Window.Height = int(size.Height)
		w.saveSettings()
	}
	// The grid's cell count follows the panel, and the pty follows the grid.
	w.Invalidate()
}

// onFrameChange records where the content area sits on screen so the next
// launch reopens there. Only the position is kept here: onResize owns the size,
// and a live drag reports every intermediate point, so saveSettings debounces
// the write instead of one per mouse move.
func (w *Window) onFrameChange(frame ui.Rect) {
	if w.secondary {
		return
	}
	win := &w.ws.Settings.Window
	x, y := int(frame.X), int(frame.Y)
	if win.Positioned && win.X == x && win.Y == y {
		return
	}
	win.X, win.Y = x, y
	win.Positioned = true
	w.saveSettings()
}

// saveSettings writes settings shortly after the last change. Git settings
// reach the runner immediately: a command started before the write finishes
// still uses the new values.
func (w *Window) saveSettings() {
	w.ws.ApplyGitSettings()
	if w.saveTimer != nil {
		w.saveTimer.Stop()
	}
	const delay = 600 * time.Millisecond
	w.saveAt = time.Now().Add(delay)
	w.saveTimer = time.AfterFunc(delay, w.Invalidate)
}

func (w *Window) flushSettings() {
	w.ws.ApplyGitSettings()
	if w.saveTimer != nil {
		w.saveTimer.Stop()
		w.saveTimer = nil
	}
	w.saveAt = time.Time{}
	_ = w.ws.Settings.Save()
}

// Paint draws the whole window.
func (w *Window) Paint(c *ui.Canvas, size ui.Size) {
	w.c, w.size = c, size
	w.painting = true
	defer func() { w.painting = false }()
	w.p = pen{c: c, pal: w.pal, mono: w.mono}
	w.scrolls = w.scrolls[:0]
	w.lists = w.lists[:0]
	w.menus = resetMap(w.menus)
	w.doubles = resetMap(w.doubles)
	w.drags = resetMap(w.drags)
	w.keys = resetMap(w.keys)
	w.tips = resetMap(w.tips)
	w.tipArea = ui.Rect{}
	w.editors = resetMap(w.editors)
	w.areas = resetMap(w.areas)
	w.modalTop = 0
	if w.started == 0 {
		w.started = c.Now() + 1
		w.ws.RecordReady()
	}

	full := rect(0, 0, size.Width, size.Height)
	w.p.fill(full, w.pal.Frame)
	if w.installingUpdate() {
		w.paintInstallingUpdate(full)
		return
	}
	if w.ws.Repo == nil {
		if w.lastGen != 0 {
			w.clearActiveRepoView()
		}
		w.paintWelcome(full)
	} else {
		w.syncRepo()
		w.paintMain(full)
	}
	w.paintNotices(full)
	if w.dialog != nil {
		w.modalTop = len(w.scrolls)
		w.paintDialog(full)
	}
	if len(w.popups) > 0 {
		w.modalTop = len(w.scrolls)
		// A dialog traps the focus scope, and the input router only lets a
		// region of that scope take a press. A menu opened from the dialog's
		// form is painted after the trap is popped, so its rows carry no scope
		// and every click falls through to the dialog behind them. Paint the
		// menu inside the trapped scope so its rows stay reachable.
		scope := w.c.TrappedFocusScope()
		if !scope.IsZero() {
			w.c.PushFocusScope(scope)
		}
		w.paintPopups(full)
		if !scope.IsZero() {
			w.c.PopFocusScope()
		}
	}
	w.paintTooltip(full)
	if w.focusNext != (ui.ID{}) {
		c.RequestFocus(w.focusNext)
		next := w.focusNext
		w.after(func() {
			if w.focusNext == next {
				w.focusNext = ui.ID{}
			}
		})
	}
	w.paints++
	if len(w.deferred) > 0 {
		// Viva runs AfterPaint only in a click's event pass; any other paint
		// drops it. Deferred work therefore runs either right after the event
		// pass or on the wake this schedules, whichever comes first.
		c.AfterPaint(w.runDeferred)
		w.Invalidate()
	}
	if w.ws.Pending() {
		// Results queued before the window existed (or between wakes) are
		// applied in OnWake; ask for one.
		w.Invalidate()
	} else if w.ws.Busy() {
		c.RequestFrameIn(120 * time.Millisecond)
	}
}

func resetMap[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return make(map[K]V)
	}
	clear(m)
	return m
}

// dismissDialogs cancels and clears any active or askpass-suspended dialog so
// in-flight dialog background requests do not outlive the repository or window.
func (w *Window) dismissDialogs() {
	if sd := w.suspendedDialog; sd != nil {
		w.suspendedDialog = nil
		if sd.onCancel != nil {
			sd.onCancel()
		}
	}
	w.closeDialog()
	w.askpassID = 0
}

// clearActiveRepoView resets repository-bound UI state when the open repository
// is closed back to the Welcome screen.
func (w *Window) clearActiveRepoView() {
	w.lastGen = 0
	if w.commitDrafts == nil {
		w.commitDrafts = make(map[string]string)
	}
	if w.lastRoot != "" {
		draft := w.cm.msg.String()
		if w.cm.amend {
			draft = w.cm.saved
		}
		w.commitDrafts[w.lastRoot] = draft
		w.lastRoot = ""
	}
	w.cm.reset()
	w.fm.reset()
	w.clearEditInput()
	w.ed.reset()
	w.lg.reset()
	w.st.sel = -1
	w.sh.reset()
	w.rf = reflogView{}
	w.markedComparePath = ""
	w.popups = nil
	if w.dialog != nil && w.dialog.keepOnRepoClose {
		if sd := w.suspendedDialog; sd != nil {
			w.suspendedDialog = nil
			if sd.onCancel != nil && !sd.keepOnRepoClose {
				sd.onCancel()
			}
		}
		w.askpassID = 0
		return
	}
	w.dismissDialogs()
}

// syncRepo resets view state that belongs to a previous repository.
func (w *Window) syncRepo() {
	rs := w.ws.Repo
	if rs.Gen == w.lastGen {
		return
	}
	w.lastGen = rs.Gen
	if w.commitDrafts == nil {
		w.commitDrafts = make(map[string]string)
	}
	if w.lastRoot != "" {
		draft := w.cm.msg.String()
		if w.cm.amend {
			draft = w.cm.saved
		}
		w.commitDrafts[w.lastRoot] = draft
	}
	w.lastRoot = rs.Repo.Root
	w.cm.reset()
	setText(w.cm.msg, w.commitDrafts[w.lastRoot])
	w.fm.reset()
	w.clearEditInput()
	w.ed.reset()
	w.lg.reset()
	w.st.sel = -1
	w.sh.reset()
	w.rf = reflogView{}
	w.markedComparePath = ""
	w.popups = nil
	w.dismissDialogs()
}

// ---- registries ----------------------------------------------------------

func (w *Window) onScrollIn(r ui.Rect, fn func(dx, dy float32)) {
	w.scrolls = append(w.scrolls, scrollRegion{r: r, fn: fn})
}

func (w *Window) onContext(id ui.ID, fn func(x, y float32)) { w.menus[id] = fn }
func (w *Window) onDouble(id ui.ID, fn func())              { w.doubles[id] = fn }
func (w *Window) onDrag(id ui.ID, fn func(e dragEvent))     { w.drags[id] = fn }
func (w *Window) onKeys(id ui.ID, fn func(e ui.KeyEvent) bool) {
	w.keys[id] = fn
}
func (w *Window) tip(id ui.ID, text string) {
	if text != "" {
		w.tips[id] = text
	}
}

// list declares a focusable list container whose rows (in scope) skip focus.
func (w *Window) list(id ui.ID, scope ui.Scope, r ui.Rect, label string) {
	w.c.HitWithOptions(id, r, label, ui.HitOptions{Role: ui.RoleListBox})
	w.lists = append(w.lists, listFocus{scope: scope, id: id})
	w.areas[id] = r
}

func (w *Window) focused(id ui.ID) bool { return w.c != nil && w.c.Focused() == id }

// ---- events --------------------------------------------------------------

func (w *Window) onPointer(e ui.PointerEvent) ui.EventResult {
	if w.installingUpdate() {
		w.drag = nil
		return ui.EventResult{Handled: true}
	}
	w.mouse = ui.Point{X: e.X, Y: e.Y}
	if d := w.drag; d != nil {
		switch e.Kind {
		case ui.PointerMove:
			d.fn(dragEvent{Phase: dragMove, X: e.X, Y: e.Y, StartX: d.sx, StartY: d.sy, Mods: e.Modifiers})
			return ui.EventResult{Handled: true, Repaint: true}
		case ui.PointerUp, ui.PointerExit:
			if e.Kind == ui.PointerExit && e.Captured {
				return ui.EventResult{Repaint: true}
			}
			d.fn(dragEvent{Phase: dragEnd, X: e.X, Y: e.Y, StartX: d.sx, StartY: d.sy, Mods: e.Modifiers})
			w.drag = nil
			return ui.EventResult{Repaint: true}
		}
	}
	if e.Kind == ui.PointerMove {
		for _, p := range w.popups {
			p.byKey = false
		}
	}
	if e.Kind == ui.PointerMove || e.Kind == ui.PointerExit {
		if w.tipID != (ui.ID{}) || w.tipArea.Width > 0 {
			return ui.EventResult{Repaint: true}
		}
		return ui.EventResult{}
	}
	if e.Kind != ui.PointerDown {
		return ui.EventResult{}
	}
	w.tipID = ui.ID{}
	w.mods = e.Modifiers
	var res ui.EventResult
	for _, l := range w.lists {
		if _, ok := e.Target.In(l.scope); ok || e.Target == l.id {
			res.Focus = l.id
			break
		}
	}
	switch e.Button {
	case ui.PointerButtonPrimary:
		if fn, ok := w.drags[e.Target]; ok {
			w.drag = &dragState{id: e.Target, fn: fn, sx: e.X, sy: e.Y}
			fn(dragEvent{Phase: dragBegin, X: e.X, Y: e.Y, StartX: e.X, StartY: e.Y, Mods: e.Modifiers})
			res.Repaint = true
		}
		if e.ClickCount == 2 {
			if fn, ok := w.doubles[e.Target]; ok {
				fn()
				res.Handled, res.Repaint = true, true
			}
		}
	case ui.PointerButtonSecondary:
		if fn, ok := w.menus[e.Target]; ok {
			fn(e.X, e.Y)
			res.Handled, res.Repaint = true, true
		}
	}
	return res
}

func (w *Window) onScroll(e ui.ScrollEvent) ui.EventResult {
	dx, dy := e.DeltaX, e.DeltaY
	if e.Modifiers&ui.ModifierShift != 0 && dx == 0 {
		dx, dy = dy, 0
	}
	if !e.Precise {
		dx *= 3
		dy *= 3
	}
	for i := len(w.scrolls) - 1; i >= w.modalTop; i-- {
		s := w.scrolls[i]
		if contains(s.r, e.X, e.Y) {
			s.fn(dx, dy)
			w.tipID = ui.ID{}
			return ui.EventResult{Handled: true, Repaint: true}
		}
	}
	return ui.EventResult{Handled: true}
}

func (w *Window) onKey(e ui.KeyEvent) ui.EventResult {
	if w.installingUpdate() {
		return ui.EventResult{Handled: true}
	}
	if e.Release {
		return ui.EventResult{}
	}
	handled := ui.EventResult{Handled: true, Repaint: true}
	// The tool-window chord belongs to the application even while the shell has
	// the keyboard: a terminal program has no use for Option+F12.
	if e.Key == ui.KeyF12 && e.Modifiers&ui.ModifierAlt != 0 && e.Modifiers&ui.ModifierMeta == 0 &&
		w.dialog == nil && len(w.popups) == 0 {
		w.after(w.toggleTerminal)
		return handled
	}
	if w.dialog == nil && len(w.popups) == 0 && w.terminalFocused() &&
		e.Key >= ui.KeyF1 && e.Key <= ui.KeyF12 && w.terminalInterceptChord(e) {
		return handled
	}
	if len(w.popups) > 0 {
		if w.popupKey(e) {
			return handled
		}
		return ui.EventResult{}
	}
	if w.dialog != nil {
		if w.dialog.key != nil && w.dialog.key(e) {
			return handled
		}
		if fn, ok := w.keys[e.Target]; ok && fn(e) {
			return handled
		}
		if w.dialogKey(e) {
			return handled
		}
		return ui.EventResult{}
	}
	if fn, ok := w.keys[e.Target]; ok && fn(e) {
		return handled
	}
	if w.globalKey(e) {
		return handled
	}
	return ui.EventResult{}
}

func (w *Window) onShortcut(e ui.KeyEvent) ui.EventResult {
	if w.installingUpdate() {
		return ui.EventResult{Handled: true}
	}
	if e.Release {
		return ui.EventResult{}
	}
	if result, handled := w.terminalShortcut(e); handled {
		return result
	}
	if w.terminalOwnsChord(e) {
		// The shell owns this Control chord; leaving it unhandled lets the
		// native key path encode it for the terminal.
		return ui.EventResult{}
	}
	if w.shortcut(e) {
		return ui.EventResult{Handled: true, Repaint: true}
	}
	return ui.EventResult{}
}

func (w *Window) onFileDrop(e ui.FileDropEvent) ui.EventResult {
	if !w.installingUpdate() && e.Phase == ui.FileDropDrop && len(e.Paths) > 0 {
		w.openRepo(e.Paths[0])
		return ui.EventResult{Handled: true, Repaint: true}
	}
	return ui.EventResult{Handled: true}
}

func (w *Window) textInput(ctx app.TextInputContext) *app.TextInput {
	if w.installingUpdate() {
		return nil
	}
	if w.termOpen && ctx.ID == w.termScreenID() {
		if v := w.curTerm(); v != nil && v.emu != nil {
			return w.ensureTerminalInput(v)
		}
	}
	if ctx.ID == idDiffText || ctx.ID == idConflictText {
		var buf *textBuffer
		if t := w.ed.cur(); t != nil {
			switch ctx.ID {
			case idDiffText:
				if t.edit != nil {
					buf = &t.edit.textBuffer
				}
			case idConflictText:
				if t.cedit != nil {
					buf = &t.cedit.textBuffer
				}
			}
		}
		if buf != nil {
			if w.inputs == nil {
				w.inputs = make(map[ui.ID]*app.TextInput)
			}
			in := w.inputs[ctx.ID]
			if in == nil {
				in = &app.TextInput{}
				w.inputs[ctx.ID] = in
			}
			// Own the event loop so pasted CRLF is normalized before it
			// reaches the editor; the editor still applies every command.
			in.Editor = nil
			in.State = app.TextStateOf(buf.ed)
			in.OnEvent = func(event app.TextEvent) (app.TextState, error) {
				// Native text input can still reference this handler until the
				// window repaints with the shared installation status.
				if w.installingUpdate() {
					return app.TextStateOf(buf.ed), nil
				}
				return buf.applyText(event)
			}
			in.NavigationKeys = false
			return in
		}
	}
	ed, ok := w.editors[ctx.ID]
	if !ok {
		return nil
	}
	if w.inputs == nil {
		w.inputs = make(map[ui.ID]*app.TextInput)
	}
	in := w.inputs[ctx.ID]
	if in == nil {
		in = &app.TextInput{}
		w.inputs[ctx.ID] = in
	}
	in.Editor = ed
	in.NavigationKeys = ctx.NavigationKeys
	return in
}

// ---- helpers -------------------------------------------------------------

// after defers a state change until the paint that detected it finishes.
// after schedules fn to run on the UI thread once this paint is over.
func (w *Window) after(fn func()) {
	if fn != nil {
		w.deferred = append(w.deferred, fn)
		if !w.painting {
			w.Invalidate() // called from an event handler: run on the next wake
		}
	}
}

// runDeferred runs the work scheduled by after, in order.
func (w *Window) runDeferred() {
	if w.installingUpdate() {
		return
	}
	fns := w.deferred
	w.deferred = nil
	for _, fn := range fns {
		fn()
	}
}

// clicked reports a click on id and schedules fn.
func (w *Window) clicked(id ui.ID, fn func()) bool {
	if w.c.Clicked(id) {
		w.after(fn)
		return true
	}
	return false
}

func (w *Window) hovered(id ui.ID) bool { return w.c.Hovered() == id }
func (w *Window) pressed(id ui.ID) bool { return w.c.Pressed() == id }

func (w *Window) repo() *vapp.RepoState { return w.ws.Repo }

func (w *Window) openRepo(dir string) {
	w.confirmDiscardEdits(func() {
		w.ws.Open(dir, func(err error) {
			switch {
			case err == nil:
			case vapp.IsNotRepository(err) && !sshpath.Is(dir):
				// A folder that is not itself a repository may contain several
				// repositories: offer discovery instead of Git's raw error. A
				// remote path is one repository by contract; scanning it would
				// start a second, unrelated transport.
				w.after(func() { w.openRepositoryDiscovery(dir) })
			default:
				w.ws.NotifyError("Cannot open "+repoRootName(dir), err)
			}
		})
	})
}

func (w *Window) chooseRepo() {
	w.after(func() {
		dir, err := app.OpenDirectory(app.OpenDirectoryOptions{Title: w.t(i18n.ChromeDialogOpenRepository)})
		if err != nil || dir == "" {
			return
		}
		w.openRepo(dir)
	})
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func systemDark() bool { return app.SystemAppearance() != app.AppearanceLight }
