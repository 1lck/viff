# 0071：与剪贴板 / 任意双文件对比、有界移动代码块高亮与三方冲突 Base 词级差异及自动合并

- 状态：已采用（2026-12）

## 背景

在日常代码审查、跨文件重构与复杂合并冲突处理中，现有 Diff 与冲突查看器存在三项明显缺口：

1. **只能对比同一路径的 Git 版本，不能临时对比剪贴板或工作树中的两个不同文件**：排查配置漂移、比对外部聊天框/网页片段或核对两份相似实现时，用户不得不先把内容粘贴到临时文件再用外部工具对比。
2. **代码搬移在 Diff 中与「整段删除 + 整段重写」混为一谈**：当函数在文件内调整顺序或缩进层级变化时，普通行级 Diff 把原位置标灰/红、新位置标绿，审阅者难以一眼确认「这段只是原样搬移」。
3. **冲突查看器虽有底部只读 Base 栏（[ADR 0062](0062-conflict-base-pane.md)），但缺少相对 Base 的词级差异高亮、逐块还原为 Base，以及对 Git 相邻行误判冲突的无重叠自动合并**：标准二路冲突标记（`merge.conflictStyle=merge`）不含 `|||||||` 段，用户也经常遇到 Ours 改第 1 行、Theirs 改紧邻第 2 行却被 Git 合并进同一个冲突块的伪冲突。

## 替代项

1. **调用外部对比/合并工具（如 Beyond Compare / KDiff3）**
   Viff 已支持外部打开文件，但内置极速轻量对比与合并体验是桌面客户端的核心竞争力。
2. **无行数上限地对任意大文件做全量 `O(N^2)` 移动块匹配**
   在数千行自动生成文件上会阻塞页签准备耗费数百毫秒，违背性能受控原则。
3. **复用 `DiffSource` 承载只读临时对比（剪贴板/双文件）+ 在 `internal/ui/diffmodel` 提供有界 FNV-1a 哈希窗口移动块检测 + 基于 stage 1 共同祖先投影提供词级差异、逐块 `Base` 还原与严格无重叠三方行级自动合并**
   零外部依赖、零磁盘残留、复杂度严格有界且完全兼容可撤销的 Result 编辑缓冲区（[ADR 0051](0051-editable-conflict-result.md)）。

## 决定

采用方案 3：

1. **与剪贴板对比 & 任意双文件对比（`internal/app/diff.go` `DiffSource.AdHoc`、`internal/ui/adhoc_compare.go`）**：
   - 在 Project 文件树右键菜单新增 `Compare with Clipboard`、`Select for Compare` 与 `Compare with "<file>"`，并在只读文件查看器工具栏与右键菜单同步提供 `Compare with Clipboard`（历史修订页签同样支持与剪贴板对比）。
   - 剪贴板文本仅在用户点击瞬间读取快照并保存在当前页签内存（遵守 `8 MiB` 内容上限，从不落盘、不写日志、不进诊断包，已在 `docs/privacy.md` 声明）；双文件对比各自按自身扩展名独立进行语法高亮，工作树文件变更时自动实时刷新。
2. **有界移动代码块高亮（`internal/ui/diffmodel/moved.go`、`internal/ui/theme.go` `DiffMoved`、`internal/storage/settings.go` `DiffMovedBlocks`）**：
   - `diffmodel.DetectMovedLines` 对 `len(oldLines)+len(newLines) <= 4,000` 的文本 Diff，提取长度 `>= 3` 行的增删区间，按 `strings.TrimSpace` 归一化后构建 3 行滑动窗口 FNV-1a 哈希索引（单桶候选上限 `16` 个以防重复生成代码退化），贪心匹配含实质代码行的最长无重叠搬移片段（跨缩进变化同样命中）。
   - 在 Islands Dark 与 Islands Light 主题新增 `DiffMoved` 颜色 token 并辅以左侧 3px 紫色边条（不单靠底色区分），Diff 工具栏新增 `Highlight Moved Blocks` 开关（持久化于 `diffMovedBlocks`，默认开启）。
3. **三方冲突 Base 词级差异、逐块还原 `Base` 与 `Auto-Resolve`（`internal/domain/conflict_resolve.go`、`internal/ui/conflict.go`、`internal/ui/conflictedit.go`）**：
   - 当存在 stage 1 共同祖先时，冲突查看器的 Ours 与 Theirs 栏对相对 Base 修改的行计算 `domain.InlineDiff` 并绘制词级高亮。
   - `domain.MapConflictBlockBaseLines` 在存在 stage 1 `Base` 时同时投影当前缓冲区的 Ours 与 Theirs 两侧并与 `Base` 对齐，仅在冲突标记紧邻外侧定位到一致的未修改共同祖先边界时返回该块对应的共同祖先段落（防止前置提升改动或 `zdiff3` 未裁剪段导致行错位）；逐块操作栏新增 `Base` 按钮，一键将该块还原为共同祖先。
   - `domain.MergeDisjoint3Way` 仅在 Ours 与 Theirs 相对 Base 修改的行区间**严格无重叠**（包括拒绝在另一侧删改区间边界处的零宽插入，或两侧做了完全相同的修改）时输出合并行；操作栏新增 `Auto-Resolve`（中文 `自动合并`），作为一次可撤销编辑批量消解相邻行伪冲突，而将真正修改了同一 Base 行的重叠冲突保留给人工裁决。

## 代价

- 超过 `4,000` 行总长度的大文件会自动跳过移动块检测以保证零卡顿，仍按常规增删色展示。
- `Auto-Resolve` 坚持保守的「行级严格无重叠」准则：同一行内不同单词的并发修改仍视为重叠冲突，绝不静默猜测拼接。

## 复审条件

- 若用户希望在移动代码块之间绘制跨行连线或在页签间跳转对应搬移位置，可在 `DetectMovedLines` 返回布尔掩码之上扩展配对区间元数据。
- 若未来引入四栏冲突布局（issue #89），可直接复用 `conflictPane.words` 在 Base 栏同步标出两侧各自的词级删改区间。
