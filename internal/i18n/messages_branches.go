package i18n

// Message keys for the Log branches panel (directory tree search) and the
// follow-up notice action offering to delete a matching remote branch.
const (
	BranchSearchPlaceholder     = Key("branch.search.placeholder")
	BranchSearchEmpty           = Key("branch.search.empty")
	AppActionDeleteRemoteBranch = Key("app.action.deleteRemoteBranch")
)

func init() {
	register(EN, map[Key]string{
		BranchSearchPlaceholder:     "Search branches…",
		BranchSearchEmpty:           "No matching branches",
		AppActionDeleteRemoteBranch: "Delete Remote Branch",
	})
	register(ZHCN, map[Key]string{
		BranchSearchPlaceholder:     "搜索分支…",
		BranchSearchEmpty:           "没有匹配的分支",
		AppActionDeleteRemoteBranch: "删除远程分支",
	})
}
