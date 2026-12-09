# 0058 界面字号设置

- 状态：已采用（2026-12，补充 [0002](0002-fonts.md)）

## 背景

issue #122 要求界面字号与整体 UI 缩放可调。维护者确认本次只做界面字号，整体缩放（`UIScale`）仍只进设置与诊断快照，不接到真实布局，见 [viff-ui-viva](../../.agents/skills/viff-ui-viva/SKILL.md) 的缩放约束。

在此之前，界面文字的字号是 `internal/ui/theme.go` 里的常量 `fontUI=13`、`fontSmall=12`、`fontTiny=11`，设置里的 `FontSize` 只作用于 diff、文件查看器与控制台（等宽网格）。用户觉得窗口文字偏小时没有任何调整入口，只能改系统缩放。

## 替代项

- **把 `UIScale` 同时当作字号**。缩放的是整块布局与像素度量，字号只是其中一项；拿它冒充字号会让 0.75–2 的系数作用到固定行高与图标上，超出本次范围，也违反「缩放照实做」。否决。
- **复用 `FontSize` 同时控制界面与 diff**。两者语义不同：diff 是等宽网格，字号变化会改变列宽与行高；界面文字是比例字体，用户往往只想放大窗口文字而保持 diff 密度。合并会让两类视图互相牵制。否决。
- **把 `fontUI`/`fontSmall` 改成进程级可变变量，由 `applyFont` 直接赋值**。改动最小，但会把「窗口的绘制结果取决于隐藏的全局状态」变成既有做法，多个窗口与测试之间不可隔离。否决。
- **把字号做成 `Window` 的字段并在绘制时读取**。字号随窗口存在，数据流显式，测试可直接断言；代价是 `internal/ui` 里每处绘制都要从 `w.uiFont`/`w.uiSmall`/`w.uiTiny` 取值，而不是包级常量。采用。

## 决定

- `internal/storage/settings.go` 新增 `UIFontSize`（JSON `uiFontSize`，默认 13，范围 10–18，常量 `DefaultUIFontSize`/`MinUIFontSize`/`MaxUIFontSize`）。与 `FontSize` 一样：旧设置文件没有该键时取默认值（`Load` 先解到 `Defaults()`），越界值由 `sanitize` 回落到默认值，写盘时单独保存。范围上限来自固定的界面度量（行高 24、状态栏 28、工具栏与页签 40）：超过 18 px 一行文字会被裁切；下限 10 px 是正文可读性的底线。
- `internal/ui/window.go` 的 `Window` 持有 `uiFont`、`uiSmall`、`uiTiny`，由 `applyFont` 从设置推导：小字号与更小字号保持默认 13/12/11 的 1 px、2 px 间距，因此 10 px 时分别为 9 px 与 8 px。`theme.go` 保留默认值常量，`viewTheme(uiFont, smallFont)` 把字号写进 Viva 主题度量（提交信息输入框、加载指示）。
- `internal/ui` 所有界面文字改用 `w.uiFont`/`w.uiSmall`/`w.uiTiny`；diff、控制台、文件查看器与终端仍用 `FontSize`，互不影响。
- 设置 → General 的「字体」分组在「Interface font」下方新增「Interface font size」（中文「界面字号」），与 `FontSize` 一样在 OK 时校验范围并热应用：`applyPreferences` 先 `applyFont`（推导字号）再 `applyTheme`（把字号写进 Viva 主题），随后请求重绘，不需要重启。
- 诊断设置摘要新增 `ui_font_size`，便于复现字号相关的问题。

## 代价

- 界面字号只改文字大小，不改行高、图标与面板宽度：放大后同一行文字占的比例更大，长标签更容易被省略号截断；这正是把上限压到 18 px 的原因。
- 字号写进 `Window` 后，`internal/ui` 的绘图层不再有单一的包级字号常量，新增绘制时必须取窗口字段；用字面量 13 会绕过设置，代码评审要拦。
- 设置页多一行，General 页正文更高，矮窗口下更依赖正文滚动；已有滚动与 Tab 跟随逻辑覆盖。

## 复审条件

- 若接入真实的整体 UI 缩放（`UIScale`），把行高、图标、间距也做成可缩放度量时，重新评估界面字号是否改为随缩放的派生值，或按比例换算的范围是否仍然成立。
- 若用户反馈 18 px 仍不够，需要先解决固定行高与页签高度，再放宽上限，而不是单独加大字号。
