package app

import (
	"context"

	"viff/internal/domain"
	"viff/internal/i18n"
)

// AddIgnore records ignore rules for untracked paths (.gitignore on Git,
// versioned svn:ignore properties on Subversion).
func (w *Workspace) AddIgnore(paths []string) {
	if w.Repo == nil || len(paths) == 0 {
		return
	}
	ig := w.Caps.Ignore
	if ig == nil {
		w.NotifyError(w.tr(i18n.IgnoreCannotUpdate), ErrUnsupported)
		return
	}
	cp := append([]string(nil), paths...)
	w.Run(w.tr(i18n.IgnoreTaskTitle), func(ctx context.Context, repo domain.Repo, _ func(string)) error {
		return ig.AddIgnore(ctx, repo, cp)
	}, RunOptions{
		OnError: func(err error) bool {
			w.NotifyError(w.tr(i18n.IgnoreCannotUpdate), err)
			return true
		},
	})
}
