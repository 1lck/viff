# 0056 日志提交图中的 stash 行

- 状态：已采用（2026-12）

## 背景

stash 只在 Commit 面板的 Stash 页签里列出，日志提交图看不到它挂在哪个提交上，也不能在图上直接应用或删除（issue #127，参照 VS Code Git Graph）。

stash 在 Git 里是一个合并提交：第一父是建立 stash 时的 HEAD（base），第二父是索引，带未跟踪文件时还有第三父。它不在 `--branches --remotes --tags HEAD` 的可达集合里，`refs/stash` 只指向最新的一条，其余只在 reflog 中，以 `stash@{n}` 的位置编号寻址。

## 替代项

- **把 `refs/stash` 和 reflog 交给 `git log` 一起遍历**。`git log --reflog` 或 `stash@{n}` 作为修订传入会把索引与未跟踪提交也画成三条分支，并把 stash 按时间插进历史里，离 base 可能隔开很多页，分页时要为一条短边保留跨页通道。否决。
- **单独一列或一个侧栏显示 stash**。不需要改提交图，但看不出 stash 基于哪个提交，正是 issue 想解决的问题。否决。
- **把 stash 作为合成行插在 base 正上方，只保留第一父**。图上只多一条从 base 分出的短边；行在 base 所在页读入时才加入，所以边永远不跨页。采用。

## 决定

- `gitcli.Stashes` 额外读取 `%P` 与 `%an`，`domain.Stash` 新增 `Base`（第一父）与 `Author`；`Stash.LogCommit` 把条目转成只有 base 一个父的日志提交。
- `app.LogState` 在重载时按 base 分组暂存当前 stash 列表；每读入一个提交，先追加以它为 base 的 stash（新的在上），再追加提交本身，并记录 hash → stash 供 `LogState.Stash` 查询。同一提交已在日志里时不重复追加：分支恰好指向 stash 提交时按普通提交显示。
- 日志有任何过滤条件（文本、分支、作者、日期、路径）时不显示 stash 行：过滤结果只应列出匹配的提交，而 stash 的 base 可能不在其中。base 不在已加载日志里的 stash（例如基于已删除分支上的提交）不画，仍可在 Stash 页签操作。
- 刷新时的引用指纹加入 stash 的 hash 列表：在别处 drop 一条非最新的 stash 时 `refs/stash` 不变，只靠引用无法触发日志重载。
- 界面：stash 行的节点画成空心圆角方块，引用标签用 shelve 图标与新的 `RefStash` 颜色 token（明暗各一）；右键弹出与 Stash 页签相同的菜单（Apply、Apply with Index、Pop Stash、Unstash as Branch…、Copy Stash Name、Copy Revision Number、Drop…），右键 stash 行或含 stash 的多选时选择收拢到该行。提交详情沿用 `CommitDetail`，对第一父做 diff，即 stash 相对 base 的工作树改动。
- 写前按 hash 重查：Apply / Pop / Drop / 转为分支在写锁内重新列出 stash，用 hash 找到它此刻的 `stash@{n}`。外部 push 或 drop 让位置编号移动后，命令仍作用于用户选中的那一条；该条已不在时返回 `git.not_found`，不对同一位置上的其他条目动手。这同样修正了 Stash 页签在外部改动后可能操作错条目的问题。

## 代价

- 每次日志重载都依赖同一轮刷新里读到的 stash 列表；stash 很多时（数百条）`pending` 映射与行数相应增加，但只在 base 被读到时才进入布局。
- stash 行是合成提交，只有一个父；需要看索引或未跟踪部分时仍要用 Stash 页签的 diff。
- 每个 stash 写操作多一次 `git stash list`。

## 复审条件

- 用户要求在过滤后的日志里也显示 stash，或希望看到 base 不在日志中的 stash（例如作为悬空行置顶）时，重新评估插入规则。
- 若 Viva 或日志改为按需渲染、不再按页追加，需要重新确认 stash 行仍紧邻 base。
- 若后续给 stash 加入更多写操作（如部分应用），沿用 hash 重查，不直接使用视图里的 `stash@{n}`。
