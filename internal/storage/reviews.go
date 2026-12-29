package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// ReviewSchemaVersion is the on-disk schema version of reviews.json.
	ReviewSchemaVersion = 1
	// MaxReviewedRepos caps how many repositories keep reviewed-digest records.
	MaxReviewedRepos = 32
	// MaxReviewedPerRepo caps how many file/scope digests one repository keeps.
	MaxReviewedPerRepo = 512
)

type reviewDoc struct {
	Version int                        `json:"version"`
	Repos   map[string]*reviewRepoData `json:"repos"`
}

type reviewRepoData struct {
	Updated time.Time            `json:"updated"`
	Entries map[string]reviewRec `json:"entries"`
}

type reviewRec struct {
	Digest  string    `json:"digest"`
	Updated time.Time `json:"updated"`
}

// ReviewStore persists content-hash "Reviewed" marks keyed solely by opaque
// SHA-256 prefixes of (repositoryRoot, scopeKey) -> contentDigest so neither
// plaintext repository paths, plaintext filenames, nor file contents are stored.
// When path is empty (e.g. unit tests using Defaults()), it operates purely in
// memory and never writes to disk.
type ReviewStore struct {
	mu   sync.Mutex
	path string
	doc  reviewDoc
}

// LoadReviewStore opens (or initializes in memory when path == "") a ReviewStore.
func LoadReviewStore(path string) *ReviewStore {
	s := &ReviewStore{
		path: strings.TrimSpace(path),
		doc: reviewDoc{
			Version: ReviewSchemaVersion,
			Repos:   make(map[string]*reviewRepoData),
		},
	}
	if s.path == "" {
		return s
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return s
	}
	var parsed reviewDoc
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.Version != ReviewSchemaVersion {
		return s
	}
	if parsed.Repos == nil {
		parsed.Repos = make(map[string]*reviewRepoData)
	} else {
		for k, v := range parsed.Repos {
			if v == nil {
				delete(parsed.Repos, k)
			}
		}
	}
	s.doc = parsed
	return s
}

func reviewKeyHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:12])
}

// IsReviewed reports whether scopeKey in repoKey was marked reviewed at the
// exact non-empty contentDigest. Any subsequent edit that produces a different
// contentDigest automatically returns false.
func (s *ReviewStore) IsReviewed(repoKey, scopeKey, contentDigest string) bool {
	if repoKey == "" || scopeKey == "" || contentDigest == "" {
		return false
	}
	rk := reviewKeyHash(repoKey)
	sk := reviewKeyHash(scopeKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	rd := s.doc.Repos[rk]
	if rd == nil {
		return false
	}
	rec, ok := rd.Entries[sk]
	return ok && rec.Digest == contentDigest
}

// SetMany records or clears reviewed marks for multiple (scopeKey -> digest)
// pairs in repoKey and persists atomically when backed by a file path.
func (s *ReviewStore) SetMany(repoKey string, digests map[string]string, reviewed bool) error {
	if repoKey == "" || len(digests) == 0 {
		return nil
	}
	rk := reviewKeyHash(repoKey)
	now := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	rd := s.doc.Repos[rk]
	if rd == nil {
		if !reviewed {
			return nil
		}
		rd = &reviewRepoData{Entries: make(map[string]reviewRec)}
		s.doc.Repos[rk] = rd
	}
	if rd.Entries == nil {
		rd.Entries = make(map[string]reviewRec)
	}
	for scopeKey, digest := range digests {
		if scopeKey == "" {
			continue
		}
		sk := reviewKeyHash(scopeKey)
		if !reviewed || digest == "" {
			delete(rd.Entries, sk)
			continue
		}
		rd.Entries[sk] = reviewRec{Digest: digest, Updated: now}
	}
	if len(rd.Entries) == 0 {
		delete(s.doc.Repos, rk)
	} else {
		rd.Updated = now
		pruneRepoReviews(rd)
		pruneReviewRepos(s.doc.Repos)
	}
	return s.saveLocked()
}

// ClearRepo removes all reviewed marks for repoKey.
func (s *ReviewStore) ClearRepo(repoKey string) error {
	if repoKey == "" {
		return nil
	}
	rk := reviewKeyHash(repoKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.doc.Repos[rk]; !ok {
		return nil
	}
	delete(s.doc.Repos, rk)
	return s.saveLocked()
}

func pruneRepoReviews(rd *reviewRepoData) {
	if len(rd.Entries) <= MaxReviewedPerRepo {
		return
	}
	type kv struct {
		key string
		at  time.Time
	}
	items := make([]kv, 0, len(rd.Entries))
	for k, v := range rd.Entries {
		items = append(items, kv{key: k, at: v.Updated})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].at.After(items[j].at) })
	for _, old := range items[MaxReviewedPerRepo:] {
		delete(rd.Entries, old.key)
	}
}

func pruneReviewRepos(repos map[string]*reviewRepoData) {
	if len(repos) <= MaxReviewedRepos {
		return
	}
	type kv struct {
		key string
		at  time.Time
	}
	items := make([]kv, 0, len(repos))
	for k, v := range repos {
		items = append(items, kv{key: k, at: v.Updated})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].at.After(items[j].at) })
	for _, old := range items[MaxReviewedRepos:] {
		delete(repos, old.key)
	}
}

func (s *ReviewStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create review store dir: %w", err)
	}
	payload, err := json.Marshal(s.doc)
	if err != nil {
		return fmt.Errorf("marshal review store: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".reviews-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp review store: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
