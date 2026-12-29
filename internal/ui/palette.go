package viffui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/ui/icons"
)

type paletteKind uint8

const (
	paletteKindCommand paletteKind = iota
	paletteKindBranch
	paletteKindWorktree
	paletteKindRepo
)

type paletteEntry struct {
	kind     paletteKind
	category string
	title    string
	hint     string
	keywords string
	shortcut string // formatted via kbdHint
	icon     icons.Pair
	run      func()
}

type scoredPaletteEntry struct {
	index int
	score int
}

// openCommandPalette opens the keyboard-first Command Palette (⇧⌘P /
// Ctrl+Shift+P), unifying Git/workspace/AI/view/preference actions, branch
// checkout & log filtering (@), linked worktrees, and repositories (/).
func (w *Window) openCommandPalette() {
	entries := w.collectPaletteEntries()
	input := text.NewEditor("")
	scroll := &scroller{}
	var (
		lastQuery = "\x00"
		shown     []int
		sel       int
		viewH     float32
	)

	rebuild := func(q string) {
		lastQuery = q
		shown = filterPaletteEntries(entries, q)
		if len(shown) == 0 {
			sel = -1
		} else if sel < 0 || sel >= len(shown) {
			sel = 0
		}
		scroll.Y = 0
	}

	reveal := func() {
		if sel >= 0 && viewH > 0 {
			scroll.reveal(float32(sel)*rowH, rowH, viewH)
		}
	}

	runSelected := func() bool {
		if sel < 0 || sel >= len(shown) {
			return false
		}
		picked := entries[shown[sel]]
		if picked.run == nil {
			return false
		}
		w.dialog = nil
		picked.run()
		return true
	}

	w.openDialog(&dialog{
		title:  w.t(i18n.PaletteTitle),
		ok:     w.t(i18n.PaletteRunButton),
		cancel: w.t(i18n.CommonCancel),
		width:  680,
		focus:  idPaletteInput,
		okDisabled: func() bool {
			return sel < 0 || sel >= len(shown)
		},
		onOK: runSelected,
		body: func(f *form) {
			f.custom(30, func(r ui.Rect) {
				if w.field(idPaletteInput, input, r, fieldOpts{
					icon:        icons.Search,
					placeholder: w.t(i18n.PalettePlaceholder),
					nav:         true,
				}) {
					w.submitDialog()
				}
				w.onKeys(idPaletteInput, func(e ui.KeyEvent) bool {
					if e.Release {
						return false
					}
					switch e.Key {
					case ui.KeyDown:
						if len(shown) > 0 {
							sel = min(len(shown)-1, sel+1)
							reveal()
							w.c.RequestFrame()
						}
						return true
					case ui.KeyUp:
						if len(shown) > 0 {
							sel = max(0, sel-1)
							reveal()
							w.c.RequestFrame()
						}
						return true
					case ui.KeyHome:
						if len(shown) > 0 {
							sel = 0
							reveal()
							w.c.RequestFrame()
						}
						return true
					case ui.KeyEnd:
						if len(shown) > 0 {
							sel = len(shown) - 1
							reveal()
							w.c.RequestFrame()
						}
						return true
					case ui.KeyPageDown:
						if len(shown) > 0 {
							sel = min(len(shown)-1, sel+12)
							reveal()
							w.c.RequestFrame()
						}
						return true
					case ui.KeyPageUp:
						if len(shown) > 0 {
							sel = max(0, sel-12)
							reveal()
							w.c.RequestFrame()
						}
						return true
					}
					return false
				})
			})
			f.gap(4)
			f.muted(w.t(i18n.PaletteHintPrefixes))
			f.gap(6)
			f.custom(340, func(lr ui.Rect) {
				w.p.outline(lr, 6, 1, w.pal.ControlBorder, w.pal.ControlBg)
				inner := inset(lr, 1, 1)
				viewH = inner.Height
				q := strings.TrimSpace(input.String())
				if q != lastQuery {
					rebuild(q)
				}
				w.list(idPaletteList, scPaletteRows, inner, w.t(i18n.PaletteTitle))
				if len(shown) == 0 {
					w.p.textCenter(w.t(i18n.PaletteEmptyNoMatches), inner, w.uiFont, regular, w.pal.TextSecond)
					return
				}
				n := len(shown)
				contentH := float32(n)*rowH + 8
				scroll.clamp(contentH, inner.Height)
				w.onScrollIn(inner, func(dx, dy float32) {
					scroll.Y += dy
					scroll.clamp(contentH, inner.Height)
				})
				w.c.Clip(inner)
				first := max(0, int(scroll.Y/rowH)-1)
				last := min(n, first+int(inner.Height/rowH)+3)
				for k := first; k < last; k++ {
					entry := entries[shown[k]]
					y := inner.Y + 4 + float32(k)*rowH - scroll.Y
					row := rect(inner.X+4, y, inner.Width-8, rowH)
					id := scPaletteRows.At(k)
					selected := k == sel
					if selected {
						w.p.round(row, 4, w.pal.Selection)
					} else if w.hovered(id) {
						w.p.round(row, 4, w.pal.Hover)
					}

					x := row.X + 8
					w.p.iconIn(entry.icon, rect(x, y, 16, rowH))
					x += 22

					catW := w.p.width(entry.category, w.uiTiny, semibold) + 10
					catR := rect(x, y+4, catW, rowH-8)
					w.p.round(catR, 4, w.pal.SelectedSoft)
					w.p.textCenter(entry.category, catR, w.uiTiny, semibold, w.pal.TextSecond)
					x += catW + 8

					rightLim := right(row) - 10
					if entry.shortcut != "" {
						sw := w.p.width(entry.shortcut, w.uiSmall, regular)
						w.p.text(entry.shortcut, rect(rightLim-sw, y, sw+2, rowH), w.uiSmall, regular, w.pal.TextMuted)
						rightLim -= sw + 12
					}

					avail := max(40, rightLim-x)
					tw := w.p.text(entry.title, rect(x, y, avail, rowH), w.uiFont, regular, w.pal.Text)
					if entry.hint != "" && x+tw+10 < rightLim-30 {
						hx := x + tw + 10
						hw := rightLim - hx
						w.p.text(w.p.truncateMiddle(entry.hint, w.uiSmall, regular, hw), rect(hx, y, hw, rowH), w.uiSmall, regular, w.pal.TextSecond)
					}

					w.c.HitWithOptions(id, row, entry.category+": "+entry.title, ui.HitOptions{
						Role:      ui.RoleOption,
						SkipFocus: true,
						Selected:  selected,
					})
					if w.c.Clicked(id) {
						idx := k
						w.after(func() {
							sel = idx
							w.submitDialog()
						})
					}
				}
				w.c.Unclip()
				w.vbar(idPaletteScroll, inner, scroll, contentH)
			})
		},
	})
}

func (w *Window) collectPaletteEntries() []paletteEntry {
	var out []paletteEntry
	catGit := w.t(i18n.PaletteCatGit)
	catBranch := w.t(i18n.PaletteCatBranch)
	catWorktree := w.t(i18n.PaletteCatWorktree)
	catWorkspace := w.t(i18n.PaletteCatWorkspace)
	catView := w.t(i18n.PaletteCatView)
	catAI := w.t(i18n.PaletteCatAI)
	catPref := w.t(i18n.PaletteCatPreferences)
	catHelp := w.t(i18n.PaletteCatHelp)

	addCmd := func(cat, title, hint, kw string, act KeyAction, icon icons.Pair, run func()) {
		sc := ""
		if act != "" {
			sc = w.actionDisplay(act)
		}
		out = append(out, paletteEntry{
			kind:     paletteKindCommand,
			category: cat,
			title:    title,
			hint:     hint,
			keywords: kw,
			shortcut: sc,
			icon:     icon,
			run:      run,
		})
	}

	rs := w.repo()
	ro := w.readOnly()
	isSSH := rs != nil && rs.Repo.IsSSH()

	if rs != nil {
		// View & Search actions.
		addCmd(catView, w.t(i18n.ChromeMenuOpenFile), "", "quick open file search path", actQuickOpen, icons.Search, w.openQuickOpen)
		if w.ws.SupportsContentSearch() {
			addCmd(catView, w.t(i18n.SearchMenuFindInFiles), "", "grep search text content ripgrep", actFindInFiles, icons.Search, w.openFindInFiles)
		}
		addCmd(catView, w.t(i18n.KeymapActToggleProject), "", "project files explorer tree dock", actToggleProject, icons.Project, func() {
			w.toggleProject()
			w.Invalidate()
		})
		addCmd(catView, w.t(i18n.KeymapActToggleCommit), "", "commit changes staging panel dock", actToggleCommit, icons.Commit, func() {
			w.toggleCommit()
			w.Invalidate()
		})
		addCmd(catView, w.t(i18n.KeymapActToggleGit), "", "git log history graph console panel", actToggleGit, icons.Vcs, func() {
			w.toggleGitWindow()
			w.Invalidate()
		})
		addCmd(catView, w.t(i18n.KeymapActToggleTerminal), "", "terminal shell console pty ssh", actToggleTerminal, icons.Shell, w.toggleTerminal)
		if isSSH {
			if ro {
				addCmd(catGit, w.t(i18n.RemoteUnlockButton), w.remoteDisplayHost(), "ssh remote enable unlock writes", "", icons.Vcs, w.confirmEnableRemoteWrites)
			} else {
				addCmd(catGit, w.t(i18n.RemoteLockButton), w.remoteDisplayHost(), "ssh remote lock read-only", "", icons.Vcs, w.lockRemoteWrites)
			}
		}
		addCmd(catView, w.t(i18n.WorkspaceActionSplitProjectCommit), "", "split side by side project commit", "", icons.SideBySide, func() {
			w.setProjectCommitSplit(!w.projectCommitSplit(), false)
		})
		if t := w.ed.cur(); t != nil && t.src.Path != "" && !t.src.AdHoc && t.res != nil && t.res.New.Text {
			curPath, curCommit := t.src.Path, t.src.Commit
			addCmd(catView, w.t(i18n.CompareMenuClipboard), curPath, "compare clipboard diff", "", icons.Diff, func() {
				w.compareFileWithClipboard(curPath, curCommit)
			})
			if curCommit == "" {
				addCmd(catView, w.t(i18n.CompareMenuSelectForCompare), curPath, "compare two files select base", "", icons.Diff, func() {
					w.selectFileForCompare(curPath)
				})
				if marked := w.markedComparePath; marked != "" && marked != curPath {
					addCmd(catView, w.t(i18n.CompareMenuWithSelected, domain.FileName(marked)), curPath, "compare two files selected diff", "", icons.Diff, func() {
						w.compareTwoFiles(marked, curPath)
					})
				}
			}
		}
		addCmd(catGit, w.t(i18n.KeymapActRefresh), "", "refresh reload git status", actRefresh, icons.Refresh, w.ws.RefreshManually)

		// Git write & sync commands (respecting read-only and backend capabilities).
		if !ro {
			addCmd(catGit, w.t(i18n.KeymapActCommit), "", "commit message changes stage", actCommit, icons.Commit, w.focusCommit)
			staged, unstaged, untracked, _ := rs.Status.Counts()
			if unstaged+untracked > 0 && w.ws.Caps.Index {
				addCmd(catGit, w.t(i18n.PaletteStageAll), "", "stage all add index", "", icons.Add, w.stageAllVisible)
			}
			if staged > 0 && w.ws.Caps.Index {
				addCmd(catGit, w.t(i18n.PaletteUnstageAll), "", "unstage all reset index", "", icons.Hide, w.unstageAll)
			}
			if len(w.rollbackTargets()) > 0 {
				addCmd(catGit, w.t(i18n.KeymapActRollback), "", "rollback discard revert changes", actRollback, icons.Revert, w.openRollback)
			}
			if w.ws.Caps.SeparatePush && len(rs.Remotes) > 0 {
				addCmd(catGit, w.t(i18n.KeymapActFetch), "", "fetch remote", actFetch, icons.Fetch, func() { w.ws.Fetch(false) })
			}
			if len(rs.Remotes) > 0 {
				addCmd(catGit, w.t(i18n.KeymapActUpdateProject), "", "pull update merge rebase", actUpdateProject, icons.Update, w.openUpdate)
			}
			if w.ws.Caps.SeparatePush && rs.HasHead() {
				addCmd(catGit, w.t(i18n.KeymapActPush), "", "push publish remote", actPush, icons.Push, w.openPush)
			}
			if rs.HasHead() && w.canWriteBranches() {
				addCmd(catBranch, w.t(i18n.KeymapActNewBranch), rs.HeadLabel(), "new create branch", actNewBranch, icons.Add, func() {
					w.openNewBranch("", rs.HeadLabel())
				})
			}
			addCmd(catBranch, w.t(i18n.ChromeMenuCheckoutTagRev), "", "checkout tag commit revision detach", "", icons.BranchLabel, w.openCheckoutRevision)
			if w.ws.Caps.Stash != nil {
				if !rs.Status.Clean() {
					addCmd(catGit, w.t(i18n.WorkspaceActionStashChanges), "", "stash save push", "", icons.Shelve, w.openStashDialog)
				}
				addCmd(catView, w.t(i18n.PaletteOpenStash), "", "stash list panel", "", icons.Shelve, func() {
					w.openCommitTab(1)
				})
			}
			if !isSSH {
				shelfIdx := 1
				if w.ws.Caps.Stash != nil {
					shelfIdx = 2
				}
				addCmd(catView, w.t(i18n.PaletteOpenShelf), "", "shelf local patch panel", "", icons.Shelve, func() {
					w.openCommitTab(shelfIdx)
				})
			}
			if name := w.ws.UndoName(); name != "" && !w.ws.Busy() {
				addCmd(catGit, w.t(i18n.ChromeMenuUndoOperation, name), "", "undo revert last operation", "", icons.Undo, w.ws.Undo)
			}
		}

		// Worktrees, Submodules, Review Basket, AI Assistants.
		if w.ws.Caps.Worktrees != nil {
			addCmd(catWorktree, w.t(i18n.WorktreeTitle), "", "worktree cockpit parallel branches", "", icons.Project, w.openWorktrees)
		}
		if w.ws.Caps.Submodules != nil {
			addCmd(catGit, w.t(i18n.SubmoduleMenu), "", "submodules list manage", "", icons.Folder, w.openSubmodules)
		}
		if len(rs.ReviewNotes) > 0 {
			addCmd(catView, w.t(i18n.ReviewBasketButton, len(rs.ReviewNotes)), "", "review notes basket prompt copy", "", icons.Checked, w.openReviewBasketDialog)
		}
		if revDone, revTotal := w.ws.WorkingReviewProgress(); revTotal > 0 && revDone < revTotal {
			addCmd(catView, w.t(i18n.ReviewActionNextUnreviewed), strconv.Itoa(revDone)+"/"+strconv.Itoa(revTotal), "next unreviewed file diff", "", icons.Checked, func() {
				w.openNextUnreviewedWorkingFile("")
			})
		}
		if w.ws.Caps.HistoryWriter != nil && rs.HasHead() {
			addCmd(catAI, w.t(i18n.AIPRMenuGenerate), rs.HeadLabel(), "ai pull request description summary markdown", "", icons.Bot, func() {
				w.openPRDescriptionDialog(rs.CurrentBranch())
			})
		}
		if !ro && !rs.Status.Clean() && !w.cm.spotBusy {
			addCmd(catAI, w.t(i18n.AISpotCheckMenu), "", "ai pre-commit spot check review diff", "", icons.Problems, w.startAISpotCheck)
		}
	}

	// Multi-repo workspace & repository actions (available everywhere).
	addCmd(catWorkspace, w.t(i18n.ChromeMenuOpen), "", "open local repository folder", actOpenRepo, icons.Open, w.chooseRepoNow)
	addCmd(catWorkspace, w.t(i18n.ChromeMenuClone), "", "clone git repository url", "", icons.Download, w.openClone)
	addCmd(catWorkspace, w.t(i18n.ChromeMenuOpenRemote), "", "open ssh remote server repository", "", icons.Vcs, w.openRemote)
	addCmd(catWorkspace, w.t(i18n.ChromeMenuRepositories), "", "manage workspace repositories sync", "", icons.Project, w.openRepositories)
	if len(w.ws.Repositories) > 1 && !w.ws.Busy() {
		addCmd(catWorkspace, w.t(i18n.MultiSyncFetchAll), "", "fetch all workspace repositories batch", "", icons.Fetch, func() { w.ws.FetchAllRepositories(nil) })
		addCmd(catWorkspace, w.t(i18n.MultiSyncUpdateAll), "", "update pull all workspace repositories batch", "", icons.Update, func() { w.ws.UpdateAllWithConfiguredMode(nil) })
		addCmd(catWorkspace, w.t(i18n.MultiSyncPushAll), "", "push all workspace repositories batch", "", icons.Push, func() { w.openMultiPushDialog(false) })
	}
	if rs != nil {
		addCmd(catWorkspace, w.t(i18n.ChromeMenuCloseProject), rs.Repo.Name(), "close project welcome", "", icons.Close, w.closeProject)
	}

	// Preferences: Settings, Keymap, Theme, Language.
	addCmd(catPref, w.t(i18n.SettingsTitle), "", "settings preferences configuration", actSettings, icons.Settings, w.openSettings)
	addCmd(catPref, w.t(i18n.PaletteOpenKeymap), "", "keymap keyboard shortcuts bindings vscode intellij", "", icons.Settings, func() { w.openSettingsAt(3) })
	addCmd(catPref, w.t(i18n.PaletteThemeDark), "", "theme dark islands appearance", "", icons.Settings, func() { w.setPaletteTheme("dark") })
	addCmd(catPref, w.t(i18n.PaletteThemeLight), "", "theme light islands appearance", "", icons.Settings, func() { w.setPaletteTheme("light") })
	addCmd(catPref, w.t(i18n.PaletteThemeSystem), "", "theme system os auto appearance", "", icons.Settings, func() { w.setPaletteTheme("system") })
	addCmd(catPref, w.t(i18n.PaletteLangEnglish), "", "language english en locale", "", icons.Settings, func() { w.setPaletteLanguage("en") })
	addCmd(catPref, w.t(i18n.PaletteLangChinese), "", "language chinese zh-cn 简体中文 locale", "", icons.Settings, func() { w.setPaletteLanguage("zh-CN") })

	// Help & Diagnostics.
	addCmd(catHelp, w.t(i18n.HelpSaveDiagnostics), "", "diagnostics bundle zip logs", "", icons.Archive, w.saveDiagnostics)
	addCmd(catHelp, w.t(i18n.HelpReportProblem), "", "report problem record incident", "", icons.Problems, w.openReportProblem)
	addCmd(catHelp, w.t(i18n.AboutTitle), "", "about version credits", "", icons.Info, w.openAbout)

	// Dynamic Branches (@): checkout and log filter.
	if rs != nil {
		for _, ref := range rs.Refs {
			if ref.Kind != domain.RefLocal && ref.Kind != domain.RefRemote {
				continue
			}
			ref := ref
			name := ref.Short
			if name == "" || strings.HasSuffix(name, "/HEAD") {
				continue
			}
			if !ro && !ref.Current {
				out = append(out, paletteEntry{
					kind:     paletteKindBranch,
					category: catBranch,
					title:    w.t(i18n.PaletteCheckoutBranch, name),
					hint:     domain.ShortHash(ref.Target),
					keywords: "checkout switch branch " + name,
					icon:     icons.BranchLabel,
					run:      func() { w.checkoutBranch(ref) },
				})
			}
			out = append(out, paletteEntry{
				kind:     paletteKindBranch,
				category: catBranch,
				title:    w.t(i18n.PaletteFilterLogBranch, name),
				hint:     domain.ShortHash(ref.Target),
				keywords: "filter log history branch " + name,
				icon:     icons.History,
				run: func() {
					w.gitOpen = true
					w.termOpen = false
					w.gitTab = 0
					w.lg.brSel = ref.Name
					w.setFilter(func(f *vapp.LogFilter) { f.Branch = name })
				},
			})
		}

		// Dynamic Worktrees (/).
		for _, wt := range rs.Worktrees {
			if wt.Bare || rs.IsCurrentWorktree(wt) || !w.openableWorktree(wt) {
				continue
			}
			wt := wt
			label := wt.Branch
			if label == "" {
				label = repoRootName(wt.Path)
			}
			out = append(out, paletteEntry{
				kind:     paletteKindWorktree,
				category: catWorktree,
				title:    w.t(i18n.PaletteOpenWorktree, label),
				hint:     repoRootLabel(wt.Path),
				keywords: "worktree switch open " + label + " " + wt.Path,
				icon:     icons.Project,
				run:      func() { w.openRepo(wt.Path) },
			})
		}
	}

	// Dynamic Repositories (/) from workspace catalog and recent list.
	curRoot := ""
	if rs != nil {
		curRoot = rs.Repo.Root
	}
	seenRepos := map[string]bool{}
	if curRoot != "" {
		seenRepos[curRoot] = true
	}
	addRepoEntry := func(path string) {
		if path == "" || seenRepos[path] {
			return
		}
		seenRepos[path] = true
		name := repoRootName(path)
		hint := repoRootLabel(path)
		out = append(out, paletteEntry{
			kind:     paletteKindRepo,
			category: catWorkspace,
			title:    w.t(i18n.PaletteSwitchRepo, name),
			hint:     hint,
			keywords: "repository project switch open " + name + " " + path,
			icon:     icons.Project,
			run:      func() { w.openRepo(path) },
		})
	}
	for _, repo := range w.ws.Repositories {
		addRepoEntry(repo.Root)
	}
	if w.ws.Settings != nil {
		for _, rec := range w.ws.Settings.Recent {
			addRepoEntry(rec.Path)
		}
	}
	return out
}

func (w *Window) openCommitTab(tab int) {
	w.commitOpen = true
	w.lastLeftProject = false
	if !w.projectCommitSplit() {
		w.projectOpen = false
	}
	w.commitTab = tab
	w.Invalidate()
}

func (w *Window) setPaletteTheme(theme string) {
	if w.ws == nil || w.ws.Settings == nil {
		return
	}
	w.ws.Settings.Theme = theme
	if w.windows != nil {
		for _, win := range w.windows.windows {
			win.applyTheme()
			win.Invalidate()
		}
	} else {
		w.applyTheme()
		w.Invalidate()
	}
	w.saveSettings()
}

func (w *Window) setPaletteLanguage(lang string) {
	if w.ws == nil || w.ws.Settings == nil {
		return
	}
	w.ws.Settings.Language = lang
	if w.windows != nil {
		for _, win := range w.windows.windows {
			win.applyLanguage()
			win.Invalidate()
		}
	} else {
		w.applyLanguage()
		w.Invalidate()
	}
	w.saveSettings()
}

// filterPaletteEntries applies optional prefix scoping (>, @, /) and multi-term
// fuzzy ranking across title, category, hint, and keywords.
func filterPaletteEntries(entries []paletteEntry, rawQuery string) []int {
	q := strings.TrimSpace(rawQuery)
	mode := byte(0)
	if len(q) > 0 && (q[0] == '>' || q[0] == '@' || q[0] == '/') {
		mode = q[0]
		q = strings.TrimSpace(q[1:])
	}
	matchesMode := func(k paletteKind) bool {
		switch mode {
		case '>':
			return k == paletteKindCommand
		case '@':
			return k == paletteKindBranch
		case '/':
			return k == paletteKindRepo || k == paletteKindWorktree
		default:
			return true
		}
	}

	if q == "" {
		out := make([]int, 0, len(entries))
		for i, e := range entries {
			if matchesMode(e.kind) {
				out = append(out, i)
			}
		}
		return out
	}

	tokens := strings.Fields(strings.ToLower(q))
	var scored []scoredPaletteEntry
	for i, e := range entries {
		if !matchesMode(e.kind) {
			continue
		}
		total := 0
		matchedAll := true
		titleLow := strings.ToLower(e.title)
		haystack := strings.ToLower(e.category + " " + e.title + " " + e.hint + " " + e.keywords)
		for _, tok := range tokens {
			s, ok := paletteTokenScore(tok, titleLow, haystack)
			if !ok {
				matchedAll = false
				break
			}
			total += s
		}
		if !matchedAll {
			continue
		}
		// Slight priority to primary commands when query scores tie.
		if e.kind == paletteKindCommand {
			total += 5
		}
		scored = append(scored, scoredPaletteEntry{index: i, score: total})
	}
	slices.SortStableFunc(scored, func(a, b scoredPaletteEntry) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		return cmp.Compare(a.index, b.index)
	})
	out := make([]int, len(scored))
	for i, s := range scored {
		out[i] = s.index
	}
	return out
}

func paletteTokenScore(tok, titleLow, haystack string) (int, bool) {
	if tok == "" {
		return 0, true
	}
	if titleLow == tok {
		return 200, true
	}
	if strings.HasPrefix(titleLow, tok) {
		return 150, true
	}
	if idx := strings.Index(titleLow, tok); idx >= 0 {
		bonus := 110
		if idx > 0 && isWordBoundary(rune(titleLow[idx-1])) {
			bonus = 130
		}
		return bonus - min(idx, 30), true
	}
	if idx := strings.Index(haystack, tok); idx >= 0 {
		return 80 - min(idx, 30), true
	}
	// Ordered subsequence match on titleLow (fuzzy initials / abbreviation).
	if s, ok := subsequenceScore(tok, titleLow); ok {
		return s, true
	}
	return 0, false
}

func subsequenceScore(needle, target string) (int, bool) {
	nr := []rune(needle)
	tr := []rune(target)
	if len(nr) == 0 || len(nr) > len(tr) {
		return 0, false
	}
	ni := 0
	score := 30
	prevMatch := -2
	for ti, r := range tr {
		if r != nr[ni] {
			continue
		}
		if ti == 0 || isWordBoundary(tr[ti-1]) {
			score += 12
		} else if ti == prevMatch+1 {
			score += 8
		} else {
			score -= 1
		}
		prevMatch = ti
		ni++
		if ni == len(nr) {
			return max(1, score), true
		}
	}
	return 0, false
}

func isWordBoundary(r rune) bool {
	return unicode.IsSpace(r) || r == ':' || r == '/' || r == '-' || r == '_' || r == '.' || r == '('
}
