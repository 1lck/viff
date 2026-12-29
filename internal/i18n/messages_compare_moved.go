package i18n

const (
	CompareMenuClipboard        = Key("compare.menu.clipboard")
	CompareMenuSelectForCompare = Key("compare.menu.select")
	CompareMenuWithSelected     = Key("compare.menu.withSelected")
	CompareLabelClipboard       = Key("compare.label.clipboard")
	CompareNoticeSelected       = Key("compare.notice.selected")
	CompareNoticeClipboardEmpty = Key("compare.notice.clipboardEmpty")
	DiffActionMovedBlocks       = Key("diff.action.movedBlocks")
	ConflictAcceptBase          = Key("conflict.accept.base")
	ConflictTipKeepBase         = Key("conflict.tip.keepBase")
	ConflictActionAutoResolve   = Key("conflict.action.autoResolve")
	ConflictTipAutoResolve      = Key("conflict.tip.autoResolve")
	ConflictNoticeAutoResolved  = Key("conflict.notice.autoResolved")
	ConflictNoticeNoDisjoint    = Key("conflict.notice.noDisjoint")
	ConflictNoticeBaseUnmapped  = Key("conflict.notice.baseUnmapped")
)

func init() {
	register(EN, map[Key]string{
		CompareMenuClipboard:        "Compare with Clipboard",
		CompareMenuSelectForCompare: "Select for Compare",
		CompareMenuWithSelected:     "Compare with %q",
		CompareLabelClipboard:       "Clipboard",
		CompareNoticeSelected:       "Selected %q for comparison — right-click another file to compare",
		CompareNoticeClipboardEmpty: "Clipboard is empty",
		DiffActionMovedBlocks:       "Highlight Moved Blocks",
		ConflictAcceptBase:          "Base",
		ConflictTipKeepBase:         "Reset this block to the common ancestor (Base)",
		ConflictActionAutoResolve:   "Auto-Resolve",
		ConflictTipAutoResolve:      "Automatically merge blocks where Ours and Theirs modify disjoint Base lines",
		ConflictNoticeAutoResolved:  "Auto-resolved %d non-overlapping conflict block(s)",
		ConflictNoticeNoDisjoint:    "All remaining conflict blocks modify overlapping Base lines",
		ConflictNoticeBaseUnmapped:  "Cannot determine exact Base lines for this block because adjacent edits were hoisted outside the conflict markers",
	})
	register(ZHCN, map[Key]string{
		CompareMenuClipboard:        "与剪贴板对比",
		CompareMenuSelectForCompare: "选为对比基准",
		CompareMenuWithSelected:     "与 %q 对比",
		CompareLabelClipboard:       "剪贴板",
		CompareNoticeSelected:       "已将 %q 选为对比基准，右键另一个文件即可对比",
		CompareNoticeClipboardEmpty: "剪贴板为空",
		DiffActionMovedBlocks:       "高亮移动的代码块",
		ConflictAcceptBase:          "共同祖先（Base）",
		ConflictTipKeepBase:         "将此冲突块还原为共同祖先（Base）内容",
		ConflictActionAutoResolve:   "自动合并",
		ConflictTipAutoResolve:      "自动合并 Ours 与 Theirs 修改了不同 Base 行的无重叠冲突块",
		ConflictNoticeAutoResolved:  "已自动合并 %d 个无重叠冲突块",
		ConflictNoticeNoDisjoint:    "剩余冲突块均在同一 Base 行区间发生重叠，需手动抉择",
		ConflictNoticeBaseUnmapped:  "相邻改动已被合并到冲突标记之外，无法唯一定位该块的共同祖先（Base）行",
	})
}
