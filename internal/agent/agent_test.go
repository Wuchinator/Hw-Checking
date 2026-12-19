package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const report = `{"v":1,"tool":"hardcheck-ps/1.1","cpu":{"name":"Intel(R) Core(TM) i5-12400F"}}`

// fakeScript pretends to be PowerShell: it checks the environment and writes the report.
func fakeScript(t *testing.T, payload string) func(context.Context, string, []string) error {
	return func(_ context.Context, script string, env []string) error {
		b, err := os.ReadFile(script)
		if err != nil {
			return err
		}
		if !bytes.HasPrefix(b, []byte("\xEF\xBB\xBF& {")) {
			t.Error("script must be written with a UTF-8 BOM")
		}
		out := ""
		vars := strings.Join(env, "\n")
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, "HC_OUT="); ok {
				out = v
			}
		}
		if out == "" || !strings.Contains(vars, "HC_NO_UPLOAD=1") {
			t.Errorf("agent must set HC_OUT and HC_NO_UPLOAD, got %q", vars)
		}
		return os.WriteFile(out, []byte(payload), 0o600)
	}
}

func newAgent(t *testing.T, server string) (*Agent, *bytes.Buffer, *[]string) {
	var out bytes.Buffer
	var calls []string
	a := New(server, &out)
	a.ReportDir = t.TempDir()
	a.RunScript = fakeScript(t, report)
	a.OpenURL = func(u string) error { calls = append(calls, "open "+u); return nil }
	a.ShowFile = func(p string) error { calls = append(calls, "show "+p); return nil }
	a.Now = func() time.Time { return time.Date(2026, 12, 18, 15, 30, 0, 0, time.UTC) }
	return a, &out, &calls
}

func TestExecuteUploadsAndOpens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/api/v1/reports" || r.Method != http.MethodPost || !bytes.Contains(b, []byte("i5-12400F")) {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"abc123def456","url":"https://hc.example.com/r/abc123def456","score":88,"verdict":"Есть что подкрутить"}`)
	}))
	defer srv.Close()

	a, out, calls := newAgent(t, srv.URL+"/")
	if err := a.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0] != "open https://hc.example.com/r/abc123def456" {
		t.Errorf("calls %v", *calls)
	}
	if !strings.Contains(out.String(), "88/100") {
		t.Errorf("output:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(a.ReportDir, "hardcheck-report-20261218-1530.json")); err != nil {
		t.Errorf("report copy not saved: %v", err)
	}
}

func TestExecuteFallsBackWhenServerFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":"internal error"}`)
	}))
	defer srv.Close()

	a, out, calls := newAgent(t, srv.URL)
	if err := a.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || !strings.HasPrefix((*calls)[0], "show ") {
		t.Errorf("expected the saved file to be shown, calls %v", *calls)
	}
	if !strings.Contains(out.String(), "сервер ответил 500: internal error") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestCollectRejectsBrokenReport(t *testing.T) {
	a, _, _ := newAgent(t, "http://unused")
	a.RunScript = fakeScript(t, "not json")
	if _, err := a.Collect(context.Background()); err == nil {
		t.Fatal("broken report accepted")
	}
	a.RunScript = func(context.Context, string, []string) error { return errors.New("powershell not found") }
	if _, err := a.Collect(context.Background()); err == nil || !strings.Contains(err.Error(), "powershell not found") {
		t.Fatalf("runner error lost: %v", err)
	}
}

func TestUploadErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"x"}`)
	}))
	defer srv.Close()
	if _, err := Upload(context.Background(), srv.Client(), srv.URL, []byte(report)); err == nil {
		t.Error("response without url accepted")
	}
	if _, err := Upload(context.Background(), srv.Client(), "http://127.0.0.1:1", []byte(report)); err == nil {
		t.Error("connection error not reported")
	}
}
