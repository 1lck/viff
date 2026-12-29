package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewStoreDigestInvalidationPrivacyAndQuotas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reviews.json")
	store := LoadReviewStore(path)

	repo := "/Users/secret-owner/private-repo"
	file := "internal/secret/api_key_handler.go"
	if err := store.SetMany(repo, map[string]string{file: "digest-v1"}, true); err != nil {
		t.Fatalf("SetMany: %v", err)
	}
	if !store.IsReviewed(repo, file, "digest-v1") {
		t.Fatal("expected file to be reviewed at digest-v1")
	}
	// External AI edit produces digest-v2 -> automatically unreviewed!
	if store.IsReviewed(repo, file, "digest-v2") {
		t.Fatal("expected changed digest-v2 to invalidate reviewed status")
	}

	// Verify persisted JSON holds zero plaintext repo or file names.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-owner") || strings.Contains(string(raw), "api_key_handler") {
		t.Fatalf("reviews.json leaked plaintext paths: %s", string(raw))
	}

	// Reload from disk preserves reviewed digest.
	reloaded := LoadReviewStore(path)
	if !reloaded.IsReviewed(repo, file, "digest-v1") {
		t.Fatal("reloaded store lost digest-v1")
	}

	// Enforce MaxReviewedPerRepo pruning.
	many := make(map[string]string, MaxReviewedPerRepo+20)
	for i := 0; i < MaxReviewedPerRepo+20; i++ {
		many[fmt.Sprintf("file-%d.go", i)] = "d"
	}
	if err := reloaded.SetMany(repo, many, true); err != nil {
		t.Fatal(err)
	}
	reloaded.mu.Lock()
	count := len(reloaded.doc.Repos[reviewKeyHash(repo)].Entries)
	reloaded.mu.Unlock()
	if count > MaxReviewedPerRepo {
		t.Fatalf("entries count = %d, want <= %d", count, MaxReviewedPerRepo)
	}
}
