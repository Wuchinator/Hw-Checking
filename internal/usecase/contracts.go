// Package usecase holds application logic. It depends only on entity and on
// the interfaces declared here; adapters (storage, HTTP) implement or use them.
package usecase

import (
	"context"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// ReportRepo stores reports. Implementations: repo/filestore, repo/memory.
type ReportRepo interface {
	Save(ctx context.Context, r entity.StoredReport) error
	// Get returns entity.ErrNotFound for unknown or expired reports.
	Get(ctx context.Context, id string) (entity.StoredReport, error)
	DeleteExpired(ctx context.Context, now time.Time) (int, error)
}

// Analyzer turns a report into findings. Implementation: analyzer.Analyzer.
type Analyzer interface {
	Analyze(r entity.Report) entity.Analysis
}

// Reports is the port the HTTP layer talks to.
type Reports interface {
	Submit(ctx context.Context, payload []byte) (entity.StoredReport, entity.Analysis, error)
	Get(ctx context.Context, id string) (entity.StoredReport, entity.Analysis, error)
	Sample() (entity.Report, entity.Analysis)
}
