package i18n

const (
	ReviewBadgeLabel           = Key("review.badgeLabel")
	ReviewProgressLabel        = Key("review.progressLabel")
	ReviewMenuMarkReviewed     = Key("review.menu.markReviewed")
	ReviewMenuMarkUnreviewed   = Key("review.menu.markUnreviewed")
	ReviewMenuClearReviewed    = Key("review.menu.clearReviewed")
	ReviewActionToggleReviewed = Key("review.action.toggleReviewed")
	ReviewActionNextUnreviewed = Key("review.action.nextUnreviewed")
	ReviewMenuAddNote          = Key("review.menu.addNote")
	ReviewActionAddNote        = Key("review.action.addNote")
	ReviewBasketButton         = Key("review.basket.button")
	ReviewBasketTip            = Key("review.basket.tip")
	ReviewAddNoteTitle         = Key("review.addNote.title")
	ReviewAddNoteCommentLabel  = Key("review.addNote.commentLabel")
	ReviewAddNotePlaceholder   = Key("review.addNote.placeholder")
	ReviewAddNoteOK            = Key("review.addNote.ok")
	ReviewBasketTitle          = Key("review.basket.title")
	ReviewBasketCopyOK         = Key("review.basket.copyOK")
	ReviewBasketClearAll       = Key("review.basket.clearAll")
	ReviewBasketDeleteNote     = Key("review.basket.deleteNote")
	ReviewBasketEmpty          = Key("review.basket.empty")
	ReviewBasketHint           = Key("review.basket.hint")
	ReviewNoticeNoteAdded      = Key("review.notice.noteAdded")
	ReviewNoticePromptCopied   = Key("review.notice.promptCopied")
	ReviewNoticeAllReviewed    = Key("review.notice.allReviewed")
)

func init() {
	register(EN, map[Key]string{
		ReviewBadgeLabel:           "Reviewed",
		ReviewProgressLabel:        "Reviewed %d/%d",
		ReviewMenuMarkReviewed:     "Mark as Reviewed",
		ReviewMenuMarkUnreviewed:   "Mark as Unreviewed",
		ReviewMenuClearReviewed:    "Clear All Reviewed Marks",
		ReviewActionToggleReviewed: "Mark File as Reviewed",
		ReviewActionNextUnreviewed: "Next Unreviewed File",
		ReviewMenuAddNote:          "Add Review Note…",
		ReviewActionAddNote:        "Add Review Note…",
		ReviewBasketButton:         "Notes (%d)",
		ReviewBasketTip:            "Open Review Notes Basket and Copy AI Prompt",
		ReviewAddNoteTitle:         "Add Review Note — %s : L%d–L%d",
		ReviewAddNoteCommentLabel:  "Review feedback",
		ReviewAddNotePlaceholder:   "Describe what should be changed or checked…",
		ReviewAddNoteOK:            "Add Note",
		ReviewBasketTitle:          "Review Notes (%d)",
		ReviewBasketCopyOK:         "Copy Review Prompt",
		ReviewBasketClearAll:       "Clear All",
		ReviewBasketDeleteNote:     "Remove Selected Note",
		ReviewBasketEmpty:          "No review notes in this session",
		ReviewBasketHint:           "Select diff lines and choose Add Review Note…, then copy a structured Markdown prompt for external AI tools.",
		ReviewNoticeNoteAdded:      "Added review note",
		ReviewNoticePromptCopied:   "Copied review prompt to clipboard",
		ReviewNoticeAllReviewed:    "All changed files are reviewed",
	})
	register(ZHCN, map[Key]string{
		ReviewBadgeLabel:           "已审阅",
		ReviewProgressLabel:        "已审 %d/%d",
		ReviewMenuMarkReviewed:     "标记为已审阅",
		ReviewMenuMarkUnreviewed:   "取消已审阅标记",
		ReviewMenuClearReviewed:    "清除全部已审阅标记",
		ReviewActionToggleReviewed: "切换文件已审阅状态",
		ReviewActionNextUnreviewed: "下一个未审阅文件",
		ReviewMenuAddNote:          "添加审查批注…",
		ReviewActionAddNote:        "添加审查批注…",
		ReviewBasketButton:         "批注 (%d)",
		ReviewBasketTip:            "打开审查批注篮并复制 AI 提示词",
		ReviewAddNoteTitle:         "添加审查批注 — %s : L%d–L%d",
		ReviewAddNoteCommentLabel:  "审查意见",
		ReviewAddNotePlaceholder:   "输入需要修改或核实的问题说明…",
		ReviewAddNoteOK:            "添加批注",
		ReviewBasketTitle:          "审查批注篮 (%d)",
		ReviewBasketCopyOK:         "复制审查提示词",
		ReviewBasketClearAll:       "清空全部",
		ReviewBasketDeleteNote:     "移除所选批注",
		ReviewBasketEmpty:          "当前会话暂无审查批注",
		ReviewBasketHint:           "在差异或源码中选中行并选择「添加审查批注…」，可一键复制结构化 Markdown 提示词给外部 AI 工具。",
		ReviewNoticeNoteAdded:      "已添加审查批注",
		ReviewNoticePromptCopied:   "已复制审查提示词到剪贴板",
		ReviewNoticeAllReviewed:    "所有变更文件均已审阅完成",
	})
}
