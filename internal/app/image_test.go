package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"viff/internal/domain"
	"viff/internal/gitcli"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// #129: image detection must not depend on the backend's binary heuristic.
func TestImageSideRejectsRestrictedAndCorruptContent(t *testing.T) {
	pic := gitcli.Content{Exists: true, Data: testPNG(t, 2, 3)}
	if got := imageSide(pic); got != (ImageSide{Format: "PNG", Width: 2, Height: 3}) {
		t.Fatalf("non-binary image = %+v", got)
	}
	for _, tc := range []struct {
		name string
		edit func(*gitcli.Content)
	}{
		{"absent", func(c *gitcli.Content) { c.Exists = false }},
		{"empty", func(c *gitcli.Content) { c.Data = nil }},
		{"too-large", func(c *gitcli.Content) { c.TooLarge = true }},
		{"submodule", func(c *gitcli.Content) { c.Submodule = true }},
		{"symlink", func(c *gitcli.Content) { c.Symlink = true }},
		{"corrupt", func(c *gitcli.Content) { c.Data = []byte("\x89PNG\r\n\x1a\nbroken") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := pic
			tc.edit(&c)
			if got := imageSide(c); got != (ImageSide{}) {
				t.Fatalf("restricted image side = %+v", got)
			}
			// Missing sides are intentionally allowed for additions/deletions.
			if c.Exists && (imageDiffInfo(c, pic) != nil || imageDiffInfo(pic, c) != nil) {
				t.Fatal("restricted or corrupt side allowed in image pair")
			}
		})
	}
}

func TestFinishDiffImageComparison(t *testing.T) {
	pic := gitcli.Content{Exists: true, Data: testPNG(t, 2, 3)}
	next := gitcli.Content{Exists: true, Data: testPNG(t, 4, 5)}
	otherPixels := image.NewRGBA(image.Rect(0, 0, 2, 3))
	otherPixels.Set(0, 0, color.RGBA{G: 255, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, otherPixels); err != nil {
		t.Fatal(err)
	}
	sameSize := gitcli.Content{Exists: true, Data: encoded.Bytes()}
	binaryPic, binaryNext := pic, next
	binaryPic.Binary, binaryNext.Binary = true, true
	text := gitcli.Content{Exists: true, Data: []byte("plain text")}
	corrupt := gitcli.Content{Exists: true, Binary: true, Data: []byte("\x89PNG\r\n\x1a\nbroken")}
	restricted := pic
	restricted.TooLarge, restricted.Binary = true, true
	restricted.Size = gitcli.ContentLimit + 1
	submodule := pic
	submodule.Submodule = true
	link := pic
	link.Symlink = true
	for _, tc := range []struct {
		name      string
		old, next gitcli.Content
		image     bool
		identical bool
		notice    string
	}{
		{"changed-without-binary", pic, next, true, false, ""},
		{"same-size-different-bytes", pic, sameSize, true, false, ""},
		{"changed-binary", binaryPic, binaryNext, true, false, ""},
		{"identical", pic, pic, true, true, ""},
		{"identical-binary", binaryPic, binaryPic, true, true, ""},
		{"added", gitcli.Content{}, pic, true, false, ""},
		{"deleted", pic, gitcli.Content{}, true, false, ""},
		{"mixed-text", pic, text, false, false, ""},
		{"mixed-image", text, pic, false, false, ""},
		{"corrupt", pic, corrupt, false, false, "Binary"},
		{"too-large-old", restricted, pic, false, false, "too large"},
		{"too-large-new", pic, restricted, false, false, "too large"},
		{"too-large-both", restricted, restricted, false, false, "too large"},
		{"submodule", submodule, pic, false, false, "Submodule"},
		{"symlink", link, next, false, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := &DiffResult{Old: Side{Content: tc.old}, New: Side{Content: tc.next}}
			finishDiff(res)
			if (res.Image != nil) != tc.image || res.Identical() != tc.identical {
				t.Fatalf("image=%+v identical=%v, want image=%v identical=%v", res.Image, res.Identical(), tc.image, tc.identical)
			}
			if tc.image && res.Notice != "" || tc.notice != "" && !strings.Contains(res.Notice, tc.notice) {
				t.Fatalf("notice = %q, want %q", res.Notice, tc.notice)
			}
		})
	}
}

func TestImageDiffUsesWorkingAndHistoricalVersions(t *testing.T) {
	f := newFixture(t)
	first, staged, working := testPNG(t, 2, 3), testPNG(t, 4, 5), testPNG(t, 6, 7)
	f.write("picture.dat", string(first))
	f.commitAll("First image")
	base := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.open()
	check := func(src DiffSource, old, next []byte) {
		t.Helper()
		res := f.loadDiff(src)
		if res.Image == nil || res.Notice != "" || res.Identical() {
			t.Fatalf("image=%+v notice=%q identical=%v", res.Image, res.Notice, res.Identical())
		}
		if !bytes.Equal(res.Old.Content.Data, old) || !bytes.Equal(res.New.Content.Data, next) {
			t.Fatal("image diff read the wrong revisions")
		}
		if res.Old.Content.Exists != (old != nil) || res.New.Content.Exists != (next != nil) {
			t.Fatal("image diff has the wrong existence flags")
		}
	}
	check(DiffSource{Path: "picture.dat", Commit: base}, nil, first)
	f.write("picture.dat", string(staged))
	f.git("add", "picture.dat")
	f.write("picture.dat", string(working))
	f.sync()
	check(DiffSource{Path: "picture.dat", Working: true, Area: domain.AreaStaged}, first, staged)
	check(DiffSource{Path: "picture.dat", Working: true, Area: domain.AreaUnstaged}, staged, working)
	f.git("commit", "-q", "-m", "Staged image")
	head := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.sync()
	check(DiffSource{Path: "picture.dat", Parent: base, Commit: head}, first, staged)
	check(DiffSource{Path: "picture.dat", Commit: base}, nil, first)

	f.write("new-image", string(working))
	f.sync()
	check(DiffSource{Path: "new-image", Working: true, Area: domain.AreaUntracked}, nil, working)
	if err := os.Remove(filepath.Join(f.dir, "picture.dat")); err != nil {
		t.Fatal(err)
	}
	f.sync()
	check(DiffSource{Path: "picture.dat", Working: true, Area: domain.AreaUnstaged}, staged, nil)
	f.git("add", "picture.dat")
	f.sync()
	check(DiffSource{Path: "picture.dat", Working: true, Area: domain.AreaStaged}, staged, nil)
	f.git("commit", "-q", "-m", "Delete image")
	deleted := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.sync()
	check(DiffSource{Path: "picture.dat", Parent: head, Commit: deleted}, staged, nil)
}

// The bytes decide the format: a text file named .png is not a picture.
func TestImageFormatSniffsBytes(t *testing.T) {
	cases := map[string][]byte{
		"PNG":  testPNG(t, 2, 2),
		"JPEG": append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{0}, 8)...),
		"GIF":  []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
	}
	for want, data := range cases {
		if got := ImageFormat(data); got != want {
			t.Errorf("ImageFormat = %q, want %q", got, want)
		}
	}
	if got := ImageFormat([]byte("<html>not a picture</html>")); got != "" {
		t.Errorf("text identified as %q, want empty", got)
	}
	if got := ImageFormat(nil); got != "" {
		t.Errorf("empty identified as %q, want empty", got)
	}
}

func TestImageDiffInfoReadsSizes(t *testing.T) {
	old := testPNG(t, 3, 2)
	next := testPNG(t, 5, 4)
	o := gitcli.Content{Exists: true, Data: old, Size: int64(len(old)), Binary: true}
	n := gitcli.Content{Exists: true, Data: next, Size: int64(len(next)), Binary: true}

	got := imageDiffInfo(o, n)
	if got == nil {
		t.Fatal("picture pair not recognised")
	}
	if got.Old.Width != 3 || got.Old.Height != 2 || got.Old.Format != "PNG" {
		t.Errorf("old side = %+v, want 3x2 PNG", got.Old)
	}
	if got.New.Width != 5 || got.New.Height != 4 || got.New.Format != "PNG" {
		t.Errorf("new side = %+v, want 5x4 PNG", got.New)
	}

	// An added picture has no old side, a deleted one no new side.
	added := imageDiffInfo(gitcli.Content{}, n)
	if added == nil || added.Old.Format != "" || added.New.Width != 5 {
		t.Errorf("added = %+v, want only the new side", added)
	}
	deleted := imageDiffInfo(o, gitcli.Content{})
	if deleted == nil || deleted.New.Format != "" || deleted.Old.Width != 3 {
		t.Errorf("deleted = %+v, want only the old side", deleted)
	}
}

// A picture against text stays a binary diff: half a picture pair is not a
// picture view.
func TestImageDiffInfoRejectsMixedSides(t *testing.T) {
	pic := gitcli.Content{Exists: true, Data: testPNG(t, 2, 2), Binary: true}
	text := gitcli.Content{Exists: true, Data: []byte("plain text"), Binary: true}
	if got := imageDiffInfo(pic, text); got != nil {
		t.Errorf("picture against text recognised: %+v", got)
	}
	if got := imageDiffInfo(text, pic); got != nil {
		t.Errorf("text against picture recognised: %+v", got)
	}
	pair := gitcli.Content{Exists: true, Data: []byte("a"), Binary: true}
	if got := imageDiffInfo(pair, pair); got != nil {
		t.Errorf("text pair recognised as pictures: %+v", got)
	}
}
