// Package v1 is the JSON API used by the collector script and the agent.
package v1

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/controller/http/middleware"
	"github.com/hardcheck-dev/hardcheck/internal/entity"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
)

// Handler serves /api/v1.
type Handler struct {
	reports      usecase.Reports
	log          *slog.Logger
	maxBodyBytes int64
}

// New creates the API handler.
func New(reports usecase.Reports, log *slog.Logger, maxBodyBytes int64) *Handler {
	return &Handler{reports: reports, log: log, maxBodyBytes: maxBodyBytes}
}

// Register mounts the routes. limit wraps endpoints that create data.
func (h *Handler) Register(mux *http.ServeMux, limit middleware.Middleware) {
	mux.Handle("POST /api/v1/reports", limit(http.HandlerFunc(h.createReport)))
	mux.HandleFunc("GET /api/v1/reports/{id}", h.getReport)
}

// CreateReportResponse is returned by POST /api/v1/reports.
type CreateReportResponse struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Score     int       `json:"score"`
	Verdict   string    `json:"verdict"`
	Findings  int       `json:"findings"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ReportResponse is returned by GET /api/v1/reports/{id}.
type ReportResponse struct {
	ID        string          `json:"id"`
	URL       string          `json:"url"`
	CreatedAt time.Time       `json:"created_at"`
	ExpiresAt time.Time       `json:"expires_at"`
	Report    json.RawMessage `json:"report"`
	Analysis  entity.Analysis `json:"analysis"`
}

// ErrorResponse is the body of every error.
type ErrorResponse struct {
	Error string `json:"error"`
}

func (h *Handler) createReport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "report is too large")
			return
		}
		writeError(w, http.StatusBadRequest, "cannot read request body")
		return
	}
	stored, analysis, err := h.reports.Submit(r.Context(), body)
	switch {
	case errors.Is(err, entity.ErrInvalidReport):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "submit report", slog.Any("error", err), slog.String("request_id", middleware.RequestIDFrom(r.Context())))
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	url := middleware.BaseURLFrom(r.Context()) + "/r/" + stored.ID
	w.Header().Set("Location", url)
	writeJSON(w, http.StatusCreated, CreateReportResponse{
		ID: stored.ID, URL: url, Score: analysis.Score, Verdict: analysis.Verdict,
		Findings: len(analysis.Findings), ExpiresAt: stored.ExpiresAt,
	})
}

func (h *Handler) getReport(w http.ResponseWriter, r *http.Request) {
	stored, analysis, err := h.reports.Get(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, entity.ErrNotFound):
		writeError(w, http.StatusNotFound, "report not found or expired")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "get report", slog.Any("error", err), slog.String("request_id", middleware.RequestIDFrom(r.Context())))
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, ReportResponse{
		ID: stored.ID, URL: middleware.BaseURLFrom(r.Context()) + "/r/" + stored.ID,
		CreatedAt: stored.CreatedAt, ExpiresAt: stored.ExpiresAt,
		Report: stored.Payload, Analysis: analysis,
	})
}

// TooManyRequests is the rate limiter response for API routes.
func TooManyRequests(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusTooManyRequests, "too many reports, try again later")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: msg})
}
