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
// The returned CancelFunc stops the in-flight Git query when the caller closes
// its view.
func (w *Workspace) LineHistory(rev vcs.Revision, path string, startLine, endLine int, done func([]domain.LineHistoryEntry, error)) context.CancelFunc {
	rs := w.Repo
	if rs == nil {
		return func() {}
	}
	lh := w.Caps.LineHistory
	if lh == nil {
		done(nil, ErrUnsupported)
		return func() {}
	}
	repo := rs.Repo
	parent := w.lifetime
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	go func() {
		defer cancel()
		entries, err := lh.LineHistory(ctx, repo, rev, path, startLine, endLine, 100)
		if ctx.Err() == context.Canceled {
			return
		}
		w.post(func() {
			if w.Repo != rs {
				return
			}
			done(entries, err)
		})
	}()
	return cancel
}
