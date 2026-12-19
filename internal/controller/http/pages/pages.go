// Package pages serves the HTML frontend (server-rendered, works without JS).
package pages

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/analyzer"
	"github.com/hardcheck-dev/hardcheck/internal/collector"
	"github.com/hardcheck-dev/hardcheck/internal/controller/http/middleware"
	"github.com/hardcheck-dev/hardcheck/internal/entity"
	"github.com/hardcheck-dev/hardcheck/internal/kb"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
)

// AgentFile is the Windows agent binary name looked up in the downloads dir.
const AgentFile = "hardcheck-agent.exe"

// Options configures the pages handler.
type Options struct {
	MaxBodyBytes int64
	ReportTTL    time.Duration
	DownloadsDir string
}

// Handler serves the HTML pages.
type Handler struct {
	reports usecase.Reports
	kb      *kb.Base
	log     *slog.Logger
	view    *Renderer
	static  fs.FS
	opts    Options
}

// New creates the handler.
func New(reports usecase.Reports, base *kb.Base, log *slog.Logger, view *Renderer, static fs.FS, opts Options) *Handler {
	return &Handler{reports: reports, kb: base, log: log, view: view, static: static, opts: opts}
}

// Register mounts the routes. limit wraps endpoints that create data.
func (h *Handler) Register(mux *http.ServeMux, limit middleware.Middleware) {
	mux.HandleFunc("GET /{$}", h.index)
	mux.Handle("POST /reports", limit(middleware.RejectCrossSite(http.HandlerFunc(h.submit))))
	mux.HandleFunc("GET /r/{id}", h.report)
	mux.HandleFunc("GET /r/{id}/report.json", h.reportJSON)
	mux.HandleFunc("GET /r/{id}/report.txt", h.reportText)
	mux.HandleFunc("GET /sample", h.sample)
	mux.HandleFunc("GET /kb", h.knowledgeBase)
	mux.HandleFunc("GET /kb/{slug}", h.article)
	mux.HandleFunc("GET /privacy", h.privacy)
	mux.HandleFunc("GET /collect.ps1", h.script)
	mux.HandleFunc("GET /download/agent", h.agent)
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheForever(http.FileServerFS(h.static))))
	mux.HandleFunc("/", h.notFound)
}

type indexPage struct {
	Meta
	OneLiner string
	AgentURL string
	Card     ScoreCard
	Draft    string
	Error    string
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	h.renderIndex(w, r, http.StatusOK, "", "")
}

func (h *Handler) renderIndex(w http.ResponseWriter, r *http.Request, status int, draft, errMsg string) {
	_, sample := h.reports.Sample()
	agent := ""
	if h.agentPath() != "" {
		agent = "/download/agent"
	}
	h.render(w, r, status, "index", indexPage{
		Meta: Meta{
			Description: "Проверка настроек ПК: выключенный XMP, память в одном канале, монитор на 60 Гц, видеокарта в x4, старый микрокод Intel. С инструкциями для BIOS твоей платы.",
			Nav:         "check",
		},
		OneLiner: fmt.Sprintf("irm %s/collect.ps1 | iex", middleware.BaseURLFrom(r.Context())),
		AgentURL: agent,
		Card:     newScoreCard(sample, "Пример отчёта: вымышленный ПК", "/sample", "Открыть пример отчёта"),
		Draft:    draft,
		Error:    errMsg,
	})
}

// submit handles the paste/upload form.
func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	payload, err := h.readForm(w, r)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			h.renderIndex(w, r, http.StatusRequestEntityTooLarge, "", "Файл слишком большой — это точно отчёт HardCheck?")
			return
		}
		h.renderIndex(w, r, http.StatusBadRequest, "", "Не удалось прочитать форму. Попробуй ещё раз.")
		return
	}
	if len(strings.TrimSpace(string(payload))) == 0 {
		h.renderIndex(w, r, http.StatusBadRequest, "", "Вставь отчёт в поле или выбери файл hardcheck-report.json.")
		return
	}
	stored, _, err := h.reports.Submit(r.Context(), payload)
	switch {
	case errors.Is(err, entity.ErrInvalidReport):
		draft := ""
		if len(payload) <= 64<<10 {
			draft = string(payload)
		}
		h.renderIndex(w, r, http.StatusBadRequest, draft, "Это не похоже на отчёт HardCheck. Скопируй его из окна PowerShell целиком или выбери файл с рабочего стола.")
		return
	case err != nil:
		h.internalError(w, r, "submit report", err)
		return
	}
	http.Redirect(w, r, "/r/"+stored.ID, http.StatusSeeOther)
}

func (h *Handler) readForm(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	// Allow some multipart overhead on top of the report itself.
	r.Body = http.MaxBytesReader(w, r.Body, h.opts.MaxBodyBytes+32<<10)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(h.opts.MaxBodyBytes); err != nil {
			return nil, err
		}
		if f, _, err := r.FormFile("file"); err == nil {
			defer f.Close()
			b, err := io.ReadAll(http.MaxBytesReader(w, f, h.opts.MaxBodyBytes))
			if err != nil {
				return nil, err
			}
			if len(strings.TrimSpace(string(b))) > 0 {
				return b, nil
			}
		}
	} else if err := r.ParseForm(); err != nil {
		return nil, err
	}
	return []byte(r.FormValue("report")), nil
}

type reportPage struct {
	Meta
	Card    ScoreCard
	A       entity.Analysis
	ID      string
	URL     string
	Sample  bool
	Created time.Time
	Expires time.Time
	Plain   string
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	stored, a, ok := h.load(w, r)
	if !ok {
		return
	}
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Cache-Control", "no-store")
	h.render(w, r, http.StatusOK, "report", reportPage{
		Meta:    Meta{Title: "Отчёт " + a.Summary, NoIndex: true},
		Card:    newScoreCard(a, "Проверка от "+russianDate(stored.CreatedAt), "#findings", "К списку проблем"),
		A:       a,
		ID:      stored.ID,
		URL:     middleware.BaseURLFrom(r.Context()) + "/r/" + stored.ID,
		Created: stored.CreatedAt,
		Expires: stored.ExpiresAt,
		Plain:   a.Text(),
	})
}

func (h *Handler) sample(w http.ResponseWriter, r *http.Request) {
	_, a := h.reports.Sample()
	h.render(w, r, http.StatusOK, "report", reportPage{
		Meta:   Meta{Title: "Пример отчёта", Description: "Пример отчёта HardCheck для вымышленного игрового ПК.", Nav: "report"},
		Card:   newScoreCard(a, "Пример отчёта: вымышленный ПК", "#findings", "К списку проблем"),
		A:      a,
		URL:    middleware.BaseURLFrom(r.Context()) + "/sample",
		Sample: true,
		Plain:  a.Text(),
	})
}

func (h *Handler) reportJSON(w http.ResponseWriter, r *http.Request) {
	stored, _, ok := h.load(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="hardcheck-`+stored.ID+`.json"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(stored.Payload)
}

func (h *Handler) reportText(w http.ResponseWriter, r *http.Request) {
	_, a, ok := h.load(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, a.Text()+"\n")
}

func (h *Handler) load(w http.ResponseWriter, r *http.Request) (entity.StoredReport, entity.Analysis, bool) {
	stored, a, err := h.reports.Get(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, entity.ErrNotFound):
		h.errorPage(w, r, http.StatusNotFound, "Отчёт не найден. Возможно, ссылка неполная или срок хранения отчёта истёк — запусти проверку ещё раз.")
		return entity.StoredReport{}, entity.Analysis{}, false
	case err != nil:
		h.internalError(w, r, "get report", err)
		return entity.StoredReport{}, entity.Analysis{}, false
	}
	return stored, a, true
}

type kbPage struct {
	Meta
	Articles []kb.Article
	Guides   []analyzer.BIOSGuide
}

func (h *Handler) knowledgeBase(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, "kb", kbPage{
		Meta:     Meta{Title: "База знаний", Description: "Что такое XMP, двухканальный режим, PCIe x16, микрокод Intel и другие настройки, от которых зависит производительность ПК.", Nav: "kb"},
		Articles: h.kb.All(),
		Guides:   analyzer.BIOSGuides(),
	})
}

type articlePage struct {
	Meta
	Article  kb.Article
	Articles []kb.Article
}

func (h *Handler) article(w http.ResponseWriter, r *http.Request) {
	a, ok := h.kb.Get(r.PathValue("slug"))
	if !ok {
		h.notFound(w, r)
		return
	}
	desc := ""
	if len(a.Paragraphs) > 0 {
		desc = strings.ReplaceAll(a.Paragraphs[0], "`", "")
	}
	h.render(w, r, http.StatusOK, "article", articlePage{
		Meta:     Meta{Title: a.Title, Description: desc, Nav: "kb"},
		Article:  a,
		Articles: h.kb.All(),
	})
}

type privacyPage struct {
	Meta
	Script  string
	TTLDays int
}

func (h *Handler) privacy(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, "privacy", privacyPage{
		Meta:    Meta{Title: "Что собирает скрипт", Description: "Какие данные собирает скрипт HardCheck, какие не собирает и сколько хранится отчёт.", Nav: "privacy"},
		Script:  string(h.scriptFor(r)),
		TTLDays: int(h.opts.ReportTTL.Hours() / 24),
	})
}

func (h *Handler) scriptFor(r *http.Request) []byte {
	s, err := collector.ForServer(middleware.BaseURLFrom(r.Context()))
	if err != nil {
		return collector.Raw()
	}
	return s
}

// script serves the collector for `irm <server>/collect.ps1 | iex`.
func (h *Handler) script(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(h.scriptFor(r))
}

func (h *Handler) agentPath() string {
	if h.opts.DownloadsDir == "" {
		return ""
	}
	p := filepath.Join(h.opts.DownloadsDir, AgentFile)
	if info, err := os.Stat(p); err != nil || info.IsDir() {
		return ""
	}
	return p
}

func (h *Handler) agent(w http.ResponseWriter, r *http.Request) {
	p := h.agentPath()
	if p == "" {
		h.errorPage(w, r, http.StatusNotFound, "Агент для Windows на этом сервере не собран. Используй команду PowerShell с главной страницы — она делает то же самое.")
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+AgentFile+`"`)
	http.ServeFile(w, r, p)
}

type errorPage struct {
	Meta
	Code    int
	Message string
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	h.errorPage(w, r, http.StatusNotFound, "Такой страницы нет.")
}

func (h *Handler) errorPage(w http.ResponseWriter, r *http.Request, code int, msg string) {
	h.render(w, r, code, "error", errorPage{Meta: Meta{Title: http.StatusText(code), NoIndex: true}, Code: code, Message: msg})
}

func (h *Handler) internalError(w http.ResponseWriter, r *http.Request, what string, err error) {
	h.log.ErrorContext(r.Context(), what, slog.Any("error", err), slog.String("request_id", middleware.RequestIDFrom(r.Context())))
	h.errorPage(w, r, http.StatusInternalServerError, "Что-то сломалось на сервере. Попробуй ещё раз через минуту.")
}

// TooManyRequests is the rate limiter response for HTML routes.
func (h *Handler) TooManyRequests(w http.ResponseWriter, r *http.Request) {
	h.errorPage(w, r, http.StatusTooManyRequests, "Слишком много проверок подряд. Подожди минуту и попробуй снова.")
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, page string, data any) {
	if err := h.view.Render(w, status, page, data); err != nil {
		h.log.ErrorContext(r.Context(), "render page", slog.String("page", page), slog.Any("error", err))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}

// cacheForever is for /static/: URLs carry a content hash (?v=...).
func cacheForever(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		next.ServeHTTP(w, r)
	})
}
