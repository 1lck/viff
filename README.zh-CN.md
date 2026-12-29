<div align="center">

<img src="assets/branding/icon.png" width="128" height="128" alt="Viff" />

# Viff

**轻量、原生的 Git 与 Subversion 桌面客户端，内置项目浏览与工作树文本编辑、中英文界面与可选的 AI 提交说明。**

Go + Viva。无需 Electron，无需 WebView，不捆绑浏览器运行时。

[English](README.md) · [简体中文](README.zh-CN.md)

[![CI](https://github.com/1lck/viff/actions/workflows/ci.yml/badge.svg)](https://github.com/1lck/viff/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27.3%2B-00ADD8.svg)](https://go.dev/dl/)

[功能](#轻量也能覆盖完整的-git-工作流) · [交流群](#加入交流群) · [参与贡献](CONTRIBUTING.md) · [下载](https://github.com/1lck/viff/releases)

</div>

![Viff 深色界面：勾选的变更、并排 Diff 与提交历史](docs/screenshots/diff-dark.png)

## 让工具轻一点，让工作流完整一点

Git 仍是核心。围绕它，Viff 提供项目浏览与 Quick Open、工作树文本编辑、
图片 diff、中英双语界面，以及可选的 AI 提交说明。它使用 Go 和
[Viva](https://github.com/vivaui/viva) 编写，不依赖浏览器引擎绘制界面，
通过本机安装的 Git 执行操作。

- **分发轻量**：一个应用可执行文件，加上许可证文件，不需要安装独立浏览器运行时或本地服务。
- **原生桌面基础**：Viva 负责绘制与平台集成，Viff 不采用 Electron 或 WebView。
- **沿用你的 Git**：使用现有仓库、远端、钩子及凭据配置，在 Console 中查看实际执行的命令和输出。
- **按需加载**：历史分页读取，Diff 按需打开，避免启动时把大仓库的全部内容一次加载进来。

作为可复现的体积参考：2026 年 11 月 5 日发布的 v0.2.0 安装包中，
**macOS arm64 可执行文件为 12.13 MiB，Windows amd64 为 13.67 MiB**
（`-trimpath -ldflags="-s -w"`，仅统计可执行文件）。压缩包大小、本机 Git 和运行内存不在这个数字内。

“轻量”是设计目标，不是未经测量的性能承诺。实际内存与启动耗时取决于仓库、平台和渲染环境，
目前不宣称具体内存占用，也不使用“比某产品快几倍”的对比数字。

## 加入交流群

欢迎加入 Viff 交流群，分享使用体验、提出问题，并获取最新动态。

<p align="center">
  <img src="docs/assets/community/wechat-group.png" width="240" alt="Viff 微信群二维码">
</p>

<p align="center"><sub>使用微信扫码加入交流群。群二维码会周期性过期，如无法加入，欢迎在 Issue 中告知，我们会更新。</sub></p>

## 轻量，也能覆盖完整的 Git 工作流

| 场景       | 功能                                                                                                                              |
| ---------- | --------------------------------------------------------------------------------------------------------------------------------- |
| 查看改动   | 可调整分栏宽度、折叠未更改片段的并排 Diff、统一 Diff、`与剪贴板对比` 及 `任意双文件对比`、语法 / 词级 / 移动代码块高亮、内容哈希驱动的「已审阅（Reviewed）」文件进度（外部工具改写磁盘文件后自动失效重审）与 Diff 审查批注篮（一键复制结构化 Markdown 提示词给外部 AI 代理）、搜索、同步滚动、多页签、PNG/JPEG/GIF/WebP/SVG 四模式图像对比（并排、滑动分割、洋葱皮叠影、像素差异；SVG 支持图形与 XML 源码切换）、右边缘改动标记                            |
| 整理提交   | 按文件、文件夹（支持嵌套树与单子目录前缀聚合）或整组勾选后直接提交这些文件的工作树内容；也可按块或选中行精细暂存后提交索引；支持按所选路径局部储藏（Partial Stash）或搁置到本地补丁暂存架（Shelf，支持单文件预览与选择性恢复）；取消暂存、回滚、Amend、Sign-off、提交并推送；说明区可折叠，支持可选的 AI 提交前变更自检（Spot Check）、AI 生成提交说明与分支 PR 描述 |
| 管理工作区 | 多仓库、各仓库独立提交草稿、分支 `↑Ahead / ↓Behind` 偏离指示与工作区批量 `全部抓取` / `全部更新` / `批量推送…`、从项目菜单在独立窗口打开仓库、Project 面板按工作区聚合与切换、目录分组、命名 ChangeList、从父目录发现子仓库                    |
| 阅读历史   | 提交图（stash 挂在其基于的提交上，可右键应用或删除）、提交说明或 Pickaxe 差异检索（`-S` / `-G`）、分支 / 作者 / 路径筛选、单提交与多提交已更改文件（支持按目录树分组）、所选行区间演化历史（`git log -L`）、Blame、Reflog、历史仓库树                                         |
| 浏览与编辑 | Project 面板（目录折叠、状态着色）、Quick Open、只读查看（可选代码缩略图）、PNG/JPEG/GIF/WebP/SVG 预览、Markdown 排版、CSV/TSV 表格、Blame、文件历史，以及工作树 UTF-8 文本编辑（不超过 1 MiB，保存后也需在上限内） |
| 操作分支   | Checkout、Merge、Rebase、交互式与 `Autosquash` 自动整理变基（支持针对历史提交一键创建 `fixup!` / `squash!` 提交）、交互式 `git bisect` 二分排查向导、Cherry-pick、Revert、Reset、借助 Stash 切换分支 |
| 撤销操作   | ⌘Z 撤销本会话内上一次本地提交、合并、rebase、检出或分支改动                                                                       |
| 解决冲突   | Ours / Result / Theirs 三栏（含可折叠共同祖先 `Base` 栏及相对 `Base` 的词级差异高亮），中间 Result 栏可直接编辑，逐块接受 `Ours` / `Theirs` / `Both` / `Base` 以及对无重叠冲突块的一键 `自动合并` 应用到结果缓冲区，带陈旧检测的保存，显式标记解决，可复制冲突上下文给外部 AI |
| 多工作目录 | 并行 Worktree 驾驶舱（实时展示各关联工作树的 `干净 / N 项改动 / N 项冲突` 与相对当前分支的 `↑Ahead / ↓Behind` 胶囊，支持一键 `对比改动…`、`合并到当前分支…` 与 `新窗口打开`），从新分支或已有分支创建 Worktree，管理子模块，保护未提交改动                                                                       |
| 大文件     | 检测 Git LFS 规则与缺失依赖；可从 LFS 标记或 Git 工具窗口菜单按需统计受管文件并复制清单                                            |
| 同步协作   | Fetch、Pull、Push、force-with-lease、远端、补丁、应用内 SSH/HTTPS 认证弹窗、签名与凭据设置                                       |
| 网页协作   | 在 GitHub、GitLab、Bitbucket 或 Gitea 打开提交、分支、比较与创建 PR 的页面                                                        |
| 执行命令   | 内置终端，在当前仓库打开（含 `ssh://` 远程仓库的一键 `ssh -t` 远端终端）；支持多个标签页、滚动回看、选择复制、粘贴、清屏、重启与缩放 |
| 打开 WSL 仓库 | Windows 版可直接打开发行版内的仓库：Git、内置终端与 `rg` 搜索均在发行版内执行，文件经 `\\wsl.localhost` 读取                                |
| 连接远程仓库 | 以 `ssh://host/path` 打开 Linux/macOS 服务器上的工作区：默认只读观察（macOS/Linux 自动启用 `ControlMaster` 连接复用），支持一键打开 `SSH 终端` 及显式确认后的当前会话远程 Git 写入（暂存、提交、储藏、分支、抓取/拉取与推送） |
| 键盘驱动与改键 | 全局命令面板（`⇧⌘P` / `Ctrl+Shift+P`，支持 `>` 命令、`@` 分支、`/` 仓库与工作树前缀模糊检索），以及「设置 → 快捷键」中的 `默认（IntelliJ）` / `VS Code` 键位预设与带冲突检测的自定义按键录制 |
| 使用母语   | 界面支持英文与简体中文，默认英文，可在 设置 → General → Language 切换                                                             |

在 Log → Branch 中可直接输入名称搜索本地分支、远端分支和标签。
用 ↑/↓ 选择、Enter 应用筛选，或按 Esc 取消。

在日志分支树右键单击分支，或打开分支弹窗中的分支子菜单，选择「复制分支名」。
远端分支会带上远端名，例如 `origin/feature/search`。

在提交详情的提交信息面板中，可以拖选或双击选词（`⌘A` 全选、`⌘C` 复制选区），点击右上角的一键复制按钮，或右键选择「复制」/「复制提交信息」。在日志提交列表、blame 注解与提交输入框的右键菜单中也可直接选择「复制提交信息」。

**界面默认英文，可在 设置 → General → Language 切到简体中文。**

**ChangeList 是文件分组，不是独立的 Git 索引。** 勾选文件后，**提交**与**提交并推送…**
会直接提交这些勾选项的工作树内容——修改、新增/未跟踪与删除都算——不需要先暂存；
未勾选但已暂存的内容保持暂存，且不会进入这次提交。没有勾选时默认行为不变：提交
**全部已暂存文件**，即使开启了清单筛选；筛选后的批量暂存仍只处理可见文件。勾选本身
从不暂存，**Stage Selected** 仍可用于精细暂存。勾选文件同时有已暂存与未暂存改动时，
面板会说明将提交工作树版本并先确认；合并或 cherry-pick 进行中只能提交整个索引，
会提示取消勾选或先完成该操作。

**AI 辅助功能是可选的，默认关闭。** 启用后，生成提交说明、分支「生成 PR 描述…」与非阻断的「提交前变更自检（Spot Check）」只会把有界文本差异（最多 8 个非锁文件、单文件 4,000 字符）在你确认后发送到你自己配置的端点，边界见[隐私说明](docs/privacy.md)与 [ADR 0073](docs/decisions/0073-ai-pr-description-and-spot-check.md)。

**冲突查看器可直接编辑合并结果。** 中间 Result 栏支持输入与逐块 Ours / Theirs / Both 选择；
`Save Merge Result`（⌘S）会重读文件并拒绝覆盖外部修改，`Mark as Resolved` 仍是显式步骤。
二进制、过大、子模块、符号链接、标记不可解析以及 Subversion/远端冲突仍只读。

**Copy for AI 只把冲突上下文复制到剪贴板**，交给外部工具；Viff 不调用模型、不发送任何内容。

**内容搜索不建索引。** 在文件中查找每次直接读取工作树，大仓库上的宽泛搜索可能需要数秒；
结果最多 300 条，超出时会提示缩小范围。

**文件预览保持原生、只读。** Markdown 和 CSV/TSV 可切换源码，提交中比较原始文本；
PNG/JPEG/GIF/WebP/SVG 支持 `并排对比`、`滑动分割`、`洋葱皮叠影` 与 `像素差异` 四种图像对比模式，
其中 512 KiB 以内的 SVG 在单文件查看与 Diff 中均可随时切换 `图形视图` 与 `XML 源码`。
不支持 Office、PDF 渲染（需用外部应用打开），不执行 HTML、脚本、公式或远程内容。
Markdown 排版上限 256 KiB；表格最多预览 1,000 行、64 列、16,000 个单元格；
单条记录超过 1 MiB 或 256 个字段时不渲染表格，仍可切换源码。图片解码上限 16,777,216 像素。
文件读取仍限于 8 MiB。详见 [ADR 0061](docs/decisions/0061-file-preview.md) 与
[ADR 0072](docs/decisions/0072-image-diff-modes-and-svg-webp.md)。

**ripgrep 是可选项，不随应用打包。** 默认的 `auto` 模式在已安装时优先使用它，否则回退 Git grep。

<details>
<summary>查看浅色主题</summary>

![Viff 浅色界面：Diff 与所选提交详情](docs/screenshots/diff-light.png)

</details>

截图来自真实 Viva 无头测试，使用可销毁的演示仓库。

## 支持的版本控制

Viff 在同一个窗口里同时服务 Git 与 Subversion 仓库。后端不支持的能力入口会被隐藏，
而不是显示出来再报错；取舍理由见 [0025](docs/decisions/0025-svn-support.md)。

Subversion 使用本机安装的 `svn`。在 **设置 → 常规 → Subversion 可执行文件** 中留空
**svn 路径** 时，Viff 会先查找 `PATH`，在 macOS 上找不到时再查找 Homebrew 的默认安装路径。
打开 SVN 工作副本之前即可设置自定义路径。

| 能力                                              | Git                  | Subversion                     |
| ------------------------------------------------- | -------------------- | ------------------------------ |
| 检出/打开、状态、diff、blame、文件内容            | 有                   | 有                             |
| 历史                                              | 有（提交图）         | 有（线性，需要本地缓存）       |
| update / commit / revert / add / delete           | 有                   | 有（部分提交用目标集表达）     |
| 分支切换、创建、删除                              | 有                   | 有（目录 + `switch`）          |
| 冲突展示与应用内结果编辑                          | 有                   | 仅展示                         |
| 属性编辑（`svn:ignore`、`svn:eol-style`）         | 不适用               | 已支持右键添加 `svn:ignore`（其他属性尚未实现） |
| lock / unlock                                     | 不适用               | 尚未实现                       |
| rebase、cherry-pick、reset、交互式 rebase、bisect | 有                   | 不适用                         |
| stash                                             | 有                   | 不适用                         |
| worktree、reflog、submodule                       | 有                   | 不适用                         |
| 暂存区（部分暂存）                                | 有                   | 不适用                         |

**Subversion 有三处日常使用中会遇到的差异：**

- **历史需要访问仓库。** 工作副本本身不含历史，所以 Viff 向仓库查询并保留有界本地缓存；
  仓库不可达时若存在已缓存的历史，会在日志工具栏显式标注「离线缓存（可能过期）」，绝不把旧结果伪装成最新在线数据；没有可用缓存时直接报错。
- **没有暂存区。** 提交改用显式的提交目标集：在提交区勾选本次要提交的文件。
- **提交是远程原子操作。** 没有本地提交；中断后必须重新查询工作副本而不是自动重试，
  已完成的提交也无法在本地撤销。

## macOS 提示“无法打开 Viff.app”

如果 macOS 提示“Apple 无法验证 Viff.app 是否包含可能危害 Mac 安全或泄漏隐私的恶意软件”，
通常是因为手动下载的安装包尚未经过 Apple 公证。请先确认应用来自可信的
[GitHub Releases](https://github.com/1lck/viff/releases)，然后选择以下任一方式：

<p align="center">
  <img src="./docs/assets/screenshots/macos-app-verification-warning.png" width="492" alt="macOS 提示无法打开 Viff.app">
</p>

1. 在“应用程序”中按住 Control 键点按 `Viff.app`，选择“打开”，再在确认对话框中选择“打开”。
2. 如果仍被阻止，打开“系统设置 > 隐私与安全性”，在安全性提示旁点按“仍要打开”，然后再次启动应用。
3. 也可以在终端中移除下载文件的隔离标记：

   ```bash
   sudo xattr -dr com.apple.quarantine /Applications/Viff.app
   ```

上述命令只应对你确认来源可靠的应用使用。

## ⭐ 特别鸣谢

<p align="center">
  <a href="https://linux.do/">
    <img src="./docs/assets/special-thanks/linux-do.png" width="42%" alt="LINUX DO">
  </a>
</p>

<p align="center">
  <strong>关于 AI 的一切，欢迎前往 <a href="https://linux.do/">LINUX DO</a>！祝社区越来越好～</strong>
</p>

## 贡献者

感谢所有参与 Viff 开发和改进的贡献者。

<a href="https://github.com/1lck/viff/graphs/contributors">
  <img src="https://raw.githubusercontent.com/1lck/viff/chart-assets/contributors.svg" alt="贡献者">
</a>

## 许可与致谢

Viff 原创代码采用 [MIT 许可证](LICENSE)。Viva、JetBrains Mono、IntelliJ Platform 图标及其它依赖
保留各自许可，详见[第三方声明](THIRD_PARTY_NOTICES.md)。

界面参考了 IntelliJ IDEA 的 Git 工作流。Viff 是独立项目，与 JetBrains 没有关联，也未获得其背书。

## Star History

<a href="https://www.star-history.com/#1lck/viff&Date">
  <img alt="Star History 图表" src="https://raw.githubusercontent.com/1lck/viff/chart-assets/star-history-light.svg" width="100%" />
</a>
