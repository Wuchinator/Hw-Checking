// Package http wires the HTTP layer: routes, middleware, API and pages.
package http

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/hardcheck-dev/hardcheck/internal/controller/http/middleware"
	"github.com/hardcheck-dev/hardcheck/internal/controller/http/pages"
	v1 "github.com/hardcheck-dev/hardcheck/internal/controller/http/v1"
	"github.com/hardcheck-dev/hardcheck/internal/kb"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
	"github.com/hardcheck-dev/hardcheck/web"
)

// Config is what the HTTP layer needs from the app configuration.
type Config struct {
	BaseURL       string
	TrustProxy    bool
	MaxBodyBytes  int64
	RatePerMinute int
	Pages         pages.Options
}

// NewRouter builds the root handler.
func NewRouter(reports usecase.Reports, base *kb.Base, log *slog.Logger, cfg Config) (http.Handler, error) {
	view, err := pages.NewRenderer(web.Templates(), web.Static())
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	limiter := middleware.NewRateLimiter(cfg.RatePerMinute)

	api := v1.New(reports, log, cfg.MaxBodyBytes)
	api.Register(mux, limiter.Limit(http.HandlerFunc(v1.TooManyRequests)))

	cfg.Pages.MaxBodyBytes = cfg.MaxBodyBytes
	site := pages.New(reports, base, log, view, web.Static(), cfg.Pages)
	site.Register(mux, limiter.Limit(http.HandlerFunc(site.TooManyRequests)))

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok\n")
	})

	return middleware.Chain(mux,
		middleware.RequestID,
		middleware.RealIP(cfg.TrustProxy),
		middleware.Logger(log),
		middleware.Recover(log),
		middleware.SecureHeaders,
		middleware.BaseURL(cfg.BaseURL, cfg.TrustProxy),
	), nil
}
