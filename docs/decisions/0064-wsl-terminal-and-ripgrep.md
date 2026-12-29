# 0064 WSL 仓库的发行版终端直通与 ripgrep 搜索

- 状态：已采用（2026-12）
- 更新：[0028](0028-integrated-terminal.md)、[0037](0037-content-search.md)、[0038](0038-wsl-repositories.md)

## 背景

[0038](0038-wsl-repositories.md) 让 Windows 版 Viff 打开 `\\wsl.localhost\<发行版>\<路径>` 时通过发行版内的 `git` 执行版本控制命令，但留下了两处跨系统割裂：

1. **内置终端落回 Windows 宿主**：终端工具窗直接把 `\\wsl.localhost\...` 作为 `CreateProcess` 的工作目录启动 PowerShell / `cmd.exe`；`cmd.exe` 不支持 UNC 当前目录而退化到 `C:\Windows`，用户也无法在终端里直接使用发行版内的构建工具、SSH 密钥与 hooks 环境。
2. **`rg` 搜索跨 9P 读取工作树**：内容搜索在 `auto` 或 `rg` 模式下调用 Windows 侧 `rg.exe` 遍历 `\\wsl.localhost` 路径，每个文件和目录都要经过 9P 重定向器往返，明显慢于在发行版原生文件系统内直接运行 `rg` 或 `git grep`。

## 替代项

- **终端继续启动 PowerShell 并在启动后注入 `wsl -d ...` 输入行**：会在终端回看区留下人造命令回显，且退出发行版 shell 后仍停留在宿主 PowerShell，退出状态与标签生命周期不一致。直接让 ConPTY 承载 `wsl.exe -d <distro> --cd <linuxPath>` 更干净。
- **把设置里的 Windows `RipgrepPath` 转成 `/mnt/c/...` 在 WSL 内执行**：在 Linux 内启动 Windows PE 版 `rg.exe` 仍要走跨系统互操作与路径映射，没有性能收益，甚至因输出路径分隔符为反斜杠破坏解析。

## 决定

1. **终端启动规格收口到 `app.Workspace.TerminalLaunch()`**：
   - `internal/ui` 不直接解析 `wslpath`。在 Windows 平台且当前仓库为 WSL 路径时，`TerminalLaunch` 返回 `Shell: "wsl.exe"`、`Args: ["-d", distro, "--cd", linuxPath]`、`Dir: ""`（宿主进程以本机家目录启动，避免 Win32 UNC 工作目录退化），状态栏标签显示 `<distro>:<linuxPath>`。
   - 非 WSL 仓库保持原有本机默认登录 shell 与仓库根工作目录。
2. **WSL 内容搜索优先使用发行版内 `rg`**：
   - `Runner.SearchContent` 识别 `wslpath.Is(repo.Root)`：先按发行版探测并缓存 Linux 侧是否安装了可用的原生 `rg`（排除 `/mnt/<盘符>/*` 的 Windows 互操作包装脚本，并执行 `--version` 确认可执行；成功结果按进程期缓存，失败不缓存，后续若 `execvpe` 失败则自动清除缓存）。
   - `auto` 模式下：发行版内存在 `rg` 时通过 `wsl.exe -d <distro> --cd <linuxPath> --exec rg --json ...` 直接在 Linux 文件系统内搜索；不存在时回退发行版内的 `git grep`（不跨 9P 调用 Windows `rg.exe`）。
   - 显式指定 `rg` 模式时：优先运行发行版内 `rg`；发行版未安装 `rg` 时返回 `ErrRipgrepMissing` 提示安装或切回 `auto`/`git`。设置页配置的 Windows `RipgrepPath` 不注入 WSL，规则与 `GitPath`（[0038](0038-wsl-repositories.md)）一致。

## 代价

- 同一窗口先在 WSL 仓库打开终端标签、随后切换到本机 Windows 仓库时，已运行的 WSL 终端会话按既有规则（[0028](0028-integrated-terminal.md)）保持原发行版 shell 不被强杀，新建标签才进入新仓库。
- 用户如果在 Windows 上安装了 `rg.exe` 但在 WSL 发行版内未安装 `ripgrep`，`auto` 模式在 WSL 仓库上会改走发行版内的 `git grep`（实际仍比跨 9P 跑 Windows `rg.exe` 更快），显式选 `rg` 则需在发行版内 `apt install ripgrep`。

## 复审条件

- 用户需要在 WSL 仓库下同时打开「发行版终端」和「Windows 宿主 PowerShell」时，在终端工具栏 `+` 菜单提供显式下拉选择，不改变默认进入发行版的行为。
- 未来若在设置页增加按环境（本机 / WSL 发行版）区分的工具路径配置，再评估是否支持自定义发行版内 `rg` 绝对路径。
