package i18n

const (
	LineHistoryCopySelection    = Key("linehistory.copySelection")
	LineHistoryMenuAction       = Key("linehistory.menuAction")
	LineHistoryToolbarTip       = Key("linehistory.toolbarTip")
	LineHistoryTitleSingle      = Key("linehistory.titleSingle")
	LineHistoryTitleRange       = Key("linehistory.titleRange")
	LineHistoryLoading          = Key("linehistory.loading")
	LineHistoryEmpty            = Key("linehistory.empty")
	LineHistoryShowInLog        = Key("linehistory.showInLog")
	LineHistoryOpenDiff         = Key("linehistory.openDiff")
	LineHistoryHint             = Key("linehistory.hint")
	LogSearchModeLabel          = Key("log.searchMode.label")
	LogSearchModeMessage        = Key("log.searchMode.message")
	LogSearchModePickaxeLiteral = Key("log.searchMode.pickaxeLiteral")
	LogSearchModePickaxeRegex   = Key("log.searchMode.pickaxeRegex")
	LogSearchModeChipLiteral    = Key("log.searchMode.chipLiteral")
	LogSearchModeChipRegex      = Key("log.searchMode.chipRegex")
	LogPlaceholderPickaxeS      = Key("log.placeholder.pickaxeS")
	LogPlaceholderPickaxeG      = Key("log.placeholder.pickaxeG")
)

func init() {
	register(EN, map[Key]string{
		LineHistoryCopySelection:    "Copy",
		LineHistoryMenuAction:       "Show History for Selection…",
		LineHistoryToolbarTip:       "Show History for Selection",
		LineHistoryTitleSingle:      "Line History — %s : L%d",
		LineHistoryTitleRange:       "Line History — %s : L%d–L%d",
		LineHistoryLoading:          "Tracing line history…",
		LineHistoryEmpty:            "No committed history found for the selected lines",
		LineHistoryShowInLog:        "Show in Log",
		LineHistoryOpenDiff:         "Open Commit Diff",
		LineHistoryHint:             "Select a commit to inspect its line-range patch, or double-click to reveal it in Log.",
		LogSearchModeLabel:          "Match",
		LogSearchModeMessage:        "Commit Message",
		LogSearchModePickaxeLiteral: "Diff Content (-S)",
		LogSearchModePickaxeRegex:   "Diff Regex (-G)",
		LogSearchModeChipLiteral:    "Diff (-S)",
		LogSearchModeChipRegex:      "Regex (-G)",
		LogPlaceholderPickaxeS:      "Added or removed text (-S)",
		LogPlaceholderPickaxeG:      "Changed line regex (-G)",
	})
	register(ZHCN, map[Key]string{
		LineHistoryCopySelection:    "复制",
		LineHistoryMenuAction:       "查看所选行的历史…",
		LineHistoryToolbarTip:       "查看所选行的历史",
		LineHistoryTitleSingle:      "行历史 — %s : L%d",
		LineHistoryTitleRange:       "行历史 — %s : L%d–L%d",
		LineHistoryLoading:          "正在追溯行历史…",
		LineHistoryEmpty:            "未找到所选行的已提交历史",
		LineHistoryShowInLog:        "在日志中显示",
		LineHistoryOpenDiff:         "打开提交差异",
		LineHistoryHint:             "选择一次提交查看该行区间的演化补丁，双击可在日志中定位该提交。",
		LogSearchModeLabel:          "匹配",
		LogSearchModeMessage:        "提交说明",
		LogSearchModePickaxeLiteral: "差异内容 (-S)",
		LogSearchModePickaxeRegex:   "差异正则 (-G)",
		LogSearchModeChipLiteral:    "差异 (-S)",
		LogSearchModeChipRegex:      "正则 (-G)",
		LogPlaceholderPickaxeS:      "新增或移除的文本 (-S)",
		LogPlaceholderPickaxeG:      "变更行正则 (-G)",
	})
}
