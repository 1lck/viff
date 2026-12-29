package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"viff/internal/domain"
	"viff/internal/gitcli"
	"viff/internal/i18n"
	"viff/internal/sshpath"
	"viff/internal/vcs"
)

// MultiRepoResult describes the outcome of a batch sync operation on one
// workspace repository.
type MultiRepoResult struct {
	Root    string
	Branch  string
	Skipped bool
	Reason  string
	Err     error
}

// PushCandidate is one writable Git repository in the workspace that currently
// has outgoing commits ready to push (or an unpublished local branch with a
// configured remote).
type PushCandidate struct {
	Root         string
	Branch       string
	Head         string
	Remote       string
	RemoteBranch string
	SetUpstream  bool
	Ahead        int
	Behind       int
}

func (w *Workspace) snapshotRepositoryRoots() []string {
	roots := make([]string, len(w.repos.entries))
	for i, e := range w.repos.entries {
		roots[i] = e.root
	}
	if len(roots) == 0 && w.Repo != nil && w.Repo.Repo.Root != "" {
		roots = []string{w.Repo.Repo.Root}
	}
	return roots
}

func (w *Workspace) configuredPullMode() vcs.PullMode {
	if w.Settings == nil {
		return vcs.PullMerge
	}
	switch w.Settings.PullMode {
	case "rebase":
		return vcs.PullRebase
	case "ff-only":
		return vcs.PullFastForwardOnly
	default:
		return vcs.PullMerge
	}
}

// LoadPushCandidates inspects every workspace repository in the background and
// returns those writable Git checkouts that have outgoing commits (`Ahead > 0`)
// or an unpublished local branch with at least one remote.
func (w *Workspace) LoadPushCandidates(done func([]PushCandidate, error)) context.CancelFunc {
	roots := w.snapshotRepositoryRoots()
	type target struct {
		root    string
		backend Git
	}
	var targets []target
	for _, root := range roots {
		if sshpath.Is(root) {
			continue
		}
		b := w.backendForRoot(root)
		if b == nil {
			b = w.Git
		}
		if b == nil || !CapabilitiesOf(b).SeparatePush {
			continue
		}
		targets = append(targets, target{root: root, backend: b})
	}

	parent := w.lifetime
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, time.Minute)

	go func() {
		defer cancel()
		var out []PushCandidate
		for _, t := range targets {
			if ctx.Err() != nil {
				break
			}
			repo, err := t.backend.Discover(ctx, t.root)
			if err != nil || repo.IsSSH() {
				continue
			}
			st, err := t.backend.Status(ctx, repo)
			if err != nil || st.Branch.Detached || st.Branch.Branch == "" || st.Branch.Head == "" {
				continue
			}
			remotes, err := t.backend.Remotes(ctx, repo)
			if err != nil || len(remotes) == 0 {
				continue
			}
			if st.Branch.Upstream != "" {
				if st.Branch.Ahead <= 0 {
					continue
				}
				rem, rbr := splitRemoteBranch(st.Branch.Upstream, remotes, st.Branch.Branch)
				out = append(out, PushCandidate{
					Root:         t.root,
					Branch:       st.Branch.Branch,
					Head:         st.Branch.Head,
					Remote:       rem,
					RemoteBranch: rbr,
					Ahead:        st.Branch.Ahead,
					Behind:       st.Branch.Behind,
				})
			} else {
				rem := preferredRemoteName(remotes)
				ahead, behind := 0, 0
				if refHash, rerr := t.backend.ResolveRef(ctx, repo, "refs/remotes/"+rem+"/"+st.Branch.Branch); rerr == nil && refHash != "" {
					if refHash == st.Branch.Head {
						continue
					}
					if wtCap, ok := t.backend.(vcs.WorktreeWriter); ok {
						if a, b, cerr := wtCap.RevCounts(ctx, repo, refHash, st.Branch.Head); cerr == nil {
							if a <= 0 {
								continue
							}
							ahead, behind = a, b
						}
					}
				}
				out = append(out, PushCandidate{
					Root:         t.root,
					Branch:       st.Branch.Branch,
					Head:         st.Branch.Head,
					Remote:       rem,
					RemoteBranch: st.Branch.Branch,
					SetUpstream:  true,
					Ahead:        ahead,
					Behind:       behind,
				})
			}
		}
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			w.post(func() {
				if done != nil {
					done(nil, err)
				}
			})
			return
		}
		w.post(func() {
			if done != nil {
				done(out, nil)
			}
		})
	}()
	return cancel
}

func preferredRemoteName(remotes []domain.Remote) string {
	for _, r := range remotes {
		if r.Name == "origin" {
			return r.Name
		}
	}
	return remotes[0].Name
}

func splitRemoteBranch(upstream string, remotes []domain.Remote, fallbackBranch string) (remoteName, remoteBranch string) {
	for _, r := range remotes {
		prefix := r.Name + "/"
		if strings.HasPrefix(upstream, prefix) {
			rb := strings.TrimPrefix(upstream, prefix)
			if rb != "" {
				return r.Name, rb
			}
		}
	}
	if idx := strings.IndexByte(upstream, '/'); idx > 0 && idx+1 < len(upstream) {
		return upstream[:idx], upstream[idx+1:]
	}
	return preferredRemoteName(remotes), fallbackBranch
}

// FetchAllRepositories fetches remotes sequentially across all writable
// workspace repositories that support SeparatePush, serializing per common Git
// directory and refreshing workspace summaries afterwards.
func (w *Workspace) FetchAllRepositories(done func([]MultiRepoResult)) {
	roots := w.snapshotRepositoryRoots()
	if len(roots) == 0 {
		if done != nil {
			done(nil)
		}
		return
	}
	prune := w.Settings == nil || w.Settings.FetchPrune
	type item struct {
		root    string
		backend Git
	}
	items := make([]item, len(roots))
	for i, r := range roots {
		b := w.backendForRoot(r)
		if b == nil {
			b = w.Git
		}
		items[i] = item{root: r, backend: b}
	}

	title := w.tr(i18n.MultiSyncTaskFetchAll)
	task, ctx, finish := w.startTask(title, true)
	go func() {
		ctx = gitcli.WithAskpass(ctx)
		results := make([]MultiRepoResult, 0, len(items))
		for _, it := range items {
			if ctx.Err() != nil {
				break
			}
			if sshpath.Is(it.root) || it.backend == nil || !CapabilitiesOf(it.backend).SeparatePush {
				results = append(results, MultiRepoResult{Root: it.root, Skipped: true, Reason: "no separate fetch"})
				continue
			}
			repo, err := it.backend.Discover(ctx, it.root)
			if err != nil {
				results = append(results, MultiRepoResult{Root: it.root, Err: err})
				continue
			}
			remotes, err := it.backend.Remotes(ctx, repo)
			if err != nil {
				results = append(results, MultiRepoResult{Root: it.root, Err: err})
				continue
			}
			if len(remotes) == 0 {
				results = append(results, MultiRepoResult{Root: it.root, Skipped: true, Reason: "no remote"})
				continue
			}
			w.setProgress(task, filepath.Base(it.root))
			lock := writeLock(repo)
			lock.Lock()
			ferr := it.backend.Fetch(ctx, repo, "", prune, func(line string) {
				w.setProgress(task, filepath.Base(it.root)+": "+line)
			})
			lock.Unlock()
			results = append(results, MultiRepoResult{Root: it.root, Err: ferr})
		}
		cancelled := ctx.Err() != nil
		w.post(func() {
			finish()
			w.finishMultiSync(w.tr(i18n.MultiSyncFetchAll), results, cancelled, done)
		})
	}()
}

// UpdateAllRepositories pulls/updates every writable workspace repository using
// the given PullMode (defaulting to settings when callers pass configuredPullMode).
func (w *Workspace) UpdateAllRepositories(mode vcs.PullMode, done func([]MultiRepoResult)) {
	roots := w.snapshotRepositoryRoots()
	if len(roots) == 0 {
		if done != nil {
			done(nil)
		}
		return
	}
	type item struct {
		root    string
		backend Git
	}
	items := make([]item, len(roots))
	for i, r := range roots {
		b := w.backendForRoot(r)
		if b == nil {
			b = w.Git
		}
		items[i] = item{root: r, backend: b}
	}

	title := w.tr(i18n.MultiSyncTaskUpdateAll)
	task, ctx, finish := w.startTask(title, true)
	go func() {
		ctx = gitcli.WithAskpass(ctx)
		results := make([]MultiRepoResult, 0, len(items))
		for _, it := range items {
			if ctx.Err() != nil {
				break
			}
			if sshpath.Is(it.root) || it.backend == nil {
				results = append(results, MultiRepoResult{Root: it.root, Skipped: true, Reason: "read-only"})
				continue
			}
			repo, err := it.backend.Discover(ctx, it.root)
			if err != nil {
				results = append(results, MultiRepoResult{Root: it.root, Err: err})
				continue
			}
			caps := CapabilitiesOf(it.backend)
			w.setProgress(task, filepath.Base(it.root))
			lock := writeLock(repo)
			lock.Lock()
			if it.backend.Operation(ctx, repo).Active() {
				lock.Unlock()
				results = append(results, MultiRepoResult{Root: it.root, Skipped: true, Reason: "operation in progress"})
				continue
			}
			st, err := it.backend.Status(ctx, repo)
			if err != nil {
				lock.Unlock()
				results = append(results, MultiRepoResult{Root: it.root, Err: err})
				continue
			}
			_, _, _, conflicts := st.Counts()
			if conflicts > 0 {
				lock.Unlock()
				results = append(results, MultiRepoResult{Root: it.root, Branch: st.Branch.Branch, Skipped: true, Reason: "unresolved conflicts"})
				continue
			}
			if caps.SeparatePush && st.Branch.Upstream == "" {
				lock.Unlock()
				results = append(results, MultiRepoResult{Root: it.root, Branch: st.Branch.Branch, Skipped: true, Reason: "no upstream"})
				continue
			}
			_, perr := it.backend.Pull(ctx, repo, mode, func(line string) {
				w.setProgress(task, filepath.Base(it.root)+": "+line)
			})
			lock.Unlock()
			results = append(results, MultiRepoResult{Root: it.root, Branch: st.Branch.Branch, Err: perr})
		}
		cancelled := ctx.Err() != nil
		w.post(func() {
			finish()
			w.finishMultiSync(w.tr(i18n.MultiSyncUpdateAll), results, cancelled, done)
		})
	}()
}

// UpdateAllWithConfiguredMode runs UpdateAllRepositories using Settings.PullMode.
func (w *Workspace) UpdateAllWithConfiguredMode(done func([]MultiRepoResult)) {
	w.UpdateAllRepositories(w.configuredPullMode(), done)
}

// PushRepositories pushes the selected PushCandidates sequentially without
// ForceWithLease, refreshing workspace summaries and the active repository afterwards.
func (w *Workspace) PushRepositories(targets []PushCandidate, pushTags bool, done func([]MultiRepoResult)) {
	if len(targets) == 0 {
		if done != nil {
			done(nil)
		}
		return
	}
	type item struct {
		cand    PushCandidate
		backend Git
	}
	items := make([]item, len(targets))
	for i, c := range targets {
		b := w.backendForRoot(c.Root)
		if b == nil {
			b = w.Git
		}
		items[i] = item{cand: c, backend: b}
	}

	title := w.tr(i18n.MultiSyncTaskPushSelected)
	task, ctx, finish := w.startTask(title, true)
	go func() {
		ctx = gitcli.WithAskpass(ctx)
		results := make([]MultiRepoResult, 0, len(items))
		for _, it := range items {
			if ctx.Err() != nil {
				break
			}
			c := it.cand
			if sshpath.Is(c.Root) || it.backend == nil {
				results = append(results, MultiRepoResult{Root: c.Root, Branch: c.Branch, Skipped: true, Reason: "read-only"})
				continue
			}
			repo, err := it.backend.Discover(ctx, c.Root)
			if err != nil {
				results = append(results, MultiRepoResult{Root: c.Root, Branch: c.Branch, Err: err})
				continue
			}
			w.setProgress(task, filepath.Base(c.Root))
			lock := writeLock(repo)
			lock.Lock()
			st, serr := it.backend.Status(ctx, repo)
			if serr != nil {
				lock.Unlock()
				results = append(results, MultiRepoResult{Root: c.Root, Branch: c.Branch, Err: serr})
				continue
			}
			if st.Branch.Detached || st.Branch.Branch != c.Branch {
				lock.Unlock()
				cur := st.Branch.Branch
				if st.Branch.Detached {
					cur = "detached HEAD"
				}
				results = append(results, MultiRepoResult{
					Root:   c.Root,
					Branch: c.Branch,
					Err:    fmt.Errorf("checked-out branch changed from %s to %s: %w", c.Branch, cur, ErrStale),
				})
				continue
			}
			if st.Branch.Head == "" || (c.Head != "" && st.Branch.Head != c.Head) {
				lock.Unlock()
				results = append(results, MultiRepoResult{
					Root:   c.Root,
					Branch: c.Branch,
					Err:    fmt.Errorf("branch %s HEAD changed from %s to %s: %w", c.Branch, domain.ShortHash(c.Head), domain.ShortHash(st.Branch.Head), ErrStale),
				})
				continue
			}
			_, perr := it.backend.Push(ctx, repo, vcs.PushOptions{
				Remote:      c.Remote,
				Branch:      c.Branch,
				RemoteName:  c.RemoteBranch,
				SetUpstream: c.SetUpstream,
				Tags:        pushTags,
			}, func(line string) {
				w.setProgress(task, filepath.Base(c.Root)+": "+line)
			})
			lock.Unlock()
			results = append(results, MultiRepoResult{Root: c.Root, Branch: c.Branch, Err: perr})
		}
		cancelled := ctx.Err() != nil
		w.post(func() {
			finish()
			w.finishMultiSync(w.tr(i18n.MultiSyncPushAll), results, cancelled, done)
		})
	}()
}

func (w *Workspace) finishMultiSync(actionLabel string, results []MultiRepoResult, cancelled bool, done func([]MultiRepoResult)) {
	if w.Repo != nil {
		w.Refresh(true)
	}
	w.RefreshRepositories(func() {
		if done != nil {
			done(results)
		}
	})
	okCount, skipCount, failCount, cancelCount := 0, 0, 0, 0
	var failedNames []string
	var firstFailedRoot string
	var firstFailedErr error
	for _, r := range results {
		switch {
		case r.Err != nil:
			if gitcli.KindOf(r.Err) == gitcli.ErrCancelled {
				cancelCount++
				continue
			}
			failCount++
			if firstFailedRoot == "" {
				firstFailedRoot = filepath.Base(r.Root)
				firstFailedErr = r.Err
			}
			failedNames = append(failedNames, fmt.Sprintf("%s: %s", filepath.Base(r.Root), w.ErrorText(r.Err)))
		case r.Skipped:
			skipCount++
		default:
			okCount++
		}
	}
	switch {
	case failCount > 0:
		w.notify(NoticeWarning, w.tr(i18n.MultiSyncNoticeFailed, actionLabel, okCount, failCount, firstFailedRoot), strings.Join(failedNames, "\n"), vcs.CodeOf(firstFailedErr))
	case cancelled || cancelCount > 0:
		w.Notify(NoticeInfo, actionLabel, w.tr(i18n.AppNoticeCancelled))
	case okCount > 0 || skipCount > 0:
		w.Notify(NoticeSuccess, w.tr(i18n.MultiSyncNoticeSummary, actionLabel, okCount, skipCount), "")
	}
}
