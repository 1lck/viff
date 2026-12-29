package app

import (
	"context"
	"errors"
	"strings"

	"viff/internal/domain"
	"viff/internal/gitcli"
	"viff/internal/i18n"
	"viff/internal/vcs"
)

// BisectStart begins an interactive git bisect session with badRev (and
// optional goodRev). When git bisect isolates the first bad commit on the
// initial step, a notice offers to select that commit in the Log.
func (w *Workspace) BisectStart(badRev, goodRev string) {
	var out vcs.Output
	w.Run("Bisect start", func(ctx context.Context, repo domain.Repo, _ func(string)) error {
		bi, err := w.bisect()
		if err != nil {
			return err
		}
		var berr error
		out, berr = bi.BisectStart(ctx, repo, badRev, goodRev)
		return berr
	}, RunOptions{
		After: func() {
			if culprit := gitcli.ParseBisectCulprit(out.Stdout); culprit != "" {
				w.notifyBisectCulprit(culprit)
				return
			}
			w.Notify(NoticeInfo, w.tr(i18n.BisectNoticeStarted), "")
		},
	})
}

// BisectMark records a good, bad, or skip verdict for rev (or HEAD when rev == "").
func (w *Workspace) BisectMark(verdict domain.BisectVerdict, rev string) {
	var out vcs.Output
	w.Run("Bisect step", func(ctx context.Context, repo domain.Repo, _ func(string)) error {
		bi, err := w.bisect()
		if err != nil {
			return err
		}
		var berr error
		out, berr = bi.BisectMark(ctx, repo, verdict, rev)
		return berr
	}, RunOptions{
		After: func() {
			if culprit := gitcli.ParseBisectCulprit(out.Stdout); culprit != "" {
				w.notifyBisectCulprit(culprit)
			}
		},
	})
}

// BisectReset exits an active git bisect session and returns to the starting HEAD.
func (w *Workspace) BisectReset() {
	w.Run("Bisect reset", func(ctx context.Context, repo domain.Repo, _ func(string)) error {
		bi, err := w.bisect()
		if err != nil {
			return err
		}
		_, berr := bi.BisectReset(ctx, repo)
		return berr
	}, RunOptions{
		Success: w.tr(i18n.BisectNoticeReset),
	})
}

func (w *Workspace) notifyBisectCulprit(hash string) {
	short := domain.ShortHash(hash)
	w.Notify(NoticeSuccess, w.tr(i18n.BisectNoticeFound, short), "",
		NoticeAction{
			Title: w.tr(i18n.BisectActionShowCulprit),
			Run: func() {
				if w.ShowCommitInLog != nil {
					w.ShowCommitInLog(hash)
					return
				}
				w.SelectCommit(hash)
			},
		})
}

// CommitFixup records the checked paths (or the staged index when paths is
// empty) as a `fixup!` or `squash!` commit targeting targetHash.
func (w *Workspace) CommitFixup(targetHash string, squash bool, extraMessage string, paths []string, signOff, noVerify bool) {
	rs := w.Repo
	if rs == nil || targetHash == "" {
		return
	}
	staged, _, _, _ := rs.Status.Counts()
	committed := staged
	if len(paths) > 0 && w.Caps.Index {
		committed = commitScopeCount(rs.Status, paths)
	}
	prefix := "fixup! "
	if squash {
		prefix = "squash! "
	}
	subject := prefix + domain.ShortHash(targetHash)
	body := w.trPlural(committed, i18n.AppNoticeCommittedBody, i18n.AppNoticeCommittedBodyMany, committed, subject)

	w.run("Commit", &undoSpec{kind: undoCommit}, func(ctx context.Context, repo domain.Repo, _ func(string)) error {
		if _, err := w.history(); err != nil {
			return err
		}
		if len(paths) > 0 && w.Caps.Index {
			if err := w.checkCommitScope(ctx, repo, paths); err != nil {
				return err
			}
		} else {
			switch w.Git.Operation(ctx, repo).Kind {
			case domain.OpMerge, domain.OpCherryPick:
				return errCommitScopeBlocked
			}
		}
		opts := gitcli.CommitOptions{
			Message:  extraMessage,
			SignOff:  signOff,
			NoVerify: noVerify,
			Paths:    paths,
		}
		if squash {
			opts.Squash = targetHash
		} else {
			opts.Fixup = targetHash
		}
		_, err := w.Git.Commit(ctx, repo, opts)
		return err
	}, RunOptions{
		Success:     w.tr(i18n.AppNoticeCommitted),
		SuccessBody: body,
		Askpass:     w.Settings != nil && w.Settings.CommitSigning,
		OnError: func(err error) bool {
			switch {
			case errors.Is(err, errCommitScopeBlocked):
				w.Notify(NoticeWarning, w.tr(i18n.AppNoticeCommitScopeBlocked), w.tr(i18n.AppNoticeCommitScopeBlockedBody))
				return true
			case errors.Is(err, ErrStale):
				w.Notify(NoticeWarning, w.tr(i18n.AppNoticeCommitScopeChanged), w.tr(i18n.AppNoticeCommitScopeChangedBody))
				return true
			}
			return false
		},
	})
}

// AutosquashOrder rearranges `fixup! <target>` and `squash! <target>` commits in
// chronological rebase order directly after their matching earlier target
// commit and assigns RebaseFixup or RebaseSquash. Unmatched commits remain in
// place as RebasePick so the plan stays valid.
func AutosquashOrder(commits []vcs.RebaseCommit) (ordered []vcs.RebaseCommit, actions []vcs.RebaseAction, changed bool) {
	if len(commits) == 0 {
		return nil, nil, false
	}
	type attached struct {
		idx    int
		action vcs.RebaseAction
	}
	isAuto := make([]bool, len(commits))
	moved := make([]bool, len(commits))
	deps := make([][]attached, len(commits))

	for i, c := range commits {
		act, target, ok := parseAutosquashSubject(c.Subject)
		if !ok || i == 0 {
			continue
		}
		isAuto[i] = true
		matchIdx := -1
		// Exact subject match against an earlier non-autosquash commit wins.
		for j := i - 1; j >= 0; j-- {
			if !isAuto[j] && commits[j].Subject == target {
				matchIdx = j
				break
			}
		}
		// Fall back to subject prefix or short commit hash prefix.
		if matchIdx < 0 {
			lowerTarget := strings.ToLower(target)
			hexTarget := isHexPrefix(lowerTarget)
			for j := i - 1; j >= 0; j-- {
				if isAuto[j] {
					continue
				}
				if strings.HasPrefix(commits[j].Subject, target) || (hexTarget && strings.HasPrefix(strings.ToLower(commits[j].Hash), lowerTarget)) {
					matchIdx = j
					break
				}
			}
		}
		if matchIdx >= 0 {
			moved[i] = true
			deps[matchIdx] = append(deps[matchIdx], attached{idx: i, action: act})
		}
	}

	ordered = make([]vcs.RebaseCommit, 0, len(commits))
	actions = make([]vcs.RebaseAction, 0, len(commits))
	var emit func(idx int, act vcs.RebaseAction)
	emit = func(idx int, act vcs.RebaseAction) {
		ordered = append(ordered, commits[idx])
		actions = append(actions, act)
		for _, d := range deps[idx] {
			emit(d.idx, d.action)
		}
	}
	for i := range commits {
		if moved[i] {
			continue
		}
		emit(i, vcs.RebasePick)
	}
	for i := range ordered {
		if ordered[i].Hash != commits[i].Hash || actions[i] != vcs.RebasePick {
			changed = true
			break
		}
	}
	return ordered, actions, changed
}

func parseAutosquashSubject(subject string) (action vcs.RebaseAction, target string, ok bool) {
	s := strings.TrimSpace(subject)
	for {
		switch {
		case strings.HasPrefix(s, "fixup! "):
			if !ok {
				action = vcs.RebaseFixup
				ok = true
			}
			s = strings.TrimSpace(strings.TrimPrefix(s, "fixup! "))
		case strings.HasPrefix(s, "squash! "):
			if !ok {
				action = vcs.RebaseSquash
				ok = true
			}
			s = strings.TrimSpace(strings.TrimPrefix(s, "squash! "))
		default:
			if !ok || s == "" {
				return "", "", false
			}
			return action, s, true
		}
	}
}

func isHexPrefix(s string) bool {
	if len(s) < 4 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
