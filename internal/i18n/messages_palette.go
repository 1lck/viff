package i18n

const (
	PaletteMenuOpen        = Key("palette.menu.open")
	PaletteWelcomeButton   = Key("palette.welcome.button")
	PaletteTitle           = Key("palette.dialog.title")
	PalettePlaceholder     = Key("palette.search.placeholder")
	PaletteHintPrefixes    = Key("palette.search.hintPrefixes")
	PaletteRunButton       = Key("palette.button.run")
	PaletteEmptyNoMatches  = Key("palette.empty.noMatches")
	PaletteCatGit          = Key("palette.cat.git")
	PaletteCatBranch       = Key("palette.cat.branch")
	PaletteCatWorktree     = Key("palette.cat.worktree")
	PaletteCatWorkspace    = Key("palette.cat.workspace")
	PaletteCatView         = Key("palette.cat.view")
	PaletteCatAI           = Key("palette.cat.ai")
	PaletteCatPreferences  = Key("palette.cat.preferences")
	PaletteCatHelp         = Key("palette.cat.help")
	PaletteCheckoutBranch  = Key("palette.item.checkoutBranch")
	PaletteFilterLogBranch = Key("palette.item.filterLogBranch")
	PaletteOpenWorktree    = Key("palette.item.openWorktree")
	PaletteSwitchRepo      = Key("palette.item.switchRepo")
	PaletteStageAll        = Key("palette.item.stageAll")
	PaletteUnstageAll      = Key("palette.item.unstageAll")
	PaletteOpenStash       = Key("palette.item.openStash")
	PaletteOpenShelf       = Key("palette.item.openShelf")
	PaletteThemeDark       = Key("palette.item.themeDark")
	PaletteThemeLight      = Key("palette.item.themeLight")
	PaletteThemeSystem     = Key("palette.item.themeSystem")
	PaletteLangEnglish     = Key("palette.item.langEnglish")
	PaletteLangChinese     = Key("palette.item.langChinese")
	PaletteOpenKeymap      = Key("palette.item.openKeymap")

	SettingsTabKeymap           = Key("settings.tab.keymap")
	SettingsKeymapPresetLabel   = Key("settings.keymap.preset")
	SettingsKeymapPresetDefault = Key("settings.keymap.presetDefault")
	SettingsKeymapPresetVSCode  = Key("settings.keymap.presetVSCode")
	SettingsKeymapHint          = Key("settings.keymap.hint")
	SettingsKeymapRecord        = Key("settings.keymap.record")
	SettingsKeymapRecording     = Key("settings.keymap.recording")
	SettingsKeymapReset         = Key("settings.keymap.reset")
	SettingsKeymapResetAll      = Key("settings.keymap.resetAll")
	SettingsKeymapCustomized    = Key("settings.keymap.customized")
	SettingsKeymapConflict      = Key("settings.keymap.conflict")
	SettingsKeymapInvalidChord  = Key("settings.keymap.invalidChord")
	KeymapActCommandPalette     = Key("keymap.act.commandPalette")
	KeymapActSettings           = Key("keymap.act.settings")
	KeymapActOpenRepo           = Key("keymap.act.openRepo")
	KeymapActQuickOpen          = Key("keymap.act.quickOpen")
	KeymapActFindInFiles        = Key("keymap.act.findInFiles")
	KeymapActCommit             = Key("keymap.act.commit")
	KeymapActPush               = Key("keymap.act.push")
	KeymapActUpdateProject      = Key("keymap.act.updateProject")
	KeymapActFetch              = Key("keymap.act.fetch")
	KeymapActRefresh            = Key("keymap.act.refresh")
	KeymapActShowDiff           = Key("keymap.act.showDiff")
	KeymapActNewBranch          = Key("keymap.act.newBranch")
	KeymapActRollback           = Key("keymap.act.rollback")
	KeymapActToggleProject      = Key("keymap.act.toggleProject")
	KeymapActToggleCommit       = Key("keymap.act.toggleCommit")
	KeymapActToggleGit          = Key("keymap.act.toggleGit")
	KeymapActToggleTerminal     = Key("keymap.act.toggleTerminal")
)

func init() {
	register(EN, map[Key]string{
		PaletteMenuOpen:        "Command Palette…",
		PaletteWelcomeButton:   "Command Palette",
		PaletteTitle:           "Command Palette",
		PalettePlaceholder:     "Type a command, branch (@), or repository (/)…",
		PaletteHintPrefixes:    "Prefixes: > commands · @ branches · / repositories & worktrees",
		PaletteRunButton:       "Run",
		PaletteEmptyNoMatches:  "No matching commands, branches, or repositories",
		PaletteCatGit:          "Git",
		PaletteCatBranch:       "Branch",
		PaletteCatWorktree:     "Worktree",
		PaletteCatWorkspace:    "Workspace",
		PaletteCatView:         "View",
		PaletteCatAI:           "AI",
		PaletteCatPreferences:  "Preferences",
		PaletteCatHelp:         "Help",
		PaletteCheckoutBranch:  "Checkout Branch: %s",
		PaletteFilterLogBranch: "Filter Log by Branch: %s",
		PaletteOpenWorktree:    "Open Worktree: %s",
		PaletteSwitchRepo:      "Switch Repository: %s",
		PaletteStageAll:        "Stage All Changes",
		PaletteUnstageAll:      "Unstage All Changes",
		PaletteOpenStash:       "Show Stash Panel",
		PaletteOpenShelf:       "Show Local Shelf Panel",
		PaletteThemeDark:       "Theme: Switch to Islands Dark",
		PaletteThemeLight:      "Theme: Switch to Islands Light",
		PaletteThemeSystem:     "Theme: Sync with OS",
		PaletteLangEnglish:     "Language: Switch to English",
		PaletteLangChinese:     "Language: Switch to 简体中文",
		PaletteOpenKeymap:      "Preferences: Configure Keymap & Shortcuts…",

		SettingsTabKeymap:           "Keymap",
		SettingsKeymapPresetLabel:   "Keymap preset:",
		SettingsKeymapPresetDefault: "Default (IntelliJ)",
		SettingsKeymapPresetVSCode:  "VS Code",
		SettingsKeymapHint:          "Click Record and press a Cmd/Ctrl combination (or F1–F12). Press Esc to cancel or Backspace to reset.",
		SettingsKeymapRecord:        "Record",
		SettingsKeymapRecording:     "Press keys…",
		SettingsKeymapReset:         "Reset",
		SettingsKeymapResetAll:      "Reset Overrides",
		SettingsKeymapCustomized:    "custom",
		SettingsKeymapConflict:      "Duplicate shortcut: %s is assigned to multiple actions.",
		SettingsKeymapInvalidChord:  "Use Cmd/Ctrl with a key (or F1–F12); standard Copy/Paste/Undo/Save chords stay reserved.",
		KeymapActCommandPalette:     "Command Palette",
		KeymapActSettings:           "Open Settings",
		KeymapActOpenRepo:           "Open Repository",
		KeymapActQuickOpen:          "Quick Open File",
		KeymapActFindInFiles:        "Find in Files",
		KeymapActCommit:             "Focus Commit Panel",
		KeymapActPush:               "Push…",
		KeymapActUpdateProject:      "Update Project…",
		KeymapActFetch:              "Fetch All Remotes",
		KeymapActRefresh:            "Refresh Repository",
		KeymapActShowDiff:           "Show Diff",
		KeymapActNewBranch:          "New Branch…",
		KeymapActRollback:           "Rollback Changes…",
		KeymapActToggleProject:      "Toggle Project Panel",
		KeymapActToggleCommit:       "Toggle Commit Panel",
		KeymapActToggleGit:          "Toggle Git Log Panel",
		KeymapActToggleTerminal:     "Toggle Integrated Terminal",
	})
	register(ZHCN, map[Key]string{
		PaletteMenuOpen:        "命令面板…",
		PaletteWelcomeButton:   "命令面板",
		PaletteTitle:           "命令面板",
		PalettePlaceholder:     "输入命令、分支（@）或仓库（/）…",
		PaletteHintPrefixes:    "前缀筛选：> 命令 · @ 分支 · / 仓库与工作树",
		PaletteRunButton:       "执行",
		PaletteEmptyNoMatches:  "没有匹配的命令、分支或仓库",
		PaletteCatGit:          "Git",
		PaletteCatBranch:       "分支",
		PaletteCatWorktree:     "工作树",
		PaletteCatWorkspace:    "工作区",
		PaletteCatView:         "视图",
		PaletteCatAI:           "AI",
		PaletteCatPreferences:  "偏好设置",
		PaletteCatHelp:         "帮助",
		PaletteCheckoutBranch:  "检出分支：%s",
		PaletteFilterLogBranch: "按分支筛选日志：%s",
		PaletteOpenWorktree:    "打开工作树：%s",
		PaletteSwitchRepo:      "切换仓库：%s",
		PaletteStageAll:        "暂存全部更改",
		PaletteUnstageAll:      "取消暂存全部更改",
		PaletteOpenStash:       "打开储藏（Stash）面板",
		PaletteOpenShelf:       "打开本地暂存架（Shelf）面板",
		PaletteThemeDark:       "主题：切换到 Islands 深色",
		PaletteThemeLight:      "主题：切换到 Islands 浅色",
		PaletteThemeSystem:     "主题：跟随系统外观",
		PaletteLangEnglish:     "语言：切换到 English",
		PaletteLangChinese:     "语言：切换到简体中文",
		PaletteOpenKeymap:      "偏好设置：配置键位预设与快捷键…",

		SettingsTabKeymap:           "快捷键",
		SettingsKeymapPresetLabel:   "键位预设：",
		SettingsKeymapPresetDefault: "默认（IntelliJ）",
		SettingsKeymapPresetVSCode:  "VS Code",
		SettingsKeymapHint:          "点击「录制」后按下 Cmd/Ctrl 组合键（或 F1–F12）；按 Esc 取消录制，按退格键恢复预设。",
		SettingsKeymapRecord:        "录制",
		SettingsKeymapRecording:     "请按键…",
		SettingsKeymapReset:         "重置",
		SettingsKeymapResetAll:      "重置全部自定义",
		SettingsKeymapCustomized:    "自定义",
		SettingsKeymapConflict:      "快捷键冲突：%s 同时分配给了多个操作。",
		SettingsKeymapInvalidChord:  "请使用 Cmd/Ctrl 组合键（或 F1–F12）；复制/粘贴/撤销/保存等基础编辑键保持保留。",
		KeymapActCommandPalette:     "打开命令面板",
		KeymapActSettings:           "打开设置",
		KeymapActOpenRepo:           "打开仓库",
		KeymapActQuickOpen:          "快速打开文件",
		KeymapActFindInFiles:        "在文件中查找",
		KeymapActCommit:             "聚焦提交面板",
		KeymapActPush:               "推送…",
		KeymapActUpdateProject:      "更新项目…",
		KeymapActFetch:              "抓取全部远端",
		KeymapActRefresh:            "刷新当前仓库",
		KeymapActShowDiff:           "查看所选差异",
		KeymapActNewBranch:          "新建分支…",
		KeymapActRollback:           "回滚更改…",
		KeymapActToggleProject:      "切换项目面板",
		KeymapActToggleCommit:       "切换提交面板",
		KeymapActToggleGit:          "切换 Git 日志面板",
		KeymapActToggleTerminal:     "切换内置终端",
	})
}
