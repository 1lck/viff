# 0073：AI 分支 PR 描述生成与提交前变更自检（Spot Check）

- 状态：已采用（2026-12）

## 背景

Viff 此前已通过 `internal/ai` 支持由用户自配的 OpenAI / Anthropic / OpenAI Responses 兼容端点生成单条提交信息（见 [0027](0027-ai-commit-message.md) 与 [0035](0035-ai-prompt-rules.md)）。但在完整的代码交付链路中，开发者在「提交前最后一眼核对」与「推送分支后撰写合并请求说明」两个环节仍有高频摩擦：

1. **分支 PR 描述手工汇总耗时**：一条特性分支往往包含数个提交与多处文件重构，切到网页新建 PR 时需要重新翻看 `git log` 与跨提交差异来整理标题、变更摘要与验证要点。
2. **提交前容易遗漏调试残留与明显缺陷**：遗留的 `println` 调试输出、临时 `TODO`、硬编码本地绝对路径或边角空指针往往在推上远端 CI 或进入他人 Code Review 后才暴露。

这两项能力必须严格遵守 Viff 的隐私与产品边界：默认关闭（未配置端点时不启用）、零官方代理或遥测、复用并严格尊重 `AIConfirmGenerate` 发送前确认开关、发送范围有界且自动剔除锁文件与二进制内容，并且自检结果**纯属参考、绝不阻断正常提交**。

## 替代项

1. **集成 GitHub / GitLab OAuth 与 REST/GraphQL API 直接在远端创建 PR 或发表 Review Comment**
   需要管理平台令牌、处理多托管平台 API 差异与权限范围，背离 [0029](0029-pr-links.md)「只做本地客户端、不托管远端账户态」的轻量边界。
2. **在点击 Commit 时强制串行运行 AI 自检并在发现问题时拦截提交**
   模型延迟与误报会直接破坏本地快速提交流程，违背工具克制与确定性原则。
3. **复用 `internal/ai` 多协议客户端，提供本地可编辑/一键复制的「生成 PR 描述…」对话框与非阻断的「提交前变更自检（Spot Check）」动作**
   零新增第三方依赖、零平台 API 耦合、100% 复用既有端点设置与隐私确认机制。

## 决定

采用方案 3：

1. **协议与解析扩展（`internal/ai`）**：
   - 在保持 `Client.CommitMessage` 既有提示词与清洗语义逐字节不变的前提下，新增 `Client.PRDescription`（返回结构化 `PRDraft{Title, Body}`，`ParsePRDraft` 仅剥离最外层包裹围栏并完整保留正文中内嵌的 Markdown 代码块）与 `Client.SpotCheck`；三者共享 OpenAI Chat Completions、Anthropic Messages 与 OpenAI Responses 三种协议驱动及界面语言指令。
2. **基于 `merge-base` 的分支 PR 描述生成（`Workspace.GeneratePRDescription`、`internal/ui/ai_assist.go`）**：
   - 入口位于分支弹窗顶部、本地分支子菜单以及提交面板 AI 按钮右键菜单（`Generate PR Description…` / `生成 PR 描述…`）。
   - 对话框自动利用 `RepoState.BaseBranch` 预填基准分支（如 `main` / `origin/main`，可自由修改为任意分支或修订）与当前分支，打开对话框时**绝不自动发网**。
   - 点击 `Generate` 时若开启了 `AIConfirmGenerate`（默认开启），在对话框内展开确认横幅（避免模态焦点陷阱阻塞外层气泡），确认后后台解析 `base` 与 `head`、通过 `git merge-base` 计算三点分叉基线（防止 `base` 分支后续演进的无关改动混入 PR diff），采集最多 `30` 条提交标题与最多 `8` 个非锁文件文本差异（单文件上限 `4,000` 字符），生成后填入可自由编辑的 `PR Title` 与 `Markdown Description` 文本框，支持一键 `Copy Title` 或 `Copy Markdown`；关闭对话框立即取消在途请求。
3. **对齐提交范围的提交前变更自检（`Workspace.SpotCheckChanges`、`idCmSpotCheck`）**：
   - 在提交面板 `Amend` 行 AI 按钮旁新增自检图标按钮（窄侧栏下自动让位以防与复选框重叠，并始终保留在提交选项菜单与 AI 按钮右键菜单中）。
   - 检查范围与实际提交语义严格一致（见 [0050](0050-checked-files-commit-scope.md)）：有勾选文件时检查勾选文件相对 `HEAD` 的工作树与未跟踪文本内容；无勾选但有暂存时检查暂存区；否则检查工作树未暂存与未跟踪文本改动（同样剔除锁文件与二进制，上限 `8` 个文件、单文件 `4,000` 字符）。
   - 遵循 `AIConfirmGenerate` 气泡确认；返回结果在只读可复制的 `Pre-Commit Spot Check` 对话框中展示，明确标注检查范围与「仅供参考——自检结果不会阻止提交」。
4. **隐私声明同步**：在 `docs/privacy.md` 完整披露两项动作的触发条件、发送字段、截断上限与不落盘/不记录日志承诺。

## 代价

- 超过 `8` 个文件或单文件超过 `4,000` 字符的大型分支/提交只会向模型发送前段截断摘要（提示词中显式注明省略标记），因此超大规模 PR 的描述或自检仅覆盖主要变更文件。
- 模型输出质量取决于用户自行配置的端点与模型能力；Viff 不做多轮 Agent 工具调用或跨文件符号检索。

## 复审条件

- 若用户普遍希望在生成 PR 描述后直接跳转到已预填标题/正文的托管平台新建 PR URL（在 URL 长度上限允许范围内附加 `?title=...&body=...` 查询参数），可在复核各托管平台 URL 参数兼容性后作为可选按钮补充。
