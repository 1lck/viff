package app

import (
	"encoding/csv"
	"errors"
	"reflect"
	"strings"
	"testing"

	"viff/internal/gitcli"
)

func TestTablePreviewDecodesText(t *testing.T) {
	for _, tc := range []struct {
		name, path, text string
		rows             [][]string
		columns          int
	}{
		{"BOM-and-Chinese", "data.CsV", "\xef\xbb\xbf姓名,城市\n小明,北京\n", [][]string{{"姓名", "城市"}, {"小明", "北京"}}, 2},
		{"quotes-and-empty-cells", "data.csv", "\"a,b\",\"say \"\"hello\"\"\",,\n", [][]string{{"a,b", "say \"hello\"", "", ""}}, 4},
		{"embedded-newline", "data.csv", "name,note\nAlice,\"first\nsecond\"\n", [][]string{{"name", "note"}, {"Alice", "first\nsecond"}}, 2},
		{"CRLF", "data.csv", "a,\"b\r\nc\"\r\n", [][]string{{"a", "b\nc"}}, 2},
		{"TSV", "data.TsV", "\xef\xbb\xbf姓名\t值\t\n小明\t\"a\tb\nc\"\t\"d,e\"\n", [][]string{{"姓名", "值", ""}, {"小明", "a\tb\nc", "d,e"}}, 3},
		{"ragged-rows", "data.csv", "a,b,c\nd\ne,f\n", [][]string{{"a", "b", "c"}, {"d"}, {"e", "f"}}, 3},
		{"empty", "data.csv", "", [][]string{}, 0},
		{"BOM-only", "data.tsv", "\xef\xbb\xbf", [][]string{}, 0},
		{"blank-lines", "data.csv", "\n\r\n", [][]string{}, 0},
		{"empty-cells", "data.csv", ",,\n", [][]string{{"", "", ""}}, 3},
		{"no-final-newline", "data.csv", "a,b", [][]string{{"a", "b"}}, 2},
		{"displayable-Latin1", "data.csv", "caf\xe9,1\n", [][]string{{"café", "1"}}, 2},
		// Formulas are inert strings, including spreadsheet injection prefixes.
		{"formulas-are-text", "data.csv", "=1+1,+2,-3,@SUM(A1)\n", [][]string{{"=1+1", "+2", "-3", "@SUM(A1)"}}, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content := gitcli.Content{Exists: true, Data: []byte(tc.text), Size: int64(len(tc.text))}
			got := tablePreview(tc.path, SideFrom("", content))
			if got == nil || got.Err != nil || got.Truncated {
				t.Fatalf("table = %+v", got)
			}
			if got.Columns != tc.columns || !reflect.DeepEqual(got.Rows, tc.rows) {
				t.Fatalf("table rows=%q columns=%d, want rows=%q columns=%d", got.Rows, got.Columns, tc.rows, tc.columns)
			}
		})
	}
}

func TestTablePreviewRejectsNonTableContent(t *testing.T) {
	content := gitcli.Content{Exists: true, Data: []byte("a,b\n")}
	for _, name := range []string{"data", "datacsv", "data.csv.txt", "data.tsv.bak", "data.xlsx", "dir.csv/file.txt"} {
		if got := tablePreview(name, SideFrom("", content)); got != nil {
			t.Errorf("non-table extension %q recognised: %+v", name, got)
		}
	}
	for _, tc := range []struct {
		name string
		edit func(*gitcli.Content)
	}{
		{"missing", func(c *gitcli.Content) { c.Exists = false }},
		{"binary", func(c *gitcli.Content) { c.Binary = true }},
		{"symlink", func(c *gitcli.Content) { c.Symlink = true }},
		{"submodule", func(c *gitcli.Content) { c.Submodule = true }},
		{"too-large", func(c *gitcli.Content) { c.TooLarge = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := content
			tc.edit(&c)
			if got := tablePreview("data.csv", SideFrom("", c)); got != nil {
				t.Fatalf("unsupported content recognised: %+v", got)
			}
		})
	}
	if got := tablePreview("data.csv", Side{Content: content}); got != nil {
		t.Fatalf("non-displayable side recognised: %+v", got)
	}
}

func TestTablePreviewSyntaxErrorClearsPartialRows(t *testing.T) {
	for _, text := range []string{"a,b\nc,\"unterminated\n", "a,b\nc,bare\"quote\n"} {
		got := tablePreview("data.csv", SideFrom("", gitcli.Content{Exists: true, Data: []byte(text)}))
		if got == nil || got.Err == nil || len(got.Rows) != 0 || got.Columns != 0 || got.Truncated {
			t.Fatalf("invalid table = %+v", got)
		}
		var parseErr *csv.ParseError
		if !errors.As(got.Err, &parseErr) || got.Err == parseErr {
			t.Fatalf("error must wrap csv.ParseError: %v", got.Err)
		}
		if !errors.Is(got.Err, csv.ErrQuote) && !errors.Is(got.Err, csv.ErrBareQuote) {
			t.Fatalf("CSV error chain lost: %v", got.Err)
		}
	}
}

func TestTablePreviewBoundsParserAllocation(t *testing.T) {
	for _, raw := range []string{
		strings.Repeat(",", 257),
		strings.Repeat("\t", 257),
		"\"" + strings.Repeat("x", 1<<20) + "\"\n",
	} {
		name := "data.csv"
		if strings.Contains(raw, "\t") {
			name = "data.tsv"
		}
		got := tablePreview(name, SideFrom("", gitcli.Content{Exists: true, Data: []byte(raw)}))
		if got == nil || got.Err == nil || len(got.Rows) != 0 {
			t.Fatalf("oversized record was parsed: %+v", got)
		}
	}
}

func TestTablePreviewLimits(t *testing.T) {
	row := func(columns int) string { return strings.Repeat("x,", columns-1) + "x\n" }
	for _, tc := range []struct {
		name      string
		text      string
		rows      int
		columns   int
		cells     int
		lastWidth int
		truncated bool
	}{
		{"exact-rows", strings.Repeat(row(1), 1000), 1000, 1, 1000, 1, false},
		{"extra-row", strings.Repeat(row(1), 1001), 1000, 1, 1000, 1, true},
		{"multiline-records", strings.Repeat("\"x\ny\"\n", 1000), 1000, 1, 1000, 1, false},
		{"exact-columns", row(64), 1, 64, 64, 64, false},
		{"extra-column", row(65), 1, 64, 64, 64, true},
		{"wide-row-then-ragged", row(65) + row(2), 2, 64, 66, 2, true},
		{"exact-cells", strings.Repeat(row(64), 250), 250, 64, 16000, 64, false},
		{"extra-cells", strings.Repeat(row(64), 251), 250, 64, 16000, 64, true},
		{"partial-last-row", strings.Repeat(row(64), 249) + row(40) + row(40), 251, 64, 16000, 24, true},
		{"do-not-parse-tail", strings.Repeat(row(1), 1001) + "\"unterminated", 1000, 1, 1000, 1, true},
		{"ignore-error-after-row-limit", strings.Repeat(row(1), 1000) + "\"unterminated", 1000, 1, 1000, 1, true},
		{"ignore-error-after-cell-limit", strings.Repeat(row(64), 250) + "\"unterminated", 250, 64, 16000, 64, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tablePreview("data.csv", SideFrom("", gitcli.Content{Exists: true, Data: []byte(tc.text)}))
			if got == nil || got.Err != nil {
				t.Fatalf("table = %+v", got)
			}
			cells := 0
			for _, row := range got.Rows {
				cells += len(row)
				if len(row) > 64 {
					t.Fatalf("row exceeds 64 columns: %d", len(row))
				}
			}
			if len(got.Rows) != tc.rows || got.Columns != tc.columns || cells != tc.cells || got.Truncated != tc.truncated {
				t.Fatalf("rows=%d columns=%d cells=%d truncated=%v, want rows=%d columns=%d cells=%d truncated=%v", len(got.Rows), got.Columns, cells, got.Truncated, tc.rows, tc.columns, tc.cells, tc.truncated)
			}
			if len(got.Rows[len(got.Rows)-1]) != tc.lastWidth {
				t.Fatalf("last row width = %d, want %d", len(got.Rows[len(got.Rows)-1]), tc.lastWidth)
			}
		})
	}
}
