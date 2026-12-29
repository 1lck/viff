package i18n

const (
	WorktreeRefresh           = Key("worktree.cockpit.refresh")
	WorktreeCompare           = Key("worktree.cockpit.compare")
	WorktreeMerge             = Key("worktree.cockpit.merge")
	WorktreeMergeConfirmTitle = Key("worktree.cockpit.mergeConfirmTitle")
	WorktreeMergeConfirmBody  = Key("worktree.cockpit.mergeConfirmBody")
	WorktreeMergeConfirmOK    = Key("worktree.cockpit.mergeConfirmOK")
	WorktreeOpenNewWindow     = Key("worktree.cockpit.openNewWindow")
	WorktreeStatusClean       = Key("worktree.cockpit.clean")
	WorktreeStatusDirty       = Key("worktree.cockpit.dirty")
	WorktreeStatusConflicts   = Key("worktree.cockpit.conflicts")
	MultiSyncFetchAll         = Key("multisync.fetchAll")
	MultiSyncUpdateAll        = Key("multisync.updateAll")
	MultiSyncPushAll          = Key("multisync.pushAll")
	MultiSyncTaskFetchAll     = Key("multisync.task.fetchAll")
	MultiSyncTaskUpdateAll    = Key("multisync.task.updateAll")
	MultiSyncTaskPushSelected = Key("multisync.task.pushSelected")
	MultiSyncNoticeSummary    = Key("multisync.notice.summary")
	MultiSyncNoticeFailed     = Key("multisync.notice.failed")
	MultiSyncPushTitle        = Key("multisync.push.title")
	MultiSyncPushOK           = Key("multisync.push.ok")
	MultiSyncPushLoading      = Key("multisync.push.loading")
	MultiSyncPushEmpty        = Key("multisync.push.empty")
	MultiSyncPushTags         = Key("multisync.push.tags")
	MultiSyncPushHint         = Key("multisync.push.hint")
	MultiSyncNewUpstream      = Key("multisync.push.newUpstream")
)

func init() {
	register(EN, map[Key]string{
		WorktreeRefresh:           "Refresh Worktrees",
		WorktreeCompare:           "Compare…",
		WorktreeMerge:             "Merge into Current…",
		WorktreeMergeConfirmTitle: "Merge Worktree into Current Branch",
		WorktreeMergeConfirmBody:  "Merge %q into current branch %q?",
		WorktreeMergeConfirmOK:    "Merge",
		WorktreeOpenNewWindow:     "New Window",
		WorktreeStatusClean:       "Clean",
		WorktreeStatusDirty:       "%d dirty",
		WorktreeStatusConflicts:   "%d conflicted",
		MultiSyncFetchAll:         "Fetch All",
		MultiSyncUpdateAll:        "Update All",
		MultiSyncPushAll:          "Push All…",
		MultiSyncTaskFetchAll:     "Fetching workspace repositories",
		MultiSyncTaskUpdateAll:    "Updating workspace repositories",
		MultiSyncTaskPushSelected: "Pushing selected repositories",
		MultiSyncNoticeSummary:    "%s: %d succeeded, %d skipped",
		MultiSyncNoticeFailed:     "%s: %d succeeded, %d failed (%s)",
		MultiSyncPushTitle:        "Push Workspace Repositories",
		MultiSyncPushOK:           "Push Selected (%d)",
		MultiSyncPushLoading:      "Scanning workspace repositories for outgoing commits…",
		MultiSyncPushEmpty:        "No workspace repositories have outgoing commits to push",
		MultiSyncPushTags:         "Include tags",
		MultiSyncPushHint:         "Checked repositories are pushed sequentially without force-pushing.",
		MultiSyncNewUpstream:      "set upstream",
	})
	register(ZHCN, map[Key]string{
		WorktreeRefresh:           "刷新工作树状态",
		WorktreeCompare:           "对比改动…",
		WorktreeMerge:             "合并到当前分支…",
		WorktreeMergeConfirmTitle: "合并工作树到当前分支",
		WorktreeMergeConfirmBody:  "确定将 %q 合并到当前分支 %q 吗？",
		WorktreeMergeConfirmOK:    "合并",
		WorktreeOpenNewWindow:     "新窗口打开",
		WorktreeStatusClean:       "干净",
		WorktreeStatusDirty:       "%d 项改动",
		WorktreeStatusConflicts:   "%d 项冲突",
		MultiSyncFetchAll:         "全部抓取",
		MultiSyncUpdateAll:        "全部更新",
		MultiSyncPushAll:          "批量推送…",
		MultiSyncTaskFetchAll:     "正在抓取工作区仓库",
		MultiSyncTaskUpdateAll:    "正在更新工作区仓库",
		MultiSyncTaskPushSelected: "正在推送所选仓库",
		MultiSyncNoticeSummary:    "%s：%d 个成功，%d 个跳过",
		MultiSyncNoticeFailed:     "%s：%d 个成功，%d 个失败（%s）",
		MultiSyncPushTitle:        "批量推送工作区仓库",
		MultiSyncPushOK:           "推送所选 (%d)",
		MultiSyncPushLoading:      "正在扫描工作区仓库的待推送提交…",
		MultiSyncPushEmpty:        "当前工作区没有包含待推送提交的仓库",
		MultiSyncPushTags:         "同时推送标签",
		MultiSyncPushHint:         "已勾选的仓库将按顺序安全推送（不使用强制推送）。",
		MultiSyncNewUpstream:      "关联上游",
	})
}
