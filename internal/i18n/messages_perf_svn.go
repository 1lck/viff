package i18n

const (
	LogStaleBadge               = Key("log.staleBadge")
	LogStaleTip                 = Key("log.staleTip")
	WorkspaceMenuAddToSVNIgnore = Key("workspace.menu.addToSVNIgnore")
	IgnoreCannotUpdate          = Key("ignore.cannotUpdate")
)

func init() {
	register(EN, map[Key]string{
		LogStaleBadge:               "Offline cache (stale)",
		LogStaleTip:                 "Repository unreachable; showing cached history from %s",
		WorkspaceMenuAddToSVNIgnore: "Add to svn:ignore",
		IgnoreCannotUpdate:          "Cannot update ignore rules",
	})
	register(ZHCN, map[Key]string{
		LogStaleBadge:               "离线缓存（可能过期）",
		LogStaleTip:                 "无法连接仓库；当前显示 %s 缓存的历史",
		WorkspaceMenuAddToSVNIgnore: "添加到 svn:ignore",
		IgnoreCannotUpdate:          "无法更新忽略规则",
	})
}
