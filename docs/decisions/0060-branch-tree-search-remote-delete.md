# 0060 日志分支目录树、内联搜索与删除远端分支提示

- 状态：已采用（2026-12，补充 [0055](0055-directory-tree-changes.md)）

## 背景

在包含大量 `feature/*`、`fix/*`、`codex/*` 等斜杠命名分支的仓库中，Log 工具窗口左侧分支栏面临三个效率问题（issue #146）：
1. 本地分支与各远端分支只能平铺展示，同名目录前缀重复出现，无法像 Commit 面板和提交详情那样按目录树折叠浏览。
2. 分支数量多时缺少内联搜索框，必须依赖顶栏「分支」筛选下拉框或肉眼滚动定位。
3. 删除已跟踪或存在同名远端分支的本地分支后，Viff 只在通知里提供「恢复」操作；用户若希望顺带清理远端分支，仍需再展开远端组找到对应分支并手动删除。

## 替代项

- **删除本地分支时弹出阻塞确认框并附带「同时删除远端分支」复选框**：会改变既有的低摩擦本地删除流程（可随时从通知恢复，且未合并分支才拦截提示），并把不可逆的远端推送删除和常规本地清理绑进同一次弹窗。否决。
- **为分支树另写一套树构建算法**：会与 `internal/ui/filetree.go` 中的 `buildCompactFileTree[T]` 重复，后续前缀聚合、排序与深度计数容易产生偏差。否决。
- **复用 `buildCompactFileTree[domain.Ref]`、增加内联搜索框，并在删除成功通知上提供非阻塞的「删除远程分支」动作**：与 Commit/详情目录树行为一致，默认保持平铺以不打扰既有习惯；远端删除通过二次确认弹窗兜底，避免误删共享引用。采用。

## 决定

- **持久化开关与诊断摘要**：
  - `internal/storage/settings.go` 新增 `BranchesTree bool`（`branchesTree`，默认 `false`，`omitempty`），与 `CommitTree` 和 `DetailsTree` 保持独立，无需 schema 迁移。
  - `internal/app/diagnostics.go` 的 `SettingsSummary` 同步暴露 `branches_tree`。
- **日志分支目录树与内联搜索（`internal/ui/gitwin.go`、`internal/ui/ids.go`、`internal/i18n/messages_branches.go`）**：
  - 分支栏顶部 38 px 工具条新增 `idBrTree`（「按目录分组」，复用 `icons.ShowAsTree` 与 `WorkspaceActionGroupByDirectory`），切换并持久化 `branchesTree`。
  - 工具条下方新增 34 px 内联搜索栏 `idBrSearch`：按大小写不敏感子串过滤 `HEAD`、本地分支、远端分支与标签（匹配 `Short` 与 `BranchName()`）；搜索非空时隐藏无匹配结果的分组与远端节点，并忽略折叠状态（`brClosed`）自动展开匹配路径；按 `Esc` 清空非空搜索词，按 `Down` 将焦点移到分支列表 `idBranchesTree`；无匹配结果时显示居中弱化空状态文案。
  - 开启 `BranchesTree` 后，本地分支（按 `Short`，`baseDepth = 1`，前缀 `g:local:dir:`）与各远端下的分支（按 `BranchName()`，`baseDepth = 2`，前缀 `g:remote:<name>:dir:`）均复用 `buildCompactFileTree[domain.Ref]` 做单子目录链聚合与排序；目录行复用折叠/展开图标并支持鼠标点击与键盘 `←` / `→` / `↑` / `↓` / `Enter` / `Space` 导航，叶子行保留完整引用身份（`ref.Name`）用于选中、筛选、双击与右键菜单。标签列表保持平铺。
- **删除本地分支后的远端删除提示（`internal/app/commands.go`、`internal/app/workspace.go`、`internal/ui/branches.go`、`internal/ui/window.go`）**：
  - 新增 `matchingRemoteBranch(refs, local)` 匹配逻辑：优先取 `local.Upstream != "" && !local.Gone` 且仍存在于 `refs` 中的远端分支；否则按 `BranchName() == local.Short` 查找，命中 `origin` 优先，或仅存在唯一同名远端分支时返回；存在多个非 `origin` 同名远端分支时返回 `false`，避免猜测误删。
  - 仅在本地仓库非只读且后端具备 `SeparatePush` 与 `References` 能力时，在 `DeleteBranch` 成功通知中于「恢复」旁追加「删除远程分支」（`AppActionDeleteRemoteBranch`）动作。
  - `Workspace` 新增 `ConfirmDeleteRemoteBranch func(domain.Ref)` 回调并由窗口层接到复用后的 `confirmDeleteRemoteBranch(ref)`（沿用现有 `ChromeDialogDeleteRemoteBranch` 确认弹窗），回调为空时回退直接调用 `DeleteBranch(remoteRef, false)`。

## 代价

- 分支栏顶部多出 34 px 的常驻搜索条，纵向可视分支行数减少约 1.4 行。
- 分支树与搜索结果每次重绘时线性构建派生切片 `[]brRow`；常规分支数量下耗时可忽略，与 [0055](0055-directory-tree-changes.md) 一致。
- 删除通知出现两个并排链接动作（「恢复」与「删除远程分支」），在 380 px 宽的气泡内中英文均能完整排下；若后续新增第三个动作，需要为通知操作区增加换行。

## 复审条件

- 若用户反馈分支栏常驻搜索条在矮窗口中占用过多高度，可评估改为快捷键或工具栏按钮按需展开。
- 若有大量仓库存在数千个分支且重绘出现明显 CPU 占用，可将 `buildBranchRows` 的结果按 `Refs` 版本、搜索词与折叠状态缓存。
- 若后续有用户希望在多远端同名分支场景下也能选择删除目标，可把确认动作扩展为远端选择对话框。
