package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	// MaxReviewNotes caps how many review notes one repository session keeps.
	MaxReviewNotes = 100
	// MaxReviewSnippetLines caps how many lines one review note stores.
	MaxReviewSnippetLines = 80
	// MaxReviewSnippetBytes caps the snippet payload of one review note (8 KiB).
	MaxReviewSnippetBytes = 8 << 10
	// MaxReviewCommentBytes caps one review comment's UTF-8 length (16 KiB).
	MaxReviewCommentBytes = 16 << 10
	// MaxReviewPromptBytes caps the total formatted clipboard prompt (200 KiB).
	MaxReviewPromptBytes = 200 << 10
	// promptOmitTrailerReserve reserves room for the omitted-notes trailer line.
	promptOmitTrailerReserve = 128
)

// ReviewNote is one line-range observation collected while reviewing diffs or
// source files, ready to export as a structured Markdown prompt for external AI
// coding tools. Notes live strictly in session memory and never touch disk,
// event logs, diagnostic bundles, or the network.
type ReviewNote struct {
	ID        uint64
	Path      string
	Side      string // "new", "old", "unified", "file"
	StartLine int
	EndLine   int
	Snippet   string
	Comment   string
	CreatedAt time.Time
}

// AddReviewNote appends a bounded review note to the active repository's basket.
func (w *Workspace) AddReviewNote(path, side string, startLine, endLine int, snippet, comment string) (ReviewNote, error) {
	rs := w.Repo
	if rs == nil {
		return ReviewNote{}, errors.New("no open repository")
	}
	cleanComment := strings.TrimSpace(comment)
	if cleanComment == "" {
		return ReviewNote{}, errors.New("enter a review comment")
	}
	cleanComment = truncateUTF8(cleanComment, MaxReviewCommentBytes)
	if startLine < 1 {
		startLine = 1
	}
	if endLine < startLine {
		endLine = startLine
	}
	if len(rs.ReviewNotes) >= MaxReviewNotes {
		// Evict oldest note to stay strictly bounded.
		rs.ReviewNotes = append([]ReviewNote(nil), rs.ReviewNotes[1:]...)
	}
	rs.nextReviewNoteID++
	note := ReviewNote{
		ID:        rs.nextReviewNoteID,
		Path:      strings.TrimSpace(path),
		Side:      side,
		StartLine: startLine,
		EndLine:   endLine,
		Snippet:   boundReviewSnippet(snippet),
		Comment:   cleanComment,
		CreatedAt: w.now(),
	}
	rs.ReviewNotes = append(rs.ReviewNotes, note)
	if w.invalidate != nil {
		w.invalidate()
	}
	return note, nil
}

// RemoveReviewNote removes one note by ID from the active repository's basket.
func (w *Workspace) RemoveReviewNote(id uint64) {
	rs := w.Repo
	if rs == nil {
		return
	}
	for i, n := range rs.ReviewNotes {
		if n.ID == id {
			rs.ReviewNotes = append(rs.ReviewNotes[:i], rs.ReviewNotes[i+1:]...)
			if w.invalidate != nil {
				w.invalidate()
			}
			return
		}
	}
}

// ClearReviewNotes empties the active repository's review notes basket.
func (w *Workspace) ClearReviewNotes() {
	rs := w.Repo
	if rs == nil || len(rs.ReviewNotes) == 0 {
		return
	}
	rs.ReviewNotes = nil
	if w.invalidate != nil {
		w.invalidate()
	}
}

func boundReviewSnippet(s string) string {
	s = strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	truncated := false
	if len(lines) > MaxReviewSnippetLines {
		lines = lines[:MaxReviewSnippetLines]
		truncated = true
	}
	joined := strings.Join(lines, "\n")
	if len(joined) > MaxReviewSnippetBytes {
		joined = truncateUTF8(joined, MaxReviewSnippetBytes)
		truncated = true
	}
	if truncated {
		joined += "\n… (truncated)"
	}
	return joined
}

func truncateUTF8(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && (s[limit]&0xC0) == 0x80 {
		limit--
	}
	return s[:limit]
}

// FormatReviewPrompt formats all review notes of the active repository into a
// structured Markdown prompt suitable for pasting into an external AI coding agent.
func (w *Workspace) FormatReviewPrompt() string {
	rs := w.Repo
	if rs == nil || len(rs.ReviewNotes) == 0 {
		return ""
	}
	repoName := filepath.Base(rs.Repo.Root)
	branch := rs.HeadLabel()
	var b strings.Builder
	fmt.Fprintf(&b, "# Code Review Feedback (%s", repoName)
	if branch != "" {
		fmt.Fprintf(&b, " — %s", branch)
	}
	b.WriteString(")\n\n")
	fmt.Fprintf(&b, "Please review and address the following %d item(s):\n", len(rs.ReviewNotes))

	for i, n := range rs.ReviewNotes {
		var sec strings.Builder
		loc := fmt.Sprintf("L%d", n.StartLine)
		if n.EndLine > n.StartLine {
			loc = fmt.Sprintf("L%d–L%d", n.StartLine, n.EndLine)
		}
		sideTag := ""
		if n.Side == "old" {
			sideTag = " (previous version)"
		}
		fmt.Fprintf(&sec, "\n## %d. `%s` (%s%s)\n", i+1, n.Path, loc, sideTag)
		if n.Snippet != "" {
			fence := markdownFenceFor(n.Snippet)
			lang := fenceLangForPath(n.Path)
			sec.WriteString(fence + lang + "\n")
			sec.WriteString(n.Snippet)
			sec.WriteString("\n" + fence + "\n")
		}
		sec.WriteString("**Instruction:** " + n.Comment + "\n")

		if b.Len()+sec.Len()+promptOmitTrailerReserve > MaxReviewPromptBytes {
			fmt.Fprintf(&b, "\n… (%d additional review note(s) omitted due to 200 KiB prompt cap)\n", len(rs.ReviewNotes)-i)
			break
		}
		b.WriteString(sec.String())
	}
	return b.String()
}

func markdownFenceFor(s string) string {
	fence := "```"
	for strings.Contains(s, fence) {
		fence += "`"
	}
	return fence
}

func fenceLangForPath(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".ts", ".tsx":
		return "ts"
	case ".js", ".jsx":
		return "js"
	case ".rs":
		return "rust"
	case ".json":
		return "json"
	case ".md":
		return "markdown"
	case ".yml", ".yaml":
		return "yaml"
	case ".sh":
		return "sh"
	default:
		return ""
	}
}
