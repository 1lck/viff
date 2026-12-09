# 0057 应用内 HTTPS 认证弹窗（GIT_ASKPASS）与凭据引导

- 状态：已采用（2026-12）

## 背景

[ADR 0054](0054-ssh-askpass.md) 已经通过回环通道与 `SSH_ASKPASS` 解决了带口令 SSH 私钥的弹窗问题，但对需要用户名/密码或个人访问令牌的 HTTPS 仓库仍未生效（Issue #133）：

- `internal/gitcli/runner.go` 为所有 Git 子进程注入了 `GIT_TERMINAL_PROMPT=0`，防止 GUI 启动的 Git 卡死在不可见的终端提示上。
- 在没有全局或系统级 `credential.helper`（例如内网 Windows 虚拟机无法使用在线 Git Credential Manager、或全新环境中未配置助手）时，Git 执行 `clone` / `fetch` / `pull` / `push` 等 HTTPS 操作会直接失败并返回 `ErrAuth`（`could not read username` / `could not read password`），应用既不弹出输入窗口，也没有给出直达 `credential.helper` 设置的入口。
- 同时，Git 在存在已配置的 `SSH_ASKPASS` 或 `SSH_ASKPASS_REQUIRE=never` 时也不会自动把 HTTP(S) 认证转给 `SSH_ASKPASS`，需要独立尊重并处理 `GIT_ASKPASS`。

## 替代项

- **仅改善错误文案，仍要求用户在终端配置凭据助手**：无法解决首次 Clone 或临时输入账号/令牌的场景，对普通桌面用户和内网环境仍不友好。
- **在 Viff 设置里新增或持久化保存 Git 账号密码**：违背 [0016](0016-git-settings.md) 与 [docs/privacy.md](../privacy.md) 的凭据边界，也无法替代企业/系统各类 `credential.helper` 协议与多仓库凭据区分。
- **直接让 Git 回退到控制台提示**：在 GUI 进程（尤其是 Windows `CREATE_NO_WINDOW`）下没有可用的控制台，会导致进程挂起或闪烁控制台窗口。

## 决定

- **复用回环 IPC 并注入 `GIT_ASKPASS`**：
  - 所有已经通过 `gitcli.WithAskpass(ctx)` 显式标记的手动交互远程操作（Clone、Fetch、Pull、Push、UpdateBranch、UnshallowRepository、删除远端分支/标签、PushTag、更新/添加子模块等），在 `Runner.attachAskpass` 中除 `SSH_ASKPASS` 外，同样按需注入 `GIT_ASKPASS=<exe>`。
  - `SSH_ASKPASS` 与 `GIT_ASKPASS` 的注入条件各自独立：外部已设置且可执行 `GIT_ASKPASS` 时保持尊重；`SSH_ASKPASS_REQUIRE=never` 或外部已有 `SSH_ASKPASS` 不阻断 `GIT_ASKPASS` 注入，避免彼此互相屏蔽。
  - 后台自动抓取（quiet `Fetch`）与常规状态刷新不带 `WithAskpass`，保持静默。
- **区分用户名明文输入与密码/令牌掩码输入**：
  - 在 `gitcli.AskpassMode` 新增 `AskpassText`（用于 `Username for ...` / `User Name` / `Login` 等非密钥提示），UI 渲染为普通文本框（Title 为 `Git Authentication`），方便用户核对并输入用户名。
  - 凡提示中包含 `password`、`passphrase`、`token`、`secret`、`pin` 或无法明确判定为纯用户名的，一律回退为 `AskpassSecret`（`HitOptions.Secure = true` 掩码输入，支持眼睛按钮临时显隐），确保秘密字段绝不会明文暴露在辅助功能/命中树中。
  - 延续 0054 的安全边界：输入的用户名与密码/令牌仅在当前命令生命周期内通过回环通道（带 256-bit 随机 bearer token）传给 Git，提交或取消后立即清空编辑器缓冲区，绝不落盘、记入日志或进入诊断包；用户取消一次即抑制同一命令的后续重试，错误分类同步识别 `could not read password` 为 `ErrAuth`。
- **认证失败后的设置引导**：
  - `Workspace.NotifyError` 在遇到非 SVN 的 `ErrAuth` 且 UI 已接线 `OpenGitSettings` 时，在错误通知上附带 `Git Settings…`（`Git 设置…`）按钮，点击直接打开「设置 → Git」页，配合 `Credential helper` 下方的说明帮助用户按需配置 `store`、`cache`、`manager`、`osxkeychain` 等助手（见 [0016](0016-git-settings.md)）。

## 代价

- Viff 本身仍不内置凭据存储：如果用户既未配置任何可用的 `credential.helper`，也未由环境提供外部 `GIT_ASKPASS`，每次手动执行 HTTPS 远程操作时都需要重新输入用户名与密码/令牌；后台自动抓取在未缓存凭据时会静默失败。
- `Username` 与 `Password` 的模式识别基于 Git 标准英文提示（运行时已固定 `LC_ALL=C` / `LANGUAGE=C`）；如果极少数第三方凭据包装脚本在忽略 `LC_ALL=C` 的情况下输出自定义文本且不包含常见关键字，会保守落入 `AskpassSecret` 掩码框，不会影响输入功能，仅表现为输入时默认隐藏字符。
- 欢迎页及主窗口的错误通知按钮通过 `Workspace.OpenGitSettings` 回调驱动，仅在 UI 运行时可用，纯 `app` 无头测试需显式注入或留空。

## 复审条件

- 若未来用户强烈需要「仅在当前会话或重启前短时记住已通过的 HTTPS 凭据」，或需要内置简单的内存/系统钥匙串凭据助手，应单独立项并重新评估隐私承诺与清除机制。
- 若未来只读远程模式（[0043](0043-remote-ssh-readonly.md)）扩展到 HTTPS 或开放交互认证，需重新审视非本地仓库的凭据与会话生命周期。
