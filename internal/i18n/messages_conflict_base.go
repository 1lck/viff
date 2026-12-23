package i18n

// Message keys of the conflict viewer's toggleable Base (common ancestor) pane.
const (
	ConflictActionShowBase = Key("conflict.action.showBase")
	ConflictActionHideBase = Key("conflict.action.hideBase")
	ConflictLabelBase      = Key("conflict.label.base")
	ConflictLabelReadOnly  = Key("conflict.label.readOnly")
	ConflictTipShowBase    = Key("conflict.tip.showBase")
	ConflictTipNoBase      = Key("conflict.tip.noBase")
)

func init() {
	register(EN, map[Key]string{
		ConflictActionShowBase: "Show Base",
		ConflictActionHideBase: "Hide Base",
		ConflictLabelBase:      "Base (Common Ancestor)",
		ConflictLabelReadOnly:  "Read-only",
		ConflictTipShowBase:    "Toggle the read-only common ancestor (stage 1) pane",
		ConflictTipNoBase:      "No common ancestor (stage 1) is available for this conflict",
	})
	register(ZHCN, map[Key]string{
		ConflictActionShowBase: "显示 Base",
		ConflictActionHideBase: "隐藏 Base",
		ConflictLabelBase:      "Base（共同祖先）",
		ConflictLabelReadOnly:  "只读",
		ConflictTipShowBase:    "切换显示只读的共同祖先（stage 1）面板",
		ConflictTipNoBase:      "此冲突没有可用的共同祖先（stage 1）",
	})
}
