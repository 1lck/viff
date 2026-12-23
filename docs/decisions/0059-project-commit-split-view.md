# 0059 Project 与 Commit 左侧并排双栏视图

- 状态：已采用（2026-12，补充 [0049](0049-left-dock-width.md)）

## 背景

[0049](0049-left-dock-width.md) 规定 Project 与 Commit 共用同一个左侧停靠区与共享宽度（`leftPanelWidth`），切换页签互相替代。但多仓库工作区（issue #136）下，用户经常需要在 Project 树中切换不同仓库的同时直接查看右侧 Commit 面板里的待提交更改，单栏互斥需要反复按 ⌘1 / ⌘0 或点左侧边栏切换。

## 替代项

- **无条件改为双栏并排**：单栏用户和中等宽度窗口会失去一部分编辑器水平空间，也会改变 [0049](0049-left-dock-width.md) 已建立的默认工作流。否决。
- **只在独立弹出窗口中查看多仓库**：仍无法在同一主窗口内让 Project 选择与 Commit 面板即时联动。否决。
- **保留单栏为默认布局，增加可持久化并排双栏模式**：默认关闭以维持既有单栏行为；用户可在 Project / Commit 标题栏、Project ⋯ 菜单或「设置 → General → 行为」一键切换双栏并排。采用。

## 决定

- `internal/storage/settings.go` 新增 `ProjectCommitSplit bool`（`projectCommitSplit`，默认 `false`）与 `ProjectSplitWidth float32`（`projectSplitWidth`，默认 `240`，常量 `DefaultProjectSplitWidth`，经 `sanitize` 约束不低于 `MinLeftPanelWidth`）；`LeftPanelWidth` 仍作为单栏宽度及双栏模式下 Commit 列的宽度。诊断设置摘要 `SettingsSummary` 同步暴露 `project_commit_split` 与 `project_split_width`。
- 双栏开启且 `projectOpen && commitOpen` 时，只要当前工作区可用宽度不少于 `2*leftPanelMinWidth + 2*islandGap + leftPanelEditorMin`，`paintMain` 在左侧依次绘制 Project（宽度由 `idSplitProject` 调节并写回 `ProjectSplitWidth`）与 Commit（宽度由 `idSplitCommit` 调节并写回 `LeftPanelWidth`），同时确保中央编辑/Diff 区域始终保留不少于 `leftPanelEditorMin`（300 px）。
- 当窗口较窄不足以容纳两栏和最小编辑器宽度时，自动退回单栏渲染最近激活的一侧面板（通过 `lastLeftProject` 跟踪），避免两栏重叠或挤压编辑器。
- 双栏开启期间 `toggleProject()`、`toggleCommit()` 与 `focusCommit()`（⌘K）各自独立开关或聚焦所属面板而不互斥关闭另一栏；关闭双栏时若两栏同开则按触发源保留当前聚焦栏（Project 标题栏/菜单保留 Project，Commit 标题栏或设置页保留 Commit）。
- `paintProject` 标题栏右起保留隐藏、并排切换与刷新等核心动作，次要快捷按钮在窄列宽下自动退让给 `⋯` 菜单与快捷键，避免 240 px 列宽下与面板标题重叠。

## 代价

- 启动或从设置打开双栏会同时展开 Project 与 Commit，占用至少两倍 `leftPanelMinWidth` 的左侧空间，只适合宽屏或大窗口使用。
- 左侧停靠区增加了第二组宽度状态（`projectSplitWidth`），但只在双栏并排时使用，单栏模式与 [0049](0049-left-dock-width.md) 完全兼容。

## 复审条件

- 若后续引入通用的多停靠区网格拖拽或可停靠面板布局，再把 `ProjectSplitWidth` 与 `LeftPanelWidth` 统一纳入通用布局模型。
