package svncli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"viff/internal/domain"
)

const (
	svnDiskCacheVersion    = 1
	maxPersistedSVNCommits = 1000
	maxPersistedSVNFiles   = 8
	maxPersistedSVNBytes   = 1 << 20 // 1 MiB per cached query file
)

type persistedSVNLog struct {
	Version int             `json:"version"`
	Fetched time.Time       `json:"fetched"`
	Commits []domain.Commit `json:"commits"`
}

func svnCacheKey(repo domain.Repo, filterKey string) string {
	id := repo.UUID
	if id == "" {
		id = repo.RepoRoot
	}
	sum := sha256.Sum256([]byte(id + "\x00" + repo.URL + "\x00" + repo.Root + "\x00" + filterKey))
	return "svnlog-" + hex.EncodeToString(sum[:12]) + ".json"
}

func (r *Runner) writeDiskLogCache(repo domain.Repo, filterKey string, commits []domain.Commit, fetched time.Time) {
	dir := strings.TrimSpace(r.CacheDir)
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	capped := commits
	if len(capped) > maxPersistedSVNCommits {
		capped = capped[:maxPersistedSVNCommits]
	}
	payload, err := json.Marshal(persistedSVNLog{
		Version: svnDiskCacheVersion,
		Fetched: fetched.UTC(),
		Commits: capped,
	})
	if err != nil || len(payload) > maxPersistedSVNBytes {
		return
	}
	target := filepath.Join(dir, svnCacheKey(repo, filterKey))
	tmp, err := os.CreateTemp(dir, ".svnlog-*")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return
	}
	pruneSVNDiskCache(dir)
}

func (r *Runner) readDiskLogCache(repo domain.Repo, filterKey string) ([]domain.Commit, time.Time, bool) {
	dir := strings.TrimSpace(r.CacheDir)
	if dir == "" {
		return nil, time.Time{}, false
	}
	target := filepath.Join(dir, svnCacheKey(repo, filterKey))
	info, err := os.Stat(target)
	if err != nil || info.IsDir() || info.Size() > maxPersistedSVNBytes {
		return nil, time.Time{}, false
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, time.Time{}, false
	}
	var parsed persistedSVNLog
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.Version != svnDiskCacheVersion || len(parsed.Commits) == 0 {
		return nil, time.Time{}, false
	}
	return parsed.Commits, parsed.Fetched, true
}

func pruneSVNDiskCache(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fileAge struct {
		path string
		mod  time.Time
	}
	var files []fileAge
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "svnlog-") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil {
			continue
		}
		files = append(files, fileAge{path: filepath.Join(dir, e.Name()), mod: info.ModTime()})
	}
	if len(files) <= maxPersistedSVNFiles {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for _, f := range files[maxPersistedSVNFiles:] {
		_ = os.Remove(f.path)
	}
}

// AddIgnore updates the versioned `svn:ignore` property on each target path's
// parent directory inside the working copy, deduplicating basename patterns.
func (r *Runner) AddIgnore(ctx context.Context, repo domain.Repo, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(paths) == 0 {
		return nil
	}

	byParent := make(map[string][]string)
	var parentOrder []string
	for _, raw := range paths {
		clean, err := sanitizeSVNIgnorePath(raw)
		if err != nil {
			return err
		}
		if clean == "" {
			continue
		}
		parent := path.Dir(clean)
		base := path.Base(clean)
		if _, exists := byParent[parent]; !exists {
			parentOrder = append(parentOrder, parent)
		}
		byParent[parent] = append(byParent[parent], base)
	}

	for _, parent := range parentOrder {
		targetDir := "."
		if parent != "." && parent != "" {
			targetDir = filepath.FromSlash(parent)
		}
		pegTarget := svnPegSafeTarget(targetDir)
		out, err := r.Run(ctx, repo.Root, "proplist", "-v", "--xml", "--", pegTarget)
		if err != nil {
			return err
		}
		existingIgnore, err := parseSVNProplistIgnore(out)
		if err != nil {
			return fmt.Errorf("parse svn:ignore on %s: %w", targetDir, err)
		}
		var lines []string
		seen := make(map[string]bool)
		for _, line := range strings.Split(existingIgnore, "\n") {
			item := strings.TrimRight(line, "\r")
			if strings.TrimSpace(item) != "" && !seen[item] {
				seen[item] = true
				lines = append(lines, item)
			}
		}
		changed := false
		for _, base := range byParent[parent] {
			if !seen[base] {
				seen[base] = true
				lines = append(lines, base)
				changed = true
			}
		}
		if !changed {
			continue
		}
		propVal := strings.Join(lines, "\n") + "\n"
		if err := r.setSVNPropertyFromFile(ctx, repo.Root, "svn:ignore", propVal, pegTarget); err != nil {
			return err
		}
	}
	return nil
}

func svnPegSafeTarget(target string) string {
	if strings.Contains(target, "@") {
		return target + "@"
	}
	return target
}

func parseSVNProplistIgnore(xmlBytes []byte) (string, error) {
	if len(strings.TrimSpace(string(xmlBytes))) == 0 {
		return "", nil
	}
	var doc struct {
		Targets []struct {
			Properties []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:",chardata"`
			} `xml:"property"`
		} `xml:"target"`
	}
	if err := xml.Unmarshal(xmlBytes, &doc); err != nil {
		return "", err
	}
	for _, t := range doc.Targets {
		for _, p := range t.Properties {
			if p.Name == "svn:ignore" {
				return p.Value, nil
			}
		}
	}
	return "", nil
}

func (r *Runner) setSVNPropertyFromFile(ctx context.Context, root, propName, propVal, pegTarget string) error {
	tmp, err := os.CreateTemp("", "viff-svnprop-*")
	if err != nil {
		return fmt.Errorf("create temp property file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.WriteString(propVal); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp property file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp property file: %w", err)
	}
	_, err = r.Run(ctx, root, "propset", propName, "--file", tmpPath, "--", pegTarget)
	return err
}

func sanitizeSVNIgnorePath(p string) (string, error) {
	p = strings.ReplaceAll(p, `\`, "/")
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	if p == "" || p == "." {
		return "", nil
	}
	if strings.ContainsAny(p, "\r\n\x00") {
		return "", errors.New("svn:ignore path contains control characters")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." || seg == ".svn" {
			return "", fmt.Errorf("invalid svn:ignore path %q", p)
		}
	}
	return p, nil
}
