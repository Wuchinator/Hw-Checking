// Package app is the composition root: it builds every dependency from the
// config and runs the server until the context is cancelled.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/analyzer"
	"github.com/hardcheck-dev/hardcheck/internal/config"
	httpctrl "github.com/hardcheck-dev/hardcheck/internal/controller/http"
	"github.com/hardcheck-dev/hardcheck/internal/controller/http/pages"
	"github.com/hardcheck-dev/hardcheck/internal/kb"
	"github.com/hardcheck-dev/hardcheck/internal/repo/filestore"
	"github.com/hardcheck-dev/hardcheck/internal/repo/memory"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
	"github.com/hardcheck-dev/hardcheck/pkg/httpserver"
)

// Version is set at build time: -ldflags "-X github.com/hardcheck-dev/hardcheck/internal/app.Version=v1.0.0".
var Version = "dev"

// Run starts the server and blocks until ctx is done or the server fails.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	repo, err := newRepo(cfg.Storage)
	if err != nil {
		return err
	}
	base, err := kb.Load()
	if err != nil {
		return fmt.Errorf("load knowledge base: %w", err)
	}
	reports := usecase.NewReportService(repo, analyzer.New(), analyzer.Sample(), usecase.WithTTL(cfg.Reports.TTL))

	router, err := httpctrl.NewRouter(reports, base, log, httpctrl.Config{
		BaseURL:       cfg.HTTP.BaseURL,
		TrustProxy:    cfg.HTTP.TrustProxy,
		MaxBodyBytes:  cfg.HTTP.MaxBodyBytes,
		RatePerMinute: cfg.HTTP.RatePerMinute,
		Pages:         pages.Options{ReportTTL: cfg.Reports.TTL, DownloadsDir: cfg.Downloads},
	})
	if err != nil {
		return fmt.Errorf("build router: %w", err)
	}

	srv := httpserver.New(router,
		httpserver.Addr(cfg.HTTP.Addr),
		httpserver.ReadTimeout(cfg.HTTP.ReadTimeout),
		httpserver.WriteTimeout(cfg.HTTP.WriteTimeout),
		httpserver.ShutdownTimeout(cfg.HTTP.ShutdownTimeout),
	)
	addr, err := srv.Start()
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.HTTP.Addr, err)
	}
	log.Info("hardcheck started", slog.String("version", Version), slog.String("addr", addr.String()),
		slog.String("storage", cfg.Storage.Driver), slog.Duration("report_ttl", cfg.Reports.TTL))

	cleanupCtx, stopCleanup := context.WithCancel(ctx)
	defer stopCleanup()
	go runCleanup(cleanupCtx, reports, cfg.Reports.CleanupInterval, log)

	select {
	case <-ctx.Done():
		log.Info("shutting down")
	case err := <-srv.Notify():
		return fmt.Errorf("http server: %w", err)
	}
	if err := srv.Shutdown(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}

func newRepo(cfg config.Storage) (usecase.ReportRepo, error) {
	switch cfg.Driver {
	case "memory":
		return memory.New(), nil
	case "fs":
		return filestore.New(cfg.Dir)
	default:
		return nil, fmt.Errorf("unknown storage driver %q", cfg.Driver)
	}
}

// runCleanup deletes expired reports periodically.
func runCleanup(ctx context.Context, reports *usecase.ReportService, every time.Duration, log *slog.Logger) {
	if every <= 0 {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if n, err := reports.Cleanup(ctx); err != nil && ctx.Err() == nil {
			log.Warn("cleanup failed", slog.Any("error", err))
		} else if n > 0 {
			log.Info("expired reports deleted", slog.Int("count", n))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
