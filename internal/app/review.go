package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"viff/internal/domain"
	"viff/internal/storage"
	"viff/internal/vcs"
)

func (w *Workspace) reviewStore() *storage.ReviewStore {
	if w.reviews != nil {
		return w.reviews
	}
	path := ""
	if w.Settings != nil && w.Settings.Path() != "" {
		path = filepath.Join(filepath.Dir(w.Settings.Path()), "reviews.json")
	}
	w.reviews = storage.LoadReviewStore(path)
	return w.reviews
}

// computeWorkingReviewDigests runs in Refresh's background goroutine (never on
// the UI paint thread) and computes a content-sensitive digest for each changed
// file in st.Entries. Staging or unstaging a file without altering its bytes on
// disk preserves the digest, whereas any external edit on disk changes the
// digest and automatically invalidates its "Reviewed" mark.
func computeWorkingReviewDigests(repo domain.Repo, st domain.Status) map[string]string {
	if len(st.Entries) == 0 {
		return nil
	}
	out := make(map[string]string, len(st.Entries))
	rootClean := filepath.Clean(repo.Root)
	for _, e := range st.Entries {
		if e.Ignored() || e.Path == "" {
			continue
		}
		out[e.Path] = computeEntryDigest(repo, rootClean, e)
	}
	return out
}

func computeEntryDigest(repo domain.Repo, rootClean string, e domain.StatusEntry) string {
	h := sha256.New()
	if repo.IsSSH() {
		_, _ = io.WriteString(h, "ssh\x00"+e.Path+"\x00"+e.OrigPath+"\x00")
		_, _ = h.Write([]byte{e.Index, e.Worktree, e.Props})
		_, _ = io.WriteString(h, "\x00"+e.ModeHead+"\x00"+e.ModeWork)
		return hex.EncodeToString(h.Sum(nil)[:16])
	}
	if e.IsSubmodule() {
		_, _ = io.WriteString(h, "sub\x00"+e.Path+"\x00"+e.Submodule+"\x00")
		_, _ = h.Write([]byte{e.Index, e.Worktree})
		return hex.EncodeToString(h.Sum(nil)[:16])
	}
	full := filepath.Join(rootClean, filepath.FromSlash(e.Path))
	rel, rerr := filepath.Rel(rootClean, full)
	if rerr != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	info, err := os.Lstat(full)
	if err != nil {
		if os.IsNotExist(err) {
			_, _ = io.WriteString(h, "del\x00"+e.Path+"\x00"+e.OrigPath)
			return hex.EncodeToString(h.Sum(nil)[:16])
		}
		return ""
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, _ := os.Readlink(full)
		_, _ = io.WriteString(h, "sym\x00"+e.Path+"\x00"+target)
		return hex.EncodeToString(h.Sum(nil)[:16])
	}
	if !info.Mode().IsRegular() {
		return ""
	}
	if info.Size() <= vcs.ContentLimit {
		f, ferr := os.Open(full)
		if ferr == nil {
			_, _ = io.WriteString(h, "bytes\x00"+e.Path+"\x00"+e.OrigPath+"\x00")
			_, _ = io.CopyN(h, f, vcs.ContentLimit+1)
			_ = f.Close()
			return hex.EncodeToString(h.Sum(nil)[:16])
		}
	}
	_, _ = fmt.Fprintf(h, "stat\x00%s\x00%d\x00%d", e.Path, info.Size(), info.ModTime().UnixNano())
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func workingReviewScopeKey(path string) string {
	return "wt:" + path
}

func commitReviewScopeKey(from, to, path string) string {
	return "cm:" + from + ".." + to + ":" + path
}

func commitReviewDigest(from, to, path, oldPath string, kind domain.ChangeKind) string {
	sum := sha256.Sum256([]byte(from + "\x00" + to + "\x00" + path + "\x00" + oldPath + "\x00" + kind.Letter()))
	return hex.EncodeToString(sum[:16])
}

// IsWorkingFileReviewed reports whether path in the active working copy is
// marked reviewed at its current content digest.
func (w *Workspace) IsWorkingFileReviewed(path string) bool {
	rs := w.Repo
	if rs == nil || rs.rootKey == "" || path == "" {
		return false
	}
	digest := rs.ReviewDigests[path]
	if digest == "" {
		return false
	}
	return w.reviewStore().IsReviewed(rs.rootKey, workingReviewScopeKey(path), digest)
}

// SetWorkingFilesReviewed marks or clears Reviewed for paths at their current
// working-copy content digests.
func (w *Workspace) SetWorkingFilesReviewed(paths []string, reviewed bool) {
	rs := w.Repo
	if rs == nil || rs.rootKey == "" || len(paths) == 0 {
		return
	}
	batch := make(map[string]string, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		d := rs.ReviewDigests[p]
		if reviewed && d == "" {
			continue
		}
		batch[workingReviewScopeKey(p)] = d
	}
	if len(batch) == 0 {
		return
	}
	_ = w.reviewStore().SetMany(rs.rootKey, batch, reviewed)
	if w.invalidate != nil {
		w.invalidate()
	}
}

// ToggleWorkingFileReviewed flips the Reviewed state of path and returns its new state.
func (w *Workspace) ToggleWorkingFileReviewed(path string) bool {
	next := !w.IsWorkingFileReviewed(path)
	w.SetWorkingFilesReviewed([]string{path}, next)
	return next
}

// ClearWorkingReviewed removes all Reviewed marks for the active repository.
func (w *Workspace) ClearWorkingReviewed() {
	rs := w.Repo
	if rs == nil || rs.rootKey == "" {
		return
	}
	_ = w.reviewStore().ClearRepo(rs.rootKey)
	if w.invalidate != nil {
		w.invalidate()
	}
}

// WorkingReviewProgress counts how many unique non-ignored, non-conflicted
// changed files in the active working copy are currently marked Reviewed.
func (w *Workspace) WorkingReviewProgress() (reviewed, total int) {
	rs := w.Repo
	if rs == nil {
		return 0, 0
	}
	store := w.reviewStore()
	seen := make(map[string]bool, len(rs.Status.Entries))
	for _, e := range rs.Status.Entries {
		if e.Ignored() || e.Conflicted() || e.Path == "" || seen[e.Path] {
			continue
		}
		seen[e.Path] = true
		total++
		if d := rs.ReviewDigests[e.Path]; d != "" && store.IsReviewed(rs.rootKey, workingReviewScopeKey(e.Path), d) {
			reviewed++
		}
	}
	return reviewed, total
}

// NextUnreviewedWorkingFile finds the next unreviewed changed file in sorted
// path order after afterPath (wrapping around to the first unreviewed file).
func (w *Workspace) NextUnreviewedWorkingFile(afterPath string) (domain.StatusEntry, domain.Area, bool) {
	rs := w.Repo
	if rs == nil {
		return domain.StatusEntry{}, 0, false
	}
	type candidate struct {
		entry domain.StatusEntry
		area  domain.Area
	}
	var list []candidate
	seen := make(map[string]bool, len(rs.Status.Entries))
	for _, e := range rs.Status.Entries {
		if e.Ignored() || e.Conflicted() || e.Path == "" || seen[e.Path] {
			continue
		}
		seen[e.Path] = true
		if w.IsWorkingFileReviewed(e.Path) {
			continue
		}
		area := domain.AreaUnstaged
		switch {
		case e.Untracked():
			area = domain.AreaUntracked
		case e.Staged() && !e.Unstaged():
			area = domain.AreaStaged
		}
		list = append(list, candidate{entry: e, area: area})
	}
	if len(list) == 0 {
		return domain.StatusEntry{}, 0, false
	}
	sort.Slice(list, func(i, j int) bool { return list[i].entry.Path < list[j].entry.Path })
	for _, c := range list {
		if c.entry.Path > afterPath {
			return c.entry, c.area, true
		}
	}
	return list[0].entry, list[0].area, true
}

// IsCommitFileReviewed reports whether a file in a commit comparison (from -> to)
// has been marked Reviewed.
func (w *Workspace) IsCommitFileReviewed(from, to, path, oldPath string, kind domain.ChangeKind) bool {
	rs := w.Repo
	if rs == nil || rs.rootKey == "" || to == "" || path == "" {
		return false
	}
	return w.reviewStore().IsReviewed(rs.rootKey, commitReviewScopeKey(from, to, path), commitReviewDigest(from, to, path, oldPath, kind))
}

// ToggleCommitFileReviewed flips the Reviewed mark for a file in a commit comparison.
func (w *Workspace) ToggleCommitFileReviewed(from, to, path, oldPath string, kind domain.ChangeKind) bool {
	rs := w.Repo
	if rs == nil || rs.rootKey == "" || to == "" || path == "" {
		return false
	}
	next := !w.IsCommitFileReviewed(from, to, path, oldPath, kind)
	_ = w.reviewStore().SetMany(rs.rootKey, map[string]string{
		commitReviewScopeKey(from, to, path): commitReviewDigest(from, to, path, oldPath, kind),
	}, next)
	if w.invalidate != nil {
		w.invalidate()
	}
	return next
}
