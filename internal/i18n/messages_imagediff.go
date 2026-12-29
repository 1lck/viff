package i18n

const (
	ImgModeSideBySide = Key("imgdiff.mode.sideBySide")
	ImgModeSwipe      = Key("imgdiff.mode.swipe")
	ImgModeOnion      = Key("imgdiff.mode.onion")
	ImgModePixelDiff  = Key("imgdiff.mode.pixelDiff")
	ImgAlphaLabel     = Key("imgdiff.onion.alpha")
	ImgSwipeHint      = Key("imgdiff.swipe.hint")
	ImgPixelSummary   = Key("imgdiff.pixel.summary")
	ImgPixelIdentical = Key("imgdiff.pixel.identical")
	ImgToggleVisual   = Key("imgdiff.svg.visual")
	ImgToggleSource   = Key("imgdiff.svg.source")
)

func init() {
	register(EN, map[Key]string{
		ImgModeSideBySide: "Side by Side",
		ImgModeSwipe:      "Swipe",
		ImgModeOnion:      "Onion Skin",
		ImgModePixelDiff:  "Pixel Diff",
		ImgAlphaLabel:     "Opacity: %d%%",
		ImgSwipeHint:      "Drag divider to compare Old (left) and New (right)",
		ImgPixelSummary:   "%d / %d px changed (%.2f%%)",
		ImgPixelIdentical: "0 px changed (0.00%%)",
		ImgToggleVisual:   "Visual",
		ImgToggleSource:   "XML Source",
	})
	register(ZHCN, map[Key]string{
		ImgModeSideBySide: "并排对比",
		ImgModeSwipe:      "滑动分割",
		ImgModeOnion:      "洋葱皮叠影",
		ImgModePixelDiff:  "像素差异",
		ImgAlphaLabel:     "叠影透明度：%d%%",
		ImgSwipeHint:      "拖动分割线对比旧版（左）与新版（右）",
		ImgPixelSummary:   "%d / %d 像素变更 (%.2f%%)",
		ImgPixelIdentical: "0 像素变更 (0.00%%)",
		ImgToggleVisual:   "图形视图",
		ImgToggleSource:   "XML 源码",
	})
}
