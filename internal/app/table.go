package app

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"
)

const (
	tableRowLimit    = 1000
	tableColumnLimit = 64
	tableCellLimit   = 16000
	tableRecordLimit = 1 << 20
	tableFieldLimit  = 256
)

var errTableRecordLimit = errors.New("table record exceeds preview parsing limits")

// TablePreview retains plain-text cells or a nonfatal error without losing the source.
type TablePreview struct {
	Rows      [][]string
	Columns   int
	Truncated bool
	Err       error
}

func tablePreview(filename string, side Side) *TablePreview {
	c := side.Content
	if !side.Text || !c.Exists || c.Binary || c.TooLarge || c.Submodule || c.Symlink {
		return nil
	}
	comma := ','
	switch strings.ToLower(path.Ext(filename)) {
	case ".csv":
	case ".tsv":
		comma = '\t'
	default:
		return nil
	}
	data := bytes.TrimPrefix(c.Data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		data = []byte(latin1(data)) // match the text shown by SideFrom
	}
	preview := &TablePreview{Rows: make([][]string, 0)}
	cells := 0
	for len(data) > 0 {
		if len(preview.Rows) == tableRowLimit || cells == tableCellLimit {
			preview.Truncated = len(bytes.Trim(data, "\r\n")) > 0
			return preview
		}
		raw, rest, err := tableRecord(data, byte(comma))
		if err != nil {
			return &TablePreview{Err: fmt.Errorf("parse table preview: %w", err)}
		}
		data = rest
		reader := csv.NewReader(bytes.NewReader(raw))
		reader.Comma = comma
		reader.FieldsPerRecord = -1
		record, err := reader.Read()
		if err == io.EOF {
			continue
		}
		if err != nil {
			return &TablePreview{Err: fmt.Errorf("parse table preview: %w", err)}
		}
		columns := min(len(record), tableColumnLimit, tableCellLimit-cells)
		if columns < len(record) {
			preview.Truncated = true
		}
		// Truncated fields must not retain the full decoded record.
		row := append([]string(nil), record[:columns]...)
		if columns < len(record) {
			for i := range row {
				row[i] = strings.Clone(row[i])
			}
		}
		preview.Rows = append(preview.Rows, row)
		preview.Columns = max(preview.Columns, columns)
		cells += columns
		if columns < min(len(record), tableColumnLimit) {
			return preview
		}
	}
	return preview
}

// Bound a logical record before encoding/csv allocates field arrays and strings.
func tableRecord(data []byte, comma byte) (raw, rest []byte, err error) {
	quoted, fieldStart, fields := false, true, 1
	for i := 0; i < len(data); i++ {
		if i >= tableRecordLimit {
			return nil, nil, errTableRecordLimit
		}
		b := data[i]
		if quoted {
			if b == '"' {
				if i+1 < len(data) && data[i+1] == '"' {
					i++
				} else {
					quoted = false
				}
			}
			continue
		}
		switch b {
		case '"':
			quoted = fieldStart
			fieldStart = false
		case comma:
			fields++
			if fields > tableFieldLimit {
				return nil, nil, errTableRecordLimit
			}
			fieldStart = true
		case '\n':
			return data[:i+1], data[i+1:], nil
		default:
			fieldStart = false
		}
	}
	if len(data) > tableRecordLimit {
		return nil, nil, errTableRecordLimit
	}
	return data, nil, nil
}
