package gitcli

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"

	"viff/internal/domain"
	"viff/internal/vcs"
)

const defaultLineHistoryLimit = 100

// LineHistory traces how the 1-based inclusive line range [startLine, endLine]
// of repoPath at rev evolved across commits and file renames using `git log -L`.
//
// When rev refers to the working tree or index rather than a committed
// revision, LineHistory maps [startLine, endLine] back to HEAD's line numbers
// before invoking Git so uncommitted insertions or deletions above the
// selection do not shift the queried lines or fail when the working file is
// longer than HEAD. Newly added paths or purely uncommitted line ranges that do
// not overlap any line in HEAD return an empty slice without error.
func (r *Runner) LineHistory(ctx context.Context, repo domain.Repo, rev vcs.Revision, repoPath string, startLine, endLine, limit int) ([]domain.LineHistoryEntry, error) {
	cleanPath := strings.TrimPrefix(path.Clean(strings.ReplaceAll(strings.TrimSpace(repoPath), "\\", "/")), "/")
	if cleanPath == "" || cleanPath == "." || strings.HasPrefix(cleanPath, "../") || strings.ContainsRune(cleanPath, 0) {
		return nil, fmt.Errorf("line history: invalid path")
	}
	if startLine < 1 {
		startLine = 1
	}
	if endLine < startLine {
		endLine = startLine
	}
	if limit <= 0 {
		limit = defaultLineHistoryLimit
	}

	targetRev := rev.Rev
	if rev.Kind != "commit" || targetRev == "" {
		headHash, err := r.ResolveRef(ctx, repo, "HEAD")
		if err != nil || headHash == "" {
			return nil, nil
		}
		headContent, err := r.Read(ctx, repo, vcs.RevHead, cleanPath)
		if err != nil {
			return nil, fmt.Errorf("line history read HEAD: %w", err)
		}
		if !headContent.Exists || headContent.Binary || headContent.TooLarge || headContent.Submodule {
			return nil, nil
		}
		headLines := splitTextLines(headContent.Data)
		if len(headLines) == 0 {
			return nil, nil
		}
		curContent, err := r.Read(ctx, repo, rev, cleanPath)
		if err != nil {
			return nil, fmt.Errorf("line history read current: %w", err)
		}
		if curContent.Exists && !curContent.Binary && !curContent.TooLarge && !bytes.Equal(curContent.Data, headContent.Data) {
			curLines := splitTextLines(curContent.Data)
			var ok bool
			startLine, endLine, ok = mapLineRangeToBase(headLines, curLines, startLine, endLine)
			if !ok {
				return nil, nil
			}
		} else {
			startLine = min(startLine, len(headLines))
			endLine = max(startLine, min(endLine, len(headLines)))
		}
		targetRev = "HEAD"
	} else {
		if strings.HasPrefix(targetRev, "-") {
			return nil, fmt.Errorf("line history: invalid revision %q", targetRev)
		}
		revContent, err := r.Read(ctx, repo, vcs.RevCommit(targetRev), cleanPath)
		if err != nil {
			return nil, fmt.Errorf("line history read revision: %w", err)
		}
		if !revContent.Exists || revContent.Binary || revContent.TooLarge || revContent.Submodule {
			return nil, nil
		}
		revLines := splitTextLines(revContent.Data)
		if len(revLines) == 0 {
			return nil, nil
		}
		startLine = min(startLine, len(revLines))
		endLine = max(startLine, min(endLine, len(revLines)))
	}

	headerFmt := "%x1e" + strings.TrimSuffix(logFormat, "%x1e") + "%x1d"
	rangeArg := fmt.Sprintf("-L%d,%d:%s", startLine, endLine, cleanPath)
	out, err := r.Run(
		ctx, repo.Root,
		"log", "-n", strconv.Itoa(limit),
		"--no-show-signature", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/",
		"--format="+headerFmt, rangeArg, targetRev,
	)
	if err != nil {
		return nil, fmt.Errorf("line history: %w", err)
	}
	return parseLineHistoryOutput(out, cleanPath), nil
}

func splitTextLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	s := strings.TrimSuffix(string(data), "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// mapLineRangeToBase projects a 1-based inclusive line range [curStart, curEnd]
// from curLines onto baseLines using domain.DiffLines. It returns ok=false when
// the selected lines are purely newly inserted and overlap no base lines.
func mapLineRangeToBase(baseLines, curLines []string, curStart, curEnd int) (baseStart, baseEnd int, ok bool) {
	if len(baseLines) == 0 || len(curLines) == 0 {
		return 0, 0, false
	}
	c0 := max(0, min(curStart-1, len(curLines)-1))
	c1 := max(c0+1, min(curEnd, len(curLines)))

	blocks := domain.DiffLines(baseLines, curLines, domain.WhitespaceExact, 0)
	// Slide pure-insertion blocks downward when Myers suffix trimming matched a
	// trailing delimiter (e.g. closing "}") against an identical line right
	// before the newly inserted function.
	for i := range blocks {
		b := &blocks[i]
		maxOld, maxNew := len(baseLines), len(curLines)
		if i+1 < len(blocks) {
			maxOld, maxNew = blocks[i+1].OldStart, blocks[i+1].NewStart
		}
		if b.OldStart == b.OldEnd && b.NewStart < b.NewEnd {
			for b.OldEnd < maxOld && b.NewEnd < maxNew && curLines[b.NewStart] == curLines[b.NewEnd] {
				b.OldStart++
				b.OldEnd++
				b.NewStart++
				b.NewEnd++
			}
		}
	}
	var minBase, maxBase int
	have := false
	addRange := func(b0, b1 int) {
		if b1 <= b0 {
			return
		}
		if !have {
			minBase, maxBase, have = b0, b1, true
			return
		}
		minBase = min(minBase, b0)
		maxBase = max(maxBase, b1)
	}

	oldPos, newPos := 0, 0
	for _, b := range blocks {
		// Unchanged segment before block b: [oldPos, b.OldStart) <-> [newPos, b.NewStart).
		uLen := b.NewStart - newPos
		if uLen > 0 {
			ov0 := max(c0, newPos)
			ov1 := min(c1, b.NewStart)
			if ov1 > ov0 {
				addRange(oldPos+(ov0-newPos), oldPos+(ov1-newPos))
			}
		}
		// Changed block b: [b.OldStart, b.OldEnd) <-> [b.NewStart, b.NewEnd).
		// Only modified blocks (Old lines replaced by New lines) map back to
		// those replaced base lines; pure insertions (OldStart == OldEnd) do not.
		if b.OldEnd > b.OldStart && b.NewEnd > b.NewStart {
			ov0 := max(c0, b.NewStart)
			ov1 := min(c1, b.NewEnd)
			if ov1 > ov0 {
				addRange(b.OldStart, b.OldEnd)
			}
		}
		oldPos = b.OldEnd
		newPos = b.NewEnd
	}
	// Trailing unchanged segment after the final block.
	if newPos < len(curLines) && oldPos < len(baseLines) {
		ov0 := max(c0, newPos)
		ov1 := min(c1, len(curLines))
		if ov1 > ov0 {
			addRange(oldPos+(ov0-newPos), min(len(baseLines), oldPos+(ov1-newPos)))
		}
	}
	if !have {
		return 0, 0, false
	}
	baseStart = max(1, min(minBase+1, len(baseLines)))
	baseEnd = max(baseStart, min(maxBase, len(baseLines)))
	return baseStart, baseEnd, true
}

func parseLineHistoryOutput(out []byte, defaultPath string) []domain.LineHistoryEntry {
	raw := string(out)
	chunks := strings.Split(raw, "\x1e")
	var entries []domain.LineHistoryEntry
	for _, chunk := range chunks {
		if chunk == "" {
			continue
		}
		sep := strings.IndexByte(chunk, 0x1d)
		if sep < 0 {
			if len(entries) > 0 {
				entries[len(entries)-1].Patch += "\x1e" + chunk
			}
			continue
		}
		header := strings.TrimLeft(chunk[:sep], "\x00\r\n")
		commit, ok := parseCommitRecord([]byte(header))
		if !ok {
			if len(entries) > 0 {
				entries[len(entries)-1].Patch += "\x1e" + chunk
			}
			continue
		}
		patchText := validUTF8(strings.Trim(chunk[sep+1:], "\r\n"))
		curPath, oldPath := parsePatchPaths(patchText, defaultPath)
		entries = append(entries, domain.LineHistoryEntry{
			Commit:  commit,
			Path:    curPath,
			OldPath: oldPath,
			Patch:   patchText,
		})
	}
	return entries
}

func parsePatchPaths(patchText, fallback string) (curPath, oldPath string) {
	curPath = fallback
	for _, line := range strings.Split(patchText, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "@@ ") || line == "@@" {
			break
		}
		switch {
		case strings.HasPrefix(line, "rename from "):
			if p := strings.TrimPrefix(line, "rename from "); p != "" {
				oldPath = p
			}
		case strings.HasPrefix(line, "rename to "):
			if p := strings.TrimPrefix(line, "rename to "); p != "" {
				curPath = p
			}
		case strings.HasPrefix(line, "--- a/"):
			if p := strings.TrimPrefix(line, "--- a/"); p != "" {
				oldPath = p
			}
		case strings.HasPrefix(line, "+++ b/"):
			if p := strings.TrimPrefix(line, "+++ b/"); p != "" {
				curPath = p
			}
		}
	}
	if oldPath == curPath {
		oldPath = ""
	}
	return curPath, oldPath
}
