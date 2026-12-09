package viffui

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRunsForSplitsNonASCIIAndPreservesCommentItalics(t *testing.T) {
	w := &Window{pal: DarkPalette()}
	line := `// note: “，逐项绑定该版” ok`
	spans := []span{{start: 0, end: len(line), kind: tkComment}}

	runs := w.runsFor(line, spans, nil, w.pal.EditorText)
	if len(runs) == 0 {
		t.Fatal("runsFor returned no runs")
	}

	off, col := 0, int32(0)
	for _, run := range runs {
		if run.Bytes <= 0 || off+int(run.Bytes) > len(line) {
			t.Fatalf("run %+v overflows line at offset %d", run, off)
		}
		seg := line[off : off+int(run.Bytes)]
		off += int(run.Bytes)

		if run.Column != col {
			t.Errorf("run %q column = %d, want %d", seg, run.Column, col)
		}
		if !run.Italic {
			t.Errorf("comment run %q lost Italic=true", seg)
		}
		if run.Color != w.tokColor(tkComment) {
			t.Errorf("comment run %q color = %v, want %v", seg, run.Color, w.tokColor(tkComment))
		}

		cells := int32(0)
		ascii := true
		for _, r := range seg {
			cells += int32(cellWidthOf(r))
			if r < 0x20 || r >= 0x7f {
				ascii = false
			}
		}
		if run.Cells != cells {
			t.Errorf("run %q cells = %d, want %d", seg, run.Cells, cells)
		}
		if !ascii && utf8.RuneCountInString(seg) != 1 {
			t.Errorf("non-ASCII run %q contains %d runes, want 1", seg, utf8.RuneCountInString(seg))
		}
		col += run.Cells
	}
	if off != len(line) {
		t.Errorf("runs covered %d of %d bytes", off, len(line))
	}
	if col != int32(displayCells(line)) {
		t.Errorf("runs covered %d cells, want %d", col, displayCells(line))
	}
}

func TestRunsForCapsLongASCIIRunsAndIgnoresMalformedSpans(t *testing.T) {
	w := &Window{pal: DarkPalette()}
	line := strings.Repeat("a", 300) + "世界"
	// Include an inverted span (start > end) to verify runsFor ignores it cleanly.
	spans := []span{{start: 10, end: 5, kind: tkKeyword}, {start: 2, end: 6, kind: tkKeyword}}

	runs := w.runsFor(line, spans, nil, w.pal.EditorText)
	off, col := 0, int32(0)
	for _, run := range runs {
		if run.Bytes > 256 {
			t.Errorf("ASCII run exceeded 256 bytes: %d", run.Bytes)
		}
		if run.Column != col {
			t.Errorf("run at off=%d column=%d, want %d", off, run.Column, col)
		}
		off += int(run.Bytes)
		col += run.Cells
	}
	if off != len(line) {
		t.Errorf("runs covered %d of %d bytes", off, len(line))
	}
	if col != int32(displayCells(line)) {
		t.Errorf("runs covered %d cells, want %d", col, displayCells(line))
	}
}
