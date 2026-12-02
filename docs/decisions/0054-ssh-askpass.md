# 0054 应用内 SSH 口令与确认弹窗（SSH_ASKPASS）

- 状态：已采用（2026-12，补充 [0016](0016-git-settings.md)）

## 背景

在桌面 GUI 环境下，Viff 固定给 Git 子进程注入 `GIT_TERMINAL_PROMPT=0` 并隐藏 Windows 控制台（[0022](0022-child-process-console.md)）。当用户的 SSH 私钥设置了口令（passphrase）且未事先加载到 `ssh-agent` 时，Windows、macOS 或 Linux 上执行 `Push`、`Fetch`、`Pull`、`Clone` 或子模块更新会直接失败并报 `Permission denied (publickey)`（issue #110）。

## 替代项

- **仅在文档中要求用户手动配置 `ssh-agent` / `ssh-add`**。零代码成本，但 Windows 10/11 默认未开启或配置 OpenSSH Authentication Agent 服务，普通桌面用户在 `Ctrl+K` 提交并推送时会直接受阻，不符合“开箱即用”的预期。
- **使用伪终端（PTY）包装所有 Git 命令**。能捕获终端提示，但会干扰机器可读输出、进度解析与进程退出语义，还会增加跨平台（尤其是 Windows ConPTY）开销与隐藏控制台冲突风险。
- **在应用设置里保存 SSH 私钥口令**。扩大秘密资产持久化边界，且多把 key 或主机确认提示仍无法覆盖。否决。
- **通过 `SSH_ASKPASS` 自调用模式 + 临时回环 IPC 接入应用内弹窗**。遵循 OpenSSH 与 Git 的标准 `SSH_ASKPASS` 契约，不破坏 Git  stdout/stderr 机器格式、无需额外二进制文件、口令仅在单次命令内存流转且不落盘。采用。

## 决定

- **自调用 helper + 临时回环 TCP**：
  - 仅当明确允许交互的命令启动时，`gitcli.Runner` 在本机 `127.0.0.1:0` 临时监听一条仅限该命令生命周期的回环 TCP 连接，并生成 256-bit 随机 bearer token。
  - 将 `SSH_ASKPASS` 指向当前 `viff` 可执行文件（`os.Executable()`），设置 `SSH_ASKPASS_REQUIRE=force`、`VIFF_ASKPASS_ADDR` 与 `VIFF_ASKPASS_TOKEN`；若环境里尚未设置非空 `DISPLAY`，再补充 `DISPLAY=viff:0` 以兼容 8.4 之前的 OpenSSH（若已存在有效的 `DISPLAY` 或用户显式设置了可用的外部 `SSH_ASKPASS` / `SSH_ASKPASS_REQUIRE=never`，则保留用户配置）。
  - `cmd/viff` 在 `run()` 最开头检测环境变量进入 helper 模式：读取 prompt 与 `SSH_ASKPASS_PROMPT` 分类（`AskpassSecret` / `AskpassConfirm` / `AskpassInfo`），校验一次性 token 后经回环连接向主进程请求，完成后向 stdout 输出结果（确认写入 `yes\n`、口令去除 `\r`/`\n` 后写入）并退出，不加载配置、不写日志、不初始化 Viva。
  - 命令结束或取消时 `cleanup` 立即关闭监听与连接，不留常驻 goroutine。
- **显式 opt-in 范围（`gitcli.WithAskpass`）**：
  - 只有用户显式触发的远程操作启用 askpass：`Push`、`PushUpTo`、`PushHeadTo`、`PushTag`、`DeleteRemoteTag`、`DeleteBranch`（远程分支）、手动 `Fetch(false)`、`Pull`、`UpdateBranch`、`UnshallowRepository`、`Clone`、`AddSubmodule`、`UpdateSubmodule`，以及开启提交签名时的 `Commit`。
  - 后台自动抓取 `Fetch(true)` 与常规只读刷新**保持非交互**，绝不在后台静默任务中抢占焦点弹窗。
  - 同一命令中若用户在弹窗点取消，该命令后续的 `SSH_ASKPASS` 重试直接返回失败，避免弹出多次取消框；若用户输入后验证失败并点确认，则允许 OpenSSH 正常进入下一次重试。
- **UI 路由与隐私边界**：
  - 通过 `Workspace` 的待处理队列把请求投递到对应窗口的 UI 线程，`Window.onWake()` 同步弹出模态对话框；`Workspace.CancelTask`、`Workspace.Dispose` 或切换仓库时自动解除阻塞并关闭弹窗。若当前正打开另一个模态框（如 Submodules 对话框），先暂存并在 askpass 结束后恢复。
  - 口令输入框默认掩码并提供眼睛显隐开关，未明文显示时设置 Viva `HitOptions.Secure = true`（确保无障碍/镜像路径拿不到明文）；提交或取消后立即清空编辑器缓冲区。口令、`VIFF_ASKPASS_TOKEN` 与完整 `argv` 均不写入设置、日志或诊断包。

## 代价

- 每次启用 askpass 的交互式远程命令需要起停一条临时回环监听，且在提示口令时额外启动一次极短生命周期的 `viff` helper 子进程（无弹窗场景不触发子进程）。
- 若用户未启用 `ssh-agent`，每次手动交互命令仍需输入一次口令（Viff 不在内存中跨命令缓存口令），而后台自动抓取依赖 `ssh-agent` 或无口令私钥。
- 只读观察模式下的 `ssh://host/path` 远程仓库（[0043](0043-remote-ssh-readonly.md)）仍保留 `BatchMode=yes`，WSL 仓库（[0038](0038-wsl-repositories.md)）仍完全由发行版内的 Linux Git 与 SSH 处理，均不走本机弹窗。

## 复审条件

- 若未来需要支持只读观察 `ssh://` 远程仓库（0043）的密码/口令认证或主机密钥一键信任，可沿用同一套 `Workspace` askpass 队列去掉 `BatchMode=yes` 并评估连接复用。
- 若未来支持通过本地 HTTPS `GIT_ASKPASS` 输入账号密码/令牌，可复用当前回环 IPC 与弹窗通道。
- 若用户强烈要求在同一会话内短时记住已解锁的 SSH 口令或托管 `ssh-agent`，需单独评估内存安全与锁屏清理策略并单独立项。
