// Package repotest is a contract test suite that every ReportRepo must pass.
package repotest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
)

func report(id string, created time.Time, ttl time.Duration) entity.StoredReport {
	payload := []byte(fmt.Sprintf(`{"v":1,"cpu":{"name":"CPU %s"}}`, id))
	r, _, _ := entity.ParseReport(payload)
	return entity.StoredReport{ID: id, CreatedAt: created, ExpiresAt: created.Add(ttl), Payload: payload, Report: r}
}

// Run executes the suite against repositories produced by newRepo.
func Run(t *testing.T, newRepo func(t *testing.T) usecase.ReportRepo) {
	ctx := context.Background()
	base := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	t.Run("save and get", func(t *testing.T) {
		repo := newRepo(t)
		want := report("abcDEF123456", base, time.Hour)
		if err := repo.Save(ctx, want); err != nil {
			t.Fatal(err)
		}
		got, err := repo.Get(ctx, want.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != want.ID || !got.CreatedAt.Equal(want.CreatedAt) || !got.ExpiresAt.Equal(want.ExpiresAt) ||
			string(got.Payload) != string(want.Payload) || got.Report.CPU.Name != "CPU abcDEF123456" {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := newRepo(t)
		for _, id := range []string{"nope00000000", "../../etc/passwd", ""} {
			if _, err := repo.Get(ctx, id); !errors.Is(err, entity.ErrNotFound) {
				t.Errorf("Get(%q): want ErrNotFound, got %v", id, err)
			}
		}
	})

	t.Run("delete expired", func(t *testing.T) {
		repo := newRepo(t)
		old := report("old000000001", base, time.Hour)
		fresh := report("fresh0000001", base, 48*time.Hour)
		for _, r := range []entity.StoredReport{old, fresh} {
			if err := repo.Save(ctx, r); err != nil {
				t.Fatal(err)
			}
		}
		n, err := repo.DeleteExpired(ctx, base.Add(2*time.Hour))
		if err != nil || n != 1 {
			t.Fatalf("DeleteExpired = %d, %v; want 1", n, err)
		}
		if _, err := repo.Get(ctx, old.ID); !errors.Is(err, entity.ErrNotFound) {
			t.Errorf("expired report still there: %v", err)
		}
		if _, err := repo.Get(ctx, fresh.ID); err != nil {
			t.Errorf("fresh report removed: %v", err)
		}
	})

	t.Run("concurrent writes", func(t *testing.T) {
		repo := newRepo(t)
		var wg sync.WaitGroup
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				if err := repo.Save(ctx, report(fmt.Sprintf("conc%08d", i), base, time.Hour)); err != nil {
					t.Error(err)
				}
			}(i)
		}
		wg.Wait()
		for i := 0; i < 20; i++ {
			if _, err := repo.Get(ctx, fmt.Sprintf("conc%08d", i)); err != nil {
				t.Errorf("report %d: %v", i, err)
			}
		}
	})
}
