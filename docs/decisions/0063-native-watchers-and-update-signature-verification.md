# 0063 Linux/Windows 原生文件监听、更新防降级验签与编辑器环境隔离

- 状态：已采用（2026-12）
- 更新：[0003](0003-file-watching.md)、[0023](0023-app-update.md)

## 背景

1. **非 macOS 文件监听延迟**：[0003](0003-file-watching.md) 此前仅在 macOS 接入 FSEvents，Linux 与 Windows 一直停留在 `.git` 5 秒、工作树 30 秒轮询。外部编辑器或终端 AI 工具修改代码后，切回 Viff 最多要等 30 秒才看到变更。
2. **应用内更新缺少签名防降级校验**：[0023](0023-app-update.md) 的复审条件明确指出，一旦发布流水线支持 Developer ID / Authenticode 签名，安装前应核验新包签名。若已签名的正式安装允许被替换为未签名或不同团队签名的二进制，单靠 HTTPS + `SHA256SUMS` 无法阻止发布资产被一并篡改后的签名降级。
3. **宿主 `GIT_EDITOR` 劫持非交互改写**：Git 对编辑器配置的优先级为 `GIT_EDITOR` > `-c core.editor` > `VISUAL` > `EDITOR`（序列编辑器为 `GIT_SEQUENCE_EDITOR` > `-c sequence.editor`）。当用户从导出 `GIT_EDITOR=false`、`GIT_EDITOR=vim` 等变量的终端或自动化宿主启动 Viff 时，`Runner` 继承了 `os.Environ()` 中的 `GIT_EDITOR`，导致 `reword`、`squash`、交互式 rebase 及冲突后 `continue` 传入的 `-c core.editor=...` 被 Git 忽略而报错或挂起。

## 替代项

- **引入 `fsnotify` 等第三方监听库**：`fsnotify` 本身不提供递归目录树监听，仍需自行遍历目录、动态补充新建子目录、过滤 `.git/objects` 并控制描述符上限；而 `golang.org/x/sys` 已是现有直接依赖，直接调用 `inotify` 与 `ReadDirectoryChangesW` 更可控且零新增第三方依赖。
- **对所有构建一律强制要求 Developer ID / Authenticode**：会直接破坏当前默认 ad-hoc / 未签名便携构建的自更新能力。采用「不低于当前运行实例签名等级」的防降级策略，既兼容无证书构建，又能在正式签名发布后自动锁定发布者身份。
- **在 `Runner` 中固定注入 `GIT_EDITOR=true`**：会反向覆盖 `rewrite.go` 自身传入的 `-c core.editor=cp ...`。正确做法是剥离继承环境中的 `GIT_EDITOR`、`GIT_SEQUENCE_EDITOR`、`VISUAL`、`EDITOR`，仅以最低优先级的 `EDITOR=true` 兜底。

## 决定

1. **Linux `inotify` 原生监听（`internal/platform/watch_linux.go`）**：
   - 使用 `unix.InotifyInit1` 与唤醒管道递归订阅工作树及外部 `MetaDir`/`CommonDir`，跳过 `.git/objects`、`.git/lfs`、`.git/logs`。
   - 新建或移入子目录时动态补挂监听，并补扫已落地文件；单仓库监听目录上限设为 `8192`，超限或遇到内核 `ENOSPC` 时自动降级回 5 秒 / 30 秒有界轮询。
   - 沿用 250 ms 去抖合并与 30 秒 `.git` 指纹兜底校验。
2. **Windows `ReadDirectoryChangesW` 原生监听（`internal/platform/watch_windows.go`）**：
   - 对本机磁盘仓库使用 `FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE` 与 `FILE_FLAG_OVERLAPPED` 打开根目录并启用 `bWatchSubtree=true` 单句柄子树监听；`Close()` 通过 `CancelIoEx` 与事件句柄同步回收重叠 I/O。
   - `\\wsl.localhost` 仓库保持 5 秒有界轮询（延续 [0038](0038-wsl-repositories.md)），不长期占用 9P 目录句柄。
3. **应用内更新签名防降级校验（`internal/updater`）**：
   - macOS：除既有 `codesign --verify --deep --strict` 外，读取当前运行 `.app` 的 `TeamIdentifier`；若当前应用带有正式 Apple 团队标识（非 `not set`），强制要求新包具备有效 Apple 证书链且 `subject.OU` 与当前 `TeamIdentifier` 完全一致。
   - Windows：通过 `wintrust.dll` 的 `WinVerifyTrust`（开启 `WTD_CACHE_ONLY_URL_RETRIEVAL` 避免安装期额外联网）检测当前 `viff.exe`；若当前程序拥有受信任的 Authenticode 签名，则强制要求待替换的新 `viff.exe` 同样通过 `WinVerifyTrust` 校验。
4. **Git 编辑器环境变量隔离（`internal/gitcli`）**：
   - `Runner` 构建子进程环境时剔除宿主继承的 `GIT_EDITOR`、`GIT_SEQUENCE_EDITOR`、`VISUAL`、`EDITOR`，并以 `EDITOR=true` 作为最低优先级非交互兜底（显式配置的 `Runner.Env` 仍在其后追加生效）。

## 代价

- Linux `inotify` 需要为工作树内非 `.git/objects` 的每个目录占用一个 watch descriptor（单仓库封顶 8,192 个）；目录数超过上限的超大型仓库仍会退回有界轮询。
- Windows `ReadDirectoryChangesW` 打开了根目录句柄；尽管声明了 `FILE_SHARE_DELETE`，移动或删除正在打开的仓库根目录本身时仍可能受 Windows 文件系统语义约束。
- 未签名的便携版/ad-hoc 构建在升级时仍只校验 HTTPS、`SHA256SUMS` 与可执行格式（macOS 另校验 ad-hoc `codesign` 完整性），只有当前实例本身已签名时才会强制启用发布者身份锁定。

## 复审条件

- Linux 用户在多仓库同时打开时遇到 `fs.inotify.max_user_watches` 耗尽反馈：评估按全局预算分配目录配额或仅对活跃窗口挂载工作树 `inotify`。
- Windows 实机发现特定杀毒软件或网络映射盘上 `ReadDirectoryChangesW` 持续报缓冲区溢出：按文件系统类型自动降级为有界轮询。
- 所有官方发布渠道全面固定单一 Developer ID / Authenticode 证书主体后：可将签名主体白名单编译进官方构建变体，同时为本地 `dev` 构建保留跳过机制。
