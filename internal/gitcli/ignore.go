package gitcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"viff/internal/domain"
)

// AddIgnore appends repo-relative paths as anchored `/path` entries to the
// repository's root `.gitignore`, skipping entries already present and writing
// atomically via a sibling temporary file.
func (r *Runner) AddIgnore(ctx context.Context, repo domain.Repo, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := readOnlyRemote(repo, "ignore"); err != nil {
		return err
	}
	if len(paths) == 0 {
		return nil
	}

	var entries []string
	seen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		clean, err := sanitizeIgnoreRelPath(raw)
		if err != nil {
			return err
		}
		if clean == "" {
			continue
		}
		pattern := "/" + escapeGitignorePath(clean)
		if !seen[pattern] {
			seen[pattern] = true
			entries = append(entries, pattern)
		}
	}
	if len(entries) == 0 {
		return nil
	}

	target := filepath.Join(repo.Root, ".gitignore")
	existing, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read .gitignore: %w", err)
	}
	existingSet := make(map[string]bool)
	for _, line := range strings.Split(string(existing), "\n") {
		existingSet[strings.TrimRight(line, "\r")] = true
	}

	var toAppend []string
	for _, pattern := range entries {
		if !existingSet[pattern] {
			toAppend = append(toAppend, pattern)
		}
	}
	if len(toAppend) == 0 {
		return nil
	}

	eol := "\n"
	if strings.Contains(string(existing), "\r\n") {
		eol = "\r\n"
	}
	var out strings.Builder
	out.Write(existing)
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		out.WriteString(eol)
	}
	for _, pattern := range toAppend {
		out.WriteString(pattern)
		out.WriteString(eol)
	}

	mode := os.FileMode(0o644)
	if st, serr := os.Lstat(target); serr == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			return errors.New("refusing to overwrite symlinked .gitignore")
		}
		mode = st.Mode().Perm()
	}
	tmp, err := os.CreateTemp(repo.Root, ".viff-gitignore-*")
	if err != nil {
		return fmt.Errorf("create temporary .gitignore: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(out.String()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write .gitignore: %w", err)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod .gitignore: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close .gitignore: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("replace .gitignore: %w", err)
	}
	return nil
}

func sanitizeIgnoreRelPath(p string) (string, error) {
	p = strings.ReplaceAll(p, `\`, "/")
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	if p == "" || p == "." {
		return "", nil
	}
	if strings.ContainsAny(p, "\r\n\x00") {
		return "", errors.New("ignore path contains control characters")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." || seg == ".git" {
			return "", fmt.Errorf("invalid ignore path %q", p)
		}
	}
	return p, nil
}

// escapeGitignorePath escapes fnmatch metacharacters (\, *, ?, [, ]) and
// trailing spaces so anchored `/path` patterns match literal filenames such as
// `src/routes/[id]/draft.ts`.
func escapeGitignorePath(p string) string {
	var b strings.Builder
	b.Grow(len(p) + 4)
	for i := 0; i < len(p); i++ {
		ch := p[i]
		switch ch {
		case '\\', '*', '?', '[', ']':
			b.WriteByte('\\')
			b.WriteByte(ch)
		default:
			b.WriteByte(ch)
		}
	}
	s := b.String()
	if strings.HasSuffix(s, " ") {
		s = s[:len(s)-1] + `\ `
	}
	return s
}
