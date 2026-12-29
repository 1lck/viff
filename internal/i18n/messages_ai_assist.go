package i18n

const (
	AIPRMenuGenerate          = Key("ai.pr.menu")
	AIPRDialogTitle           = Key("ai.pr.dialog.title")
	AIPRFieldBase             = Key("ai.pr.field.base")
	AIPRFieldHead             = Key("ai.pr.field.head")
	AIPRFieldTitle            = Key("ai.pr.field.title")
	AIPRFieldBody             = Key("ai.pr.field.body")
	AIPRPlaceholderTitle      = Key("ai.pr.placeholder.title")
	AIPRPlaceholderBody       = Key("ai.pr.placeholder.body")
	AIPRButtonGenerate        = Key("ai.pr.button.generate")
	AIPRButtonRegenerate      = Key("ai.pr.button.regenerate")
	AIPRButtonGenerating      = Key("ai.pr.button.generating")
	AIPRButtonCopyAll         = Key("ai.pr.button.copyAll")
	AIPRButtonCopyTitle       = Key("ai.pr.button.copyTitle")
	AIPRConfirmPrompt         = Key("ai.pr.confirm.prompt")
	AIPRConfirmButton         = Key("ai.pr.confirm.button")
	AIPRStatsSummary          = Key("ai.pr.stats.summary")
	AIPRNoticeCopied          = Key("ai.pr.notice.copied")
	AIPRErrorBranchesRequired = Key("ai.pr.error.branchesRequired")
	AIPRErrorInvalidRevision  = Key("ai.pr.error.invalidRevision")
	AISpotCheckMenu           = Key("ai.spot.menu")
	AISpotCheckTip            = Key("ai.spot.tip")
	AISpotCheckRunning        = Key("ai.spot.running")
	AISpotCheckConfirmAsk     = Key("ai.spot.confirm.ask")
	AISpotCheckConfirmRun     = Key("ai.spot.confirm.run")
	AISpotCheckDialogTitle    = Key("ai.spot.dialog.title")
	AISpotCheckScopeChecked   = Key("ai.spot.scope.checked")
	AISpotCheckScopeStaged    = Key("ai.spot.scope.staged")
	AISpotCheckScopeWorking   = Key("ai.spot.scope.working")
	AISpotCheckNonBlocking    = Key("ai.spot.note.nonBlocking")
	AISpotCheckCopyFindings   = Key("ai.spot.button.copy")
	AISpotCheckNoticeCopied   = Key("ai.spot.notice.copied")
	AISpotCheckGenerateFailed = Key("ai.spot.error.failed")
	AISpotCheckErrorNoChanges = Key("ai.spot.error.noChanges")
)

func init() {
	register(EN, map[Key]string{
		AIPRMenuGenerate:          "Generate PR Description…",
		AIPRDialogTitle:           "Generate Pull Request Description",
		AIPRFieldBase:             "Base Branch / Revision",
		AIPRFieldHead:             "Head Branch / Revision",
		AIPRFieldTitle:            "PR Title",
		AIPRFieldBody:             "Markdown Description",
		AIPRPlaceholderTitle:      "Generated pull request title",
		AIPRPlaceholderBody:       "Click Generate to draft a pull request summary from branch commits and diffs…",
		AIPRButtonGenerate:        "Generate",
		AIPRButtonRegenerate:      "Regenerate",
		AIPRButtonGenerating:      "Generating…",
		AIPRButtonCopyAll:         "Copy Markdown",
		AIPRButtonCopyTitle:       "Copy Title",
		AIPRConfirmPrompt:         "Send commits and bounded diffs (%s..%s) to your configured AI endpoint?",
		AIPRConfirmButton:         "Confirm & Generate",
		AIPRStatsSummary:          "Summarized %d commit(s) across %d changed file(s) (%s..%s)",
		AIPRNoticeCopied:          "Copied PR description to clipboard",
		AIPRErrorBranchesRequired: "Enter non-empty, different base and head branches or revisions.",
		AIPRErrorInvalidRevision:  "Branch or revision names cannot start with \"-\".",
		AISpotCheckMenu:           "Spot Check Changes…",
		AISpotCheckTip:            "Pre-Commit Diff Spot Check (AI)",
		AISpotCheckRunning:        "Running pre-commit spot check…",
		AISpotCheckConfirmAsk:     "Send commit-scope diffs to your AI endpoint for spot check?",
		AISpotCheckConfirmRun:     "Spot Check",
		AISpotCheckDialogTitle:    "Pre-Commit Spot Check",
		AISpotCheckScopeChecked:   "Inspected %d checked file(s) from the working tree",
		AISpotCheckScopeStaged:    "Inspected %d staged file(s)",
		AISpotCheckScopeWorking:   "Inspected %d working-tree file(s)",
		AISpotCheckNonBlocking:    "Advisory review only — findings never block committing.",
		AISpotCheckCopyFindings:   "Copy Findings",
		AISpotCheckNoticeCopied:   "Copied spot-check findings to clipboard",
		AISpotCheckGenerateFailed: "Cannot run pre-commit spot check",
		AISpotCheckErrorNoChanges: "There are no eligible text changes to spot-check.",
	})
	register(ZHCN, map[Key]string{
		AIPRMenuGenerate:          "生成 PR 描述…",
		AIPRDialogTitle:           "生成合并请求（PR）描述",
		AIPRFieldBase:             "基准分支 / 修订",
		AIPRFieldHead:             "当前分支 / 修订",
		AIPRFieldTitle:            "PR 标题",
		AIPRFieldBody:             "Markdown 描述正文",
		AIPRPlaceholderTitle:      "生成的 PR 标题",
		AIPRPlaceholderBody:       "点击「生成」基于分支提交与有界差异起草 PR 说明…",
		AIPRButtonGenerate:        "生成",
		AIPRButtonRegenerate:      "重新生成",
		AIPRButtonGenerating:      "正在生成…",
		AIPRButtonCopyAll:         "复制 Markdown",
		AIPRButtonCopyTitle:       "复制标题",
		AIPRConfirmPrompt:         "是否将分支提交与有界差异（%s..%s）发送至您配置的 AI 端点？",
		AIPRConfirmButton:         "确认并生成",
		AIPRStatsSummary:          "已汇总 %d 个提交、%d 个变更文件（%s..%s）",
		AIPRNoticeCopied:          "已将 PR 描述复制到剪贴板",
		AIPRErrorBranchesRequired: "请输入不为空且不相同的基准分支与当前分支（或修订）。",
		AIPRErrorInvalidRevision:  "分支或修订名称不能以“-”开头。",
		AISpotCheckMenu:           "提交前变更自检…",
		AISpotCheckTip:            "提交前差异自检（AI Spot Check）",
		AISpotCheckRunning:        "正在执行提交前差异自检…",
		AISpotCheckConfirmAsk:     "是否将当前提交范围的差异发送至 AI 端点进行自检？",
		AISpotCheckConfirmRun:     "开始自检",
		AISpotCheckDialogTitle:    "提交前变更自检（Spot Check）",
		AISpotCheckScopeChecked:   "已检查工作树中勾选的 %d 个文件",
		AISpotCheckScopeStaged:    "已检查暂存区中的 %d 个文件",
		AISpotCheckScopeWorking:   "已检查工作树中的 %d 个变更文件",
		AISpotCheckNonBlocking:    "仅供参考——自检结果不会阻止提交。",
		AISpotCheckCopyFindings:   "复制自检结果",
		AISpotCheckNoticeCopied:   "已将自检结果复制到剪贴板",
		AISpotCheckGenerateFailed: "无法执行提交前变更自检",
		AISpotCheckErrorNoChanges: "当前提交范围内没有可自检的文本变更。",
	})
}
