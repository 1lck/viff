# 功能指南

用 Go 和 [Viva](https://github.com/vivaui/viva) 编写的原生 Git 客户端，内置项目浏览与工作树文本编辑、中英双语界面与可选的 AI 提交说明。界面与交互参照最新版 IntelliJ IDEA 的新 UI（Islands 主题），目标是低内存，并保证 Git 状态正确。

设计文档见 [docs/design.md](design.md)，架构决策见 [docs/decisions](decisions/README.md)。

## 功能

- **欢迎页**：最近项目（支持搜索和移除，不存在的路径标红）、打开、克隆、新建仓库，也可以把文件夹拖进窗口。搜索框在有查询词时同时匹配工作区里已添加的仓库，因此最近列表装不下的项目也能直接找到并打开，见 [0041](decisions/0041-commit-time-and-clock-format.md)。默认只按仓库名称做子串匹配；搜索框右侧的 Name / Path 可切到完整路径（子序列匹配），用于按父目录或路径片段筛选，见 [0044](decisions/0044-repository-name-search.md)。
- **多仓库工作区**：欢迎页或项目菜单的 Repositories 可添加仓库、统一查看分支与 `↑Ahead / ↓Behind` 偏离及改动计数、切换和移除条目，并支持在总览底部（或项目菜单）执行工作区级 `全部抓取（Fetch All）`、`全部更新（Update All）` 与 `批量推送…（Push All…）`（后台扫描所有带待推送提交或未关联上游的本地分支，按仓库勾选后顺序串行推送并在写前重查当前检出分支与 `HEAD` 提交哈希防陈旧错位），见 [0069](decisions/0069-worktree-cockpit-and-multi-repo-sync.md)。打开不是仓库的父目录时，Viff 会提供发现对话框，扫描并勾选其中的子仓库批量导入（包括仓库内嵌套的仓库、submodule 与 linked worktree）；扫描在后台执行、可取消，结果不会自动改变工作区，见 [0036](decisions/0036-repository-discovery.md)。点击文件会先切到所属仓库再查看 Diff；移除不删除磁盘文件，切换保留当前窗口内各仓库的提交说明草稿。通过左上角项目菜单的「在新窗口中打开…」可选择另一个仓库，各窗口保留自己的活动仓库、编辑页签、终端和草稿，已添加仓库与偏好设置在窗口间共享。重新启动时打开一个窗口，见 [0052](decisions/0052-repository-windows.md)。工作区里有多个仓库时，Project 面板会用 Workspace 根节点列出它们，行内显示分支与改动摘要，点击非活动仓库即切换，见 [0046](decisions/0046-multi-repository-projects.md)。
- **远程仓库（SSH，默认只读 + 会话级写入与 SSH 终端）**：欢迎页或项目菜单的“打开远程仓库…”输入主机（`dev`、`me@host:2222`）与服务器上的绝对路径（`/srv/app`）。Viff 用系统 `ssh` 在服务器上执行 Git（macOS 与 Linux 自动通过 `0700` 私有临时目录启用 OpenSSH `ControlMaster` 连接复用，关闭仓库或退出时自动回收），读取状态、历史、diff、引用、文件树与工作树文件；打开时始终默认只读，随时可点击横幅的 `SSH 终端`（或底部 Terminal 工具窗）通过 `ssh -t` 直接进入服务器仓库目录的登录 shell，也可点击 `启用远程写入…`（或状态栏 `SSH · 只读` 徽标）经二次确认后在当前会话内解锁非交互式 Git 写操作（暂存、按块应用、提交、储藏、分支/标签更新、fetch/pull/push、非交互式 merge/rebase/cherry-pick/revert 与回滚），切换或关闭仓库后自动恢复只读。认证继承 `~/.ssh/config`、ssh-agent 与 known_hosts；文件变化靠每 5 秒轮询 `git status`（每第 6 次轮询补一次完整元数据刷新）。依赖本机磁盘或本机辅助脚本的能力（应用内文件编辑、冲突结果编辑、本地暂存架 Shelf、外部打开、ripgrep、交互式 rebase/改写历史、`git bisect`、worktree/submodule 增删）在远程模式下始终禁用，worktree/submodule 列表仍可只读查看。见 [0043](decisions/0043-remote-ssh-readonly.md) 与 [0074](decisions/0074-ssh-remote-terminal-and-session-writes.md)。
- **Commit 工具窗口**
  - 分组：Merge Conflicts / Staged / Changes / Unversioned Files，可按目录分组。
  - ChangeList：创建、重命名、删除清单，右键分配文件并按清单筛选。筛选仅影响未暂存和未跟踪文件；始终显示全部已暂存文件。没有勾选时提交仍包含全部暂存内容；有勾选时只提交勾选项，未勾选的暂存内容保持暂存。筛选后的批量暂存只作用于可见文件。
  - 暂存：悬停行上的 +/−，空格键，多选（Shift、⌘）后批量暂存，回滚，加入 .gitignore。
  - 复选框：每行前的复选框可勾选单个文件、目录或整组，暂存、取消暂存、回滚、查看 diff 等批量操作作用于勾选的文件；勾选同时是提交范围。点框只切换勾选，不触发行本身的单击行为。右键已勾选的文件、目录或整组时保留现有勾选与跨组多选，不清空选择；折叠节点里已勾选的文件仍计入批量操作，实际作用范围与勾选状态保持一致。
  - 提交：Amend，Sign-off，跳过钩子，⌘↩ 提交，“Commit and Push…”。有勾选项时，**提交范围就是勾选文件当前的工作树内容**：修改、新增/未跟踪与删除都直接提交，不必先暂存；未勾选但已暂存的内容保持暂存，也不进入这次提交。没有勾选时保持默认行为，只提交已暂存内容。按钮上方常驻范围说明（勾选数量、是否包含未暂存改动、未勾选但已暂存的条数），勾选文件同时有已暂存与未暂存改动时额外提示并二次确认，因为提交会记录工作树版本、替换该文件的已暂存版本。合并或 cherry-pick 进行中不能部分提交，勾选时提交按钮会禁用并提示取消勾选或先完成操作；rebase 中 Git 允许部分提交，行为与 Git 一致。Amend 同样按勾选范围改写：`git commit --amend --only` 只把勾选文件的工作树内容叠加到 HEAD，未勾选的暂存内容保持暂存。冲突文件仍按 Resolve 流程处理；没有配置远端时“Commit and Push…”不可点，悬停提示添加远端。实现与取舍见 [0050](decisions/0050-checked-files-commit-scope.md)。
  - 精细暂存：Stage Selected 仍可用，只暂存勾选的文件；Stage All、单行 +/−、块与选中行暂存都不变，需要“只提交已暂存内容”时取消全部勾选即可。
  - 折叠说明：说明输入区左侧的箭头可把输入框、拖拽条与两个提交按钮一起收起，把空间让给变更树；折叠状态在会话内保留。
  - AI 生成说明与提交前自检：Amend 行右侧的 AI 按钮按当前生效的规则生成一条提交说明并填入输入框，不自动提交；其左侧的自检图标（以及提交选项菜单 / AI 按钮右键菜单中的「提交前变更自检…」）可对当前提交范围（有勾选文件时为勾选的工作树内容，否则优先暂存区、其次工作树）执行非阻断的提交前差异自检（排查调试残留、硬编码敏感信息或明显逻辑缺陷，仅供参考、绝不拦截提交）；分支弹窗与本地分支子菜单亦提供「生成 PR 描述…」，基于 `merge-base` 汇总分支提交与有界差异生成可编辑、一键复制的 PR 标题与 Markdown 正文。端点、密钥与模型在设置的 AI 页配置，默认关闭，见 [0027](decisions/0027-ai-commit-message.md) 与 [0073](decisions/0073-ai-pr-description-and-spot-check.md)。右键 AI 按钮可切换提交信息规则、按项目分别选择或自行编写规则，并有一个「生成前先确认」开关；该开关默认开启，上述三项 AI 动作均在确认后才发请求，关闭后点一下即执行，见 [0035](decisions/0035-ai-prompt-rules.md)。按钮提示会显示当前生效的规则名，便于确认这次用的是哪一条。
  - 正在进行 merge、rebase 等操作时显示横幅，带 Continue / Abort。
- **Project 面板**：左侧 stripe 的文件夹图标或 ⌘1 打开，与 Commit 面板共用停靠区。顶部是仓库根节点（名称 + 路径）、工具条（Refresh、Collapse All、Expand All、Open File、Hide）和过滤框；下面是工作树的索引文件与未跟踪文件（ignored 除外），按目录折叠，按 Git 状态给文件名着色。工作区里有多个仓库时，根节点变为 Workspace，下面列出每个仓库及分支/改动摘要；活动仓库保留原有文件树，非活动仓库只显示仓库行，点击后才切换并加载它的文件树，见 [0046](decisions/0046-multi-repository-projects.md)。单击文件在预览页签中只读打开，双击固定；右键可外部编辑、看 blame、看文件历史、复制路径或在文件管理器中显示。⇧⌘O 打开 Quick Open，输入路径片段后回车打开，见 [0024](decisions/0024-file-browser.md)。工作树里的 UTF-8 文本文件可在查看器工具栏点 Edit（⌘E）进入编辑模式，见[应用内编辑](decisions/0042-in-app-editing.md)。
- **Stash 与暂存架（Shelf）页签**：
  - **Stash**：储藏整棵工作树或在变更列表右键「储藏所选更改…」只储藏指定路径（可包含未跟踪文件、保留索引）、应用、Pop、删除、转为分支，复制名称或修订号，并可查看 stash 中的文件 diff。操作前按 hash 重新定位条目，外部增删 stash 后不会作用到错位的 `stash@{n}`。
  - **暂存架（Shelf）**：在变更列表右键「搁置到暂存架…」或在 `Shelf` 页签工具栏将所选（或全部）已修改、已暂存及未跟踪文件搁置到 Viff 本地补丁暂存架（不触碰 Git `refs/stash`，Subversion 工作副本同样可用）；支持点击单文件预览着色补丁、整条恢复或右键单个文件选择性恢复（保留或移除），见 [0067](decisions/0067-partial-stash-and-local-shelf.md)。
- **补丁**：变更列表右键“Create Patch…”把选中的改动保存为 `.patch`（二进制和 CRLF 原样保留，重命名仍是 rename）；Git 工具窗口菜单可以把补丁应用到工作树或只应用到索引，应用失败时文件不变并显示 Git 的原始错误。
- **Diff**
  - 并排与统一两种视图，同步滚动，曲线连接相同块，词级高亮、移动代码块高亮（工具栏可开关，对 4,000 行以内的文件自动识别跨位置/跨缩进搬移的 3 行以上代码块并以独立色调与左边缘色条标示），按语言语法着色；Project 文件树右键与文件查看器支持「与剪贴板对比」以及「选为对比基准 → 与另一文件对比」，见 [0071](decisions/0071-compare-clipboard-moved-blocks-and-3way-conflict.md)。并排视图可拖动两条对比栏之间的分隔条调整左右宽度，聚焦分隔条后也可用左右方向键调整，双击恢复默认比例；比例保留在当前页签。
  - 横向滚动：最长的一行超出并排视图较窄的一栏（或统一视图的正文宽度）时，diff 底部会出现一条横向滚动条，并排视图两侧共用同一偏移、拖动时两栏同步；滚动条占用底部独立高度，不覆盖最后一行，右端让开改动标记或竖向滚动条，没有超长行时不显示。滚轮横向滚动与 Shift+滚轮仍可直接使用。
  - 折叠未更改片段：diff 中超过几个上下文行的相同代码默认收成一行「未更改的 N 行」，点击该行或聚焦后按 Enter / Space 即可展开；diff 工具栏的「折叠未更改的片段」按钮可整体关闭或重新开启折叠，并排与统一视图共用同一份折叠状态，见 [0045](decisions/0045-diff-folding-and-pane-resize.md)。
  - 跳转到源：diff 工具栏的编辑图标打开当前视图对应的文件——工作区 diff 打开工作区文件并刷新一次 Git 状态，提交 diff 打开该提交里的版本；同一来源已有页签时复用它并固定，没有时才新建。冲突视图与文件查看页签用的是各自的工具栏，不提供这个动作。
  - 文本选中：并排与统一视图的行内容都可鼠标拖选、双击选词，⌘C 复制、⌘A 全选（复制原始行内容，不含行号与 +/- 前缀）；并排视图两侧各自独立选中，互不串扰。选中或定位任意行后，可通过工具栏历史图标或右键菜单「查看所选行的历史…」追踪该行区间跨提交与重命名的演化补丁（`git log -L`），见 [0066](decisions/0066-line-history-and-pickaxe-search.md)；也可通过右键或工具栏「添加审查批注…」收集多处代码片段与修改要求到会话审查批注篮，一键 `Copy Review Prompt` 复制结构化 Markdown 提示词给外部 AI 工具，见 [0068](decisions/0068-content-hash-reviewed-and-review-basket.md)。
  - 内容哈希已审阅（Reviewed）追踪：在 Commit 变更树右键、Diff 工具栏或两次提交对比对话框中可将文件标记为「已审阅」，并支持一键跳到「下一个未审阅文件」；标记绑定文件当前内容哈希——暂存或取消暂存不会丢失已审状态，但外部 AI 或编辑器一旦修改了磁盘上的文件内容，刷新后该文件会自动恢复为未审阅，防止漏审，见 [0068](decisions/0068-content-hash-reviewed-and-review-basket.md)。
  - 改动标记：diff 右边缘一条窄带，只标出改动所在的段落（新增、删除、修改各一种颜色），不画代码本身；半透明框标出当前可视范围，按下或拖动可直接滚到该位置。它占的就是滚动条那一列并兼作滚动条，所以两者不会并排抢位置。设置 → General 的「在 diff 旁显示改动标记」可关闭，关闭后恢复普通滚动条。
  - 代码缩略图（可选，默认关闭）：只在只读文件查看器右侧出现，把整份文件压成一条窄列，每行按语法着色，看得出缩进与代码疏密；半透明框标出当前可视范围，拖动它或点击别处即可定位。文件查看器工具栏的「代码缩略图」按钮切换显示，设置 → General 的「在文件查看器右侧显示代码缩略图」是同一个开关。
  - 部分暂存：块按钮（→ ← + ⟲）可暂存、取消暂存或回滚单个块，也可以在行号栏选中几行后只暂存这些行。勾选文件提交的是工作树版本，因此“已暂存一部分、工作树还有新改动”的文件在提交前会提示并确认，见 [0050](decisions/0050-checked-files-commit-scope.md)。
  - F7 / ⇧F7 在差异之间跳转，⌘F 搜索，可忽略空白差异，F4 用外部编辑器打开。
  - 预览页签跟随选中的文件；双击或 ⌘D 固定页签。
  - 图片预览与四模式对比：PNG / JPEG / GIF（仅首帧）/ WebP / SVG（512 KiB 以内有界离线矢量子集）在透明棋盘格底板上等比缩放并标注格式、像素尺寸与文件大小；两侧都存在时顶部提供 `并排对比`、`滑动分割`（拖拽或方向键移动分割线）、`洋葱皮叠影`（0%–100% 透明度滑块）与 `像素差异`（逐像素高亮变更区域并统计变更像素数与占比）四种对比模式，SVG 还可随时在 `图形视图` 与 `XML 源码`（含按块/按行暂存）之间切换，见 [0072](decisions/0072-image-diff-modes-and-svg-webp.md)；超过内容读取上限的图片仍按“文件过大”处理。
- **冲突查看器**：Ours / Result / Theirs 三栏，在冲突块间跳转；横幅中的 `Show Base` / `Hide Base` 可按需在底部展开或收起只读的 Base（共同祖先，stage 1）栏（无 stage 1 的冲突如 add/add 时禁用），通过水平分隔条在 18%–50% 高度间拖动调整，并与上方三栏同步垂直与水平滚动，见 [0062](decisions/0062-conflict-base-pane.md)；存在 stage 1 时，Ours 与 Theirs 栏会同时标出相对 Base 修改行的词级差异。中间的 Result 栏可直接编辑合并结果，输入、选区、光标、输入法、剪贴板与撤销/重做和文件编辑器一致，左右两栏与 Base 栏保持只读。逐块接受 Ours / Theirs / Both / Base（还原为共同祖先）以及一键 `自动合并`（自动消解 Ours 与 Theirs 修改了不同 Base 行的相邻行伪冲突，保留真正重叠的块待人工处理，见 [0071](decisions/0071-compare-clipboard-moved-blocks-and-3way-conflict.md)）都会把选择应用到结果缓冲区（一次可撤销编辑），不会丢掉手改；⌘S 或“Save Merge Result”才写盘，沿用应用内保存的重读与陈旧检测（文件被外部改动则拒绝并保留缓冲区），成功后重载视图。有未保存修改时不能“Mark as Resolved”；磁盘上没有标记后仍由你显式标记并暂存，不自动提交。关闭页签、关闭其他/全部页签、关闭窗口/退出、切换或移除仓库、替换预览页签前都会确认未保存的修改。横幅的 Copy for AI（以及每块的 Copy This Block）复制结果栏的当前文本，交给外部 AI 修改——Viff 不调用模型、不联网。只读回退：远端/只读仓库、Subversion、二进制、过大、子模块、符号链接、非 UTF-8 与标记不可解析的冲突仍不可编辑。见 [0051](decisions/0051-editable-conflict-result.md)。
- **常见文件预览**：Project 与历史版本查看器支持 PNG/JPEG/GIF/WebP/SVG 单文件预览、Markdown 原生排版及 CSV/TSV 只读表格；SVG、Markdown 与表格工具栏提供图形/预览与源码切换。Markdown 可拖选或 ⌘A 全选后复制；表格可点选单元格、用方向键移动并复制，⌘A/⌘C 复制已预览的表格为 TSV（带引号的跨行单元格保留结构）。搜索、blame 和编辑自动使用源码。Commit 和历史 diff 中，图片与 SVG 提供四模式视觉对比（SVG 亦可切回 XML 文本 diff），其余格式仍比较原始文本；不解析 Office、PDF，也不执行 HTML、脚本、公式或远程内容，见 [0061](decisions/0061-file-preview.md) 与 [0072](decisions/0072-image-diff-modes-and-svg-webp.md)。
- **文件查看**：只读打开某个提交里的文件（“Open Repository Version”），显示行数、换行符，以及二进制、超大文件和子模块的说明；工作树文件可定位到当前行用外部编辑器打开（F4），历史版本不提供这个动作。工作树里的 UTF-8 文本文件（原始文件和编辑后内容都不超过 1 MiB）可通过工具栏的 Edit 或 ⌘E 进入编辑模式：保留行号、水平滚动与语法着色，⌘S 保存，Revert 还原到最近一次保存或重新加载的内容，Done 返回只读查看；保存时会恢复原行尾与 UTF-8 BOM、保留文件末尾是否有换行，并重新读取磁盘，内容被外部改动或文件消失时拒绝覆盖并提供 Reload。历史版本、diff、二进制、子模块和符号链接仍然只读；冲突文件不使用这个编辑模式，而是在冲突页签的 Result 栏中编辑，见 [0042](decisions/0042-in-app-editing.md) 与 [0051](decisions/0051-editable-conflict-result.md)。
  - **Git blame 注解**：按提交新旧着色，显示作者与日期；点击注解在日志中定位该提交，右键可看该提交的 diff 或注解上一个版本。在只读源码中选中或点击行后，也可从工具栏或右键「查看所选行的历史…」打开行区间历史对话框（工作树未提交偏移会自动映射回 `HEAD`），见 [0066](decisions/0066-line-history-and-pickaxe-search.md)。
- **浏览提交的仓库树**（“Browse Repository at Revision…”）：在日志里右键一个提交，列出该提交里的全部文件（路径、大小，并标出可执行、符号链接和子模块），可按路径过滤，双击或回车以只读方式打开该版本。
- **在文件中查找**（⇧⌘F）：与 ⇧⌘O 的 Open File 共用一个双页签对话框；Contents 页搜索工作树里的文件内容，列出相对路径、行号与该行文本，回车以只读方式打开命中行。每次查询直接读取工作树，不建索引，结果最多 300 条；遵守 Git 跟踪与 `.gitignore`，跳过二进制。默认后端为 `auto`（已安装 ripgrep 时优先，否则 Git grep）；ripgrep 不随应用打包，可在 设置 → General → Search 填路径，或从 <https://github.com/BurntSushi/ripgrep/releases> 下载，见 [0037](decisions/0037-content-search.md)。
- **子模块**：Git 工具窗口的 ⋯ 菜单列出子模块的状态（未初始化 / 已修改 / 冲突）、当前提交和 describe，可 Update、Sync 或打开子模块；变更列表里子模块条目的右键菜单也有 Update Submodule 与 Open Submodule。递归子模块一并列出；可以添加子模块，或确认后移除、停用（deinit）当前仓库的直接子模块，脏内容需要明确确认强制操作。
- **Git 工具窗口**
  - 日志：分支树（工具条支持「按目录分组」切换并在 `branchesTree` 中持久化，按 `/` 折叠本地与远端分支目录；内联搜索框按大小写不敏感子串过滤分支与标签，自动展开匹配路径，`Esc` 清空，`↓` 进入列表）；提交图；引用标签（本地分支为实心标签、远端分支为描边标签、标签用书签图标，形状与图标即可区分，不依赖颜色）；按文本或哈希、Pickaxe 差异内容（`Match` 切换提交说明 / `-S` 字面量增删 / `-G` 变更行正则，见 [0066](decisions/0066-line-history-and-pickaxe-search.md)）、分支、作者、日期、路径过滤；懒加载。点开「分支」后可直接输入名称搜索本地分支、远端分支和标签，用 ↑/↓ 选择、Enter 应用，或按 Esc 取消。
  - 引用名称提示：悬停在提交的分支/标签区域或 `+N` 数字上，显示完整名称（包括折叠项）；长名称自动换行，列表保持紧凑。单击、右键和键盘选择仍按提交行处理。
  - 提交详情：文件列表和可滚动的完整提交信息，支持拖选、双击选词、`⌘A` 全选、`⌘C` 复制选区，右上角一键复制完整提交信息与右键复制；多选提交显示受影响文件的去重并集，点击文件可查看来源提交的 diff。
  - stash 行：未过滤的日志里，每条 stash 画在它所基于的提交正上方，带 `stash@{n}` 标签与方形节点；选中后详情显示 stash 相对 base 的改动，右键可 Apply、Apply with Index、Pop、转为分支、复制 stash 名称或修订号、Drop，与 Stash 页签一致，见 [0056](decisions/0056-log-stash-rows.md)。
  - 提交右键菜单：复制修订号、复制提交信息、cherry-pick、revert、reset（Soft/Mixed/Hard/Keep）、将当前分支变基到此提交、交互式变基、从此处自动整理变基（`Autosquash`，自动将 `fixup!` / `squash!` 提交移至目标提交之后并预选合并动作；也可在提交右键直接将当前勾选或暂存更改提交为针对该提交的 `Fixup` / `Squash`）、开始或推进交互式 `git bisect` 二分排查（单选启动向导、双选直接对旧好新坏区间二分，配合顶部操作横幅 `Good / Bad / Skip / Reset` 与日志行 `正常 / 异常 / 首个异常` 胶囊定位回归提交，见 [0070](decisions/0070-interactive-bisect-and-autosquash.md)）、撤销提交、检出、新建分支或标签、与工作树比较；选中两个提交可比较它们之间的文件。
  - 直接编辑历史：修改提交信息、把提交 squash 进父提交、删除提交（drop），冲突时自动 abort 并保持分支不变。
  - 控制台显示所有执行过的 Git 命令及其输出，支持长行横向滚动；引用日志页签可以查看 reflog。
- **分支弹窗**（⌥⇧`）：速搜、收藏、本地和远程分支的子菜单，可执行检出、新建、重命名、合并、rebase、比较、设置上游、推送、删除；“Show Changed Files”列出两个分支 tip 之间的文件，双击打开 diff。删除本地分支后，若存在对应的远端追踪分支（或同名 `origin` / 唯一同名远端分支），成功通知会同时提供「恢复」与「删除远程分支」动作，后者先打开确认对话框再执行远端删除，见 [0060](decisions/0060-branch-tree-search-remote-delete.md)。
- **复制分支名**：在日志分支树右键单击分支，或在分支弹窗打开该分支的子菜单，选择“Copy Branch Name”。远端分支会带上远端名，例如 `origin/feature/search`。
- **双击分支检出的开关**：日志左侧分支树里双击分支默认只选中该分支并筛选日志，不改动工作区；设置 → General → 行为的「双击分支时检出该分支」打开后才检出，走与右键 Checkout 相同的入口（已被其他工作树检出的分支会改打开那个工作树）。关闭状态下右键菜单仍可检出。工作区有未提交改动时照旧按 Smart Checkout 先确认，不自动 stash、不丢弃改动，见 [0040](decisions/0040-branch-double-click.md)。
- **网页入口**：Log 单提交右键“Open Commit on GitHub/GitLab/…”，分支弹窗里本地分支可打开分支页、与基准分支比较、打开创建 PR / 合并请求的页面。只生成服务地址并用系统浏览器打开，不登录、不调用 API；Bitbucket 不生成比较与创建 PR 页面，改为打开分支页并提示。
- **撤销**：⌘Z 撤销本会话内最近一次本地操作（提交、Amend、merge、rebase、cherry-pick、revert、reset、检出、分支新建/删除/重命名）。撤销前重新校验 HEAD、分支与工作区，状态不匹配就拒绝；保留最近 20 条，切仓库清空，不持久化。
- **Git LFS**：自动检测规则和缺失依赖，复用仓库状态发现属性文件。规则刷新失败时保留上次结果，在 LFS 提示中显示原因；手动刷新仓库可重试。点状态栏的 `LFS` 或从 Git 工具窗口菜单选「更新 LFS 统计」，才会统计受管文件；菜单可复制有效的文件清单。状态栏显示数量和统计状态，提示内显示上次统计时间。缺 git-lfs 时，提交面板给出警告和可复制的安装命令。Viff 不管理 LFS 对象。
- **Smart Checkout**：工作区有未提交改动时切换分支或检出修订不再直接失败——Git 因改动会被覆盖而拒绝后弹出确认，选“Stash and Checkout”会连同未跟踪文件一起 stash，检出后自动恢复；恢复冲突时改动留在 stash 并提示，检出失败则恢复改动、当前分支不变。
- **工作树（Worktrees）驾驶舱**：分支弹窗底部的“Worktrees…”列出仓库的所有工作树（分支、短 HEAD、路径，当前工作树有标记），后台按最多 4 路有界并发实时查询每棵关联工作树的 `干净 / N 项改动 / N 项冲突` 状态胶囊及相对当前检出 `HEAD` 的 `↑Ahead / ↓Behind` 提交偏离胶囊；支持一键「对比改动…」（列出两棵工作树 `HEAD` 间的变更文件）、「合并到当前分支…」（二次确认后合并该工作树分支或提交）、「新窗口打开」（多窗口模式下）、新建（创建新分支或选择未被占用的已有本地分支，路径按分支名建议）、删除（可强制丢弃改动，分支保留）、打开为当前仓库与复制路径，见 [0069](decisions/0069-worktree-cockpit-and-multi-repo-sync.md)。已被其他工作树检出的分支在分支菜单里标注，检出会打开那个工作树。
- **推送和更新**：推送对话框列出待推送的提交，可选推送标签和 force-with-lease；更新支持 merge、rebase 或只允许快进，Update Project 对话框里的“不再询问”勾选后，⌘T 直接用记住的方式更新并以通知反馈（设置 Git 页的“询问更新方式”可改回，恢复每次询问）；也支持 Fetch、后台定时 Fetch 和管理远程仓库。
- **推送变体**：日志右键“Push Up to Commit…”把某个历史提交及其之前的提交推到远端分支；分支弹窗“Push to Another Remote…”把 HEAD 推到别的远端或分支名；标签菜单可以只删除远端标签（本地标签保留）。非 fast-forward 默认被 Git 拒绝并显示原文，强制推送需显式勾选 force-with-lease。
- **更新未检出的分支**：分支弹窗里非当前分支的本地分支有“Update from Remote”，快进到远端同名分支并说明前进了几个提交；分叉时拒绝且分支不变。浅克隆时 Git 工具窗口的 ⋯ 菜单会多出“Fetch Full History (Unshallow)”。
- **设置对话框**：分组标题（外观、行为、Git 可执行文件、Subversion 可执行文件、工具、诊断、更新、字体、搜索）可点击折叠；内容比窗口高时正文自动改为可滚动的区域并显示滚动条，OK / Cancel 固定在窗口内始终可点，滚轮与 PageUp / PageDown 都能滚动，Tab 到视野外的字段时正文会跟随滚动。分组标题前的展开/收起指示使用与项目树一致的矢量箭头。行为分组的「时间格式」在 24 小时制（默认）与 12 小时制（带 AM/PM）之间切换，作用于提交列表、提交详情、blame 提示、通知与命令控制台；时间一律按本机时区显示，见 [0041](decisions/0041-commit-time-and-clock-format.md)。外观分组的「编辑器字号」控制 diff、文件查看器与控制台；字体分组在「界面字体」下方的「界面字号」（10–18，默认 13）只缩放窗口文字，保存后立即生效，见 [0058](decisions/0058-ui-font-size.md)。
- **Git 设置**：设置对话框的 Git 页可以指定 SSH 命令、GPG 程序、签名格式（Git 默认 / OpenPGP / SSH）、签名密钥、默认签名提交与 credential helper，也可以关掉“询问更新方式”让更新不再逐次询问；保存后对下一次 Git 调用立即生效，不改写仓库或全局 Git 配置。
- **终端工具窗**：左侧 stripe 的终端图标或 ⌥F12 在底部打开，当前目录是打开的仓库。支持多标签页（标题栏 `+` 或 ⇧⌘T / Ctrl+Shift+T 新建，最多 12 个标签；点击标签或 ⇧⌘[ / ⇧⌘]、Ctrl+Shift+[ / Ctrl+Shift+] 切换；标签上的 `×` 或 macOS `⌘W` 关闭当前标签，只剩一个标签时 `⌘W` 改为隐藏面板；标签栏溢出时始终保持当前标签可见）、5000 行回看、滚轮与滚动条、拖选复制、粘贴（含 bracketed paste）、清屏、重启与拖动高度；隐藏工具窗或切换仓库不结束 shell；重启、关闭项目（有运行中的 shell 时先确认）或关闭窗口才结束进程。实现与边界见 [0028](decisions/0028-integrated-terminal.md) 与 [0053](decisions/0053-terminal-tabs.md)。
- **通知**：右下角气泡（成功消息 10 秒后自动隐藏），以及通知工具窗口。对话框打开期间不画气泡：气泡绘制在窗口内容之上，会盖住并吞掉对话框按钮的点击；通知不会丢，关掉对话框后按完整时长重新显示。
- **应用内更新**：`Help → Check for Updates…` 或启动时自动检查；发现新版本后应用内下载、用 `SHA256SUMS` 校验，点“Restart to Update”自动替换并重启，不需要打开浏览器。Windows 使用便携 ZIP，Linux 便携包使用 tar.gz；DEB 安装需要 `sudo apt install` 完成。
- **界面语言**：默认英文，设置 → General → Language 可切到简体中文；菜单、对话框、工具窗口与通知随语言切换，Git 命令与输出、路径与哈希、快捷键与日志字段保持英文。
- **主题与键盘快捷键**：主题支持 Islands Dark、Islands Light 或跟随系统。按 `⇧⌘P`（Windows / Linux 为 `Ctrl+Shift+P`，或 `⇧⌘A`）可在任意页面（含欢迎页与内置终端）呼出**全局命令面板**，模糊搜索并执行 Git/工作区/视图/AI/主题/语言命令，或用 `@` 前缀检出与筛选分支、用 `/` 前缀切换工作区仓库与关联工作树；「设置 → 快捷键（Keymap）」支持一键切换 `默认（IntelliJ）` 与 `VS Code` 键位预设，并可逐项点击「录制」自定义核心动作快捷键（实时检测重复冲突并保护基础文本编辑热键），见 [0075](decisions/0075-command-palette-and-custom-keymap.md)。
- **窗口位置**：记住上次关闭时的位置和尺寸，包括放在副屏上的位置，下次启动就在原处打开；位置对应的显示器不存在时回落到主屏，见 [0034](decisions/0034-window-geometry.md)。

## 构建与运行

需要 Go 1.27 或更高版本，以及本机安装的 `git`。在 macOS 上编译需要 Xcode Command Line Tools，因为字体注册和 FSEvents 用到了 cgo。

```sh
go run ./cmd/viff                 # 打开上次的项目，没有则显示欢迎页
go run ./cmd/viff ~/code/project  # 打开指定仓库
go build -o viff ./cmd/viff
```

设置保存在用户配置目录的 `Viff/settings.json`（macOS 上为 `~/Library/Application Support/Viff/settings.json`） 中，也可以通过设置对话框（⌘,）查看路径。

## 常用快捷键

| 快捷键        | 动作                             |
| ------------- | -------------------------------- |
| ⇧⌘P（或 ⇧⌘A） | 全局命令面板（`>` 命令 / `@` 分支 / `/` 仓库与工作树） |
| ⌘K / ⇧⌘K / ⌘T | 提交 / 推送 / 更新项目（可在设置 → 快捷键切换 VS Code 预设或自定义） |
| ⌥⇧`           | 分支弹窗                         |
| ⌘D            | 显示选中项的 diff                |
| F7 / ⇧F7      | 下一个 / 上一个差异              |
| ⌘F            | 在 diff 中搜索，或聚焦日志搜索   |
| ⌘0 / ⌘9       | 显示或隐藏 Commit / Git 工具窗口 |
| ⌥F12          | 显示或隐藏终端工具窗             |
| ⌘1            | 打开 Project 面板（与 Commit 共用停靠区） |
| ⇧⌘O           | Quick Open（按路径）             |
| ⇧⌘F           | 在文件中查找（按内容）           |
| ⌥⌘Z           | 回滚                             |
| ⌘W、⇧⌘[ / ⇧⌘] | 关闭或切换编辑器页签             |
| ⌘E            | 进入或退出工作树文件编辑         |
| ⌘S            | 保存当前编辑的文件               |
| ⌘R            | 刷新                             |

## 测试

```sh
go test ./...                                            # 领域、Git 解析与命令、工作区、监听器
go test -tags vivahead ./internal/ui/                    # 无界面 UI 测试：提交流程、日志搜索、stash、冲突等
VIFF_SHOTS=/some/dir go test -tags vivahead ./internal/ui/  # 同时把截图写到指定目录
```

所有测试都在 `t.TempDir()` 中创建临时仓库，并隔离 HOME 和 Git 全局配置，不会读写本机的仓库或设置。

## 已知限制

- 暂存、提交、变基与冲突解决只针对当前活动仓库；Repositories 总览与项目菜单提供跨工作区仓库的批量 `Fetch All`、`Update All` 与 `Push All…`（顺序串行，禁用强制推送），非活动仓库摘要在打开总览、手动刷新或批量同步结束时更新，见 [0069](decisions/0069-worktree-cockpit-and-multi-repo-sync.md)。Project 面板的 Workspace 分组只做导航与切换，非活动仓库不加载文件树，也不提供跨仓库联合提交，见 [0046](decisions/0046-multi-repository-projects.md)。ChangeList 是文件分组，不提供独立索引或跨仓库提交，见 [0020](decisions/0020-repositories-changelists.md)。从父目录发现仓库按名称跳过依赖/构建目录，默认深度 4、目录 2000、仓库 200；超出或跳过时对话框会提示，见 [0036](decisions/0036-repository-discovery.md)。
- 已在 macOS，以及 Windows Server 2022 x64（Git 2.56.0.windows.4）上验证 Git 功能和 Viva 无头界面；Windows 10/11 的实际桌面交互、输入法及安装分发尚未验收。macOS（FSEvents）、Linux（inotify，单仓库最多订阅 8,192 个目录，超限回退轮询）与 Windows（ReadDirectoryChangesW，`\\wsl.localhost` 保持 5 秒轮询）均使用原生文件监听加 30 秒 `.git` 指纹兜底，见 [0003](decisions/0003-file-watching.md) 与 [0063](decisions/0063-native-watchers-and-update-signature-verification.md)。
- 界面字体默认为系统字体（SF Pro），没有使用 Inter；设置里可分别选择「界面字体」（全部已安装族）与「diff 字体」（仅等宽族，用于 diff、控制台与哈希），见 [0002](decisions/0002-fonts.md)。界面字号只能单独调整文字大小（10–18，默认 13），不缩放行高、图标与面板：整体 UI 缩放（`UIScale`）尚未接入真实布局，见 [0058](decisions/0058-ui-font-size.md)。
- 冲突结果栏可编辑，但只覆盖 UTF-8、1 MiB 以内、标记完整可解析的文本冲突；二进制、过大、子模块、符号链接、远端/只读仓库、Subversion 以及不可靠标记仍只读，需要外部编辑器。逐块接受只改缓冲区，保存前不会写盘；结果栏的撤销历史在保存或重新加载后清空。已支持按需展开/收起的底部只读 Base（共同祖先，stage 1）栏（默认隐藏，关闭页签不持久化状态，见 [0062](decisions/0062-conflict-base-pane.md)）以及对严格无重叠 Base 行冲突块的一键「自动合并」（见 [0071](decisions/0071-compare-clipboard-moved-blocks-and-3way-conflict.md)）；仍不做同一行重叠改动的猜测拼接和四栏并排布局（issue #89 仍开放），见 [0051](decisions/0051-editable-conflict-result.md)。Copy for AI 只写系统剪贴板，不调用模型、不发网络请求；单块 200 行 / 20 KB、全文 200 KB 截断，见 [0032](decisions/0032-ai-conflict-context.md)。
- 撤销只在当前会话、当前仓库生效，保留最近 20 条；首次提交、reword/squash/drop、冲突后 continue、reset --soft/--mixed 的撤销不支持，也没有 redo，见 [0030](decisions/0030-undo.md)。
- 网页链接不做 OAuth/API：未知主机的页面布局按 GitHub 猜测，Bitbucket 不生成比较与创建 PR 页面，未推送的分支由服务端提示不存在，见 [0029](decisions/0029-pr-links.md)。
- LFS 只检测不管理：不安装 git-lfs、不执行 git lfs install/track/pull/push；未暂存的 LFS 指针文件不计入列表，见 [0031](decisions/0031-lfs.md)。
- 已有分支创建工作树见 [0018](decisions/0018-existing-branch-worktree.md)；prunable 工作树只能查看、不能删除。嵌套子模块的移除和 deinit 需要先打开其所属仓库，见 [0019](decisions/0019-git-issue-gaps.md)。
- Commit 面板与 Log 详情（单提交与多提交已更改文件）均支持切换「按目录分组」：使用紧凑前缀聚合的多层目录树展示，默认保持关闭（平铺列表）并在设置中分别记住 `commitTree` 与 `detailsTree`，见 [0055](decisions/0055-directory-tree-changes.md)。日志左侧分支栏同样提供独立的 `branchesTree` 目录树开关与内联搜索框（标签保持平铺），见 [0060](decisions/0060-branch-tree-search-remote-delete.md)。
- Project 面板与 Commit 默认共用左侧停靠区（默认显示 Commit，按 ⌘1 打开 Project），两者使用同一个宽度（`leftPanelWidth`），切换页签不会移动分隔线，拖动任一侧的分隔条另一侧同步；旧设置里的 `projectPanelWidth` / `commitPanelWidth` 在加载时迁移，优先保留用户调过的宽度，无法判断时取原 Commit 宽度，见 [0049](decisions/0049-left-dock-width.md)。如需在多仓库切换时直接联动查看 Commit 面板，可在 Project/Commit 标题栏、Project 工具窗 ⋯ 菜单或「设置 → General → 行为」中开启「并排显示项目与提交」（`projectCommitSplit`），在窗口宽度足够时于左侧分两栏并排展示并分别记忆 Project 列宽（`projectSplitWidth`）与 Commit 列宽，窗口过窄时自动回退单栏以免挤压编辑器，见 [0059](decisions/0059-project-commit-split-view.md)。ignored 文件默认不显示，折叠状态不持久化，可在 Project 工具窗 ⋯ 菜单或「设置 → General → 行为」中启用「默认折叠子文件夹」（`projectCollapseFolders`），在打开或切换项目时默认收起子目录以避免大仓库展开卡顿；单文件图片预览支持 PNG/JPEG/GIF（GIF 仅首帧）/WebP 以及 512 KiB 以内的常见离线 SVG 矢量图元（最多 4,096 个元素、16,384 段展平路径，不渲染 `<text>` 字形、复杂滤镜/蒙版与外部引用，超限或破损 XML 自动回退文本源码），解码前限制 16,777,216 像素，显示纹理最长边 2,048 像素；不内置 Office、PDF 或网页渲染器（需外部应用打开）。Markdown 预览限于 256 KiB，只排版标题、段落、列表、引用、代码与表格，不执行 HTML、不加载嵌入图片或网络资源；CSV/TSV 只读表格限于 1,000 行、64 列、16,000 个单元格，不执行公式，超出时提示切换源码；解析前限制单条记录最多 1 MiB、256 个字段，超出时不渲染表格但仍可查看源码。单元格显示截断但复制保留全文。SVG、Markdown 与表格都可切换图形/预览与源码，搜索、blame 和编辑使用原始文本，SVG 在 Diff 中也可随时在四模式图形对比与 XML 源码对比之间切换；单文件读取维持 8 MiB 上限，见 [0061](decisions/0061-file-preview.md) 与 [0072](decisions/0072-image-diff-modes-and-svg-webp.md)。文本支持鼠标拖选、Shift+方向键与 ⌘A/⌘C 复制（制表符按显示展开为空格），但不支持拖选自动滚动。工作树文本文件可显式进入编辑模式，但只支持 UTF-8，原始文件和保存后的内容都不超过 1 MiB；行尾只按第一处换行判断，混合行尾或只有 `\r` 的文件会归一化为检测到的类型，BOM 与末尾换行保留；没有补全、跳转、多光标或自动保存，编辑模式内外部修改只能用保存失败通知里的 Reload 放弃本地缓冲，或点 Done 退出后重新读取；通知里的 Reload 只覆盖内容被改动或文件消失。冲突文件不使用文件查看器的编辑模式，而是在冲突页签的 Result 栏中编辑，见 [0051](decisions/0051-editable-conflict-result.md)。关闭窗口、从菜单退出、移除当前仓库和切换仓库前都会确认未保存的修改；退出应用或安装更新并重启前，确认涵盖所有窗口的未保存编辑。见 [0024](decisions/0024-file-browser.md) 与 [0042](decisions/0042-in-app-editing.md)。
- 日志里的 stash 行只在没有过滤条件时显示，base 不在已加载日志里的 stash 不画（仍可在 Stash 页签操作）；stash 行只画到 base 的一条边，索引与未跟踪部分要在 Stash 页签查看，见 [0056](decisions/0056-log-stash-rows.md)。本地暂存架（Shelf）保存在本机配置目录 `shelf/` 下（单条目上限 `4 MiB`、每仓库最多 `32` 条、最多保留 `32` 个仓库目录），不随 `git push` 或工作树移动同步，也不支持搁置二进制的 Subversion 修改文件或非普通未跟踪文件（符号链接/子模块），见 [0067](decisions/0067-partial-stash-and-local-shelf.md)。
- 界面语言覆盖主要窗口；少量相对时间提示（如“Moments ago”“Today 14:30”）与诊断 issue 模板仍是英文。
- 提交信息的编码只做容忍不做还原：读取时非法 UTF-8 字节替换为 U+FFFD，其余提交照常显示（过去一条坏 revision 会让整个日志视图报错）；仓库里已经双重编码成乱码的提交信息不会自动修复，需要外部工具改写历史，见 [0041](decisions/0041-commit-time-and-clock-format.md)。
- AI 辅助功能（生成提交说明、生成分支 PR 描述、提交前变更自检）默认关闭；启用后会把对应动作的有界上下文（最多 8 个非锁文件、单文件 4,000 字符；PR 描述最多汇总 30 条提交）发到你自己配置的端点，范围与隐私边界见 [privacy.md](privacy.md) 与 [0073](decisions/0073-ai-pr-description-and-spot-check.md)。自定义的规则文本同样会随提交说明请求发送；规则只影响模型的指令，不会改变发送范围与截断上限。模型返回的提交说明原样填入提交框，提交前自检结果仅供参考、不阻断提交。规则选择：仓库自己的选择优先，没选过的仓库沿用你上一次在任意项目选中的规则，两者都没有时用内置规则；选中内置规则会同时清空「上一次使用」。
- 应用内更新在默认未签名/ad-hoc 构建下只做 HTTPS + SHA-256 与基础格式/ad-hoc 完整性校验，宿主的系统安全提示仍可能出现；若当前运行实例带有正式 Apple Developer ID（`TeamIdentifier`）或 Windows Authenticode 签名，更新器会强制要求新版本具备同等级且同团队标识的有效签名，拒绝签名降级，见 [0023](decisions/0023-app-update.md) 与 [0063](decisions/0063-native-watchers-and-update-signature-verification.md)。DEB 安装受权限限制只能提示手动安装；随包文档在 Windows/Linux 自替换后保持旧版本。旧版本（v0.1.0 及更早）没有更新器，升级到第一个带更新器的版本需要手动下载一次。
- Subversion 支持见 [0025](decisions/0025-svn-support.md)，其限制与 Git 不同：
  - 依赖本机安装的 `svn`。留空路径时先查找 `PATH`，macOS 上再查找 Homebrew 的默认安装路径。「设置 → 常规 → Subversion 可执行文件」随时可以配置。
  - 历史查询需要访问仓库（网络或 `file://`），因此保留有界本地缓存（最多 8 个缓存文件、单文件最多 1,000 条记录）；离线且存在缓存时在日志栏显式标注「离线缓存（可能过期）」，此时看到的历史不是最新。支持对未跟踪文件右键添加 `svn:ignore` 属性（修改所在目录的版本化属性，随下次提交生效），其余 SVN 属性编辑与 `lock`/`unlock` 尚未实现，见 [0065](decisions/0065-repo-session-and-svn-offline-cache.md)。
  - 没有暂存区，提交改用显式的提交目标集；`Ahead` 恒为 0，「有远程更新」由工作副本 BASE 与仓库 HEAD 比较得出。
  - 提交是远程原子操作，没有本地提交；提交完成后无法在本地撤销，中断后须重新查询工作副本确认是否已提交，不自动重试。目录过期时 SVN 自身会拒绝提交，需要先 update。
  - 不支持 rebase、bisect、stash、worktree、reflog、submodule；这些入口按能力位隐藏，而不是显示后报错。
  - 分支是目录约定加 `switch` 语义，不是轻量引用，所以「分支」操作的效果与 Git 不同。
  - 冲突解决后会在工作副本留下 `.mine` / `.r2` / `.r3` 辅助文件；Viff 已把它们从状态列表中过滤，但用户仍可能在文件系统里看到。
- 远程仓库默认以只读模式打开：后台 Git 命令通过 `BatchMode=yes` 使用 key/agent 认证，不弹密码/口令（内置 `SSH 终端` 则运行交互式 `ssh -t`）；服务器需为 Linux/macOS 并安装 Git，不支持 Windows 的 OpenSSH 服务器；本机设置里的 Git 路径、签名、凭据助手与 SSH 命令对远程仓库不生效。点击「启用远程写入…」确认后仅在当前会话解锁非交互式 Git 写操作（关闭或切换仓库即自动恢复只读），应用内文件编辑、冲突结果保存、本地暂存架 Shelf、外部打开、ripgrep、交互式 rebase、`git bisect` 与 worktree/submodule 增删仍不可用（worktree/submodule 面板可只读查看）；刷新依赖 5 秒轮询并每 30 秒补一次元数据刷新，macOS/Linux 自动启用 `ControlMaster` 连接复用，Windows 客户端仍为单命令连接。见 [0043](decisions/0043-remote-ssh-readonly.md) 与 [0074](decisions/0074-ssh-remote-terminal-and-session-writes.md)。
- 本地仓库的手动远程操作（Fetch、Pull、Push、Clone、更新/添加子模块、删除远端分支/标签，以及开启提交签名时的 Commit）支持通过 `SSH_ASKPASS` 与 `GIT_ASKPASS` 弹出应用内 SSH 口令/主机验证框以及 HTTPS 用户名/密码输入框；凭据仅在单次命令内存使用，不保存也不写日志，后台自动抓取保持静默（依赖 `ssh-agent`、无口令 key 或已配置的 `credential.helper`）。已配置可用的外部 `SSH_ASKPASS`/`GIT_ASKPASS` 或 `SSH_ASKPASS_REQUIRE=never` 时保持各自尊重；WSL 仓库仍由 Linux 侧处理认证。见 [0054](decisions/0054-ssh-askpass.md) 与 [0057](decisions/0057-git-askpass-https.md)。
- 终端目前支持同窗口多标签会话（上限 12 个；本地仓库打开本地 shell，`\\wsl.localhost` 仓库进入对应 WSL 发行版，`ssh://` 远程仓库通过 `ssh -t` 直连远端仓库目录；最后一个标签不关闭，由隐藏工具窗收起），不支持分屏、搜索、链接、内联图片与鼠标上报；隐藏工具窗时 shell 继续运行，会话不跨重启恢复。切换仓库不会改写已在运行的 shell 的当前目录，新标签或新会话才从新仓库根目录开始。Windows 使用 ConPTY（需要 Windows 10 1809+），本机未做 Windows 实机验收。见 [0028](decisions/0028-integrated-terminal.md)、[0053](decisions/0053-terminal-tabs.md) 与 [0074](decisions/0074-ssh-remote-terminal-and-session-writes.md)。
- Windows 版可直接打开 WSL 发行版内的仓库（`\\wsl.localhost\...` 或旧的 `\\wsl$`，两种写法视为同一仓库）：Git、内置终端（`wsl.exe -d <发行版> --cd <Linux 路径>`）与已安装 `ripgrep` 时的内容搜索均在发行版内执行（发行版未安装 `rg` 时 `auto` 回退发行版内的 `git grep`），文件经 9P 读取，因此 diff 与刷新比本地磁盘慢；设置里针对 Windows 工具的取值（Git 路径、GPG 程序、签名密钥、凭据助手、SSH 命令、ripgrep 路径）对 WSL 仓库不生效，认证、签名与 hooks 全部取自 Linux 侧。文件监听在 WSL 仓库上放宽到 5 秒。见 [0038](decisions/0038-wsl-repositories.md) 与 [0064](decisions/0064-wsl-terminal-and-ripgrep.md)。
