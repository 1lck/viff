# 0067：局部路径储藏（Partial Stash）与本地补丁暂存架（Local Shelf）

- 状态：已采用（2026-12）

## 背景

在多任务并行与外部 AI 编码工具混合作业的工作树中，开发者经常同时改了多个无关文件，需要把其中一部分暂时挪开：

1. **Git 原生 Stash 缺少按所选路径储藏入口**：Viff 原有的 `StashPush` 始终储藏整棵工作树。若用户只想把 2 个实验文件压入 `refs/stash` 而继续提交其余 3 个文件，只能退回命令行执行 `git stash push -- <paths>`。
2. **整库 `refs/stash` 并不适合所有搁置场景**：
   - `git stash` 会改动仓库引用（`refs/stash`），污染日志图中的 stash 节点，且恢复时只能整条应用而不能在界面里只挑其中单个文件恢复；
   - Subversion 工作副本根本没有 `stash` 概念，临时抽离半成品改动只能手动导出/导入 `.patch` 文件。

## 替代项

1. **只补齐按路径 `git stash push`，不提供本地暂存架（Shelf）**
   实现最省，但无法按单文件选择性恢复，且 Subversion 工作副本仍无搁置能力。
2. **把本地暂存架全部合并拼成单一 `.patch` 文本再按 `diff --git` 切分**
   遇到未跟踪新文件、同时含已暂存与未暂存两段修改的文件、二进制块或正文包含 `diff --git` 字面量时容易丢失边界或损坏补丁。
3. **同时提供按路径 `StashPushPaths`（走 NUL 标准输入字面路径）与按单文件结构化持久化的有界本地 `ShelfStore`**
   Git 用户既可使用原生 `refs/stash` 也可使用本地 `Shelf`；Subversion 用户获得完整的 `Shelf` 搁置/单文件恢复体验；每条暂存架按文件独立保存补丁或未跟踪文件字节，先原子刷盘再回滚工作树。

## 决定

采用方案 3：

1. **局部路径储藏（`StashWriter.StashPushPaths`）**：
   - 在 `internal/gitcli/ops.go` 通过 `writePaths`（`--literal-pathspecs stash push ... --pathspec-from-file=- --pathspec-file-nul`）传入所选仓库相对路径（重命名自动带上新旧两端路径），避免任何特殊字符与路径长度风险。
   - 在 Commit 变更树右键菜单提供 `Stash Selected Changes…` / `储藏所选更改…`，当所选包含未跟踪文件时默认勾选 `Include untracked`，并在取消勾选且仅剩未跟踪文件时禁用提交按钮以避免空/非法 pathspec。
2. **有界本地补丁暂存架（`internal/storage/shelf.go` + `internal/app/shelf.go` + `internal/ui/shelf.go`）**：
   - 存储位置位于配置目录下的 `shelf/repo-<sha256[:12]>/shf-*.json`（目录 `0700`、文件 `0600`，临时文件写入 + `Sync()` + `Rename()`；无持久化配置路径的单元测试走纯内存存储，绝不触碰真实用户目录）。
   - 配额受控：单条目上限 `4 MiB`，单仓库最多保留 `32` 条，最多保留 `32` 个仓库目录，超出按时间淘汰最旧项；`RepoState.Shelf` 常驻内存仅保留轻量元数据摘要（`ShelfSummary`），点击预览或恢复时才按需读取补丁/原始字节。
   - **零数据丢失顺序约束**：`Workspace.Shelve` 在仓库写锁下先重查后端最新 `Status`，生成全部文件的 `StagedPatch` / `Patch`（或未跟踪常规文件的原始字节与可执行权限位），**先完成 `ShelfStore.SaveEntry` 原子落盘**，成功后才回滚工作树（未开启「保留工作树中的更改」时）。
   - **恢复与防覆盖保护**：`Workspace.Unshelve` 支持整条恢复或仅恢复指定单文件（可选保留或移除已恢复文件；移除最后一个文件后自动删除整条记录）；未跟踪文件恢复前校验仓库内路径边界与祖先非符号链接，若磁盘已存在不同内容的同名文件则拒绝覆盖并返回 `ErrUntrackedOverwrite`。
   - Commit 工具窗口新增 `Shelf` / `暂存架` 页签（Git 为 `Commit | Stash | Shelf`，Subversion 为 `Commit | Shelf`，SSH 只读仓库隐藏），支持列表浏览、键盘导航、单文件补丁着色预览与单文件选择性恢复，并在 `docs/privacy.md` 完整披露本地落盘路径、权限、配额与清理方式。

## 代价

- 本地暂存架存储在当前机器的用户配置目录中，不随 `git push` 或工作树移动同步（需要跨机器传递时仍使用 `Create Patch…` 或分支提交）。
- 当单个搁置集合包含超过 `4 MiB` 的大体积二进制未跟踪文件时会触发 `ErrShelfTooLarge` 拒绝搁置，工作树保持原样不变。

## 复审条件

- 若用户希望将某条本地 `Shelf` 条目一键导出为标准 `.patch` 文件或将外部 `.patch` 导入 `Shelf` 页签，可在 `Shelf` 右键菜单扩展导入/导出动作。
- 若多工作树场景下用户希望同一仓库的 linked worktree 共享同一暂存架列表，可评估增加按 `CommonDir` 查看共享条目的切换开关。
