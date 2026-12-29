package i18n

const (
	ShelfPanelTab                 = Key("shelf.panelTab")
	ShelfMenuStashSelected        = Key("shelf.menu.stashSelected")
	ShelfMenuShelveChanges        = Key("shelf.menu.shelveChanges")
	ShelfDialogStashSelectedTitle = Key("shelf.dialog.stashSelectedTitle")
	ShelfDialogShelveTitle        = Key("shelf.dialog.shelveTitle")
	ShelfDialogShelveOK           = Key("shelf.dialog.shelveOK")
	ShelfDialogShelveKeepWorking  = Key("shelf.dialog.keepWorking")
	ShelfDialogFilesSummaryOne    = Key("shelf.dialog.filesOne")
	ShelfDialogFilesSummaryMany   = Key("shelf.dialog.filesMany")
	ShelfActionShelve             = Key("shelf.action.shelve")
	ShelfActionUnshelve           = Key("shelf.action.unshelve")
	ShelfActionPop                = Key("shelf.action.pop")
	ShelfActionDelete             = Key("shelf.action.delete")
	ShelfEmpty                    = Key("shelf.empty")
	ShelfEmptyHint                = Key("shelf.emptyHint")
	ShelfListLabel                = Key("shelf.listLabel")
	ShelfFilesHeaderOne           = Key("shelf.filesHeaderOne")
	ShelfFilesHeaderMany          = Key("shelf.filesHeaderMany")
	ShelfMenuUnshelveFile         = Key("shelf.menu.unshelveFile")
	ShelfMenuPopFile              = Key("shelf.menu.popFile")
	ShelfMenuPreviewPatch         = Key("shelf.menu.previewPatch")
	ShelfPreviewTitle             = Key("shelf.previewTitle")
	ShelfDeleteConfirmTitle       = Key("shelf.deleteTitle")
	ShelfDeleteConfirmBody        = Key("shelf.deleteBody")
	ShelfTaskShelve               = Key("shelf.task.shelve")
	ShelfTaskUnshelve             = Key("shelf.task.unshelve")
	ShelfNoticeShelved            = Key("shelf.notice.shelved")
	ShelfNoticeUnshelved          = Key("shelf.notice.unshelved")
	ShelfErrorCannotShelve        = Key("shelf.error.cannotShelve")
	ShelfErrorCannotUnshelve      = Key("shelf.error.cannotUnshelve")
	ShelfErrorCannotDelete        = Key("shelf.error.cannotDelete")
)

func init() {
	register(EN, map[Key]string{
		ShelfPanelTab:                 "Shelf",
		ShelfMenuStashSelected:        "Stash Selected Changes…",
		ShelfMenuShelveChanges:        "Shelve Changes…",
		ShelfDialogStashSelectedTitle: "Stash Selected Changes",
		ShelfDialogShelveTitle:        "Shelve Changes",
		ShelfDialogShelveOK:           "Shelve",
		ShelfDialogShelveKeepWorking:  "Keep changes in working tree",
		ShelfDialogFilesSummaryOne:    "%d selected file will be shelved",
		ShelfDialogFilesSummaryMany:   "%d selected files will be shelved",
		ShelfActionShelve:             "Shelve Changes…",
		ShelfActionUnshelve:           "Unshelve (Keep on Shelf)",
		ShelfActionPop:                "Unshelve and Remove",
		ShelfActionDelete:             "Delete Shelved Entry",
		ShelfEmpty:                    "No shelved changes",
		ShelfEmptyHint:                "Shelve selected files from Commit without touching Git's stash stack",
		ShelfListLabel:                "Shelved changes",
		ShelfFilesHeaderOne:           "%d file in %s",
		ShelfFilesHeaderMany:          "%d files in %s",
		ShelfMenuUnshelveFile:         "Unshelve This File",
		ShelfMenuPopFile:              "Unshelve and Remove This File",
		ShelfMenuPreviewPatch:         "Preview Shelved Patch…",
		ShelfPreviewTitle:             "Shelved Patch — %s",
		ShelfDeleteConfirmTitle:       "Delete Shelved Changes",
		ShelfDeleteConfirmBody:        "Delete shelved entry %q? This cannot be undone.",
		ShelfTaskShelve:               "Shelve",
		ShelfTaskUnshelve:             "Unshelve",
		ShelfNoticeShelved:            "Changes shelved",
		ShelfNoticeUnshelved:          "Shelved changes applied",
		ShelfErrorCannotShelve:        "Cannot shelve changes",
		ShelfErrorCannotUnshelve:      "Cannot unshelve changes",
		ShelfErrorCannotDelete:        "Cannot delete shelved entry",
	})
	register(ZHCN, map[Key]string{
		ShelfPanelTab:                 "暂存架",
		ShelfMenuStashSelected:        "储藏所选更改…",
		ShelfMenuShelveChanges:        "搁置到暂存架…",
		ShelfDialogStashSelectedTitle: "储藏所选更改",
		ShelfDialogShelveTitle:        "搁置到暂存架",
		ShelfDialogShelveOK:           "搁置",
		ShelfDialogShelveKeepWorking:  "保留工作树中的更改",
		ShelfDialogFilesSummaryOne:    "将搁置 %d 个所选文件",
		ShelfDialogFilesSummaryMany:   "将搁置 %d 个所选文件",
		ShelfActionShelve:             "搁置更改…",
		ShelfActionUnshelve:           "恢复更改（保留暂存架条目）",
		ShelfActionPop:                "恢复并从暂存架移除",
		ShelfActionDelete:             "删除暂存架条目",
		ShelfEmpty:                    "暂无搁置的更改",
		ShelfEmptyHint:                "在提交面板右键将所选文件搁置到本地暂存架，不占用 Git stash 栈",
		ShelfListLabel:                "暂存架列表",
		ShelfFilesHeaderOne:           "共 %d 个文件（%s）",
		ShelfFilesHeaderMany:          "共 %d 个文件（%s）",
		ShelfMenuUnshelveFile:         "仅恢复此文件",
		ShelfMenuPopFile:              "恢复并从暂存架移除此文件",
		ShelfMenuPreviewPatch:         "预览搁置补丁…",
		ShelfPreviewTitle:             "搁置补丁 — %s",
		ShelfDeleteConfirmTitle:       "删除暂存架条目",
		ShelfDeleteConfirmBody:        "确定删除暂存架条目 %q？此操作无法撤销。",
		ShelfTaskShelve:               "搁置更改",
		ShelfTaskUnshelve:             "恢复暂存架更改",
		ShelfNoticeShelved:            "已搁置到暂存架",
		ShelfNoticeUnshelved:          "已恢复暂存架更改",
		ShelfErrorCannotShelve:        "无法搁置更改",
		ShelfErrorCannotUnshelve:      "无法恢复暂存架更改",
		ShelfErrorCannotDelete:        "无法删除暂存架条目",
	})
}
