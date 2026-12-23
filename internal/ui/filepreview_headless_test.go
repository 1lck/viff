//go:build vivahead

package viffui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/ui"

	vapp "viff/internal/app"
	"viff/internal/domain"
	"viff/internal/i18n"
)

func TestMarkdownFilePreview(t *testing.T) {
	f := newUIFixture(t)
	f.write("guide.md", "# Overview\n\nHello **世界**.\n\n- First item\n\n```go\nfmt.Println(1)\n```\n")
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()
	f.win.openFileView("guide.md", "", false)
	f.settleTab()
	tab := f.win.ed.cur()
	if !tab.filePreviewActive() || !f.s.HasText("Overview") || f.s.HasText("# Overview") {
		t.Fatalf("Markdown is not rendered: %s", strings.Join(f.s.Texts(), " | "))
	}
	hit, ok := f.s.Hit("Preview")
	if !ok {
		t.Fatal("preview is not keyboard reachable")
	}
	if err := f.s.Click(hit.Bounds.X+24, hit.Bounds.Y+24); err != nil {
		t.Fatal(err)
	}
	for _, chord := range []string{"cmd+a", "cmd+c"} {
		if err := f.s.Keys(chord); err != nil {
			t.Fatal(err)
		}
	}
	copied := f.s.Driver().Clipboard()
	if !strings.Contains(copied, "Overview") || !strings.Contains(copied, "世界") || strings.Contains(copied, "**世界**") {
		t.Fatalf("rendered selection copied wrong text: %q", copied)
	}
	f.snap("markdown-preview-dark")
	f.win.focusNext = idFilePreview
	f.win.Invalidate()
	f.settle()
	if err := f.s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if tab.filePreviewActive() {
		t.Fatal("Enter did not activate the focused Source button")
	}
	f.click("Preview")
	f.click("Source")
	if tab.filePreviewActive() || !f.s.HasText("# Overview") {
		t.Fatal("Source did not restore the text viewer")
	}
	f.click("Preview")
	if !tab.filePreviewActive() {
		t.Fatal("Preview did not restore rendering")
	}
	if err := f.s.Keys("cmd+f"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if tab.filePreviewActive() || !tab.searchOpen {
		t.Fatal("Find did not switch to searchable source")
	}
	if err := f.s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	f.click("Preview")
	f.ws.Settings.Theme = "light"
	f.win.applyTheme()
	f.win.Invalidate()
	f.settle()
	if !f.s.HasText("Overview") {
		t.Fatal("theme change lost Markdown content")
	}
	f.snap("markdown-preview-light")
	f.assertIdle()
}

func TestTableFilePreview(t *testing.T) {
	f := newUIFixture(t)
	f.write("data.csv", "Name,Note\n世界,\"two, words\"\nAda,\"first\nsecond\"\n")
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()
	f.win.openFileView("data.csv", "", false)
	f.settleTab()
	tab := f.win.ed.cur()
	if !tab.filePreviewActive() || !f.s.HasText("two, words") || !f.s.HasText("first ↵ second") {
		t.Fatalf("CSV not shown as cells: %s", strings.Join(f.s.Texts(), " | "))
	}
	hit, ok := f.s.Hit("Preview")
	if !ok {
		t.Fatal("table cannot receive keyboard focus")
	}
	if err := f.s.Click(hit.Bounds.X+60, hit.Bounds.Y+42); err != nil {
		t.Fatal(err)
	}
	for _, chord := range []string{"down", "cmd+c"} {
		if err := f.s.Keys(chord); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.s.Driver().Clipboard(); got != "世界" {
		t.Fatalf("cell copy = %q, want 世界", got)
	}
	for _, chord := range []string{"right", "cmd+c"} {
		if err := f.s.Keys(chord); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.s.Driver().Clipboard(); got != "two, words" {
		t.Fatalf("adjacent cell copy = %q", got)
	}
	f.snap("csv-preview-dark")
	for _, chord := range []string{"cmd+a", "cmd+c"} {
		if err := f.s.Keys(chord); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.s.Driver().Clipboard(); !strings.Contains(got, "世界\ttwo, words") || !strings.Contains(got, "\"first\nsecond\"") {
		t.Fatalf("table copy lost cell structure: %q", got)
	}
	f.win.loadTab(tab)
	f.settleTab()
	if tab.filePreview.cellSelected || tab.filePreview.all {
		t.Fatal("reload kept a stale cell selection")
	}
	f.click("Source")
	if tab.filePreviewActive() || !f.s.HasText("Name,Note") {
		t.Fatal("Source did not show original CSV")
	}
	f.click("Preview")
	f.ws.Settings.Theme, f.ws.Settings.Language = "light", string(i18n.ZHCN)
	f.win.applyTheme()
	f.win.applyLanguage()
	f.win.Invalidate()
	f.settle()
	if !f.s.HasText("世界") || !f.s.HasText("3 行 · 2 列") {
		t.Fatal("light/Chinese table preview lost content or translation")
	}
	f.snap("csv-preview-light-zh")
	f.assertIdle()
}

func TestFilePreviewEmptyAndMalformed(t *testing.T) {
	f := newUIFixture(t)
	f.write("empty.csv", "")
	f.write("bad.csv", "name,note\nAda,\"unclosed\n")
	f.write("empty.md", "")
	f.write("huge.md", strings.Repeat("plain text\n", markdownPreviewLimit/11+1))
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()
	for _, name := range []string{"empty.csv", "empty.md"} {
		f.win.openFileView(name, "", false)
		f.settleTab()
		if !f.s.HasText("This file is empty.") {
			t.Fatalf("%s did not show empty preview", name)
		}
	}
	f.win.openFileView("bad.csv", "", false)
	f.settleTab()
	if !f.s.HasText("Cannot preview table. Switch to Source to inspect the file.") {
		t.Fatal("invalid CSV did not explain the preview failure")
	}
	f.click("Source")
	if !f.s.HasText("name,note") {
		t.Fatal("invalid CSV source is unavailable")
	}
	f.win.openFileView("huge.md", "", false)
	f.settleTab()
	if f.win.ed.cur().filePreviewActive() || !f.s.HasText("Markdown preview is limited to 256 KiB. Showing source instead.") {
		t.Fatal("large Markdown was not restricted to source")
	}
	f.s.Settle(60*time.Millisecond, time.Second)
	f.assertIdle()
}

func TestFilePreviewEditingKeepsSource(t *testing.T) {
	f := newUIFixture(t)
	f.write("guide.md", "# Guide\n\nOriginal.\n")
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()
	f.win.openFileView("guide.md", "", false)
	f.settleTab()
	tab := f.win.ed.cur()
	f.click("Edit\t⌘E")
	waitEditing(t, f, tab)
	if tab.edit == nil || tab.filePreviewActive() {
		t.Fatal("editing did not leave preview mode")
	}
	f.click("Done")
	f.settleTab()
	if !tab.source || tab.edit != nil {
		t.Fatal("leaving editing unexpectedly switched back to preview")
	}
	f.click("Preview")
	if !f.s.HasText("Guide") {
		t.Fatal("preview unavailable after editing")
	}
}

func TestPreviewFormatsKeepTextDiff(t *testing.T) {
	f := newUIFixture(t)
	f.write("guide.md", "# Guide\n\nOriginal.\n")
	f.write("data.csv", "Name,Note\nAda,original\n")
	f.git("add", "guide.md", "data.csv")
	f.gitDated("2026-10-20T10:00:00", "commit", "-q", "-m", "Add preview formats")
	f.write("guide.md", "# Guide\n\nChanged.\n")
	f.write("data.csv", "Name,Note\nAda,changed\n")
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()
	for _, path := range []string{"guide.md", "data.csv"} {
		f.win.showDiff(vapp.DiffSource{Path: path, Area: domain.AreaUnstaged, Working: true, Kind: domain.ChangeModified}, true)
		f.settleTab()
		tab := f.win.ed.cur()
		if tab.filePreview != nil || tab.res.Table != nil || tab.res.Image != nil || len(tab.res.Blocks) == 0 {
			t.Fatalf("%s no longer uses text diff", path)
		}
	}
	f.assertIdle()
}

func TestTablePreviewTruncationAndScroll(t *testing.T) {
	f := newUIFixture(t)
	f.write("large.csv", strings.Repeat("name,value\n", 1001))
	f.write("wide.tsv", strings.Repeat("value\t", 64)+"last\n")
	f.start(1000, 700)
	f.win.openRepo(f.dir)
	f.settle()
	tab := openEditableFile(t, f, "large.csv")
	if len(tab.res.Table.Rows) != 1000 || !tab.res.Table.Truncated || !f.s.HasText("Table preview is limited") {
		t.Fatalf("table truncation is not visible: %s", strings.Join(f.s.Texts(), " | "))
	}
	f.click("Preview")
	if err := f.s.Keys("end"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if tab.filePreview.scroll.Y <= 0 {
		t.Fatal("table keyboard scrolling did not reach the last rows")
	}
	tab = openEditableFile(t, f, "wide.tsv")
	f.click("Preview")
	tab.filePreview.col = 62
	if err := f.s.Keys("right"); err != nil {
		t.Fatal(err)
	}
	f.settle()
	if tab.filePreview.col != 63 || tab.filePreview.scroll.X <= 0 {
		t.Fatal("table selection did not reveal an offscreen column")
	}
	f.assertIdle()
}

func TestMarkdownPreviewRefreshAndDragLifecycle(t *testing.T) {
	f := newUIFixture(t)
	f.write("guide.md", "# Guide\n\nOriginal text.\n\n```go\nvar value = 1\n```\n")
	f.start(1440, 900)
	f.win.openRepo(f.dir)
	f.settle()
	tab := openEditableFile(t, f, "guide.md")
	p := tab.filePreview
	f.win.mono = ui.MonoClassic
	f.win.Invalidate()
	f.settle()
	if p.mono != f.win.mono {
		t.Fatal("preview did not remeasure after font change")
	}
	f.ws.Settings.EditorFont = "Menlo"
	f.win.Invalidate()
	f.settle()
	if p.font != f.ws.Settings.EditorFont {
		t.Fatal("preview did not remeasure after interface font change")
	}
	hit, ok := f.s.Hit("Preview")
	if !ok {
		t.Fatal("preview is not focusable")
	}
	drag := f.win.drags[idPreviewBody]
	event := dragEvent{Phase: dragBegin, X: hit.Bounds.X + 50, Y: hit.Bounds.Y + 25}
	drag(event)
	tab.clearTextSel()
	event.Phase = dragMove
	drag(event)
	event.Phase = dragEnd
	drag(event)
	if p.selection.Anchor != 0 || p.selection.Focus != 0 {
		t.Fatal("release restored cleared preview selection")
	}
	f.win.loadTab(tab)
	f.settleTab()
	event.Phase = dragMove
	drag(event)
	if p.selection.Anchor != 0 || p.selection.Focus != 0 {
		t.Fatal("stale drag wrote into a reloaded preview")
	}
	f.assertIdle()
}
