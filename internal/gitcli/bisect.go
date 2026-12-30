package gitcli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"viff/internal/domain"
)

// BisectStatus reconstructs the active git bisect state from BISECT_LOG,
// BISECT_START and refs/bisect/*.
func (r *Runner) BisectStatus(ctx context.Context, repo domain.Repo) (domain.BisectStatus, error) {
	st := domain.BisectStatus{
		Marks: make(map[string]domain.BisectVerdict),
	}
	if !repo.IsSSH() && repo.MetaDir != "" {
		logBytes, err := os.ReadFile(filepath.Join(repo.MetaDir, "BISECT_LOG"))
		if err != nil {
			if os.IsNotExist(err) {
				return domain.BisectStatus{}, nil
			}
			return domain.BisectStatus{}, err
		}
		st.Active = true
		if startBytes, serr := os.ReadFile(filepath.Join(repo.MetaDir, "BISECT_START")); serr == nil {
			st.StartHead = strings.TrimSpace(string(startBytes))
		}
		ParseBisectLog(string(logBytes), &st)
	}
	if out, err := r.Run(ctx, repo.Root, "for-each-ref", "--format=%(refname)%00%(objectname)", "refs/bisect"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if line == "" {
				continue
			}
			refName, hash, ok := strings.Cut(line, "\x00")
			if !ok || !safeObjectID(hash) {
				continue
			}
			st.Active = true
			switch {
			case refName == "refs/bisect/bad" || strings.HasPrefix(refName, "refs/bisect/bad-"):
				st.Marks[hash] = domain.BisectBad
			case strings.HasPrefix(refName, "refs/bisect/good-"):
				st.Marks[hash] = domain.BisectGood
			case strings.HasPrefix(refName, "refs/bisect/skip-"):
				st.Marks[hash] = domain.BisectSkip
			}
		}
	}
	st.GoodCount, st.BadCount, st.SkipCount = 0, 0, 0
	for _, v := range st.Marks {
		switch v {
		case domain.BisectGood:
			st.GoodCount++
		case domain.BisectBad:
			st.BadCount++
		case domain.BisectSkip:
			st.SkipCount++
		}
	}
	return st, nil
}

// ParseBisectLog extracts marked commits and any "# first bad commit:" or
// "# first 'bad' commit:" line from Git's BISECT_LOG content (Git 2.54+ quotes
// the bad term in BISECT_LOG and stdout).
func ParseBisectLog(text string, st *domain.BisectStatus) {
	if st.Marks == nil {
		st.Marks = make(map[string]domain.BisectVerdict)
	}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "# good: ["):
			if h, _ := extractBracketedCommit(strings.TrimPrefix(line, "# good: ")); h != "" {
				st.Marks[h] = domain.BisectGood
			}
		case strings.HasPrefix(line, "# old: ["):
			if h, _ := extractBracketedCommit(strings.TrimPrefix(line, "# old: ")); h != "" {
				st.Marks[h] = domain.BisectGood
			}
		case strings.HasPrefix(line, "# bad: ["):
			if h, _ := extractBracketedCommit(strings.TrimPrefix(line, "# bad: ")); h != "" {
				st.Marks[h] = domain.BisectBad
			}
		case strings.HasPrefix(line, "# new: ["):
			if h, _ := extractBracketedCommit(strings.TrimPrefix(line, "# new: ")); h != "" {
				st.Marks[h] = domain.BisectBad
			}
		case strings.HasPrefix(line, "# skip: ["):
			if h, _ := extractBracketedCommit(strings.TrimPrefix(line, "# skip: ")); h != "" {
				st.Marks[h] = domain.BisectSkip
			}
		default:
			if h, subj, ok := parseFirstBadLogLine(line); ok {
				st.FirstBad = h
				st.FirstBadSubject = subj
			}
		}
	}
}

func parseFirstBadLogLine(line string) (hash, subject string, ok bool) {
	rest, ok := strings.CutPrefix(line, "# first ")
	if !ok {
		return "", "", false
	}
	term, bracketed, ok := strings.Cut(rest, " commit: ")
	if !ok || term == "" || strings.ContainsAny(term, " \t[") {
		return "", "", false
	}
	h, subj := extractBracketedCommit(bracketed)
	if h == "" {
		return "", "", false
	}
	return h, subj, true
}

func extractBracketedCommit(s string) (hash, subject string) {
	if !strings.HasPrefix(s, "[") {
		return "", ""
	}
	end := strings.IndexByte(s, ']')
	if end <= 1 {
		return "", ""
	}
	h := strings.TrimSpace(s[1:end])
	if !safeObjectID(h) {
		return "", ""
	}
	return h, strings.TrimSpace(s[end+1:])
}

// ParseBisectCulprit extracts "<hash>" from Git bisect stdout when it announces
// "<hash> is the first bad commit" or "<hash> is the first 'bad' commit".
func ParseBisectCulprit(stdout string) string {
	for _, raw := range strings.Split(stdout, "\n") {
		line := strings.TrimSpace(raw)
		hash, rest, ok := strings.Cut(line, " is the first ")
		if !ok || !safeObjectID(hash) {
			continue
		}
		term, ok := strings.CutSuffix(rest, " commit")
		if !ok || term == "" || strings.ContainsAny(term, " \t") {
			continue
		}
		return hash
	}
	return ""
}

// BisectStart begins a bisect session, marking badRev as bad and optionally
// goodRev as good in one atomic command. Both revisions are verified before
// starting so invalid user input never leaves partial BISECT_* state behind.
func (r *Runner) BisectStart(ctx context.Context, repo domain.Repo, badRev, goodRev string) (Output, error) {
	if err := readOnlyRemote(repo, "bisect"); err != nil {
		return Output{}, err
	}
	badRev = strings.TrimSpace(badRev)
	goodRev = strings.TrimSpace(goodRev)
	if badRev == "" || strings.HasPrefix(badRev, "-") || strings.HasPrefix(goodRev, "-") {
		return Output{}, fmt.Errorf("invalid bisect revision")
	}
	if _, err := r.Run(ctx, repo.Root, "rev-parse", "--verify", "-q", badRev+"^{commit}"); err != nil {
		return Output{}, err
	}
	if goodRev != "" {
		if _, err := r.Run(ctx, repo.Root, "rev-parse", "--verify", "-q", goodRev+"^{commit}"); err != nil {
			return Output{}, err
		}
	}
	wasActive := r.Operation(ctx, repo).Kind == domain.OpBisect
	rollback := func() {
		if wasActive {
			return
		}
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_, _ = r.Run(cleanupCtx, repo.Root, "bisect", "reset")
	}
	if goodRev != "" {
		out, err := r.Run(ctx, repo.Root, "bisect", "start", badRev, goodRev, "--")
		if err != nil {
			rollback()
		}
		return Output{Stdout: string(out)}, err
	}
	if _, err := r.Run(ctx, repo.Root, "bisect", "start"); err != nil {
		return Output{}, err
	}
	out, err := r.Run(ctx, repo.Root, "bisect", "bad", badRev)
	if err != nil {
		rollback()
	}
	return Output{Stdout: string(out)}, err
}

// BisectMark marks rev (or HEAD when rev == "") as good, bad, or skip.
func (r *Runner) BisectMark(ctx context.Context, repo domain.Repo, verdict domain.BisectVerdict, rev string) (Output, error) {
	if err := readOnlyRemote(repo, "bisect"); err != nil {
		return Output{}, err
	}
	rev = strings.TrimSpace(rev)
	if strings.HasPrefix(rev, "-") {
		return Output{}, fmt.Errorf("invalid bisect revision")
	}
	var verb string
	switch verdict {
	case domain.BisectGood:
		verb = "good"
	case domain.BisectBad:
		verb = "bad"
	case domain.BisectSkip:
		verb = "skip"
	default:
		return Output{}, fmt.Errorf("unknown bisect verdict")
	}
	args := []string{"bisect", verb}
	if rev != "" {
		args = append(args, rev)
	}
	out, err := r.Run(ctx, repo.Root, args...)
	return Output{Stdout: string(out)}, err
}

// BisectReset terminates an active git bisect session and restores the original HEAD.
func (r *Runner) BisectReset(ctx context.Context, repo domain.Repo) (Output, error) {
	if err := readOnlyRemote(repo, "bisect"); err != nil {
		return Output{}, err
	}
	out, err := r.Run(ctx, repo.Root, "bisect", "reset")
	return Output{Stdout: string(out)}, err
}
