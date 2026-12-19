package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRealIPAndBaseURL(t *testing.T) {
	var gotIP, gotBase string
	h := Chain(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotIP, gotBase = ClientIPFrom(r.Context()), BaseURLFrom(r.Context())
	}), RealIP(true), BaseURL("", true))

	r := httptest.NewRequest(http.MethodGet, "http://internal:8080/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	r.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Forwarded-Host", "hc.example.com")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if gotIP != "203.0.113.7" || gotBase != "https://hc.example.com" {
		t.Errorf("behind proxy: ip %q base %q", gotIP, gotBase)
	}

	// Without trust the headers are ignored.
	h = Chain(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotIP, gotBase = ClientIPFrom(r.Context()), BaseURLFrom(r.Context())
	}), RealIP(false), BaseURL("", false))
	h.ServeHTTP(httptest.NewRecorder(), r)
	if gotIP != "10.0.0.1" || gotBase != "http://internal:8080" {
		t.Errorf("direct: ip %q base %q", gotIP, gotBase)
	}
}

func TestRecoverAndLogger(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	h := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }),
		RequestID, Logger(log), Recover(log))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/r/abcdef123456", nil))
	if rec.Code != http.StatusInternalServerError || rec.Header().Get("X-Request-ID") == "" {
		t.Fatalf("status %d", rec.Code)
	}
	out := buf.String()
	if !strings.Contains(out, "panic") || !strings.Contains(out, "path=/r/:id") || strings.Contains(out, "abcdef123456") {
		t.Errorf("log must contain the panic and a redacted path:\n%s", out)
	}
}

func TestSecureHeadersAndCrossSite(t *testing.T) {
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }),
		SecureHeaders, RejectCrossSite)
	r := httptest.NewRequest(http.MethodPost, "/reports", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "script-src 'self'") {
		t.Errorf("cross-site POST: %d", rec.Code)
	}
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusNoContent {
		t.Errorf("same-origin POST: %d", rec.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	l := NewRateLimiter(60) // 1 per second, burst 15
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	for i := 0; i < 15; i++ {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("request %d within burst was limited", i)
		}
	}
	ok, wait := l.Allow("a")
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("after burst: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("other clients must not be affected")
	}
	now = now.Add(2 * time.Second)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("tokens must refill over time")
	}
	if ok, _ := NewRateLimiter(0).Allow("x"); !ok {
		t.Fatal("perMinute 0 disables the limiter")
	}
}
