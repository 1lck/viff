package storage

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// ShelfSchemaVersion is the on-disk format version for shelved change sets.
	ShelfSchemaVersion = 1
	// MaxShelfEntriesPerRepo caps how many shelved entries one repository keeps.
	MaxShelfEntriesPerRepo = 32
	// MaxShelfRepos caps how many distinct repository shelf folders are kept.
	MaxShelfRepos = 32
	// MaxShelfEntryBytes caps the serialized payload size of one shelf entry (4 MiB).
	MaxShelfEntryBytes = 4 << 20
)

// ErrShelfTooLarge reports that a shelved change set exceeds MaxShelfEntryBytes.
var ErrShelfTooLarge = errors.New("shelved changes exceed the 4 MiB shelf entry limit")

// ShelfFile holds the persisted patch or untracked raw content of one file in a
// shelved change set.
type ShelfFile struct {
	Path        string `json:"path"`
	OldPath     string `json:"oldPath,omitempty"`
	Kind        string `json:"kind"` // "M", "A", "D", "R"
	Untracked   bool   `json:"untracked,omitempty"`
	Mode        string `json:"mode,omitempty"` // "100755" or "100644" for untracked files
	StagedPatch []byte `json:"stagedPatch,omitempty"`
	Patch       []byte `json:"patch,omitempty"`
	Raw         []byte `json:"raw,omitempty"`
}

// PreviewText renders a human-readable patch or content preview for the UI.
func (f ShelfFile) PreviewText() string {
	if !f.Untracked {
		var parts []string
		if len(f.StagedPatch) > 0 {
			parts = append(parts, strings.TrimRight(string(f.StagedPatch), "\n"))
		}
		if len(f.Patch) > 0 {
			parts = append(parts, strings.TrimRight(string(f.Patch), "\n"))
		}
		return strings.Join(parts, "\n\n")
	}
	if bytes.IndexByte(f.Raw, 0) >= 0 || !utf8.Valid(f.Raw) {
		return fmt.Sprintf("--- /dev/null\n+++ b/%s\nBinary untracked file (%d bytes)", f.Path, len(f.Raw))
	}
	var b strings.Builder
	b.WriteString("--- /dev/null\n+++ b/" + f.Path + "\n")
	text := strings.TrimSuffix(string(f.Raw), "\n")
	if text == "" {
		return b.String()
	}
	lines := strings.Split(text, "\n")
	fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", len(lines))
	for _, l := range lines {
		b.WriteByte('+')
		b.WriteString(strings.TrimRight(l, "\r"))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// ShelfFileMeta is the lightweight metadata of a shelved file kept in memory
// while browsing the Shelf tab so raw patches are only loaded on demand.
type ShelfFileMeta struct {
	Path      string
	OldPath   string
	Kind      string
	Untracked bool
}

// ShelfEntry is one complete shelved change set.
type ShelfEntry struct {
	Version   int         `json:"version"`
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	CreatedAt time.Time   `json:"createdAt"`
	Files     []ShelfFile `json:"files"`
}

// Summary strips heavy patch/raw byte slices for list display.
func (e ShelfEntry) Summary() ShelfSummary {
	files := make([]ShelfFileMeta, len(e.Files))
	for i, f := range e.Files {
		files[i] = ShelfFileMeta{
			Path:      f.Path,
			OldPath:   f.OldPath,
			Kind:      f.Kind,
			Untracked: f.Untracked,
		}
	}
	return ShelfSummary{
		ID:        e.ID,
		Title:     e.Title,
		CreatedAt: e.CreatedAt,
		Files:     files,
	}
}

// ShelfSummary is the lightweight list row for one shelved change set.
type ShelfSummary struct {
	ID        string
	Title     string
	CreatedAt time.Time
	Files     []ShelfFileMeta
}

// ShelfStore persists per-repository shelved change sets under dir (`0700`
// directories, `0600` files, atomic write-sync-rename). When dir is empty
// (such as unit tests using storage.Defaults()), ShelfStore operates purely in
// memory and never touches the filesystem.
type ShelfStore struct {
	mu    sync.Mutex
	dir   string
	mem   map[string][]ShelfEntry
	cache map[string][]ShelfSummary
}

// NewShelfStore constructs a ShelfStore backed by dir (or in-memory when dir == "").
func NewShelfStore(dir string) *ShelfStore {
	return &ShelfStore{
		dir:   strings.TrimSpace(dir),
		mem:   make(map[string][]ShelfEntry),
		cache: make(map[string][]ShelfSummary),
	}
}

func shelfRepoDirName(repoKey string) string {
	sum := sha256.Sum256([]byte(repoKey))
	return "repo-" + hex.EncodeToString(sum[:12])
}

func newShelfID(now time.Time) string {
	var rnd [4]byte
	_, _ = rand.Read(rnd[:])
	return "shf-" + strconv.FormatInt(now.UTC().UnixMilli(), 36) + "-" + hex.EncodeToString(rnd[:])
}

func validShelfID(id string) bool {
	if !strings.HasPrefix(id, "shf-") || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
			return false
		}
	}
	return true
}

// SaveEntry stores a new shelved change set for repoKey and returns its summary.
// The entry is validated against MaxShelfEntryBytes and durably synced to disk
// before returning so callers can safely clean the working copy afterwards.
func (s *ShelfStore) SaveEntry(repoKey, title string, files []ShelfFile) (ShelfSummary, error) {
	if repoKey == "" {
		return ShelfSummary{}, errors.New("shelf: empty repository key")
	}
	if len(files) == 0 {
		return ShelfSummary{}, errors.New("shelf: no files to shelve")
	}
	now := time.Now().UTC()
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = "Shelved changes"
	}
	entry := ShelfEntry{
		Version:   ShelfSchemaVersion,
		ID:        newShelfID(now),
		Title:     cleanTitle,
		CreatedAt: now,
		Files:     cloneShelfFiles(files),
	}
	payload, err := json.Marshal(entry)
	if err != nil {
		return ShelfSummary{}, fmt.Errorf("marshal shelf entry: %w", err)
	}
	if len(payload) > MaxShelfEntryBytes {
		return ShelfSummary{}, ErrShelfTooLarge
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dir == "" {
		list := append([]ShelfEntry{entry}, s.mem[repoKey]...)
		if len(list) > MaxShelfEntriesPerRepo {
			list = list[:MaxShelfEntriesPerRepo]
		}
		s.mem[repoKey] = list
		return entry.Summary(), nil
	}

	repoDir := filepath.Join(s.dir, shelfRepoDirName(repoKey))
	if err := os.MkdirAll(repoDir, 0o700); err != nil {
		return ShelfSummary{}, fmt.Errorf("create shelf directory: %w", err)
	}
	if err := writeAtomicShelfFile(filepath.Join(repoDir, entry.ID+".json"), payload); err != nil {
		return ShelfSummary{}, err
	}
	pruneRepoShelfDir(repoDir)
	pruneShelfRepos(s.dir)
	delete(s.cache, repoKey)
	return entry.Summary(), nil
}

// List returns all shelved change-set summaries for repoKey, newest first.
func (s *ShelfStore) List(repoKey string) ([]ShelfSummary, error) {
	if repoKey == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dir == "" {
		entries := s.mem[repoKey]
		out := make([]ShelfSummary, len(entries))
		for i, e := range entries {
			out[i] = e.Summary()
		}
		return out, nil
	}
	if cached, ok := s.cache[repoKey]; ok {
		out := make([]ShelfSummary, len(cached))
		copy(out, cached)
		return out, nil
	}

	repoDir := filepath.Join(s.dir, shelfRepoDirName(repoKey))
	dirEntries, err := os.ReadDir(repoDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var summaries []ShelfSummary
	for _, de := range dirEntries {
		if de.IsDir() || !strings.HasPrefix(de.Name(), "shf-") || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		e, ok := readShelfFile(filepath.Join(repoDir, de.Name()))
		if ok {
			summaries = append(summaries, e.Summary())
		}
	}
	sort.Slice(summaries, func(i, j int) bool {
		if !summaries[i].CreatedAt.Equal(summaries[j].CreatedAt) {
			return summaries[i].CreatedAt.After(summaries[j].CreatedAt)
		}
		return summaries[i].ID > summaries[j].ID
	})
	cached := make([]ShelfSummary, len(summaries))
	copy(cached, summaries)
	s.cache[repoKey] = cached
	return summaries, nil
}

// LoadEntry loads the full ShelfEntry (including patches and raw bytes) by ID.
func (s *ShelfStore) LoadEntry(repoKey, id string) (*ShelfEntry, error) {
	if !validShelfID(id) {
		return nil, errors.New("invalid shelf entry id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dir == "" {
		for _, e := range s.mem[repoKey] {
			if e.ID == id {
				cp := e
				cp.Files = cloneShelfFiles(e.Files)
				return &cp, nil
			}
		}
		return nil, os.ErrNotExist
	}

	target := filepath.Join(s.dir, shelfRepoDirName(repoKey), id+".json")
	delete(s.cache, repoKey)
	e, ok := readShelfFile(target)
	if !ok {
		return nil, os.ErrNotExist
	}
	return &e, nil
}

// DeleteEntry removes one shelved entry by ID.
func (s *ShelfStore) DeleteEntry(repoKey, id string) error {
	if !validShelfID(id) {
		return errors.New("invalid shelf entry id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dir == "" {
		list := s.mem[repoKey]
		for i, e := range list {
			if e.ID == id {
				s.mem[repoKey] = append(list[:i], list[i+1:]...)
				break
			}
		}
		return nil
	}

	target := filepath.Join(s.dir, shelfRepoDirName(repoKey), id+".json")
	delete(s.cache, repoKey)
	err := os.Remove(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// RemoveFiles drops the named file paths from an existing shelf entry, deleting
// the entry entirely when no files remain.
func (s *ShelfStore) RemoveFiles(repoKey, id string, paths []string) error {
	if !validShelfID(id) {
		return errors.New("invalid shelf entry id")
	}
	drop := make(map[string]bool, len(paths))
	for _, p := range paths {
		drop[p] = true
	}
	if len(drop) == 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dir == "" {
		list := s.mem[repoKey]
		for i, e := range list {
			if e.ID != id {
				continue
			}
			var keep []ShelfFile
			for _, f := range e.Files {
				if !drop[f.Path] {
					keep = append(keep, f)
				}
			}
			if len(keep) == 0 {
				s.mem[repoKey] = append(list[:i], list[i+1:]...)
			} else {
				list[i].Files = keep
			}
			return nil
		}
		return nil
	}

	target := filepath.Join(s.dir, shelfRepoDirName(repoKey), id+".json")
	delete(s.cache, repoKey)
	e, ok := readShelfFile(target)
	if !ok {
		return nil
	}
	var keep []ShelfFile
	for _, f := range e.Files {
		if !drop[f.Path] {
			keep = append(keep, f)
		}
	}
	if len(keep) == 0 {
		err := os.Remove(target)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	e.Files = keep
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return writeAtomicShelfFile(target, payload)
}

func writeAtomicShelfFile(target string, payload []byte) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".shelf-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp shelf file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write shelf file: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("chmod shelf file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("sync shelf file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close shelf file: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace shelf file: %w", err)
	}
	return nil
}

func readShelfFile(target string) (ShelfEntry, bool) {
	info, err := os.Stat(target)
	if err != nil || info.IsDir() || info.Size() > MaxShelfEntryBytes {
		return ShelfEntry{}, false
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return ShelfEntry{}, false
	}
	var e ShelfEntry
	if err := json.Unmarshal(data, &e); err != nil || e.Version != ShelfSchemaVersion || !validShelfID(e.ID) || len(e.Files) == 0 {
		return ShelfEntry{}, false
	}
	return e, true
}

func pruneRepoShelfDir(repoDir string) {
	entries, err := os.ReadDir(repoDir)
	if err != nil {
		return
	}
	type item struct {
		path string
		at   time.Time
	}
	var items []item
	for _, de := range entries {
		if de.IsDir() || !strings.HasPrefix(de.Name(), "shf-") || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		p := filepath.Join(repoDir, de.Name())
		if e, ok := readShelfFile(p); ok {
			items = append(items, item{path: p, at: e.CreatedAt})
		} else if info, ierr := de.Info(); ierr == nil {
			items = append(items, item{path: p, at: info.ModTime()})
		}
	}
	if len(items) <= MaxShelfEntriesPerRepo {
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].at.After(items[j].at) })
	for _, old := range items[MaxShelfEntriesPerRepo:] {
		_ = os.Remove(old.path)
	}
}

func pruneShelfRepos(baseDir string) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return
	}
	type repoAge struct {
		path string
		mod  time.Time
	}
	var dirs []repoAge
	for _, de := range entries {
		if !de.IsDir() || !strings.HasPrefix(de.Name(), "repo-") {
			continue
		}
		info, ierr := de.Info()
		if ierr != nil {
			continue
		}
		dirs = append(dirs, repoAge{path: filepath.Join(baseDir, de.Name()), mod: info.ModTime()})
	}
	if len(dirs) <= MaxShelfRepos {
		return
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].mod.After(dirs[j].mod) })
	for _, old := range dirs[MaxShelfRepos:] {
		_ = os.RemoveAll(old.path)
	}
}

func cloneShelfFiles(in []ShelfFile) []ShelfFile {
	out := make([]ShelfFile, len(in))
	for i, f := range in {
		cp := f
		cp.StagedPatch = bytes.Clone(f.StagedPatch)
		cp.Patch = bytes.Clone(f.Patch)
		cp.Raw = bytes.Clone(f.Raw)
		out[i] = cp
	}
	return out
}
