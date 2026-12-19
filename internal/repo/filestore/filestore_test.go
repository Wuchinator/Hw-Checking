package filestore_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
	"github.com/hardcheck-dev/hardcheck/internal/repo/filestore"
	"github.com/hardcheck-dev/hardcheck/internal/repo/repotest"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
)

func TestContract(t *testing.T) {
	repotest.Run(t, func(t *testing.T) usecase.ReportRepo {
		repo, err := filestore.New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return repo
	})
}

func TestLayoutAndCleanup(t *testing.T) {
	dir := t.TempDir()
	repo, err := filestore.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	payload := []byte(`{"cpu":{"name":"x"}}`)
	r, _, _ := entity.ParseReport(payload)
	if err := repo.Save(ctx, entity.StoredReport{ID: "Ab0000000001", CreatedAt: now, ExpiresAt: now.Add(time.Hour), Payload: payload, Report: r}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "reports", "Ab", "Ab0000000001.json")); err != nil {
		t.Fatalf("report is not sharded by id prefix: %v", err)
	}

	// A leftover temp file from a crash and a corrupted file must not break cleanup.
	shard := filepath.Join(dir, "reports", "Ab")
	stale := filepath.Join(shard, ".tmp-123")
	if err := os.WriteFile(stale, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shard, "Ab0000000002.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := repo.DeleteExpired(ctx, now.Add(2*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("DeleteExpired = %d, %v", n, err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale temp file was not removed")
	}
}
