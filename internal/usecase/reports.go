package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
	"github.com/hardcheck-dev/hardcheck/pkg/shortid"
)

// DefaultTTL is how long a report is kept.
const DefaultTTL = 30 * 24 * time.Hour

// ReportService implements Reports.
type ReportService struct {
	repo     ReportRepo
	analyzer Analyzer
	sample   entity.Report
	ttl      time.Duration
	now      func() time.Time
	newID    func() (string, error)
}

var _ Reports = (*ReportService)(nil)

// Option configures ReportService.
type Option func(*ReportService)

// WithTTL sets how long reports are kept.
func WithTTL(ttl time.Duration) Option { return func(s *ReportService) { s.ttl = ttl } }

// WithClock replaces time.Now (tests).
func WithClock(now func() time.Time) Option { return func(s *ReportService) { s.now = now } }

// WithIDGenerator replaces the id generator (tests).
func WithIDGenerator(f func() (string, error)) Option { return func(s *ReportService) { s.newID = f } }

// NewReportService wires the use case. sample is the demo report for the landing page.
func NewReportService(repo ReportRepo, analyzer Analyzer, sample entity.Report, opts ...Option) *ReportService {
	s := &ReportService{
		repo:     repo,
		analyzer: analyzer,
		sample:   sample,
		ttl:      DefaultTTL,
		now:      time.Now,
		newID:    func() (string, error) { return shortid.New(shortid.DefaultLength) },
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Submit validates, stores and analyzes a report.
func (s *ReportService) Submit(ctx context.Context, payload []byte) (entity.StoredReport, entity.Analysis, error) {
	r, compact, err := entity.ParseReport(payload)
	if err != nil {
		return entity.StoredReport{}, entity.Analysis{}, err
	}
	id, err := s.newID()
	if err != nil {
		return entity.StoredReport{}, entity.Analysis{}, fmt.Errorf("generate id: %w", err)
	}
	now := s.now().UTC().Truncate(time.Second)
	stored := entity.StoredReport{
		ID:        id,
		CreatedAt: now,
		ExpiresAt: now.Add(s.ttl),
		Payload:   compact,
		Report:    r,
	}
	if err := s.repo.Save(ctx, stored); err != nil {
		return entity.StoredReport{}, entity.Analysis{}, fmt.Errorf("save report: %w", err)
	}
	return stored, s.analyzer.Analyze(r), nil
}

// Get loads a report and analyzes it with the current rules, so old reports
// benefit from new checks.
func (s *ReportService) Get(ctx context.Context, id string) (entity.StoredReport, entity.Analysis, error) {
	if !shortid.Valid(id) {
		return entity.StoredReport{}, entity.Analysis{}, entity.ErrNotFound
	}
	stored, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return entity.StoredReport{}, entity.Analysis{}, entity.ErrNotFound
		}
		return entity.StoredReport{}, entity.Analysis{}, fmt.Errorf("load report %s: %w", id, err)
	}
	if !stored.ExpiresAt.IsZero() && !s.now().Before(stored.ExpiresAt) {
		return entity.StoredReport{}, entity.Analysis{}, entity.ErrNotFound
	}
	return stored, s.analyzer.Analyze(stored.Report), nil
}

// Sample returns the demo report and its analysis.
func (s *ReportService) Sample() (entity.Report, entity.Analysis) {
	return s.sample, s.analyzer.Analyze(s.sample)
}

// Cleanup removes expired reports.
func (s *ReportService) Cleanup(ctx context.Context) (int, error) {
	return s.repo.DeleteExpired(ctx, s.now())
}
