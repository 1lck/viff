package app

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	"viff/internal/domain"
	"viff/internal/gitcli"
	"viff/internal/i18n"
)

// #129: image previews must use the requested revision rather than worktree bytes.
func TestFileViewImageShowsRequestedRevision(t *testing.T) {
	f := newFixture(t)
	original := testPNG(t, 3, 2)
	f.write("picture.dat", string(original))
	f.commitAll("Original image")
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.open()

	history := DiffSource{Path: "picture.dat", Commit: head, View: true}
	work := DiffSource{Path: "picture.dat", View: true}
	check := func(src DiffSource, data []byte, width, height int) *DiffResult {
		t.Helper()
		view := f.loadDiff(src)
		if view.Image == nil || view.Notice != "" {
			t.Fatalf("image view: image=%+v notice=%q", view.Image, view.Notice)
		}
		if view.Image.Old != (ImageSide{}) || view.Image.New != (ImageSide{Format: "PNG", Width: width, Height: height}) {
			t.Fatalf("image sides = %+v", view.Image)
		}
		if !bytes.Equal(view.New.Content.Data, data) || view.Old.Content.Exists || len(view.Blocks) != 0 {
			t.Fatal("single-version image has the wrong bytes or a comparison")
		}
		return view
	}
	snapshot := check(history, original, 3, 2)
	check(work, original, 3, 2)

	modified := testPNG(t, 5, 4)
	f.write("picture.dat", string(modified))
	f.sync()
	check(work, modified, 5, 4)
	check(history, original, 3, 2)
	f.commitAll("Modified image")
	f.sync()
	check(history, original, 3, 2)
	if !bytes.Equal(snapshot.New.Content.Data, original) || snapshot.Image.New.Width != 3 {
		t.Fatal("loaded historical snapshot changed after later edits")
	}
}

type previewContentGit struct {
	Git
	content gitcli.Content
}

func (g previewContentGit) Read(context.Context, domain.Repo, gitcli.Revision, string) (gitcli.Content, error) {
	return g.content, nil
}

func TestFileViewPreviewEligibility(t *testing.T) {
	pic := gitcli.Content{Exists: true, Data: testPNG(t, 2, 3)}
	for _, tc := range []struct {
		name    string
		content gitcli.Content
		image   bool
		table   bool
		notice  string
	}{
		{"image-without-binary", pic, true, false, ""},
		{"binary-image", gitcli.Content{Exists: true, Binary: true, Data: pic.Data}, true, false, ""},
		{"too-large-image", gitcli.Content{Exists: true, Binary: true, TooLarge: true, Data: pic.Data, Size: gitcli.ContentLimit + 1}, false, false, "too large"},
		{"submodule-image", gitcli.Content{Exists: true, Binary: true, Submodule: true, Data: pic.Data}, false, false, "Submodule"},
		{"symlink-image", gitcli.Content{Exists: true, Symlink: true, Data: pic.Data}, false, false, ""},
		{"corrupt-image", gitcli.Content{Exists: true, Binary: true, Data: []byte("\x89PNG\r\n\x1a\nbroken")}, false, false, "Binary"},
		{"text", gitcli.Content{Exists: true, Data: []byte("a,b\n")}, false, true, ""},
		{"empty", gitcli.Content{Exists: true}, false, true, ""},
		{"missing", gitcli.Content{}, false, false, "does not exist"},
		{"binary-table", gitcli.Content{Exists: true, Binary: true, Data: []byte("a\x00,b\n")}, false, false, "Binary"},
		{"symlink-table", gitcli.Content{Exists: true, Symlink: true, Data: []byte("a,b\n")}, false, false, ""},
		{"submodule-table", gitcli.Content{Exists: true, Submodule: true, Data: []byte("a,b\n")}, false, false, "Submodule"},
		{"too-large-table", gitcli.Content{Exists: true, TooLarge: true, Data: []byte("a,b\n")}, false, false, "too large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, commit := range []string{"", "historical-commit"} {
				res, err := loadView(context.Background(), previewContentGit{content: tc.content}, domain.Repo{}, DiffSource{Path: "data.CSV", Commit: commit, View: true}, i18n.New(i18n.EN))
				if err != nil {
					t.Fatal(err)
				}
				if (res.Image != nil) != tc.image || (res.Table != nil) != tc.table {
					t.Fatalf("image=%+v table=%+v, want image=%v table=%v", res.Image, res.Table, tc.image, tc.table)
				}
				if tc.notice == "" && res.Notice != "" || tc.notice != "" && !strings.Contains(res.Notice, tc.notice) {
					t.Fatalf("notice = %q, want %q", res.Notice, tc.notice)
				}
			}
		})
	}
}

func TestFileViewTableShowsRequestedRevisionAndSource(t *testing.T) {
	f := newFixture(t)
	original := "\xef\xbb\xbf姓名,备注\n小明,\"first\nsecond\"\n"
	f.write("data.CSV", original)
	f.write("data.TSV", "a\tb\t\n")
	f.commitAll("Tables")
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.open()
	history := DiffSource{Path: "data.CSV", Commit: head, View: true}
	check := func(src DiffSource, raw string, rows [][]string) *DiffResult {
		t.Helper()
		res := f.loadDiff(src)
		if res.Table == nil || res.Table.Err != nil || res.Table.Truncated || res.Image != nil || res.Notice != "" {
			t.Fatalf("table=%+v image=%+v notice=%q", res.Table, res.Image, res.Notice)
		}
		if !reflect.DeepEqual(res.Table.Rows, rows) || !res.New.Text || string(res.New.Content.Data) != raw {
			t.Fatalf("table rows=%q source=%q", res.Table.Rows, res.New.Content.Data)
		}
		if res.Old.Content.Exists || len(res.Blocks) != 0 {
			t.Fatal("single-version table unexpectedly has a comparison")
		}
		return res
	}
	originalRows := [][]string{{"姓名", "备注"}, {"小明", "first\nsecond"}}
	snapshot := check(history, original, originalRows)
	check(DiffSource{Path: "data.TSV", View: true}, "a\tb\t\n", [][]string{{"a", "b", ""}})
	check(DiffSource{Path: "data.TSV", Commit: head, View: true}, "a\tb\t\n", [][]string{{"a", "b", ""}})
	f.write("data.CSV", "new,value\n")
	f.sync()
	check(DiffSource{Path: "data.CSV", View: true}, "new,value\n", [][]string{{"new", "value"}})
	check(history, original, originalRows)
	if !reflect.DeepEqual(snapshot.Table.Rows, originalRows) {
		t.Fatal("loaded table snapshot changed after working-tree edit")
	}

	// Preview parse errors must not fail loading or discard the Source view.
	invalid := "a,b\nc,\"unterminated"
	f.write("data.CSV", invalid)
	f.sync()
	bad := f.loadDiff(DiffSource{Path: "data.CSV", View: true})
	if bad.Table == nil || bad.Table.Err == nil || len(bad.Table.Rows) != 0 || bad.Notice != "" || !bad.New.Text || string(bad.New.Content.Data) != invalid {
		t.Fatalf("invalid preview table=%+v notice=%q source=%q", bad.Table, bad.Notice, bad.New.Content.Data)
	}
	f.commitAll("Invalid CSV source")
	invalidHead := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.sync()
	badHistory := f.loadDiff(DiffSource{Path: "data.CSV", Commit: invalidHead, View: true})
	if badHistory.Table == nil || badHistory.Table.Err == nil || string(badHistory.New.Content.Data) != invalid {
		t.Fatal("historical parse error lost its source")
	}
	check(history, original, originalRows)

	// Table rendering is exclusive to single-version views, not text diffs.
	diff := f.loadDiff(DiffSource{Path: "data.CSV", Commit: invalidHead, Parent: head})
	if diff.Table != nil || len(diff.Blocks) == 0 {
		t.Fatal("ordinary text diff was replaced by a table")
	}

	// Truncation only limits the preview; Source still includes all rows.
	large := strings.Repeat("a,b\n", 1001)
	f.write("large.csv", large)
	f.sync()
	limited := f.loadDiff(DiffSource{Path: "large.csv", View: true})
	if limited.Table == nil || limited.Table.Err != nil || !limited.Table.Truncated || len(limited.Table.Rows) != 1000 || string(limited.New.Content.Data) != large {
		t.Fatal("truncated table lost its complete source")
	}
}

// TestFileViewShowsOneRevision covers the read-only file tab behind
// "Open Repository Version": a working-tree and a revision view share the
// diff tab but read one side only.
func TestFileViewShowsOneRevision(t *testing.T) {
	f := newFixture(t)
	f.write("dir/a.txt", "one\r\ntwo\r\n")
	f.commitAll("First")
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.open()

	src := DiffSource{Path: "dir/a.txt", Commit: head, View: true}
	if got := src.Key(); got != "v"+head+":dir/a.txt" {
		t.Fatalf("key = %q", got)
	}
	view := f.loadDiff(src)
	if view.Notice != "" || !view.New.Text || len(view.New.Lines) != 2 || view.New.Lines[1] != "two" {
		t.Fatalf("revision view = %+v", view)
	}
	if view.New.Title != domain.ShortHash(head) || view.New.LineEnding != "CRLF" || !view.Old.Text || len(view.Old.Lines) != 0 {
		t.Fatalf("sides = %+v / %+v", view.Old, view.New)
	}

	// The working tree is a separate source: it follows edits and has no hash.
	work := DiffSource{Path: "dir/a.txt", View: true}
	if work.Key() == src.Key() {
		t.Fatal("working and revision views share a key")
	}
	f.write("dir/a.txt", "one\r\nTWO\r\nthree\r\n")
	f.sync()
	wt := f.loadDiff(work)
	if wt.Notice != "" || len(wt.New.Lines) != 3 || wt.New.Lines[1] != "TWO" || wt.New.Title != "Your version" {
		t.Fatalf("working view = %+v", wt)
	}

	// An absent path is an explanation, not an error.
	miss := f.loadDiff(DiffSource{Path: "dir/nope.txt", Commit: head, View: true})
	if miss.Notice == "" || len(miss.New.Lines) != 0 {
		t.Fatalf("missing = %+v", miss)
	}

	// Binary content is reported instead of decoded.
	f.write("dir/bin", "a\x00b")
	f.commitAll("Binary")
	binRev := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	bin := f.loadDiff(DiffSource{Path: "dir/bin", Commit: binRev, View: true})
	if !strings.Contains(bin.Notice, "Binary") {
		t.Fatalf("binary = %+v", bin)
	}
}
