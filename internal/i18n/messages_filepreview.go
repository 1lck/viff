package i18n

// Message keys for single-file previews (Markdown and CSV/TSV tables).
const (
	FileviewPreview        = Key("fileview.preview")
	FileviewSource         = Key("fileview.source")
	FileviewPreviewEmpty   = Key("fileview.previewEmpty")
	FileviewPreviewLimited = Key("fileview.previewLimited")
	FileviewTableLimited   = Key("fileview.tableLimited")
	FileviewTableError     = Key("fileview.tableError")
	FileviewTableSize      = Key("fileview.tableSize")
)

func init() {
	register(EN, map[Key]string{
		FileviewPreview:        "Preview",
		FileviewSource:         "Source",
		FileviewPreviewEmpty:   "This file is empty.",
		FileviewPreviewLimited: "Markdown preview is limited to 256 KiB. Showing source instead.",
		FileviewTableLimited:   "Table preview is limited to 1,000 rows, 64 columns and 16,000 cells. Source shows the full content.",
		FileviewTableError:     "Cannot preview table. Switch to Source to inspect the file.",
		FileviewTableSize:      "%d rows · %d columns",
	})
	register(ZHCN, map[Key]string{
		FileviewPreview:        "预览",
		FileviewSource:         "源码",
		FileviewPreviewEmpty:   "该文件为空。",
		FileviewPreviewLimited: "Markdown 预览上限为 256 KiB，已改为显示源码。",
		FileviewTableLimited:   "表格预览上限为 1,000 行、64 列和 16,000 个单元格，源码显示完整内容。",
		FileviewTableError:     "无法预览表格，请切换到源码查看文件。",
		FileviewTableSize:      "%d 行 · %d 列",
	})
}
