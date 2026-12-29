# 0070：交互式 `git bisect` 二分排查向导与 `fixup!` / `squash!` 自动整理变基（Autosquash）

- 状态：已采用（2026-12）

## 背景

在定位历史回归与整理 PR 提交栈时，开发者最常用的两套高阶 Git 工作流过去只能退回命令行完成：

1. **`git bisect` 二分排查缺少可视化闭环**：代码库虽已能识别 `.git/BISECT_LOG`（`domain.OpBisect`）并提供 `bisect reset`，但既不能从提交日志启动排查，也无法在界面上逐步标记 `Good` / `Bad` / `Skip`、查看当前已标记的提交轨迹与最终定位到的首个异常提交（First Bad Commit）。
2. **`--fixup` / `--squash` 提交与 Autosquash 交互式变基割裂**：代码审查后针对栈中间某次历史提交补打小修补时，用户往往要手动创建临时提交、再打开交互式变基逐行上移并改选 `Fixup` / `Squash`，步骤繁琐且容易拖错目标提交。

## 替代项

1. **在内置终端运行命令行 `git bisect` 与 `git rebase -i --autosquash`**
   不增加界面代码，但无法与提交图胶囊标记、Commit 勾选范围和无编辑器交互式变基对话框联动。
2. **`git rebase -i --autosquash` 直接黑盒执行、不经过交互式变基计划预览**
   一旦历史中存在同名标题前缀提交，自动重排可能把 `fixup!` 归并到非预期目标提交且事前不可见。
3. **提供可视化 `git bisect` 向导（含日志行胶囊与操作横幅步进）+ 复用 Commit 勾选范围的 `--fixup` / `--squash` 提交 + 在交互式变基计划编辑器内可视化预排并确认的 `Autosquash`**
   每一步重排和二分状态都清晰可见、可确认、可随时终止或 `⌘Z` 撤销。

## 决定

采用方案 3：

1. **交互式 `git bisect` 向导（`internal/vcs/backend.go` `BisectWriter`、`internal/gitcli/bisect.go`、`internal/app/bisect.go`、`internal/ui/bisect.go`）**：
   - 新增可选后端契约 `vcs.BisectWriter`（`BisectStatus`、`BisectStart`、`BisectMark`、`BisectReset`），仅在支持该能力的 Git 后端启用，Subversion 自动隐藏。
   - `BisectStatus` 在后台 `Refresh` 中组合解析 `BISECT_LOG`、`BISECT_START` 与 `refs/bisect/*`（校验对象 ID 合法性、拒绝以 `-` 开头的修订参数），重建每个已标记提交的 `Good` / `Bad` / `Skip` 状态及 `# first bad commit:` 结论。
   - 日志单选提交右键可打开 `Start Bisect…` 对话框（支持同时填入正常提交，或留空后在日志右键标记），双选提交右键支持一键 `Bisect Range (Older Good → Newer Bad)`；进行中时 Commit 顶部操作横幅提供 `Good` / `Bad` / `Skip` / `Reset Bisect` 按钮，日志提交行实时渲染 `GOOD` / `BAD` / `SKIP` / `FIRST BAD` 胶囊并在定位成功后提供一键跳转通知。
2. **`fixup!` / `squash!` 目标提交与可视化 `Autosquash` 变基（`internal/gitcli/ops.go`、`internal/app/bisect.go`、`internal/ui/rebase.go`）**：
   - `vcs.CommitOptions` 新增 `Fixup` 与 `Squash`：当设置 `Fixup` 时传入 `git commit --fixup=<rev> --no-edit`（不传 `--file=-` 以遵守 Git 参数互斥规则）；当设置 `Squash` 时传入 `git commit --squash=<rev> --no-edit`（仅在附带补充说明时经 stdin 传入 `--file=-`），完整复用现有的勾选文件 `--only` 部分提交范围与写前 `checkCommitScope` 陈旧重查。
   - 日志单选历史提交右键新增 `Commit Changes as Fixup`、`Commit Changes as Squash…` 与 `Autosquash Rebase from Here…`；交互式变基工具栏同步新增 `Autosquash` 按钮。
   - `app.AutosquashOrder` 按时间顺序将 `fixup! ` / `squash! ` 提交（含链式前缀、精确标题优先、标题前缀或短哈希前缀兜底）重排到匹配目标提交之后并预选 `Fixup` / `Squash`，未匹配项保持原位 `Pick` 以确保变基计划始终合法，由用户在对话框审阅后点击 `Start Rebasing` 执行。

## 代价

- `OpBisect` 激活期间每次 `Refresh` 会额外读取一次 `BISECT_LOG` 与 `for-each-ref refs/bisect`；非 bisect 状态下零额外开销。
- `AutosquashOrder` 仅处理 `fixup! ` 与 `squash! ` 前缀，暂不解析 Git 2.32+ 的 `amend! ` 消息改写指令。

## 复审条件

- 若用户需要全自动脚本驱动排查（`git bisect run <cmd>`），需先设计子进程超时、实时输出流与沙箱确认门禁，再另立 ADR 扩展 `BisectWriter`。
- 若用户需要支持 `git commit --fixup=amend:<rev>` / `reword:<rev>`，在交互式变基计划中将其映射为重排加 `RebaseReword` 步骤。
