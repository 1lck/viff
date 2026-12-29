package app

import (
	"context"
	"time"

	"viff/internal/domain"
	"viff/internal/vcs"
)

// LineHistory traces the commit-by-commit evolution of the 1-based inclusive
// line range [startLine, endLine] of path at rev in the background and delivers
// the result on the UI thread if the active repository session has not changed.
func (w *Workspace) LineHistory(rev vcs.Revision, path string, startLine, endLine int, done func([]domain.LineHistoryEntry, error)) {
	rs := w.Repo
	if rs == nil {
		return
	}
	lh := w.Caps.LineHistory
	if lh == nil {
		done(nil, ErrUnsupported)
		return
	}
	repo := rs.Repo
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		entries, err := lh.LineHistory(ctx, repo, rev, path, startLine, endLine, 100)
		w.post(func() {
			if w.Repo != rs {
				return
			}
			done(entries, err)
		})
	}()
}
