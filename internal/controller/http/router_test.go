package http_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/analyzer"
	httpctrl "github.com/hardcheck-dev/hardcheck/internal/controller/http"
	"github.com/hardcheck-dev/hardcheck/internal/controller/http/pages"
	v1 "github.com/hardcheck-dev/hardcheck/internal/controller/http/v1"
	"github.com/hardcheck-dev/hardcheck/internal/kb"
	"github.com/hardcheck-dev/hardcheck/internal/repo/memory"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
)

func newServer(t *testing.T, mutate ...func(*httpctrl.Config)) *httptest.Server {
	t.Helper()
	reports := usecase.NewReportService(memory.New(), analyzer.New(), analyzer.Sample())
	cfg := httpctrl.Config{
		BaseURL:       "https://hc.example.com",
		MaxBodyBytes:  64 << 10,
		RatePerMinute: 600,
		Pages:         pages.Options{ReportTTL: 30 * 24 * time.Hour},
	}
	for _, m := range mutate {
		m(&cfg)
	}
	h, err := httpctrl.NewRouter(reports, kb.MustLoad(), slog.New(slog.NewTextHandler(io.Discard, nil)), cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func sampleJSON(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "analyzer", "sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// noRedirect returns redirects to the test instead of following them.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func get(t *testing.T, url string) (int, string, http.Header) {
	t.Helper()
	resp, err := noRedirect.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func TestAPICreateAndGet(t *testing.T) {
	srv := newServer(t)
	resp, err := http.Post(srv.URL+"/api/v1/reports", "application/json", bytes.NewReader(sampleJSON(t)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var created v1.CreateReportResponse
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated || created.Score != 33 || created.Findings != 6 {
		t.Fatalf("create: %d %+v", resp.StatusCode, created)
	}
	if created.URL != "https://hc.example.com/r/"+created.ID || resp.Header.Get("Location") != created.URL {
		t.Errorf("url %q location %q", created.URL, resp.Header.Get("Location"))
	}

	code, body, _ := get(t, srv.URL+"/api/v1/reports/"+created.ID)
	var got v1.ReportResponse
	if err := json.Unmarshal([]byte(body), &got); err != nil || code != http.StatusOK {
		t.Fatalf("get: %d %v", code, err)
	}
	if got.Analysis.Score != 33 || !bytes.Contains(got.Report, []byte("i7-13700K")) {
		t.Errorf("get returned %+v", got.Analysis)
	}

	code, body, _ = get(t, srv.URL+"/api/v1/reports/doesnotexist")
	if code != http.StatusNotFound || !strings.Contains(body, `"error"`) {
		t.Errorf("missing report: %d %s", code, body)
	}
}

func TestAPIErrors(t *testing.T) {
	srv := newServer(t, func(c *httpctrl.Config) { c.RatePerMinute = 4 }) // burst of 3
	post := func(body string) int {
		resp, err := http.Post(srv.URL+"/api/v1/reports", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post(`{"hello":"world"}`); code != http.StatusBadRequest {
		t.Errorf("invalid report: %d", code)
	}
	if code := post(`{"cpu":{"name":"x"},"pad":"` + strings.Repeat("a", 70<<10) + `"}`); code != http.StatusRequestEntityTooLarge {
		t.Errorf("large report: %d", code)
	}
	if code := post(`{}`); code != http.StatusBadRequest {
		t.Errorf("third request: %d", code)
	}
	if code := post(`{}`); code != http.StatusTooManyRequests {
		t.Errorf("rate limit: %d", code)
	}
}

func TestPages(t *testing.T) {
	srv := newServer(t)
	cases := []struct {
		path, want string
		code       int
	}{
		{"/", "irm https://hc.example.com/collect.ps1 | iex", 200},
		{"/sample", "Память работает на 2133 МТ/с вместо 3600", 200},
		{"/kb", "Где включается профиль памяти", 200},
		{"/kb/xmp", "XMP, EXPO и D.O.C.P.", 200},
		{"/kb/nope", "Такой страницы нет", 404},
		{"/privacy", "$HCServer = &#39;https://hc.example.com&#39;", 200},
		{"/r/doesnotexist", "Отчёт не найден", 404},
		{"/download/agent", "Агент для Windows на этом сервере не собран", 404},
		{"/no/such/page", "Такой страницы нет", 404},
		{"/healthz", "ok", 200},
	}
	for _, c := range cases {
		code, body, h := get(t, srv.URL+c.path)
		if code != c.code || !strings.Contains(body, c.want) {
			t.Errorf("GET %s: %d, want %d containing %q", c.path, code, c.code, c.want)
		}
		if !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("GET %s: no CSP", c.path)
		}
	}
}

func TestCollectScript(t *testing.T) {
	srv := newServer(t)
	code, body, h := get(t, srv.URL+"/collect.ps1")
	if code != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/plain") {
		t.Fatalf("collect.ps1: %d %s", code, h.Get("Content-Type"))
	}
	if !strings.Contains(body, "$HCServer = 'https://hc.example.com'") || !strings.Contains(body, "/api/v1/reports") {
		t.Error("served script does not upload to this server")
	}
}

func TestStaticAssets(t *testing.T) {
	srv := newServer(t)
	_, page, _ := get(t, srv.URL+"/")
	i := strings.Index(page, "/static/css/style.css?v=")
	if i < 0 {
		t.Fatal("stylesheet link with version not found")
	}
	link := page[i : i+strings.IndexByte(page[i:], '"')]
	code, css, h := get(t, srv.URL+link)
	if code != 200 || !strings.Contains(css, "--red") || !strings.Contains(h.Get("Cache-Control"), "immutable") {
		t.Errorf("static: %d cache %q", code, h.Get("Cache-Control"))
	}
}

func TestFormSubmit(t *testing.T) {
	srv := newServer(t)

	// Pasted text (urlencoded).
	resp, err := noRedirect.PostForm(srv.URL+"/reports", url.Values{"report": {"PS> " + string(sampleJSON(t))}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/r/") {
		t.Fatalf("paste: %d %q", resp.StatusCode, loc)
	}
	code, body, h := get(t, srv.URL+loc)
	if code != 200 || !strings.Contains(body, "Отчёт о проверке") || !strings.Contains(body, "https://hc.example.com"+loc) || h.Get("X-Robots-Tag") != "noindex" {
		t.Errorf("report page: %d", code)
	}
	if code, body, _ := get(t, srv.URL+loc+"/report.txt"); code != 200 || !strings.HasPrefix(body, "HardCheck: 33/100") {
		t.Errorf("report.txt: %d %q", code, body[:min(len(body), 40)])
	}
	if code, body, h := get(t, srv.URL+loc+"/report.json"); code != 200 || !strings.Contains(h.Get("Content-Disposition"), "attachment") || !strings.HasPrefix(body, "{") {
		t.Errorf("report.json: %d", code)
	}

	// Uploaded file (multipart).
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "hardcheck-report.json")
	_, _ = fw.Write(sampleJSON(t))
	_ = mw.WriteField("report", "")
	mw.Close()
	resp, err = noRedirect.Post(srv.URL+"/reports", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("file upload: %d", resp.StatusCode)
	}

	// Garbage is rejected with the form re-rendered.
	resp, err = noRedirect.PostForm(srv.URL+"/reports", url.Values{"report": {"not a report <script>"}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), "Это не похоже на отчёт") || strings.Contains(string(b), "<script>") {
		t.Errorf("garbage: %d", resp.StatusCode)
	}

	// Cross-site form posts are blocked.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/reports", strings.NewReader("report=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err = noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site: %d", resp.StatusCode)
	}
}

func TestAgentDownload(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, pages.AgentFile), []byte("MZ fake exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := newServer(t, func(c *httpctrl.Config) { c.Pages.DownloadsDir = dir })
	if _, page, _ := get(t, srv.URL+"/"); !strings.Contains(page, `href="/download/agent"`) {
		t.Error("index does not link the agent")
	}
	code, body, h := get(t, srv.URL+"/download/agent")
	if code != 200 || body != "MZ fake exe" || !strings.Contains(h.Get("Content-Disposition"), pages.AgentFile) {
		t.Errorf("download: %d %q", code, body)
	}
}
