# 0069：并行 Worktree 驾驶舱与多仓库批量同步（Fetch / Update / Push All）

- 状态：已采用（2026-12）

## 背景

在多 Agent 并行编码与微服务/多包（Polyrepo）开发场景下，现有工作树与多仓库工作区存在两处高频摩擦：

1. **并行 Worktree 缺少全局健康度与一键合流视角**：当开发者为多个编码 Agent 分别建立 `git worktree` 并行推进功能时，原有 Worktrees 对话框只列出分支名、短哈希与路径，看不出哪些工作树仍有未提交脏文件或冲突、哪些已经领先/落后于当前检出分支，也无法在对话框内直接对比差异或合并回当前分支。
2. **多仓库工作区缺少批量远端同步**：[ADR 0020](0020-repositories-changelists.md) 与 [ADR 0046](0046-multi-repository-projects.md) 确立了「同一窗口一次只有一个活动 `RepoState` 承载暂存与提交」的边界，但当用户在工作区中同时维护多个关联 Git 仓库时，逐一切换仓库执行 `Fetch`、`Update` 或 `Push` 机械重复，且在 Repositories 总览中也看不到各仓库相对上游的 `↑Ahead / ↓Behind` 计数。

## 替代项

1. **保持现状：所有非活动工作树与非活动仓库只能逐一切换进去操作**
   实现零新增复杂度，但在 3–10 个并行 worktree 或多仓库项目中来回切换成本高。
2. **彻底改写 `Workspace` 为多活动仓库同时暂存、跨仓库联合提交**
   违反 [ADR 0020](0020-repositories-changelists.md) 的单活动仓库写模型，把提交草稿、冲突解决、钩子报错与 `⌘Z` 撤销混在同一个面板里，故障恢复语义复杂且容易误提交。
3. **保持暂存与提交归属单一活动仓库不变，升级并行 Worktree 驾驶舱，并在 Repositories 总览与项目菜单提供按仓库顺序串行、带写前陈旧重查的批量 `Fetch All` / `Update All` / `Push All…`**
   既不破坏单活动仓库的暂存/提交/撤销心智，又一步解决多 worktree 检视合流与多仓库远端批量同步（呼应 [ADR 0046](0046-multi-repository-projects.md) 复审条件中的跨仓库 Push Commits 诉求）。

## 决定

采用方案 3：

1. **并行 Worktree 驾驶舱（`internal/app/worktree_cockpit.go` + `internal/ui/worktrees.go`）**：
   - 在 `vcs.WorktreeWriter` 与 `gitcli.Runner` 新增 `RevCounts(ctx, repo, base, target)`（基于 `git rev-list --left-right --count base...target --`，拒绝以 `-` 开头的修订参数）。
   - 打开或刷新 Worktrees 对话框时，`Workspace.InspectWorktrees` 在后台使用最多 4 个并发槽位查询各非裸、非 prunable 工作树的 `Status` 与相对当前 `HEAD` 的 `Ahead/Behind` 计数，并绑定对话框生命周期可取消（关闭或切换子对话框时立即 `CancelFunc`）。
   - 每行工作树展示 `Clean` / `N dirty` / `N conflicted` 状态胶囊与 `↑Ahead ↓Behind` 偏离胶囊，支持键盘上下键导航，并在底部提供 `New Window`（多窗口运行时）、`Compare…`（复用 `openCompareCommits` 查看两棵工作树 `HEAD` 间变更文件）与 `Merge into Current…`（二次确认后合并所选工作树分支或提交到当前分支）。
2. **多仓库批量同步与批量推送（`internal/app/multi_sync.go` + `internal/ui/repositories.go`）**：
   - `RefreshRepositories` 通过各仓库自身后端（`Discover` + `Status`）刷新摘要；Repositories 总览列表与详情头同时展示各仓库分支的 `↑Ahead ↓Behind` 计数。
   - Repositories 总览底部新增 `Fetch All`、`Update All`（遵循设置中的 `PullMode`，自动跳过存在未解决冲突或无上游的仓库）与 `Push All…`（多仓库工作区下亦可在左上角项目菜单直接打开）。
   - `LoadPushCandidates` 在后台可取消地扫描工作区中所有可写 Git 仓库，识别 `Ahead > 0` 的已关联上游分支以及远端尚无同哈希提交的未关联上游本地分支；`PushWorkspaceRepositories` 对话框支持按仓库勾选、可选 `Include tags`，并明确禁止在批量推送中隐式开启强制推送（`ForceWithLease` 始终关闭）。
   - `PushRepositories` 按仓库顺序串行执行，每个仓库获取其 `writeLock(repo)` 后**先重查 `Status` 的当前检出分支与 `HEAD` 提交哈希**——若外部终端或 AI 代理在此期间切换了分支、进入 detached `HEAD` 或在该分支新增/改写了提交，立即对该仓库返回 `ErrStale` 并跳过推送，绝不把未经确认的提交或非预期分支推向远端；完成后统一刷新活动仓库与工作区摘要并汇总成功/跳过/失败通知。

## 代价

- 打开 Worktrees 对话框或点击 `Push All…` 时会对关联工作树或工作区仓库发起一轮后台 `git status` / `rev-list` 查询；通过 4 槽位信号量与对话框关闭即取消控制了进程峰值，不在主界面常驻轮询。
- 暂存（Stage）、提交（Commit）、变基与冲突解决仍严格限定在当前活动仓库，不提供跨仓库原子提交。

## 复审条件

- 若工作区包含 30 个以上远程仓库且顺序 `Fetch All` 耗时明显，可在保证不同 `CommonDir` 互不共享写锁的前提下，引入有界并发（如 3–4 路）的批量 `Fetch All`。
- 若用户需要在单个对话框内对多个仓库输入同一条提交信息并批量创建本地提交，再另立 ADR 评估跨仓库提交的钩子失败回滚与撤销语义。
