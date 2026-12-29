package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"viff/internal/ai"
	"viff/internal/domain"
	"viff/internal/vcs"
)

const maxPRCommits = 30

// ErrNoSpotCheckChanges reports that the active commit scope contains no
// eligible textual diffs to send for pre-commit spot checking.
var ErrNoSpotCheckChanges = errors.New("there are no eligible text changes to spot-check")

// SpotCheckScope names which change set a pre-commit spot check inspected.
type SpotCheckScope string

const (
	SpotScopeChecked SpotCheckScope = "checked"
	SpotScopeStaged  SpotCheckScope = "staged"
	SpotScopeWorking SpotCheckScope = "working"
)

// PRDescriptionResult is the generated pull request draft and summary stats.
type PRDescriptionResult struct {
	BaseRef     string
	HeadRef     string
	CommitCount int
	FileCount   int
	Draft       ai.PRDraft
}

// SpotCheckResult holds the non-blocking AI review output and the inspected scope.
type SpotCheckResult struct {
	Scope     SpotCheckScope
	FileCount int
	Findings  string
}

type mergeBaseResolver interface {
	MergeBase(ctx context.Context, repo domain.Repo, a, b string) (string, error)
}

// DefaultPRBranches chooses the initial (base, head) branch pair for PR
// description generation from the active repository's loaded state without
// launching any subprocess.
func (w *Workspace) DefaultPRBranches(preferredHead string) (baseRef, headRef string) {
	rs := w.Repo
	if rs == nil {
		return "main", strings.TrimSpace(preferredHead)
	}
	headRef = strings.TrimSpace(preferredHead)
	if headRef == "" {
		headRef = rs.CurrentBranch()
	}
	if headRef == "" {
		headRef = "HEAD"
	}
	if base, ok := rs.BaseBranch(headRef); ok {
		if _, localOK := rs.localBranch(base); localOK {
			return base, headRef
		}
		if remote := rs.BranchRemote(headRef); remote != "" && rs.hasRemoteBranch(remote+"/"+base) {
			return remote + "/" + base, headRef
		}
		return base, headRef
	}
	for _, candidate := range []string{"origin/main", "main", "origin/master", "master"} {
		if candidate == headRef {
			continue
		}
		if strings.Contains(candidate, "/") {
			if rs.hasRemoteBranch(candidate) {
				return candidate, headRef
			}
		} else if _, ok := rs.localBranch(candidate); ok {
			return candidate, headRef
		}
	}
	return "main", headRef
}

// GeneratePRDescription gathers the commits in baseRef..headRef and bounded
// file diffs against merge-base(baseRef, headRef), queries the user-configured
// AI endpoint, and delivers the draft on the UI thread.
func (w *Workspace) GeneratePRDescription(ctx context.Context, cfg ai.Config, baseRef, headRef string, done func(PRDescriptionResult, error)) {
	rs := w.Repo
	if rs == nil {
		w.post(func() { done(PRDescriptionResult{}, errors.New("no repository is open")) })
		return
	}
	baseRef = strings.TrimSpace(baseRef)
	headRef = strings.TrimSpace(headRef)
	if baseRef == "" || headRef == "" {
		w.post(func() { done(PRDescriptionResult{}, errors.New("base and head revisions are required")) })
		return
	}
	if strings.HasPrefix(baseRef, "-") || strings.HasPrefix(headRef, "-") {
		w.post(func() { done(PRDescriptionResult{}, errors.New("invalid revision name")) })
		return
	}
	if baseRef == headRef {
		w.post(func() { done(PRDescriptionResult{}, errors.New("base and head revisions must differ")) })
		return
	}
	repo := rs.Repo
	go func() {
		ctx, cancel := context.WithTimeout(ctx, aiTimeout)
		defer cancel()

		res, err := w.generatePRDescription(ctx, repo, cfg, baseRef, headRef)
		w.post(func() {
			if w.Repo != rs {
				return
			}
			done(res, err)
		})
	}()
}

func (w *Workspace) generatePRDescription(ctx context.Context, repo domain.Repo, cfg ai.Config, baseRef, headRef string) (PRDescriptionResult, error) {
	baseHash, err := w.Git.ResolveRef(ctx, repo, baseRef)
	if err != nil {
		return PRDescriptionResult{}, fmt.Errorf("resolve base %q: %w", baseRef, err)
	}
	headHash, err := w.Git.ResolveRef(ctx, repo, headRef)
	if err != nil {
		return PRDescriptionResult{}, fmt.Errorf("resolve head %q: %w", headRef, err)
	}
	if baseHash == headHash {
		return PRDescriptionResult{}, fmt.Errorf("%s and %s point to the same commit", headRef, baseRef)
	}

	diffBase := baseHash
	if mb, ok := w.Git.(mergeBaseResolver); ok {
		if m, merr := mb.MergeBase(ctx, repo, baseHash, headHash); merr == nil && m != "" {
			diffBase = m
		}
	}

	lr, err := w.Git.OpenLog(ctx, repo, vcs.LogFilter{
		Revisions: []string{baseHash + ".." + headHash},
	})
	if err != nil {
		return PRDescriptionResult{}, fmt.Errorf("list branch commits: %w", err)
	}
	commits, _, logErr := lr.Next(maxPRCommits + 1)
	lr.Close()
	if logErr != nil {
		return PRDescriptionResult{}, fmt.Errorf("read branch commits: %w", logErr)
	}
	if len(commits) == 0 {
		return PRDescriptionResult{}, fmt.Errorf("no commits on %s ahead of %s", headRef, baseRef)
	}
	moreCommits := false
	if len(commits) > maxPRCommits {
		commits = commits[:maxPRCommits]
		moreCommits = true
	}

	changes, err := w.Git.DiffNames(ctx, repo, diffBase, headHash)
	if err != nil {
		return PRDescriptionResult{}, fmt.Errorf("list changed files: %w", err)
	}

	var filtered []domain.Change
	for _, ch := range changes {
		if isLockFile(ch.Path) {
			continue
		}
		filtered = append(filtered, ch)
	}

	var diffs strings.Builder
	used := 0
	for _, ch := range filtered {
		if used >= maxDiffFiles {
			diffs.WriteString("... [more files omitted]\n")
			break
		}
		oldPath := ch.Path
		if ch.OldPath != "" {
			oldPath = ch.OldPath
		}
		var oldC, newC vcs.Content
		if ch.Kind != domain.ChangeAdded {
			oldC, err = w.Git.Read(ctx, repo, vcs.RevCommit(diffBase), oldPath)
			if err != nil {
				return PRDescriptionResult{}, err
			}
		}
		if ch.Kind != domain.ChangeDeleted {
			newC, err = w.Git.Read(ctx, repo, vcs.RevCommit(headHash), ch.Path)
			if err != nil {
				return PRDescriptionResult{}, err
			}
		}
		section := formatBoundedUnifiedDiff(oldPath, ch.Path, oldC, newC, maxDiffChars)
		if section == "" {
			continue
		}
		diffs.WriteString(section)
		used++
	}
	diffText := diffs.String()
	if diffText == "" {
		diffText = "(no textual diff available)\n"
	}

	userPrompt := buildPRDescriptionPrompt(baseRef, headRef, commits, moreCommits, filtered, diffText)
	draft, err := (&ai.Client{}).PRDescription(ctx, cfg, userPrompt)
	if err != nil {
		return PRDescriptionResult{}, err
	}
	if strings.TrimSpace(draft.Title) == "" && len(commits) > 0 {
		draft.Title = commits[0].Subject
	}
	return PRDescriptionResult{
		BaseRef:     baseRef,
		HeadRef:     headRef,
		CommitCount: len(commits),
		FileCount:   len(filtered),
		Draft:       draft,
	}, nil
}

func buildPRDescriptionPrompt(baseRef, headRef string, commits []domain.Commit, moreCommits bool, changes []domain.Change, diffText string) string {
	var b strings.Builder
	b.WriteString("Generate a pull request title and Markdown description for the following branch:\n\n")
	fmt.Fprintf(&b, "Base branch: %s\nHead branch: %s\n\n", baseRef, headRef)
	b.WriteString("Commits (oldest to newest):\n")
	for i := len(commits) - 1; i >= 0; i-- {
		c := commits[i]
		fmt.Fprintf(&b, "- %s %s\n", domain.ShortHash(c.Hash), c.Subject)
	}
	if moreCommits {
		b.WriteString("- ... [older commits omitted]\n")
	}
	b.WriteString("\nChanged files:\n")
	if len(changes) == 0 {
		b.WriteString("(no non-lock files changed)\n")
	}
	for _, ch := range changes {
		if ch.OldPath != "" && ch.OldPath != ch.Path {
			fmt.Fprintf(&b, "- %s %s -> %s\n", changeKindWord(ch.Kind), ch.OldPath, ch.Path)
		} else {
			fmt.Fprintf(&b, "- %s %s\n", changeKindWord(ch.Kind), ch.Path)
		}
	}
	b.WriteString("\nDiffs:\n")
	b.WriteString(diffText)
	return b.String()
}

func changeKindWord(k domain.ChangeKind) string {
	switch k {
	case domain.ChangeAdded:
		return "added"
	case domain.ChangeDeleted:
		return "deleted"
	case domain.ChangeRenamed:
		return "renamed"
	case domain.ChangeCopied:
		return "copied"
	default:
		return "modified"
	}
}

type spotFileSpec struct {
	path    string
	oldPath string
	label   string
	oldRev  vcs.Revision
	newRev  vcs.Revision
}

type spotSnapshot struct {
	repo   domain.Repo
	branch string
	scope  SpotCheckScope
	files  []spotFileSpec
}

// SpotCheckChanges inspects the active commit scope (checked files when
// checkedPaths is non-empty, else staged changes, else working-tree changes),
// sends bounded diffs (<= 8 files, <= 4000 chars each, excluding lock and
// binary files) to the configured AI endpoint, and delivers non-blocking
// review findings on the UI thread.
func (w *Workspace) SpotCheckChanges(ctx context.Context, cfg ai.Config, checkedPaths []string, done func(SpotCheckResult, error)) {
	snap, rs, err := w.snapshotSpotCheck(checkedPaths)
	if err != nil {
		w.post(func() { done(SpotCheckResult{}, err) })
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(ctx, aiTimeout)
		defer cancel()

		res, err := w.runSpotCheck(ctx, snap, cfg)
		w.post(func() {
			if w.Repo != rs {
				return
			}
			done(res, err)
		})
	}()
}

func (w *Workspace) snapshotSpotCheck(checkedPaths []string) (*spotSnapshot, *RepoState, error) {
	rs := w.Repo
	if rs == nil {
		return nil, nil, errors.New("no repository is open")
	}
	staged, _, _, conflicts := rs.Status.Counts()
	if conflicts > 0 {
		return nil, rs, errors.New("resolve the conflicting files first")
	}

	branch := rs.Status.Branch.Branch
	if branch == "" {
		branch = "HEAD (detached)"
	}
	hasHead := rs.HasHead()

	checkedSet := make(map[string]bool, len(checkedPaths))
	for _, p := range checkedPaths {
		if p != "" {
			checkedSet[p] = true
		}
	}

	snap := &spotSnapshot{repo: rs.Repo, branch: branch}
	switch {
	case len(checkedSet) > 0:
		snap.scope = SpotScopeChecked
		for _, e := range rs.Status.Entries {
			if !checkedSet[e.Path] || e.Ignored() || isLockFile(e.Path) {
				continue
			}
			oldPath := e.Path
			if e.OrigPath != "" {
				oldPath = e.OrigPath
			}
			var oldRev vcs.Revision
			if hasHead && !e.Untracked() {
				oldRev = vcs.RevHead
			}
			newRev := vcs.RevWorktree
			snap.files = append(snap.files, spotFileSpec{
				path:    e.Path,
				oldPath: oldPath,
				label:   statusText(e, e.Staged() && !e.Unstaged() && !e.Untracked()),
				oldRev:  oldRev,
				newRev:  newRev,
			})
		}
	case staged > 0:
		snap.scope = SpotScopeStaged
		for _, e := range rs.Status.Entries {
			if !e.Staged() || e.Ignored() || isLockFile(e.Path) {
				continue
			}
			oldPath := e.Path
			if e.OrigPath != "" {
				oldPath = e.OrigPath
			}
			var oldRev vcs.Revision
			if hasHead {
				oldRev = vcs.RevHead
			}
			snap.files = append(snap.files, spotFileSpec{
				path:    e.Path,
				oldPath: oldPath,
				label:   statusText(e, true),
				oldRev:  oldRev,
				newRev:  vcs.RevIndex,
			})
		}
	default:
		snap.scope = SpotScopeWorking
		for _, e := range rs.Status.Entries {
			if (!e.Unstaged() && !e.Untracked()) || e.Ignored() || isLockFile(e.Path) {
				continue
			}
			var oldRev vcs.Revision
			if !e.Untracked() {
				oldRev = vcs.RevIndex
			}
			snap.files = append(snap.files, spotFileSpec{
				path:    e.Path,
				oldPath: e.Path,
				label:   statusText(e, false),
				oldRev:  oldRev,
				newRev:  vcs.RevWorktree,
			})
		}
	}

	if len(snap.files) == 0 {
		return nil, rs, ErrNoSpotCheckChanges
	}
	return snap, rs, nil
}

func (w *Workspace) runSpotCheck(ctx context.Context, snap *spotSnapshot, cfg ai.Config) (SpotCheckResult, error) {
	var diffs strings.Builder
	used := 0
	for _, f := range snap.files {
		if used >= maxDiffFiles {
			diffs.WriteString("... [more files omitted]\n")
			break
		}
		var oldC, newC vcs.Content
		var err error
		if f.oldRev.Kind != "" {
			oldC, err = w.Git.Read(ctx, snap.repo, f.oldRev, f.oldPath)
			if err != nil {
				return SpotCheckResult{}, err
			}
		}
		if f.newRev.Kind != "" {
			newC, err = w.Git.Read(ctx, snap.repo, f.newRev, f.path)
			if err != nil {
				return SpotCheckResult{}, err
			}
		}
		section := formatBoundedUnifiedDiff(f.oldPath, f.path, oldC, newC, maxDiffChars)
		if section == "" {
			continue
		}
		diffs.WriteString(section)
		used++
	}
	if used == 0 {
		return SpotCheckResult{}, ErrNoSpotCheckChanges
	}
	diffText := diffs.String()

	var prompt strings.Builder
	prompt.WriteString("Perform a pre-commit spot check on the following changes:\n\n")
	fmt.Fprintf(&prompt, "Branch: %s\nScope: %s\nChanged files:\n", snap.branch, snap.scope)
	for _, f := range snap.files {
		fmt.Fprintf(&prompt, "- %s %s\n", f.label, f.path)
	}
	prompt.WriteString("\nDiffs:\n")
	prompt.WriteString(diffText)

	findings, err := (&ai.Client{}).SpotCheck(ctx, cfg, prompt.String())
	if err != nil {
		return SpotCheckResult{}, err
	}
	return SpotCheckResult{
		Scope:     snap.scope,
		FileCount: len(snap.files),
		Findings:  findings,
	}, nil
}

// formatBoundedUnifiedDiff renders a unified diff snippet for one file pair
// bounded to maxChars, or "" for binary, submodule, oversized, or identical files.
func formatBoundedUnifiedDiff(oldPath, newPath string, oldC, newC vcs.Content, maxChars int) string {
	if oldC.Binary || newC.Binary || oldC.Submodule || newC.Submodule || oldC.TooLarge || newC.TooLarge {
		return ""
	}
	if !oldC.Exists && !newC.Exists {
		return ""
	}
	oldSide := SideFrom("", oldC)
	newSide := SideFrom("", newC)
	if !oldSide.Text || !newSide.Text {
		return ""
	}
	blocks := domain.DiffLines(oldSide.Lines, newSide.Lines, domain.WhitespaceExact, 0)
	if len(blocks) == 0 {
		return ""
	}

	var section strings.Builder
	fmt.Fprintf(&section, "--- a/%s b/%s\n", oldPath, newPath)
	const ctxLines = 3
	for _, bk := range blocks {
		os0 := max(0, bk.OldStart-ctxLines)
		oe0 := min(len(oldSide.Lines), bk.OldEnd+ctxLines)
		ns0 := max(0, bk.NewStart-ctxLines)
		ne0 := min(len(newSide.Lines), bk.NewEnd+ctxLines)
		fmt.Fprintf(&section, "@@ -%d,%d +%d,%d @@\n", os0+1, oe0-os0, ns0+1, ne0-ns0)
		for i := os0; i < bk.OldStart; i++ {
			section.WriteByte(' ')
			section.WriteString(oldSide.Lines[i])
			section.WriteByte('\n')
		}
		for i := bk.OldStart; i < bk.OldEnd; i++ {
			section.WriteByte('-')
			section.WriteString(oldSide.Lines[i])
			section.WriteByte('\n')
		}
		for i := bk.NewStart; i < bk.NewEnd; i++ {
			section.WriteByte('+')
			section.WriteString(newSide.Lines[i])
			section.WriteByte('\n')
		}
		for i := bk.NewEnd; i < ne0; i++ {
			section.WriteByte(' ')
			section.WriteString(newSide.Lines[i])
			section.WriteByte('\n')
		}
		if section.Len() > maxChars {
			break
		}
	}
	raw := section.String()
	if len(raw) > maxChars {
		return truncateUTF8String(raw, maxChars) + "\n... [truncated]\n"
	}
	return raw
}

func truncateUTF8String(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
