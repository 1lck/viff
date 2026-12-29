package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"viff/internal/domain"
	"viff/internal/i18n"
	"viff/internal/storage"
	"viff/internal/vcs"
)

func (w *Workspace) shelfStore() *storage.ShelfStore {
	if w.shelf != nil {
		return w.shelf
	}
	dir := ""
	if w.Settings != nil && w.Settings.Path() != "" {
		dir = filepath.Join(filepath.Dir(w.Settings.Path()), "shelf")
	}
	w.shelf = storage.NewShelfStore(dir)
	return w.shelf
}

func (w *Workspace) reloadShelfState() {
	rs := w.Repo
	if rs == nil || rs.rootKey == "" || rs.Repo.IsSSH() {
		return
	}
	list, err := w.shelfStore().List(rs.rootKey)
	if err == nil {
		rs.Shelf = list
	}
}

// LoadShelfEntry reads the full shelved change set (with patch/raw bytes) in
// the background and delivers it on the UI thread if the repository is still active.
func (w *Workspace) LoadShelfEntry(entryID string, done func(*storage.ShelfEntry, error)) {
	rs := w.Repo
	if rs == nil {
		return
	}
	store := w.shelfStore()
	rootKey := rs.rootKey
	go func() {
		entry, err := store.LoadEntry(rootKey, entryID)
		w.post(func() {
			if w.Repo != rs {
				return
			}
			done(entry, err)
		})
	}()
}

// DeleteShelf removes a shelved entry from local storage and refreshes RepoState.Shelf.
func (w *Workspace) DeleteShelf(entryID string) {
	rs := w.Repo
	if rs == nil || rs.rootKey == "" {
		return
	}
	if err := w.shelfStore().DeleteEntry(rs.rootKey, entryID); err != nil {
		w.NotifyError(w.tr(i18n.ShelfErrorCannotUnshelve), err)
		return
	}
	w.reloadShelfState()
	if w.invalidate != nil {
		w.invalidate()
	}
}

// Shelve captures the selected repository-relative paths (or all non-conflicted
// changes when paths is empty) into Viff's local patch-backed ShelfStore.
//
// Invariant: every patch/raw file is collected and durably synced to ShelfStore
// BEFORE any working-tree or index change is reverted, so a failure never loses
// uncommitted work.
func (w *Workspace) Shelve(title string, paths []string, keepChanges bool) {
	rs := w.Repo
	if rs == nil || rs.Repo.IsSSH() {
		return
	}
	store := w.shelfStore()
	rootKey := rs.rootKey
	hasIndex := w.Caps.Index
	wantSet := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p != "" {
			wantSet[p] = true
		}
	}

	w.Run(w.tr(i18n.ShelfTaskShelve), func(ctx context.Context, repo domain.Repo, _ func(string)) error {
		st, err := w.Git.Status(ctx, repo)
		if err != nil {
			return err
		}
		hasHead := st.Branch.Head != ""
		var targets []domain.StatusEntry
		for _, e := range st.Entries {
			if e.Ignored() {
				continue
			}
			if len(wantSet) > 0 && !wantSet[e.Path] && (e.OrigPath == "" || !wantSet[e.OrigPath]) {
				continue
			}
			if e.Conflicted() {
				return errors.New("cannot shelve conflicted paths; resolve conflicts first")
			}
			if e.IsSubmodule() {
				continue
			}
			targets = append(targets, e)
		}
		if len(targets) == 0 {
			return errors.New("no matching modified or untracked files to shelve")
		}

		shelfFiles := make([]storage.ShelfFile, 0, len(targets))
		for _, e := range targets {
			sf, err := w.buildShelfFile(ctx, repo, e, hasIndex, hasHead)
			if err != nil {
				return err
			}
			shelfFiles = append(shelfFiles, sf)
		}

		// Step 1: Durably write the shelf entry before touching the working tree.
		if _, err := store.SaveEntry(rootKey, title, shelfFiles); err != nil {
			return err
		}

		// Step 2: Revert shelved files in the working copy unless keepChanges is set.
		if !keepChanges {
			if err := w.revertShelvedEntries(ctx, repo, targets, hasIndex, hasHead); err != nil {
				return err
			}
		}

		w.post(func() {
			if w.Repo == rs {
				w.reloadShelfState()
			}
		})
		return nil
	}, RunOptions{
		Success: w.tr(i18n.ShelfNoticeShelved),
		OnError: func(err error) bool {
			w.NotifyError(w.tr(i18n.ShelfErrorCannotShelve), err)
			return true
		},
	})
}

func (w *Workspace) buildShelfFile(ctx context.Context, repo domain.Repo, e domain.StatusEntry, hasIndex, hasHead bool) (storage.ShelfFile, error) {
	// Untracked files or staged additions on an unborn branch have no base in
	// HEAD/patch stream: capture their exact bytes and executable bit.
	if e.Untracked() || (!hasHead && hasIndex) {
		full, err := safeRepoChildPath(repo.Root, e.Path)
		if err != nil {
			return storage.ShelfFile{}, err
		}
		info, err := os.Lstat(full)
		if err != nil {
			return storage.ShelfFile{}, fmt.Errorf("stat %s: %w", e.Path, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return storage.ShelfFile{}, fmt.Errorf("cannot shelve non-regular untracked file %s", e.Path)
		}
		if info.Size() > storage.MaxShelfEntryBytes {
			return storage.ShelfFile{}, storage.ErrShelfTooLarge
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return storage.ShelfFile{}, fmt.Errorf("read %s: %w", e.Path, err)
		}
		mode := "100644"
		if info.Mode()&0o111 != 0 {
			mode = "100755"
		}
		return storage.ShelfFile{
			Path:      e.Path,
			Kind:      "A",
			Untracked: true,
			Mode:      mode,
			Raw:       raw,
		}, nil
	}

	filePaths := []string{e.Path}
	if e.OrigPath != "" {
		filePaths = append(filePaths, e.OrigPath)
	}
	kind := shelfKindLetter(e)
	sf := storage.ShelfFile{
		Path:    e.Path,
		OldPath: e.OrigPath,
		Kind:    kind,
	}

	if hasIndex {
		if e.Staged() {
			p, err := w.Git.CreatePatch(ctx, repo, filePaths, true)
			if err != nil {
				return storage.ShelfFile{}, fmt.Errorf("create staged patch for %s: %w", e.Path, err)
			}
			sf.StagedPatch = p
		}
		if e.Unstaged() {
			p, err := w.Git.CreatePatch(ctx, repo, []string{e.Path}, false)
			if err != nil {
				return storage.ShelfFile{}, fmt.Errorf("create working-tree patch for %s: %w", e.Path, err)
			}
			sf.Patch = p
		}
	} else {
		p, err := w.Git.CreatePatch(ctx, repo, []string{e.Path}, false)
		if err != nil {
			return storage.ShelfFile{}, fmt.Errorf("create patch for %s: %w", e.Path, err)
		}
		sf.Patch = p
	}
	return sf, nil
}

func shelfKindLetter(e domain.StatusEntry) string {
	switch {
	case e.OrigPath != "" || e.Index == 'R' || e.Worktree == 'R':
		return "R"
	case e.Index == 'A' || e.Worktree == 'A' || e.Untracked():
		return "A"
	case e.Index == 'D' || e.Worktree == 'D':
		return "D"
	default:
		return "M"
	}
}

func (w *Workspace) revertShelvedEntries(ctx context.Context, repo domain.Repo, entries []domain.StatusEntry, hasIndex, hasHead bool) error {
	var (
		revertHead    []string
		discardIndex  []string
		unstageRemove []string
		removeFiles   []string
	)
	for _, e := range entries {
		if e.Untracked() {
			removeFiles = append(removeFiles, e.Path)
			continue
		}
		if !hasIndex {
			revertHead = append(revertHead, e.Path)
			continue
		}
		if !hasHead {
			unstageRemove = append(unstageRemove, e.Path)
			removeFiles = append(removeFiles, e.Path)
			continue
		}
		switch {
		case e.Index == 'A' || e.Index == 'C':
			// Newly added to index (does not exist in HEAD): unstage then delete file.
			unstageRemove = append(unstageRemove, e.Path)
			removeFiles = append(removeFiles, e.Path)
		case e.OrigPath != "" || e.Index == 'R':
			// Renamed in index: unstage both ends, restore original path, delete new path.
			unstageRemove = append(unstageRemove, e.Path)
			if e.OrigPath != "" {
				unstageRemove = append(unstageRemove, e.OrigPath)
				discardIndex = append(discardIndex, e.OrigPath)
			}
			removeFiles = append(removeFiles, e.Path)
		case e.Staged():
			revertHead = append(revertHead, e.Path)
		default:
			discardIndex = append(discardIndex, e.Path)
		}
	}

	if len(unstageRemove) > 0 {
		if err := w.Git.Unstage(ctx, repo, unstageRemove, hasHead); err != nil {
			return err
		}
	}
	if len(revertHead) > 0 {
		if err := w.Git.Revert(ctx, repo, revertHead); err != nil {
			return err
		}
	}
	if len(discardIndex) > 0 {
		if err := w.Git.Discard(ctx, repo, discardIndex); err != nil {
			return err
		}
	}
	for _, p := range removeFiles {
		full, err := safeRepoChildPath(repo.Root, p)
		if err != nil {
			return err
		}
		if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Unshelve applies all files (or only the specified paths) of a shelved entry
// back to the working copy. When removeAfter is true, applied files are removed
// from the shelf entry (deleting the entry once empty).
func (w *Workspace) Unshelve(entryID string, paths []string, removeAfter bool) {
	rs := w.Repo
	if rs == nil || rs.Repo.IsSSH() {
		return
	}
	store := w.shelfStore()
	rootKey := rs.rootKey
	filterSet := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p != "" {
			filterSet[p] = true
		}
	}

	w.Run(w.tr(i18n.ShelfTaskUnshelve), func(ctx context.Context, repo domain.Repo, _ func(string)) error {
		entry, err := store.LoadEntry(rootKey, entryID)
		if err != nil {
			return err
		}
		var targets []storage.ShelfFile
		for _, f := range entry.Files {
			if len(filterSet) == 0 || filterSet[f.Path] {
				targets = append(targets, f)
			}
		}
		if len(targets) == 0 {
			return nil
		}

		// Pre-check untracked file destinations before touching disk so an
		// existing modified file is never overwritten.
		for _, f := range targets {
			if !f.Untracked {
				continue
			}
			full, err := safeRepoChildPath(repo.Root, f.Path)
			if err != nil {
				return err
			}
			if existing, rerr := os.ReadFile(full); rerr == nil && !bytes.Equal(existing, f.Raw) {
				return &vcs.Error{Kind: vcs.ErrUntrackedOverwrite, Stderr: fmt.Sprintf("refusing to overwrite existing file %s", f.Path)}
			}
		}

		var applied []string
		for _, f := range targets {
			if err := w.applyShelfFile(ctx, repo, f); err != nil {
				return err
			}
			applied = append(applied, f.Path)
		}

		if removeAfter {
			if len(applied) == len(entry.Files) {
				if err := store.DeleteEntry(rootKey, entryID); err != nil {
					return err
				}
			} else {
				if err := store.RemoveFiles(rootKey, entryID, applied); err != nil {
					return err
				}
			}
		}

		w.post(func() {
			if w.Repo == rs {
				w.reloadShelfState()
			}
		})
		return nil
	}, RunOptions{
		Success: w.tr(i18n.ShelfNoticeUnshelved),
		OnError: func(err error) bool {
			w.NotifyError(w.tr(i18n.ShelfErrorCannotUnshelve), err)
			return true
		},
	})
}

func (w *Workspace) applyShelfFile(ctx context.Context, repo domain.Repo, f storage.ShelfFile) error {
	if f.Untracked {
		full, err := safeRepoChildPath(repo.Root, f.Path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		perm := os.FileMode(0o644)
		if f.Mode == "100755" {
			perm = 0o755
		}
		tmp, err := os.CreateTemp(filepath.Dir(full), ".viff-unshelve-*")
		if err != nil {
			return err
		}
		tmpName := tmp.Name()
		if _, err := tmp.Write(f.Raw); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return err
		}
		if err := tmp.Chmod(perm); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return err
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpName)
			return err
		}
		return os.Rename(tmpName, full)
	}

	if len(f.StagedPatch) > 0 {
		if err := w.Git.ApplyPatch(ctx, repo, f.StagedPatch, false, false); err != nil {
			return err
		}
	}
	if len(f.Patch) > 0 {
		if err := w.Git.ApplyPatch(ctx, repo, f.Patch, false, false); err != nil {
			if len(f.StagedPatch) > 0 {
				_ = w.Git.ApplyPatch(context.Background(), repo, f.StagedPatch, false, true)
			}
			return err
		}
	}
	return nil
}

func safeRepoChildPath(repoRoot, rel string) (string, error) {
	cleanRel := strings.TrimPrefix(strings.ReplaceAll(rel, `\`, "/"), "/")
	if cleanRel == "" || cleanRel == "." || strings.ContainsAny(cleanRel, "\r\n\x00") {
		return "", fmt.Errorf("invalid repository path %q", rel)
	}
	for _, seg := range strings.Split(cleanRel, "/") {
		if seg == "" || seg == "." || seg == ".." || seg == ".git" || seg == ".svn" {
			return "", fmt.Errorf("invalid repository path %q", rel)
		}
	}
	root := filepath.Clean(repoRoot)
	full := filepath.Join(root, filepath.FromSlash(cleanRel))
	if !strings.HasPrefix(full, root+string(filepath.Separator)) {
		return "", fmt.Errorf("refusing path %q outside repository", rel)
	}
	// Reject symlinked ancestor directories inside the repository so an
	// untracked restore or delete cannot escape repoRoot through a symlink.
	cur := root
	parts := strings.Split(cleanRel, "/")
	for _, seg := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, seg)
		if info, err := os.Lstat(cur); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("refusing path %q through symlinked directory", rel)
		}
	}
	return full, nil
}

var _ = time.Now
