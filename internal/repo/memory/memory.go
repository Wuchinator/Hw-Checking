// Package memory is an in-memory ReportRepo for tests and local runs.
package memory

import (
	"context"
	"sync"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// Repo keeps reports in a map. Safe for concurrent use.
type Repo struct {
	mu      sync.RWMutex
	reports map[string]entity.StoredReport
}

// New creates an empty repository.
func New() *Repo { return &Repo{reports: make(map[string]entity.StoredReport)} }

// Save stores or replaces a report.
func (r *Repo) Save(_ context.Context, rep entity.StoredReport) error {
	rep.Payload = append([]byte(nil), rep.Payload...)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reports[rep.ID] = rep
	return nil
}

// Get returns a report by id.
func (r *Repo) Get(_ context.Context, id string) (entity.StoredReport, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rep, ok := r.reports[id]
	if !ok {
		return entity.StoredReport{}, entity.ErrNotFound
	}
	rep.Payload = append([]byte(nil), rep.Payload...)
	return rep, nil
}

// DeleteExpired removes reports that expired before now.
func (r *Repo) DeleteExpired(_ context.Context, now time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for id, rep := range r.reports {
		if !rep.ExpiresAt.IsZero() && !now.Before(rep.ExpiresAt) {
			delete(r.reports, id)
			n++
		}
	}
	return n, nil
}
