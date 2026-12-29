# 0074：SSH 远程仓库的内置终端直连、Unix ControlMaster 连接复用与会话级写入解锁

- 状态：已采用（2026-12）

## 背景

[0043](0043-remote-ssh-readonly.md) 引入了以 `ssh://[user@]host[:port]/绝对路径` 只读观察远程开发机仓库的能力，并在「复审条件」中明确留下三项演进点：

1. **没有 SSH 终端直连**：看到远程工作树里的改动或构建失败时，仍需切出 Viff 手动另开系统终端 `ssh` 登录并 `cd` 到目标目录。
2. **每条命令独立握手无连接复用**：状态轮询、分支/历史查询与工作树文件读取每次都重新完成 TCP + SSH 密钥握手，高延迟链路上首屏刷新与连续点击文件明显卡顿。
3. **缺少可控的会话级 Git 写入**：在远程开发机上工作时，用户经常希望保留默认只读防误触保护，但在明确确认后直接在 Viff 里完成暂存、按块应用补丁、提交、储藏、分支切换与推送，而不必为每一次常规 Git 动作切回命令行。

## 替代项

1. **引入内置 Go SSH 库（`golang.org/x/crypto/ssh` + SFTP）接管所有远程终端、Git 执行与文件编辑**
   会绕开用户的 `~/.ssh/config`（`ProxyJump`、`IdentityAgent`、`Match` 规则与证书配置），且需要自行维护主机密钥与复杂认证链，与 [0043](0043-remote-ssh-readonly.md) 继承系统 OpenSSH 的原则冲突。
2. **把「允许远程写入」做成持久化全局/每仓库设置项，或一并放开本地磁盘写操作**
   持久化开关容易让用户在数天后重新打开生产/共享服务器仓库时误以为仍处于只读观察态；而应用内文件保存、冲突结果写盘、本地暂存架（Shelf）、子模块/工作树增删与交互式 `rebase -i` 依赖本地文件系统或本机编辑器辅助进程，强行跨 SSH 模拟容易产生半写状态。
3. **继续复用系统 `ssh`：内置终端走 `ssh -t` 直达远端目录，Unix 侧启用有界 `ControlMaster` 连接复用，并提供默认只读、显式二次确认的会话级远程 Git 写入解锁**
   零新增第三方依赖、100% 继承 `~/.ssh/config`，既保留默认只读安全网，又把高频 Git 写工作流与终端交互补齐。

## 决定

采用方案 3：

1. **内置 SSH 终端直连（`internal/app/terminal_launch.go`、`internal/ui/terminal.go`）**：
   - 对 `ssh://` 仓库放开内置终端工具窗与提交面板横幅上的 `SSH Terminal` / `SSH 终端` 一键入口。
   - `TerminalLaunch` 生成参数数组 `ssh -t [-p <port>] [user@]host "cd '<单引号安全转义路径>' && exec \"${SHELL:-/bin/sh}\" -l"`（IPv6 主机名自动剥离 URL 方括号），在本地 PTY 中直接启动远端仓库根目录下的登录交互 shell；认证、跳板机与交互式口令提示由系统 `ssh` 在该 PTY 内原生承载。
2. **Unix OpenSSH `ControlMaster` 连接复用与确定性回收（`internal/gitcli/ssh.go`）**：
   - 在 macOS 与 Linux 上（Windows OpenSSH 不支持 Unix 域控制套接字，保持常规直连），`gitcli.Runner` 在每个进程生命周期内按需创建权限为 `0700` 的私有临时目录，为同一 `user@host:port` 注入 `-o ControlMaster=auto -o ControlPersist=60 -o ControlPath=<dir>/<12hex>.sock`。
   - 当 `os.TempDir()` 路径过长（如 macOS `/var/folders/...`）时自动优先选取 `/tmp`，并严格校验 `len(sockPath) <= 84`（预留 OpenSSH 17 字节临时后缀，确保总长恒小于 macOS/BSD `sockaddr_un.sun_path` 的 104 字节上限；若仍超长则无损回退无复用直连）。
   - 切换或关闭仓库（`teardownActiveRepo` → `CloseSSH`）以及窗口退出（`Workspace.Dispose` → `CloseAllSSH`）时，仅对实际已建立的套接字执行带超时的 `ssh -O exit` 并删除套接字与私有临时目录，不留驻留后台进程或孤儿文件。
3. **默认只读 + 会话级远程 Git 写入双层白名单（`internal/gitcli/ssh.go`、`internal/app/workspace.go`、`internal/ui/`）**：
   - `ssh://` 仓库打开时**始终默认只读**（`SSH · read-only` / `SSH · 只读`），任何切换仓库、重新打开仓库或重启应用都会自动复位回只读态，绝不持久化到 `settings.json`。
   - 用户点击提交面板横幅上的 `Enable Writes…`（`启用远程写入…`）或状态栏 `SSH · read-only` 徽标并经模态对话框二次确认后，仅对当前会话中的该 `ssh://` 仓库开启二级非交互式 Git 写白名单（`remoteWriteCommand`）：允许 `add`、`restore`、`rm --cached`、`clean -f`（用于回滚删除未跟踪文件）、通过标准输入传消息或 `--no-edit`/`--fixup`/`--squash` 的 `commit`（勾选文件部分提交改为在 `--only --` 后传字面路径，避免远端不可见的本机临时文件）、`apply`（按块/行暂存与补丁应用）、`stash`、`switch`/`checkout`、`branch`、`tag`、`fetch`、`pull --no-edit`、`push`、`reset`、`merge --no-edit|--abort|--continue`、带 `core.editor=true` 或 `--abort|--skip` 的非交互式 `rebase`、`cherry-pick`、`revert` 与 `remote add|remove|rename|set-url`；用户可随时一键 `Lock Read-Only`（`恢复只读`）。
   - 即使在会话写入解锁期间，`--ext-diff`、`--textconv`、`--filters`、交互式 `-i`/`--interactive`、`rebase -x` 以及所有直接写本机磁盘或依赖本机辅助脚本的功能（应用内文件编辑、冲突结果保存、本地暂存架 Shelf、`.gitignore` 本地追加、工作树增删、子模块增删更新、交互式变基/改写历史、`git bisect`、系统文件管理器与外部编辑器打开）**继续严格禁用**。

## 代价

- Windows 平台的系统 OpenSSH 客户端不支持 `ControlMaster`，在 Windows 上浏览 `ssh://` 仓库仍保持单命令单连接。
- 远程仓库的工作树文本编辑与冲突内容手工合并仍需通过内置 `SSH 终端` 在远端完成后，回到 Viff 刷新、审阅并提交。

## 复审条件

- 若未来需要支持在应用内直接保存远程工作树单个 UTF-8 文本文件或冲突合并结果，必须单独设计带远端文件哈希/inode 陈旧重查与原子临时文件替换（`mktemp` + `mv`）的受控写入协议，不能直接拼接无校验覆盖脚本。
