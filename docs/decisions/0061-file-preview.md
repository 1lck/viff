# 0061 单文件常见格式原生预览（图片、Markdown、CSV/TSV）

- 状态：已采用（2026-12，补充 [0024](0024-file-browser.md)）

## 背景

[0024](0024-file-browser.md) 上线 Project 工具窗口后，用户可以浏览工作树和历史版本文件，但单版本查看器仍只按纯文本或“Binary file”处理：PNG/JPEG/GIF 图片在 diff 中已有并排预览，在 Project 里点击却只看到二进制说明；README / ADR 等 Markdown 文件与 CSV/TSV 数据文件也只能看原始源码。issue #129 希望在保持原生、零 WebView 架构的前提下，补齐常用文件的只读预览。

同时，仓库内还会出现 Office（DOCX/XLSX/PPTX）、PDF 或超大文档。这些格式的完整渲染需要庞大的解析库、排版引擎或嵌入 WebView / 外部运行时，与 Viff“单一 Go 进程、低内存、无 Electron/WebView”的定位冲突。

## 替代项

- **只维持纯文本和二进制占位**：零新增代码，但 Project 浏览图片、文档和表格的体验明显不如 diff 查看器，也不回应 #129 的常见场景。否决。
- **内置 WebView 或引入重型 Office/PDF 渲染依赖（如 PDFium、LibreOffice 调用、浏览器内核）**：能覆盖更多格式，但会大幅增加安装包体积、内存占用、平台打包复杂度和安全攻击面（脚本、嵌入对象、字体回退差异）。这些文件仍交给系统外部应用打开更符合定位。否决。
- **在 diff 视图里也替换 Markdown/CSV/TSV 为排版或表格**：会把结构化代码评审退化成不可逐行定位的对比视图，也不利于审核原始语法改动。diff 仅对图片保留并排比较，文本类格式继续比较原始源码。否决。
- **复用 Go 标准库与 Viva 原生能力做轻量只读预览（图片 + Markdown + CSV/TSV），重格式交给外部应用**：零新增第三方依赖，渲染与主题完全走现有 Viva 画布，并把解码、解析和内存开销限制在明确上限内。采用。

## 决定

- **适用范围仅限单版本查看器（`DiffSource.View`）**：Project 工作树查看与历史版本查看共享同一套预览逻辑；普通 diff 中只有图片走左右并排对比，Markdown 与 CSV/TSV 继续按原始文本 diff。
- **图片预览（PNG/JPEG/GIF）**：
  - 复用 `internal/app/image.go` 的字节嗅探（不依赖扩展名或后端的 binary 启发式），同时拒绝 `TooLarge`、`Submodule` 与 `Symlink`。
  - 解码前先通过 `image.DecodeConfig` 校验像素总量不超过 `16,777,216`（`16 << 20`），避免畸形图片触发巨额内存分配；显示纹理最长边采样到 `2048` 像素（极细长图保底 1 像素）。GIF 仅显示首帧。
  - `DiffResult.Identical()` 对图片比较实际存在性与原始字节，而不是只看 `Blocks`。
- **Markdown 原生排版**：
  - 复用 Viva `v0.4.0` 的 `components.MarkdownView` 与 `markdown.Document`，配色映射自 `w.pal` 与 `components.MarkdownLookFor(w.theme)`，明暗主题自动同步；字体与字号跟随当前查看器（`w.metrics()`、`w.mono`、`EditorFont`）。
  - 上限 `256 KiB`：超出时不构建排版树，显示横幅并回退到源码视图。不执行 HTML，不加载本地或远程图片与网络资源。
  - 支持拖选、`⌘A` 全选、`⌘C` 复制排版后的纯文本、`Esc` 清空选区，以及方向键/翻页/Home/End 滚动。
- **CSV/TSV 只读表格（`internal/app/table.go`）**：
  - 仅识别单版本纯文本 `.csv` / `.tsv`（大小写不敏感），沿用 `SideFrom` 的 UTF-8 BOM 剥离与 Latin-1 回退，排除二进制、符号链接、子模块和超大文件。
  - 解析前由 `tableRecord` 限制单条逻辑记录不超过 `1 MiB` 与 `256` 个字段，避免 `encoding/csv` 在异常输入上无界分配。
  - 视图上限：`1,000` 行、`64` 列、`16,000` 个单元格；超出时截断预览并显示提示横幅，但源码视图始终保留完整内容；语法错误清空部分行并提示切换到 Source。
  - 所有单元格仅作纯文本显示，不执行公式（如 `=1+1`、`@SUM`）；支持点选单元格、方向键移动并自动滚动到视野内、`⌘C` 复制单格全文、`⌘A`/`⌘C` 按 TSV 复制整个已预览表格（保留跨行引用结构）、`Esc` 清空选区。
- **工具栏与交互边界**：
  - Markdown 与 CSV/TSV 工具栏提供 `Preview` / `Source` 切换按钮（键盘可达），切换时清空选区并转移焦点；进入搜索（`⌘F`）、Blame、编辑（`⌘E`）或行号定位时自动切回源码视图。
  - 退出编辑模式后保留源码视图，不强制跳回预览；重载页签时清空旧选区并丢弃过期拖拽。
  - 新增文案统一放在独立的 `internal/i18n/messages_filepreview.go`（中英文双语）；Office、PDF 等未支持格式仍维持现有二进制/外部打开路径，不内置渲染器。
  - 单文件读取上限维持 `8 MiB`（`gitcli.ContentLimit`）。

## 代价

- 不支持 Office（DOCX/XLSX/PPTX）、PDF、SVG 矢量渲染、WebP 或动图多帧播放；需要查看这些格式时用户仍须用外部应用打开。
- Markdown 预览不渲染嵌入图片、不支持超链接跳转与 HTML，超大 Markdown（> 256 KiB）直接回退源码。
- CSV/TSV 预览只读、不支持列排序/筛选/编辑或跨格拖选；单元格展示按 256 显示宽截断（复制保留全文），超限文件只展示前 1,000 行 / 64 列 / 16,000 个单元格。
- Markdown 排版依赖 Viva `components.MarkdownView` 的现有能力；若后续升级 Viva 调整 API，需要同步适配 `internal/ui/filepreview.go`。

## 复审条件

- 若用户高频反馈需要 WebP 或 SVG 预览，评估标准库/纯 Go 轻量解码库的体积、安全边界与维护成本后再单独开 ADR。
- 若 Viva 原生 `MarkdownView` 增加只读链接回调、表格列宽优化或语法高亮钩子，评估是否接入并同步无头测试。
- 若出现真实的超大 CSV/TSV（> 1,000 行）浏览诉求且需在不牺牲内存预算的前提下支持，再评估流式分页读取方案。
- 若以后出现可靠的、无 WebView 且跨三平台的极轻量 PDF 方案，重新审视 PDF 预览范围；Office 格式原则上维持委托外部应用。
