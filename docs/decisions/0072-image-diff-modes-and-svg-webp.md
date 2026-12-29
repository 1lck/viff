# 0072：图像对比四模式与有界离线 SVG / WebP 预览

- 状态：已采用（2026-12）

## 背景

此前 Viff 的图片预览与 Diff 仅解码 Go 标准库内置的 `PNG`、`JPEG` 与 `GIF`（首帧），且图片 Diff 只能左右并排展示（见 [0061](0061-file-preview.md)）。在实际前端、移动端与桌面客户端仓库中，存在两类高频痛点：

1. **细微视觉差异难以靠肉眼并排识别**：UI 图标偏移 1–2 像素、边距调整或色值微调在左右分栏下很难立即定位；主流图像审查流程依赖滑动分割（Swipe）、洋葱皮半透明叠影（Onion Skin）与逐像素差异高亮（Pixel Diff）。
2. **现代工程大量使用 `WebP` 与 `SVG` 资源**：站点与客户端图标、徽标、插画普遍存为 `.webp` 或 `.svg`。此前 `.webp` 在 Viff 中只能退化为「二进制文件已更改」提示，`.svg` 虽能看 XML 文本却看不到实际图形变化，或者反过来在只看图形的工具中无法审查/暂存某一行 XML 属性改动。

同时，Viff 的核心架构边界要求：单可执行文件、不嵌入浏览器引擎或 WebView、渲染路径零阻塞、不加载远程资源或执行脚本，且新增依赖必须有明确回归依据并登记许可证。

## 替代项

1. **维持现状，仅支持 PNG/JPEG/GIF 并排显示**：零新增代码，但 `.webp` 无法预览，像素级改动与 `.svg` 图标审查仍需频繁切出外部图像对比工具。
2. **通过 cgo 绑定 `librsvg` / `resvg` / `libwebp` 或调用本机无头浏览器光栅化 SVG**：渲染覆盖面广，但破坏跨平台纯 Go/轻量构建与离线单二进制分发，且引入复杂的原生库安全面与打包体积膨胀。
3. **引入官方 `golang.org/x/image/webp` 解码 WebP + 内置纯 Go 有界离线 SVG 矢量光栅器（`internal/svgrender`）+ 四模式图像对比与 SVG「图形 / XML 源码」双向切换**：
   - 使用 Go 官方扩展库 `golang.org/x/image v0.49.0`（BSD-3-Clause，零传递依赖）解码有损 VP8 / 无损 VP8L WebP；
   - 以纯标准库 `encoding/xml` 实现有界离线矢量光栅器 `internal/svgrender`，支持常见图标与徽标子集（`<svg>`、`<g>`、`<rect>`、`<circle>`、`<ellipse>`、`<line>`、`<polyline>`、`<polygon>`、`<path M/L/H/V/C/S/Q/T/A/Z>`、仿射 `transform`、十六进制/`rgb()`/命名色与 `currentColor`、2×2 超采样扫描线填充与抗锯齿描边），严格拒绝脚本、外部图片与无界展开；
   - 在图片 Diff 顶部提供 `并排对比（Side by Side）`、`滑动分割（Swipe）`、`洋葱皮叠影（Onion Skin）` 与 `像素差异（Pixel Diff）` 四种交互模式，并为 SVG 同时保留 XML 差异块以支持一键切换 `图形视图` ↔ `XML 源码`。

## 决定

采用方案 3：

1. **依赖与许可证**：
   - 引入 `golang.org/x/image v0.49.0`（仅使用 `golang.org/x/image/webp` 解码器，标准库不含 WebP 解码且自行维护 VP8/VP8L 算术/预测解码器缺陷率与维护成本过高）；同步写入 `licenses/golang-x-image-BSD-3-Clause.txt` 与 `THIRD_PARTY_NOTICES.md`。
   - `WebP` 嗅探基于 RIFF/WEBP 魔数头（`RIFF....WEBP`），并在完整解码前经 `image.DecodeConfig` 执行 `16,777,216` 像素上限守卫。
2. **有界离线 SVG 矢量预览与双视图切换（`internal/svgrender`）**：
   - `internal/svgrender` 为零内部依赖纯 Go 包，仅识别以 `<svg>` 为根元素、无 NUL 字节、不超过 `512 KiB` 且 XML 结构良构的文档（内嵌 `<svg>` 的 `.html` 文件仍按普通 HTML 文本处理；半途写坏的破损 XML 自动回退文本 Diff 以便直接定位语法错误）。
   - 硬性资源预算：单文件 ≤ `512 KiB`、访问元素 ≤ `4,096` 个、展平路径段 ≤ `16,384` 段、单次渲染内层像素评估预算 ≤ `33,554,432` 次（`32 << 20`，并对斜向描边按扫描线水平带裁剪）、嵌套深度 ≤ `64` 层、逻辑像素 ≤ `16,777,216`、输出纹理最长边 ≤ `2,048` 像素；显式跳过 `<script>`、`<foreignObject>`、`<image>`、`<style>`、`<filter>` 等节点，绝不发起网络请求或读取外部文件。
   - 在 `finishDiff` 中，当两侧均为有效 SVG（或单侧新增/删除 SVG）时，同时保留 `res.Image` 与基于文本行的 `res.Blocks` / `InlineOld` / `InlineNew`；Diff 与单文件查看器默认展示图形视图，并在工具栏提供 `XML Source` / `Visual` 切换按钮（开启搜索 `⌘F`、Blame 注解或工作树 `Edit` 编辑时自动切到 XML 源码，且源码模式下仍可按块/按行暂存或查看 `git log -L` 行历史）。
3. **四模式图像对比（`internal/ui/imageview.go`）**：
   - 透明棋盘格底板（使用主题 `Island` / `IslandAlt` 令牌，网格数量有界）衬底所有光栅与 SVG 位图，保证深浅色图标在明暗两套主题下均清晰可辨。
   - **并排对比（Side by Side）**：左右双栏同步缩放展示，新增或删除单侧图片时固定使用该模式并禁用其余三种叠合模式。
   - **滑动分割（Swipe）**：同画布对齐旧版（左）与新版（右），使用 GPU 裁剪区实时分割，支持鼠标拖拽分割把手与键盘 `←` / `→` / `Home` / `End` 微调，拖拽期间零位图重分配。
   - **洋葱皮叠影（Onion Skin）**：顶部提供 `0%`–`100%` 透明度滑块（支持拖拽与方向键步进），按百分比步长在页签内缓存预乘 BGRA 混合纹理。
   - **像素差异（Pixel Diff）**：逐像素比对旧版与新版（含尺寸不一致的超出区域）：未变更像素降暗为低对比度灰度轮廓，任何通道有差异或超出边界的像素以主题 `StatusConflict` 高亮着色，并在模式栏实时统计 `X / Y px changed (Z%)`；结果位图按页签与明暗主题缓存，空闲态零重绘开销，关闭或重载页签时立即释放。

## 代价

- 引入一个官方直接依赖 `golang.org/x/image v0.49.0`（无传递依赖），编译产物增加 WebP 解码器体积。
- `internal/svgrender` 只覆盖常见几何图元、路径与纯色描边/填充，不渲染 `<text>` 字形排版、CSS 选择器样式表、滤镜、蒙版与复杂渐变（`url(#...)` 回退为可见的中性填充色）；超过 `512 KiB` 的大型导出 SVG 自动回退为 XML 文本视图。
- 页签开启洋葱皮或像素差异模式时会额外缓存一张不超过 `2,048 × 2,048` 的合成位图（关闭页签或刷新该文件时同 `picOld` / `picNew` 一并置 `nil` 回收）。

## 复审条件

- 若用户反馈大量真实工程 SVG 因依赖 `<linearGradient>` / `<clipPath>` 或 `<text>` 导致预览失真，可在保持 `512 KiB` / `16,384` 段硬上限与零外部 IO 的前提下扩展 `internal/svgrender` 对 `<defs>` 线性渐变与简单裁剪路径的解析。
- 若未来 Go 标准库内置 WebP 解码，可移除 `golang.org/x/image/webp` 依赖并更新 `THIRD_PARTY_NOTICES.md`。
