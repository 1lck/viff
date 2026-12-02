package viffui

import "github.com/vivaui/viva/ui"

// Every clickable thing has a stable identity in one tree.
var (
	tree = ui.Tree{}

	fChrome  = tree.Feature("chrome")
	fCommit  = tree.Feature("commit")
	fEditor  = tree.Feature("editor")
	fDiff    = tree.Feature("diff")
	fLog     = tree.Feature("log")
	fPopup   = tree.Feature("popup")
	fDialog  = tree.Feature("dialog")
	fNotify  = tree.Feature("notify")
	fWelcome = tree.Feature("welcome")
	fTerm    = tree.Feature("terminal")

	// Chrome.
	idProjectWidget   = tree.ID(fChrome, "project-widget")
	idBranchWidget    = tree.ID(fChrome, "branch-widget")
	idTbUpdate        = tree.ID(fChrome, "update")
	idTbCommit        = tree.ID(fChrome, "commit")
	idTbPush          = tree.ID(fChrome, "push")
	idTbFetch         = tree.ID(fChrome, "fetch")
	idTbSearch        = tree.ID(fChrome, "search")
	idTbSettings      = tree.ID(fChrome, "settings")
	idTbHelp          = tree.ID(fChrome, "help")
	idStripeProject   = tree.ID(fChrome, "stripe-project")
	idStripeCommit    = tree.ID(fChrome, "stripe-commit")
	idStripeGit       = tree.ID(fChrome, "stripe-git")
	idStripeNotify    = tree.ID(fChrome, "stripe-notifications")
	idStripeTerm      = tree.ID(fChrome, "stripe-terminal")
	idStatusBranch    = tree.ID(fChrome, "status-branch")
	idStatusTask      = tree.ID(fChrome, "status-task")
	idStatusCancel    = tree.ID(fChrome, "status-cancel")
	idStatusRecording = tree.ID(fChrome, "status-recording")
	idStatusLFS       = tree.ID(fChrome, "status-lfs")
	idStatusRemote    = tree.ID(fChrome, "status-remote")
	idStatusRepo      = tree.ID(fChrome, "status-repo")
	idSplitProject    = tree.ID(fChrome, "split-project")
	idSplitCommit     = tree.ID(fChrome, "split-commit")
	idSplitGit        = tree.ID(fChrome, "split-git")
	idSplitTerminal   = tree.ID(fChrome, "split-terminal")
	idSplitBranches   = tree.ID(fChrome, "split-branches")
	idSplitDetails    = tree.ID(fChrome, "split-details")
	idSplitMessage    = tree.ID(fChrome, "split-message")
	idSplitDetailMsg  = tree.ID(fChrome, "split-detail-message")
	idHideCommit      = tree.ID(fChrome, "hide-commit")
	idHideGit         = tree.ID(fChrome, "hide-git")
	idOptCommit       = tree.ID(fChrome, "options-commit")
	idOptGit          = tree.ID(fChrome, "options-git")
	idTooltipLayer    = tree.ID(fChrome, "tooltip")
	idBanner          = tree.Sub(fChrome, tree.Name("banner"))

	// Terminal tool window. The visible grid carries one ID per tab, so a tab
	// switch moves the keyboard to a grid Viva has not seen focused before. A
	// window with more than one shell also shows a tab strip above the grid:
	// one tab per terminal, each with its own close button.
	scTermScreen      = tree.Sub(fTerm, tree.Name("screen"))
	idTerminalClear   = tree.ID(fTerm, "clear")
	idTerminalRestart = tree.ID(fTerm, "restart")
	idTerminalRetry   = tree.ID(fTerm, "retry")
	idTerminalHide    = tree.ID(fTerm, "hide")
	idTerminalNew     = tree.ID(fTerm, "new")
	idTerminalScroll  = tree.ID(fTerm, "scrollbar")
	scTermTabs        = tree.Sub(fTerm, tree.Name("tabs"))
	scTermClose       = tree.Sub(fTerm, tree.Name("tab-close"))

	// Commit tool window.
	idChangesList       = tree.ID(fCommit, "changes")
	scChangeRows        = tree.Sub(fCommit, tree.Name("rows"))
	scChangeChecks      = tree.Sub(fCommit, tree.Name("checks"))
	scChangeToggle      = tree.Sub(fCommit, tree.Name("toggle"))
	scChangeAction      = tree.Sub(fCommit, tree.Name("row-action"))
	idCmRefresh         = tree.ID(fCommit, "refresh")
	idCmRollback        = tree.ID(fCommit, "rollback")
	idCmDiff            = tree.ID(fCommit, "show-diff")
	idCmStage           = tree.ID(fCommit, "stage-all")
	idCmStageSelected   = tree.ID(fCommit, "stage-selected")
	idCmUnstage         = tree.ID(fCommit, "unstage-all")
	idCmExpand          = tree.ID(fCommit, "expand")
	idCmCollapse        = tree.ID(fCommit, "collapse")
	idCmGroup           = tree.ID(fCommit, "group")
	idCmStash           = tree.ID(fCommit, "stash")
	idCmMessage         = tree.ID(fCommit, "message")
	idCmAmend           = tree.ID(fCommit, "amend")
	idCmOptions         = tree.ID(fCommit, "commit-options")
	idCmOptionsDropdown = tree.ID(fCommit, "commit-options-dropdown")
	idCmAI              = tree.ID(fCommit, "commit-ai")
	idAIFetchModels     = tree.ID(fCommit, "ai-fetch-models")
	idAIEye             = tree.ID(fCommit, "ai-eye")
	idCmCommit          = tree.ID(fCommit, "commit-button")
	idCmCommitPush      = tree.ID(fCommit, "commit-push-button")
	idCmLFSCopy         = tree.ID(fCommit, "lfs-copy-install")
	idCmContinue        = tree.ID(fCommit, "continue")
	idCmAbort           = tree.ID(fCommit, "abort")
	idCmSkip            = tree.ID(fCommit, "skip")
	idCmEmptyCommit     = tree.ID(fCommit, "empty")

	// Editor and diff.
	scTabs         = tree.Sub(fEditor, tree.Name("tabs"))
	scTabClose     = tree.Sub(fEditor, tree.Name("tab-close"))
	idEditorEmpty  = tree.ID(fEditor, "empty")
	idDiffLeft     = tree.ID(fDiff, "left")
	idDiffRight    = tree.ID(fDiff, "right")
	idDiffDivider  = tree.ID(fDiff, "divider")
	idDiffResize   = tree.ID(fDiff, "resize-panes")
	idDiffPrev     = tree.ID(fDiff, "prev")
	idDiffNext     = tree.ID(fDiff, "next")
	idDiffMode     = tree.ID(fDiff, "mode")
	idDiffWS       = tree.ID(fDiff, "whitespace")
	idDiffWords    = tree.ID(fDiff, "words")
	idDiffSync     = tree.ID(fDiff, "sync")
	idDiffCollapse = tree.ID(fDiff, "collapse")
	// Fold rows are drawn one per unchanged stretch; each pane and the unified
	// viewer own a scope so the same fold can be hit in every projection.
	scDiffFoldLeft    = tree.Sub(fDiff, tree.Name("fold-left"))
	scDiffFoldRight   = tree.Sub(fDiff, tree.Name("fold-right"))
	scDiffFoldUnified = tree.Sub(fDiff, tree.Name("fold-unified"))
	// The right edge of the diff: the change ruler (which doubles as the
	// scroll bar) and the optional code map in the file viewer.
	idDiffMarks       = tree.ID(fDiff, "change-marks")
	idDiffCodemap     = tree.ID(fDiff, "codemap")
	idDiffMarksBtn    = tree.ID(fDiff, "change-marks-toggle")
	idDiffOpen        = tree.ID(fDiff, "open-file")
	idDiffJumpSource  = tree.ID(fDiff, "jump-source")
	idDiffSettings    = tree.ID(fDiff, "settings")
	idDiffStageFile   = tree.ID(fDiff, "stage-file")
	idDiffScrollL     = tree.ID(fDiff, "scroll-left")
	idDiffScrollR     = tree.ID(fDiff, "scroll-right")
	idDiffScrollX     = tree.ID(fDiff, "scroll-bottom")
	idFileAnnotate    = tree.ID(fDiff, "annotate")
	idFileHistory     = tree.ID(fDiff, "file-history")
	idFileCodemap     = tree.ID(fDiff, "file-codemap")
	idFileEdit        = tree.ID(fDiff, "file-edit")
	idFileSave        = tree.ID(fDiff, "file-save")
	idFileRevert      = tree.ID(fDiff, "file-revert")
	idFileDone        = tree.ID(fDiff, "file-done")
	idAnnotations     = tree.ID(fDiff, "annotations")
	scDiffBlockA      = tree.Sub(fDiff, tree.Name("block-a"))
	scDiffBlockB      = tree.Sub(fDiff, tree.Name("block-b"))
	scDiffLineSel     = tree.Sub(fDiff, tree.Name("line-select"))
	idDiffSearch      = tree.ID(fDiff, "search")
	idDiffSearchNext  = tree.ID(fDiff, "search-next")
	idDiffSearchPrev  = tree.ID(fDiff, "search-prev")
	idDiffSearchClose = tree.ID(fDiff, "search-close")
	scConflictNav     = tree.Sub(fDiff, tree.Name("conflict-nav"))
	idConflictCopy    = tree.ID(fDiff, "conflict-copy")
	idConflictOpen    = tree.ID(fDiff, "conflict-open")
	idConflictStage   = tree.ID(fDiff, "conflict-stage")
	scConflictTab     = tree.Sub(fDiff, tree.Name("conflict-tab"))

	// Git tool window.
	scGitTabs       = tree.Sub(fLog, tree.Name("tabs"))
	idLogTable      = tree.ID(fLog, "table")
	scLogRows       = tree.Sub(fLog, tree.Name("rows"))
	idLogSearch     = tree.ID(fLog, "search")
	idLogBranchF    = tree.ID(fLog, "filter-branch")
	idLogUserF      = tree.ID(fLog, "filter-user")
	idLogDateF      = tree.ID(fLog, "filter-date")
	idLogPathF      = tree.ID(fLog, "filter-path")
	idLogClearF     = tree.ID(fLog, "filter-clear")
	idLogRefresh    = tree.ID(fLog, "refresh")
	idLogFetch      = tree.ID(fLog, "fetch")
	idBranchesTree  = tree.ID(fLog, "branches")
	scBranchRows    = tree.Sub(fLog, tree.Name("branch-rows"))
	idBrNew         = tree.ID(fLog, "branch-new")
	idBrFetch       = tree.ID(fLog, "branch-fetch")
	idBrSearch      = tree.ID(fLog, "branch-search")
	idDetailsFiles  = tree.ID(fLog, "details-files")
	scDetailRows    = tree.Sub(fLog, tree.Name("detail-rows"))
	idDetailsMsg    = tree.ID(fLog, "details-message")
	scDetailLinks   = tree.Sub(fLog, tree.Name("detail-links"))
	idConsole       = tree.ID(fLog, "console")
	idConsoleClear  = tree.ID(fLog, "console-clear")
	idConsoleCopy   = tree.ID(fLog, "console-copy")
	idConsoleSave   = tree.ID(fLog, "console-save")
	idStashList     = tree.ID(fLog, "stash-list")
	idRebaseList    = tree.ID(fDialog, "rebase-list")
	idRebaseMessage = tree.ID(fDialog, "rebase-message")
	scRebaseRows    = tree.Sub(fDialog, tree.Name("rebase-rows"))
	scRebaseActions = tree.Sub(fDialog, tree.Name("rebase-actions"))
	scStashRows     = tree.Sub(fLog, tree.Name("stash-rows"))
	scStashActions  = tree.Sub(fLog, tree.Name("stash-actions"))
	idReflogList    = tree.ID(fLog, "reflog")
	scReflogRows    = tree.Sub(fLog, tree.Name("reflog-rows"))
	scLogScrollbars = tree.Sub(fLog, tree.Name("scrollbars"))

	// Popups and menus.
	idPopupBackdrop = tree.ID(fPopup, "backdrop")
	idPopupPanel    = tree.ID(fPopup, "panel")
	idPopupSearch   = tree.ID(fPopup, "search")
	scPopupItems    = tree.Sub(fPopup, tree.Name("items"))
	scSubItems      = tree.Sub(fPopup, tree.Name("sub-items"))
	idSubPanel      = tree.ID(fPopup, "sub-panel")
	scPopupStar     = tree.Sub(fPopup, tree.Name("star"))
	scPopupSwitch   = tree.Sub(fPopup, tree.Name("switch"))
	scPopupButtons  = tree.Sub(fPopup, tree.Name("buttons"))

	// The Report a Problem dialog's description field.
	idReportProblemText = tree.ID(fDialog, "problem-description")
	// The commit message rules editor's text area.
	idPromptRuleText = tree.ID(fDialog, "prompt-rule-text")

	// Dialogs.
	idDialogScrim  = tree.ID(fDialog, "scrim")
	idDialogPanel  = tree.ID(fDialog, "panel")
	idDialogOK     = tree.ID(fDialog, "ok")
	idDialogCancel = tree.ID(fDialog, "cancel")
	idDialogExtra  = tree.ID(fDialog, "extra")
	idDialogClose  = tree.ID(fDialog, "close")
	idDialogBar    = tree.ID(fDialog, "body-scroll")
	scDialogFields = tree.Sub(fDialog, tree.Name("fields"))
	scDialogChecks = tree.Sub(fDialog, tree.Name("checks"))
	scDialogRadios = tree.Sub(fDialog, tree.Name("radios"))
	scDialogRows   = tree.Sub(fDialog, tree.Name("rows"))
	scDialogCombos = tree.Sub(fDialog, tree.Name("combos"))
	scDialogLinks  = tree.Sub(fDialog, tree.Name("links"))
	scDialogTabs   = tree.Sub(fDialog, tree.Name("tabs"))
	scDialogGroups = tree.Sub(fDialog, tree.Name("groups"))

	idSettingsRipgrepBrowse   = tree.ID(fDialog, "settings-ripgrep-browse")
	idSettingsRipgrepDownload = tree.ID(fDialog, "settings-ripgrep-download")
	// The New Worktree dialog chooses an existing branch from a list inside
	// the dialog, not a popup: a popup opened from a dialog is painted but
	// cannot be clicked through the focus trap (0012).
	idDialogBranchList = tree.ID(fDialog, "branch-list")
	scDialogBranchRows = tree.Sub(fDialog, tree.Name("branch-rows"))
	scDialogBranchBar  = tree.Sub(fDialog, tree.Name("branch-scroll"))
	idDialogList       = tree.ID(fDialog, "list")
	idAskpassEye       = tree.ID(fDialog, "askpass-eye")

	// Worktrees dialog.
	idWorktreeNew    = tree.ID(fDialog, "worktree-new")
	idWorktreeOpen   = tree.ID(fDialog, "worktree-open")
	idWorktreeCopy   = tree.ID(fDialog, "worktree-copy")
	idWorktreeDelete = tree.ID(fDialog, "worktree-delete")
	scWorktreeRows   = tree.Sub(fDialog, tree.Name("worktree-rows"))
	scWorktreeBar    = tree.Sub(fDialog, tree.Name("worktree-scroll"))

	// Notifications.
	scNoticeClose   = tree.Sub(fNotify, tree.Name("close"))
	scNoticeAction  = tree.Sub(fNotify, tree.Name("action"))
	scNoticeBalloon = tree.Sub(fNotify, tree.Name("balloon"))
	scNoticeExpand  = tree.Sub(fNotify, tree.Name("expand"))

	// Welcome screen.
	idWelOpen   = tree.ID(fWelcome, "open")
	idWelClone  = tree.ID(fWelcome, "clone")
	idWelRemote = tree.ID(fWelcome, "remote")
	idWelInit   = tree.ID(fWelcome, "init")
	idWelSearch = tree.ID(fWelcome, "search")
	idWelScope  = tree.ID(fWelcome, "search-scope")
	idWelList   = tree.ID(fWelcome, "list")
	scWelRecent = tree.Sub(fWelcome, tree.Name("recent"))
	scWelRemove = tree.Sub(fWelcome, tree.Name("remove"))
	scWelNav    = tree.Sub(fWelcome, tree.Name("nav"))
	idWelTheme  = tree.ID(fWelcome, "theme")

	// Commit comparison dialog.
	idCompareScroll = tree.ID(fDialog, "compare-scroll")
)

// Editing history from the log.
var (
	idLogEditMessage = tree.ID(fDialog, "log-edit-message")
)

// Project tool window: the working tree's files, read-only.
var (
	fProject = tree.Feature("project")

	idProjectFilter   = tree.ID(fProject, "filter")
	idProjectList     = tree.ID(fProject, "list")
	scProjectRows     = tree.Sub(fProject, tree.Name("rows"))
	idProjectBar      = tree.ID(fProject, "scroll")
	idProjectRefresh  = tree.ID(fProject, "refresh")
	idProjectMenu     = tree.ID(fProject, "options")
	idProjectQuick    = tree.ID(fProject, "quick-open")
	idProjectCollapse = tree.ID(fProject, "collapse-all")
	idProjectExpand   = tree.ID(fProject, "expand-all")
	idProjectHide     = tree.ID(fProject, "hide")
)

// Quick Open dialog.
var (
	fQuickOpen = tree.Feature("quick-open")

	idQuickInput     = tree.ID(fQuickOpen, "input")
	idSearchInput    = tree.ID(fQuickOpen, "content-input")
	idSearchSettings = tree.ID(fQuickOpen, "settings")
	scQuickRows      = tree.Sub(fQuickOpen, tree.Name("rows"))
	idQuickBar       = tree.ID(fQuickOpen, "scroll")
)

// Text selection in the read-only viewer and the diff panes. The file view and
// the unified view use idDiffText; side-by-side keeps one ID per pane, so the
// new pane does not swallow the old pane's hit region.
var (
	idDiffText    = tree.ID(fDiff, "text")
	idDiffTextOld = tree.ID(fDiff, "text-old")
)
