# 0065 有界仓库会话缓存、日志分支去抖复用与 Subversion 离线陈旧态/忽略属性

- 状态：已采用（2026-12）
- 更新：[0020](0020-repositories-changelists.md)、[0025](0025-svn-support.md)、[0033](0033-large-repo-performance.md)

## 背景

1. **多仓库切换空白闪烁与内存上界**：切换仓库时 `setRepo` 原先直接丢弃前一个仓库的全部内存状态，切回已打开过的仓库会出现短暂空白；若反过来无上限保留所有打开过仓库的历史页与详情，则会违反 `docs/design.md`「非活动仓库只保留导航摘要，昂贵内容淘汰」的设计约束。
2. **连续浏览日志时的 `ContainingBranches` 进程风暴**：[0033](0033-large-repo-performance.md) 把 `ContainingBranches` 移出了详情关键路径，但在十万提交仓库上单次查询仍需约 2 秒；快速按方向键滚过提交会连续拉起后台 `git for-each-ref --contains` 子进程，且切回刚看过的提交仍会重复扫描。
3. **Subversion 离线历史回退与 `svn:ignore` 延后项**：[0025](0025-svn-support.md) §6 明确要求「一旦启用离线缓存回退，必须同时落地界面陈旧标注，且落盘需配额受控」，§9 同时将 `svn:ignore` 列为待补齐能力（此前右键忽略仅硬编码写入 `.gitignore`，在 SVN 工作副本下不可用且由 `internal/ui` 直接写文件）。
4. **`internal/ui` 纯算法抽离**：为控制 `internal/ui` 单包体积增长，将不依赖 Viva 渲染类型的 Diff 未更改片段折叠与行列坐标投影逻辑抽入独立纯 Go 子包 `internal/ui/diffmodel`，由 `internal/ui/diff_fold.go` 直接委托复用。

## 替代项

- **为每个仓库保留完整的 `RepoState`（含已加载的全部 `Log.Commits`、`Detail` 与 `LFSStats`）**：切换最快，但打开十几个大仓库后常驻内存线性累加，违背有界内存原则。
- **对 `SelectCommit` 整体加去抖**：会连同仅需 ~8 ms 的 `CommitDetail` 一并延迟，降低单步看提交说明的跟手度。只对慢速的 `ContainingBranches` 阶段加短去抖（默认 40 ms）并按 `refsKey` 缓存更合理。
- **Subversion 离线直接静默展示旧缓存**：违反 [0025](0025-svn-support.md) §6 的硬性复审条件，用户会把过期的本地缓存误判为远端最新历史。

## 决定

1. **有界 `repoSession` 非活动快照（`internal/app/session.go`）**：
   - 切换或关闭当前仓库时，仅封存轻量导航状态（`Status`、`Operation`、`Conflicts`、`Refs`、`Remotes`、`Stashes`、`RemoteHeads`、`Worktrees`、`Shallow`），**不保留** `Log` 分页数据与读取进程、`Detail` 及 `LFSStats.Files`。
   - 全局限制最多 `8` 个非活动会话且估算总字节不超过 `4 MiB`，超出时按 LRU 淘汰最旧条目；移除仓库时同步清除其会话快照。重新激活时先立即恢复轻量快照消除空白闪烁，同时照常触发 `Refresh(true)` 与 `ReloadLog()` 向后端重查真实状态。
2. **`ContainingBranches` 短去抖与按引用指纹缓存（`internal/app/log.go`）**：
   - `CommitDetail` 仍零延迟立即发起；若当前 `refsKey` 下已缓存该提交的包含分支（上限 `128` 条），直接命中返回，零额外子进程。
   - 未命中时在后台等待 `40 ms`（可随 `ctx` 立即取消）再启动 `ContainingBranches`，连续按键跳过中间提交时不再拉起昂贵的 `--contains` 遍历；引用指纹 `refsKey` 一旦变化立即失效整表。
3. **Subversion 有界落盘历史缓存 + 显式 `Stale` 标记（`internal/svncli`、`internal/app`、`internal/ui`）**：
   - `svncli.Runner` 在配置了 `CacheDir`（主程序指向用户缓存目录下的 `Viff/svn-history`，测试显式传入 `t.TempDir()` 或置空，绝不触碰真实用户目录）时，将最近查询的历史按 `schema=1` 原子落盘（最多保留 `8` 个缓存文件、单文件最多 `1,000` 条提交 / `1 MiB`）。
   - 在线查询成功时刷新内存与磁盘缓存（`Stale = false`），并在内存 TTL 窗口内通过轻量 `svn info -r HEAD --show-item revision` 探活与比对修订号，确保服务器掉线时立即切换至 `Stale = true`、服务器有新提交时立即重拉；当仓库不可达且存在可用缓存（内存或磁盘）时，返回实现 `vcs.StaleLogReader` 的读取器，`LogState.Stale` 置为 `true` 并记录缓存时间（也在 `docs/privacy.md` 披露缓存路径与配额），日志筛选栏下方显式绘制常驻警告横幅 `Offline cache (stale)` / `离线缓存（可能过期）`（窄窗口下亦不折叠隐藏）。
4. **统一的 `vcs.IgnoreWriter` 契约（`.gitignore` 与 `svn:ignore`）**：
   - 新增可选能力 `Capabilities.Ignore`：Git 侧对字面路径转义 fnmatch 元字符后原子去重追加 `/path` 到根 `.gitignore`（拒绝只读 SSH 仓库与符号链接覆盖）；Subversion 侧按父目录分组通过 `svn proplist -v --xml --` 读取现有 `svn:ignore`（属性未设置时不产生伪失败日志）并通过临时文件 `svn propset svn:ignore --file` + `@` peg 安全转义去重写入。
   - `internal/ui` 移除直接写 `.gitignore` 的文件 IO，改为统一调用 `Workspace.AddIgnore`，菜单文案按仓库类型显示 `Add to .gitignore` 或 `Add to svn:ignore`。
5. **纯 Go 子包 `internal/ui/diffmodel`**：承载不依赖 Viva 的 Diff 折叠区间计算（`DiffFolds`）与折叠坐标投影（`ProjectFolds` / `FoldedLines`），由 `internal/ui/diff_fold.go` 作为单一事实来源调用并独立单测。

## 代价

- 非活动会话恢复后到后台 `Refresh(true)` 返回之间的几百毫秒内，界面先展示上次离开该仓库时的状态摘要；写操作仍遵循写前重查，不会基于旧快照写入。
- 首次点击单个未缓存提交时，`In N branches` 标签会多 `40 ms` 去抖等待（相对原先 1.8–2.1 秒的遍历耗时占比约 2%），换取快速滚动时零冗余子进程。
- `svn:ignore` 修改的是工作副本目录的版本化属性（属性变更为 `Props='M'`），与 Subversion 原生语义一致，需随下次 `svn commit` 提交到服务器。

## 复审条件

- 多窗口或多仓库工作区实测需要调整 `8` 个会话 / `4 MiB` 配额时，结合基准测试数据调整阈值。
- Subversion 用户需要可视化查看或编辑已有 `svn:ignore` / `svn:eol-style` 完整属性表（而不仅是追加忽略项）时，另立属性编辑器设计。
