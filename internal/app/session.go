package app

import (
	"slices"
	"time"

	"viff/internal/domain"
	"viff/internal/storage"
)

const (
	// maxInactiveSessions caps how many parked repositories keep lightweight
	// navigation state in memory within one workspace window.
	maxInactiveSessions = 8
	// maxInactiveSessionBytes caps the total estimated memory footprint of all
	// inactive repository snapshots combined (4 MiB).
	maxInactiveSessionBytes = 4 << 20
)

// repoSession holds lightweight navigation state for a recently active
// repository while another repository owns the window. Heavy payloads —
// paginated commit history, open log readers, commit details, and full LFS
// file enumerations — are never parked here; switching back renders the
// lightweight snapshot immediately while Refresh(true) and ReloadLog()
// re-query the VCS backend as source of truth.
type repoSession struct {
	rootKey         string
	status          domain.Status
	statusLoaded    bool
	statusTime      time.Time
	operation       domain.Operation
	conflicts       []domain.Conflict
	refs            []domain.Ref
	remotes         []domain.Remote
	stashes         []domain.Stash
	shelf           []storage.ShelfSummary
	reviewDigests   map[string]string
	reviewNotes     []ReviewNote
	nextReviewID    uint64
	refsLoaded      bool
	refsKey         string
	remoteHeads     map[string]string
	refsByHash      map[string][]domain.Ref
	worktrees       []domain.Worktree
	worktreesLoaded bool
	shallow         bool
	approxBytes     int
}

type sessionCache struct {
	order      []string
	byKey      map[string]*repoSession
	totalBytes int
}

func estimateSessionBytes(s *repoSession) int {
	const base = 256
	total := base + len(s.rootKey)
	for _, e := range s.status.Entries {
		total += 64 + len(e.Path) + len(e.OrigPath)
	}
	for _, c := range s.conflicts {
		total += 96 + len(c.Path)
	}
	for _, r := range s.refs {
		total += 96 + len(r.Name) + len(r.Short) + len(r.Target) + len(r.Upstream)
	}
	for _, rem := range s.remotes {
		total += 64 + len(rem.Name) + len(rem.FetchURL) + len(rem.PushURL)
	}
	for _, st := range s.stashes {
		total += 96 + len(st.Ref) + len(st.Hash) + len(st.Message)
	}
	for _, sh := range s.shelf {
		total += 96 + len(sh.ID) + len(sh.Title)
		for _, f := range sh.Files {
			total += 48 + len(f.Path) + len(f.OldPath)
		}
	}
	for k, v := range s.reviewDigests {
		total += 32 + len(k) + len(v)
	}
	for _, rn := range s.reviewNotes {
		total += 128 + len(rn.Path) + len(rn.Snippet) + len(rn.Comment)
	}
	for _, wt := range s.worktrees {
		total += 96 + len(wt.Path) + len(wt.Branch) + len(wt.Head)
	}
	return total
}

func (w *Workspace) parkRepoSession(rs *RepoState) {
	if rs == nil || rs.rootKey == "" || (!rs.StatusLoaded && !rs.RefsLoaded) {
		return
	}
	snap := &repoSession{
		rootKey:         rs.rootKey,
		status:          cloneStatus(rs.Status),
		statusLoaded:    rs.StatusLoaded,
		statusTime:      rs.StatusTime,
		operation:       rs.Operation,
		conflicts:       slices.Clone(rs.Conflicts),
		refs:            slices.Clone(rs.Refs),
		remotes:         slices.Clone(rs.Remotes),
		stashes:         slices.Clone(rs.Stashes),
		shelf:           slices.Clone(rs.Shelf),
		reviewDigests:   cloneStringMap(rs.ReviewDigests),
		reviewNotes:     slices.Clone(rs.ReviewNotes),
		nextReviewID:    rs.nextReviewNoteID,
		refsLoaded:      rs.RefsLoaded,
		refsKey:         rs.refsKey,
		remoteHeads:     cloneStringMap(rs.RemoteHeads),
		refsByHash:      indexRefs(rs.Refs, rs.Status.Branch),
		worktrees:       slices.Clone(rs.Worktrees),
		worktreesLoaded: rs.WorktreesLoaded,
		shallow:         rs.Shallow,
	}
	snap.approxBytes = estimateSessionBytes(snap)
	w.evictRepoSession(rs.rootKey)
	if snap.approxBytes > maxInactiveSessionBytes {
		return
	}

	if w.sessions.byKey == nil {
		w.sessions.byKey = make(map[string]*repoSession)
	}
	w.sessions.byKey[rs.rootKey] = snap
	w.sessions.order = append(w.sessions.order, rs.rootKey)
	w.sessions.totalBytes += snap.approxBytes

	for len(w.sessions.order) > maxInactiveSessions ||
		(len(w.sessions.order) > 1 && w.sessions.totalBytes > maxInactiveSessionBytes) {
		oldest := w.sessions.order[0]
		w.evictRepoSession(oldest)
	}
}

func (w *Workspace) restoreRepoSession(rs *RepoState) bool {
	if rs == nil || rs.rootKey == "" || w.sessions.byKey == nil {
		return false
	}
	snap, ok := w.sessions.byKey[rs.rootKey]
	if !ok {
		return false
	}
	w.evictRepoSession(rs.rootKey)
	rs.Status = snap.status
	rs.StatusLoaded = snap.statusLoaded
	rs.StatusTime = snap.statusTime
	rs.Operation = snap.operation
	rs.Conflicts = snap.conflicts
	rs.Refs = snap.refs
	rs.Remotes = snap.remotes
	rs.Stashes = snap.stashes
	rs.Shelf = snap.shelf
	rs.ReviewDigests = snap.reviewDigests
	rs.ReviewNotes = snap.reviewNotes
	rs.nextReviewNoteID = snap.nextReviewID
	rs.RefsLoaded = snap.refsLoaded
	rs.refsKey = snap.refsKey
	rs.RemoteHeads = snap.remoteHeads
	rs.RefsByHash = snap.refsByHash
	rs.Worktrees = snap.worktrees
	rs.WorktreesLoaded = snap.worktreesLoaded
	rs.Shallow = snap.shallow
	return true
}

func (w *Workspace) evictRepoSession(rootKey string) {
	if rootKey == "" || w.sessions.byKey == nil {
		return
	}
	if old, ok := w.sessions.byKey[rootKey]; ok {
		w.sessions.totalBytes -= old.approxBytes
		if w.sessions.totalBytes < 0 {
			w.sessions.totalBytes = 0
		}
		delete(w.sessions.byKey, rootKey)
	}
	if idx := slices.Index(w.sessions.order, rootKey); idx >= 0 {
		w.sessions.order = slices.Delete(w.sessions.order, idx, idx+1)
	}
}

// teardownActiveRepo parks the active repository's lightweight navigation
// snapshot and releases all repository-scoped background resources (log reader,
// commit-detail queries, LFS scans, file watcher, content search, and undo stack).
func (w *Workspace) teardownActiveRepo() {
	oldRoot := ""
	if w.Repo != nil {
		oldRoot = w.Repo.Repo.Root
		w.Repo.RemoteWritesUnlocked = false
		w.parkRepoSession(w.Repo)
		w.Repo.Log.close()
		w.Repo.cancelDetail()
		w.cancelLFS(w.Repo)
	}
	w.closeRemoteSession(oldRoot)
	w.closeWatcher(oldRoot)
	w.cancelSearch()
	w.clearUndo()
}

func (w *Workspace) clearRepoSessions() {
	w.sessions = sessionCache{}
}

// InactiveSessionCount reports how many parked repository snapshots are held.
func (w *Workspace) InactiveSessionCount() int {
	return len(w.sessions.order)
}

// InactiveSessionBytes reports the estimated memory used by parked sessions.
func (w *Workspace) InactiveSessionBytes() int {
	return w.sessions.totalBytes
}

func cloneStatus(st domain.Status) domain.Status {
	out := st
	out.Entries = slices.Clone(st.Entries)
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
