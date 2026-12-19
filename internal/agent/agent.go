// Package agent is the logic of the Windows agent (cmd/agent): run the
// collector script, upload the report and open it in the browser.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/collector"
	"github.com/hardcheck-dev/hardcheck/internal/entity"
)

// Agent runs one check. Function fields are replaced in tests.
type Agent struct {
	Server    string // HardCheck server, e.g. https://hardcheck.example.com
	Client    *http.Client
	Out       io.Writer
	ReportDir string // where a copy of the report is saved
	NoOpen    bool

	RunScript func(ctx context.Context, scriptPath string, env []string) error
	OpenURL   func(url string) error
	ShowFile  func(path string) error
	Now       func() time.Time
}

// New returns an agent with the platform defaults.
func New(server string, out io.Writer) *Agent {
	return &Agent{
		Server:    strings.TrimRight(server, "/"),
		Client:    &http.Client{Timeout: 30 * time.Second},
		Out:       out,
		ReportDir: defaultReportDir(),
		RunScript: runPowerShell,
		OpenURL:   openURL,
		ShowFile:  showFile,
		Now:       time.Now,
	}
}

// Result is what the server answers on upload.
type Result struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Score   int    `json:"score"`
	Verdict string `json:"verdict"`
}

// Execute collects, saves and uploads the report. If the upload fails, the
// report stays on disk and the user is told how to submit it by hand.
func (a *Agent) Execute(ctx context.Context) error {
	a.printf("HardCheck — проверка настроек ПК\nСобираю данные о железе, это 10–20 секунд...\n\n")
	payload, err := a.Collect(ctx)
	if err != nil {
		return err
	}
	saved, err := a.save(payload)
	if err != nil {
		return err
	}

	res, err := Upload(ctx, a.Client, a.Server, payload)
	if err != nil {
		a.printf("Не удалось отправить отчёт на %s: %v\n", a.Server, err)
		a.printf("Отчёт сохранён: %s\nОткрой сайт HardCheck и перетащи этот файл в поле на главной странице.\n", saved)
		if a.ShowFile != nil {
			_ = a.ShowFile(saved)
		}
		return nil
	}
	a.printf("Готово: %d/100 — %s\nОтчёт: %s\n", res.Score, res.Verdict, res.URL)
	if !a.NoOpen && a.OpenURL != nil {
		if err := a.OpenURL(res.URL); err != nil {
			a.printf("Открой ссылку в браузере вручную.\n")
		}
	}
	return nil
}

// Collect runs the embedded script and returns the validated JSON report.
func (a *Agent) Collect(ctx context.Context) ([]byte, error) {
	dir, err := os.MkdirTemp("", "hardcheck-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	script := filepath.Join(dir, "collect.ps1")
	// UTF-8 BOM: Windows PowerShell 5.1 reads BOM-less files as ANSI.
	if err := os.WriteFile(script, append([]byte("\xEF\xBB\xBF"), collector.Raw()...), 0o600); err != nil {
		return nil, err
	}
	out := filepath.Join(dir, "report.json")
	env := append(os.Environ(), "HC_OUT="+out, "HC_NO_UPLOAD=1", "HC_QUIET=1")
	if err := a.RunScript(ctx, script, env); err != nil {
		return nil, fmt.Errorf("сбор данных: %w", err)
	}
	payload, err := os.ReadFile(out) //nolint:gosec // our own temp file
	if err != nil {
		return nil, fmt.Errorf("скрипт не создал отчёт: %w", err)
	}
	_, compact, err := entity.ParseReport(payload)
	if err != nil {
		return nil, fmt.Errorf("отчёт повреждён: %w", err)
	}
	return compact, nil
}

func (a *Agent) save(payload []byte) (string, error) {
	name := "hardcheck-report-" + a.Now().Format("20060102-1504") + ".json"
	p := filepath.Join(a.ReportDir, name)
	if err := os.WriteFile(p, payload, 0o644); err != nil { //nolint:gosec // the user's own report, readable by them
		return "", fmt.Errorf("сохранить отчёт: %w", err)
	}
	return p, nil
}

func (a *Agent) printf(format string, args ...any) {
	if a.Out != nil {
		fmt.Fprintf(a.Out, format, args...)
	}
}

// Upload sends the report to the server's API.
func Upload(ctx context.Context, client *http.Client, server string, payload []byte) (Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(server, "/")+"/api/v1/reports", bytes.NewReader(payload))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "hardcheck-agent")
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Result{}, err
	}
	if resp.StatusCode != http.StatusCreated {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return Result{}, fmt.Errorf("сервер ответил %d: %s", resp.StatusCode, e.Error)
		}
		return Result{}, fmt.Errorf("сервер ответил %d", resp.StatusCode)
	}
	var res Result
	if err := json.Unmarshal(body, &res); err != nil {
		return Result{}, fmt.Errorf("непонятный ответ сервера: %w", err)
	}
	if res.URL == "" {
		return Result{}, errors.New("сервер не вернул ссылку на отчёт")
	}
	return res, nil
}

// defaultReportDir is next to the executable, or the working directory if
// that is not writable (e.g. the exe was run from Program Files).
func defaultReportDir() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if f, err := os.CreateTemp(dir, ".hc-write-test-*"); err == nil {
			name := f.Name()
			f.Close()
			os.Remove(name)
			return dir
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return os.TempDir()
}
