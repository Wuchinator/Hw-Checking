package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/analyzer"
	"github.com/hardcheck-dev/hardcheck/internal/entity"
	"github.com/hardcheck-dev/hardcheck/internal/repo/memory"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type failingRepo struct{ usecase.ReportRepo }

func (failingRepo) Save(context.Context, entity.StoredReport) error { return errors.New("disk full") }

func newService(t *testing.T, repo usecase.ReportRepo) (*usecase.ReportService, *clock) {
	t.Helper()
	c := &clock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	n := 0
	ids := func() (string, error) {
		n++
		return []string{"first0000001", "second000002"}[n-1], nil
	}
	return usecase.NewReportService(repo, analyzer.New(), analyzer.Sample(),
		usecase.WithClock(c.now), usecase.WithTTL(24*time.Hour), usecase.WithIDGenerator(ids)), c
}

const payload = `{"v":1,"cpu":{"name":"13th Gen Intel(R) Core(TM) i5-13400F","vendor":"GenuineIntel"},` +
	`"ram":{"slots":4,"modules":[{"sizeGB":8,"speed":3200,"configured":3200,"locator":"DIMM_A2"}]}}`

func TestSubmitAndGet(t *testing.T) {
	ctx := context.Background()
	svc, c := newService(t, memory.New())

	stored, an, err := svc.Submit(ctx, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if stored.ID != "first0000001" || !stored.ExpiresAt.Equal(c.t.Add(24*time.Hour)) {
		t.Errorf("stored %+v", stored)
	}
	if an.Score >= 100 || len(an.Findings) == 0 {
		t.Errorf("single 8 GB stick must produce findings, got %+v", an)
	}

	got, an2, err := svc.Get(ctx, stored.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Report.CPU.Name != stored.Report.CPU.Name || an2.Score != an.Score {
		t.Errorf("Get returned a different report")
	}

	c.t = c.t.Add(25 * time.Hour)
	if _, _, err := svc.Get(ctx, stored.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("expired report: want ErrNotFound, got %v", err)
	}
	if n, err := svc.Cleanup(ctx); err != nil || n != 1 {
		t.Errorf("Cleanup = %d, %v", n, err)
	}
}

func TestSubmitErrors(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(t, memory.New())
	if _, _, err := svc.Submit(ctx, []byte("hello")); !errors.Is(err, entity.ErrInvalidReport) {
		t.Errorf("garbage: want ErrInvalidReport, got %v", err)
	}
	if _, _, err := svc.Get(ctx, "../../etc"); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("bad id: want ErrNotFound, got %v", err)
	}

	broken, _ := newService(t, failingRepo{memory.New()})
	if _, _, err := broken.Submit(ctx, []byte(payload)); err == nil || errors.Is(err, entity.ErrInvalidReport) {
		t.Errorf("storage failure must surface as an internal error, got %v", err)
	}
}

func TestSample(t *testing.T) {
	svc, _ := newService(t, memory.New())
	r, an := svc.Sample()
	if r.CPU.Name == "" || an.Score != 33 {
		t.Errorf("sample: %q score %d", r.CPU.Name, an.Score)
	}
}
