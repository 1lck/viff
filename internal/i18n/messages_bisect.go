package i18n

const (
	BisectMenuStart             = Key("bisect.menu.start")
	BisectMenuRange             = Key("bisect.menu.range")
	BisectMenuMarkGood          = Key("bisect.menu.markGood")
	BisectMenuMarkBad           = Key("bisect.menu.markBad")
	BisectMenuSkip              = Key("bisect.menu.skip")
	BisectMenuReset             = Key("bisect.menu.reset")
	BisectDialogTitle           = Key("bisect.dialog.title")
	BisectDialogOK              = Key("bisect.dialog.ok")
	BisectDialogBadField        = Key("bisect.dialog.badField")
	BisectDialogGoodField       = Key("bisect.dialog.goodField")
	BisectDialogGoodPlaceholder = Key("bisect.dialog.goodPlaceholder")
	BisectDialogHint            = Key("bisect.dialog.hint")
	BisectBannerFoundTitle      = Key("bisect.banner.foundTitle")
	BisectBannerWaiting         = Key("bisect.banner.waiting")
	BisectBannerTesting         = Key("bisect.banner.testing")
	BisectButtonGood            = Key("bisect.button.good")
	BisectButtonBad             = Key("bisect.button.bad")
	BisectButtonSkip            = Key("bisect.button.skip")
	BisectButtonReset           = Key("bisect.button.reset")
	BisectBadgeFirstBad         = Key("bisect.badge.firstBad")
	BisectBadgeBad              = Key("bisect.badge.bad")
	BisectBadgeGood             = Key("bisect.badge.good")
	BisectBadgeSkip             = Key("bisect.badge.skip")
	BisectNoticeStarted         = Key("bisect.notice.started")
	BisectNoticeFound           = Key("bisect.notice.found")
	BisectNoticeReset           = Key("bisect.notice.reset")
	BisectActionShowCulprit     = Key("bisect.action.showCulprit")
	FixupMenuCommitFixup        = Key("fixup.menu.commitFixup")
	FixupMenuCommitSquash       = Key("fixup.menu.commitSquash")
	FixupMenuAutosquashRebase   = Key("fixup.menu.autosquashRebase")
	FixupSquashDialogTitle      = Key("fixup.dialog.squashTitle")
	FixupSquashDialogOK         = Key("fixup.dialog.squashOK")
	FixupSquashDialogLabel      = Key("fixup.dialog.squashLabel")
	FixupSquashDialogHint       = Key("fixup.dialog.squashHint")
	FixupButtonAutosquash       = Key("fixup.button.autosquash")
	FixupTipAutosquash          = Key("fixup.tip.autosquash")
	FixupNoticeNothingMatches   = Key("fixup.notice.nothingMatches")
)

func init() {
	register(EN, map[Key]string{
		BisectMenuStart:             "Start Bisect…",
		BisectMenuRange:             "Bisect Range (Older Good → Newer Bad)",
		BisectMenuMarkGood:          "Bisect: Mark %s as Good",
		BisectMenuMarkBad:           "Bisect: Mark %s as Bad",
		BisectMenuSkip:              "Bisect: Skip %s",
		BisectMenuReset:             "Reset Bisect",
		BisectDialogTitle:           "Start Git Bisect",
		BisectDialogOK:              "Start Bisect",
		BisectDialogBadField:        "Bad commit:",
		BisectDialogGoodField:       "Good commit:",
		BisectDialogGoodPlaceholder: "Tag, branch, or hash (optional — can mark in Log later)",
		BisectDialogHint:            "Git checks out the midpoint commit between Good and Bad so you can test and mark each step until the first bad commit is isolated.",
		BisectBannerFoundTitle:      "First bad commit isolated: %s",
		BisectBannerWaiting:         "%d bad, %d good marked · right-click an older known-good commit in Log to start stepping",
		BisectBannerTesting:         "Testing %s · %d good, %d bad marked",
		BisectButtonGood:            "Good",
		BisectButtonBad:             "Bad",
		BisectButtonSkip:            "Skip",
		BisectButtonReset:           "Reset Bisect",
		BisectBadgeFirstBad:         "FIRST BAD",
		BisectBadgeBad:              "BAD",
		BisectBadgeGood:             "GOOD",
		BisectBadgeSkip:             "SKIP",
		BisectNoticeStarted:         "Bisect started",
		BisectNoticeFound:           "First bad commit: %s",
		BisectNoticeReset:           "Bisect reset",
		BisectActionShowCulprit:     "Select in Log",
		FixupMenuCommitFixup:        "Commit Changes as Fixup (%s)",
		FixupMenuCommitSquash:       "Commit Changes as Squash (%s)…",
		FixupMenuAutosquashRebase:   "Autosquash Rebase from Here…",
		FixupSquashDialogTitle:      "Commit Changes as Squash into %s",
		FixupSquashDialogOK:         "Commit Squash",
		FixupSquashDialogLabel:      "Optional extra squash message:",
		FixupSquashDialogHint:       "Creates a squash! commit targeting %q, ready to fold cleanly via Autosquash Rebase.",
		FixupButtonAutosquash:       "Autosquash",
		FixupTipAutosquash:          "Reorder fixup! and squash! commits onto their target commits",
		FixupNoticeNothingMatches:   "No fixup! or squash! commits in this range match an earlier commit",
	})
	register(ZHCN, map[Key]string{
		BisectMenuStart:             "开始二分排查（Bisect）…",
		BisectMenuRange:             "二分排查所选范围（旧提交正常 → 新提交异常）",
		BisectMenuMarkGood:          "Bisect：标记 %s 为正常（Good）",
		BisectMenuMarkBad:           "Bisect：标记 %s 为异常（Bad）",
		BisectMenuSkip:              "Bisect：跳过 %s（Skip）",
		BisectMenuReset:             "退出二分排查（Reset）",
		BisectDialogTitle:           "开始 Git 二分排查（Bisect）",
		BisectDialogOK:              "开始排查",
		BisectDialogBadField:        "异常提交（Bad）：",
		BisectDialogGoodField:       "正常提交（Good）：",
		BisectDialogGoodPlaceholder: "标签、分支或哈希（可选，也可稍后在日志中右键标记）",
		BisectDialogHint:            "Git 会自动检出正常与异常提交之间的中点提交，逐步标记 Good / Bad 即可定位引入回归的首个异常提交。",
		BisectBannerFoundTitle:      "已定位首个异常提交：%s",
		BisectBannerWaiting:         "已标记 %d 个异常、%d 个正常 · 请在日志中右键更早的已知正常提交标记为 Good",
		BisectBannerTesting:         "正在验证 %s · 已标记 %d 个正常、%d 个异常",
		BisectButtonGood:            "正常",
		BisectButtonBad:             "异常",
		BisectButtonSkip:            "跳过",
		BisectButtonReset:           "退出排查",
		BisectBadgeFirstBad:         "首个异常",
		BisectBadgeBad:              "异常",
		BisectBadgeGood:             "正常",
		BisectBadgeSkip:             "跳过",
		BisectNoticeStarted:         "已启动二分排查",
		BisectNoticeFound:           "已定位首个异常提交：%s",
		BisectNoticeReset:           "已退出二分排查",
		BisectActionShowCulprit:     "在日志中查看",
		FixupMenuCommitFixup:        "提交当前更改为 Fixup（%s）",
		FixupMenuCommitSquash:       "提交当前更改为 Squash（%s）…",
		FixupMenuAutosquashRebase:   "从此处自动整理变基（Autosquash）…",
		FixupSquashDialogTitle:      "提交更改为针对 %s 的 Squash",
		FixupSquashDialogOK:         "提交 Squash",
		FixupSquashDialogLabel:      "可选的补充说明：",
		FixupSquashDialogHint:       "将创建针对 %q 的 squash! 提交，后续可通过 Autosquash 变基自动归并。",
		FixupButtonAutosquash:       "自动整理（Autosquash）",
		FixupTipAutosquash:          "将 fixup! 与 squash! 提交自动移动到目标提交之后并设为合并",
		FixupNoticeNothingMatches:   "当前范围内没有匹配更早提交的 fixup! 或 squash! 提交",
	})
}
