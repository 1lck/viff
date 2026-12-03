package viffui

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
)

func TestSliceCellsHandlesWideRunesAndBounds(t *testing.T) {
	// "ab中文cd": cells a(0) b(1) 中(2..3) 文(4..5) c(6) d(7)
	const line = "ab中文cd"

	tests := []struct {
		name      string
		from, to  int
		wantPart  string
		wantStart int
		wantEnd   int
		wantOK    bool
	}{
		{name: "full line", from: 0, to: 20, wantPart: line, wantStart: 0, wantEnd: 8, wantOK: true},
		{name: "straddle wide start", from: 3, to: 7, wantPart: "中文c", wantStart: 2, wantEnd: 7, wantOK: true},
		{name: "straddle wide end", from: 1, to: 5, wantPart: "b中文", wantStart: 1, wantEnd: 6, wantOK: true},
		{name: "past end", from: 8, to: 16, wantOK: false},
		{name: "empty window", from: 4, to: 4, wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bs, be, sc, ec, ok := sliceCells(line, tc.from, tc.to)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got := line[bs:be]; got != tc.wantPart {
				t.Errorf("part = %q, want %q", got, tc.wantPart)
			}
			if sc != tc.wantStart || ec != tc.wantEnd {
				t.Errorf("cells = [%d, %d), want [%d, %d)", sc, ec, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

func TestRunsForSliceClipsSyntaxSpansAndPreservesItalic(t *testing.T) {
	w := &Window{pal: LightPalette()}
	// "const x = \"hello world\" // long comment"
	const line = `const x = "hello world" // long comment`
	spans := []span{
		{start: 0, end: 5, kind: tkKeyword},
		{start: 10, end: 23, kind: tkString},
		{start: 24, end: len(line), kind: tkComment},
	}

	// Slice starts inside the string literal and ends inside the comment.
	bs, be, _, _, ok := sliceCells(line, 13, 31)
	if !ok {
		t.Fatal("expected non-empty slice")
	}
	part := line[bs:be]
	runs := w.runsForSlice(line, spans, bs, be, nil, w.pal.EditorText)

	var totalBytes int
	var col int32
	for _, r := range runs {
		if r.Column != col {
			t.Errorf("run column = %d, want %d (%+v)", r.Column, col, r)
		}
		totalBytes += int(r.Bytes)
		col += r.Cells
	}
	if totalBytes != len(part) {
		t.Fatalf("totalBytes = %d, want %d (part=%q)", totalBytes, len(part), part)
	}
	if len(runs) != 3 {
		t.Fatalf("got %d runs (%+v), want 3 (string tail, plain space, comment head)", len(runs), runs)
	}
	if runs[0].Color != w.pal.SynString || runs[0].Italic {
		t.Errorf("run[0] = %+v, want non-italic string color", runs[0])
	}
	if runs[1].Color != w.pal.EditorText || runs[1].Italic {
		t.Errorf("run[1] = %+v, want non-italic base color", runs[1])
	}
	if runs[2].Color != w.pal.SynComment || !runs[2].Italic {
		t.Errorf("run[2] = %+v, want italic comment color", runs[2])
	}
}

func TestPaintCodeLineChunksWideViewportUnderMaxLabelWidth(t *testing.T) {
	w := &Window{c: &ui.Canvas{}, pal: LightPalette()}
	longLine := strings.Repeat("0123456789", 200) // 2000 cells * 8 pt = 16000 pt
	style := ui.TextStyle{Size: 13, Color: w.pal.EditorText, Mono: true}

	// Simulate an ultra-wide pane (10,000 pt) where a single unchunked label
	// would exceed maxCodeLabelW.
	w.paintCodeLine(longLine, nil, rect(0, 0, 10000, 20), 0, 0, 8, 20, style, w.pal.EditorText, nil)

	texts := w.c.Texts()
	if len(texts) < 2 {
		t.Fatalf("expected multi-chunk labels for 10,000 pt viewport, got %d", len(texts))
	}
	var joined strings.Builder
	for i, txt := range texts {
		if txt.Bounds.Width > maxCodeLabelW {
			t.Errorf("chunk %d width = %v exceeds maxCodeLabelW (%v)", i, txt.Bounds.Width, maxCodeLabelW)
		}
		joined.WriteString(txt.Value)
	}
	if !strings.HasPrefix(longLine, joined.String()) {
		t.Fatalf("concatenated chunks do not match prefix of line (len=%d)", joined.Len())
	}
	// Viewport of 10,000 pt / 8 pt = 1,250 cells must be covered without gaps.
	if joined.Len() < 1250 {
		t.Errorf("chunks only covered %d cells, want at least 1250", joined.Len())
	}
}
