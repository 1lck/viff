package app

import (
	"context"
	"slices"
	"sync"
	"time"

	"viff/internal/domain"
)

// WorktreeInsight summarizes the live working-tree dirtiness and divergence of
// one linked worktree relative to the active checkout's HEAD.
type WorktreeInsight struct {
	Path       string
	DirtyCount int
	Conflicted int
	Ahead      int
	Behind     int
	Loaded     bool
	Err        error
}

// InspectWorktrees queries the working-tree status and commit ahead/behind
// counts of every non-bare, non-prunable worktree of the active repository in
// the background. The returned CancelFunc stops in-flight queries when the
// cockpit dialog closes.
func (w *Workspace) InspectWorktrees(done func(map[string]WorktreeInsight)) context.CancelFunc {
	rs := w.Repo
	if rs == nil {
		return func() {}
	}
	wtCap, err := w.worktrees()
	if err != nil {
		return func() {}
	}
	repo := rs.Repo
	currentHead := rs.Status.Branch.Head
	currentStaged, currentUnstaged, currentUntracked, currentConflicts := rs.Status.Counts()
	currentStatusLoaded := rs.StatusLoaded
	list := slices.Clone(rs.Worktrees)
	currentFlags := make([]bool, len(list))
	for i, wt := range list {
		currentFlags[i] = rs.IsCurrentWorktree(wt)
	}

	parent := w.lifetime
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	gitReader := w.Git

	go func() {
		defer cancel()
		var (
			mu  sync.Mutex
			wg  sync.WaitGroup
			out = make(map[string]WorktreeInsight, len(list))
		)
		// Bound concurrency to 4 worker slots so repositories with dozens of
		// linked worktrees do not spawn unbounded subprocess bursts.
		sem := make(chan struct{}, 4)

		for i, wt := range list {
			if wt.Bare || wt.Prunable || wt.Path == "" {
				continue
			}
			isCur := currentFlags[i]
			if isCur && currentStatusLoaded {
				mu.Lock()
				out[wt.Path] = WorktreeInsight{
					Path:       wt.Path,
					DirtyCount: currentStaged + currentUnstaged + currentUntracked + currentConflicts,
					Conflicted: currentConflicts,
					Loaded:     true,
				}
				mu.Unlock()
				continue
			}

			wg.Add(1)
			go func(wt domain.Worktree, isCur bool) {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-ctx.Done():
					return
				}

				ins := WorktreeInsight{Path: wt.Path}
				if !repo.IsSSH() {
					st, serr := gitReader.Status(ctx, domain.Repo{Root: wt.Path, Kind: repo.Kind})
					if serr != nil {
						ins.Err = serr
					} else {
						s, u, un, c := st.Counts()
						ins.DirtyCount = s + u + un + c
						ins.Conflicted = c
						ins.Loaded = true
					}
				} else {
					ins.Loaded = true
				}
				if !isCur && currentHead != "" && wt.Head != "" && wt.Head != currentHead {
					if ahead, behind, rerr := wtCap.RevCounts(ctx, repo, currentHead, wt.Head); rerr == nil {
						ins.Ahead = ahead
						ins.Behind = behind
					}
				}
				mu.Lock()
				out[wt.Path] = ins
				mu.Unlock()
			}(wt, isCur)
		}
		wg.Wait()
		if ctx.Err() == context.Canceled {
			return
		}
		w.post(func() {
			if w.Repo != rs {
				return
			}
			if done != nil {
				done(out)
			}
		})
	}()
	return cancel
}
