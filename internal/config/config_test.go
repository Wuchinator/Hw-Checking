package config

import (
	"strings"
	"testing"
	"time"
)

func lookup(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestDefaults(t *testing.T) {
	cfg, err := load(lookup(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.Addr != ":8080" || cfg.Storage.Driver != "fs" || cfg.Reports.TTL != 30*24*time.Hour || cfg.HTTP.RatePerMinute != 20 {
		t.Errorf("defaults: %+v", cfg)
	}
}

func TestOverrides(t *testing.T) {
	cfg, err := load(lookup(map[string]string{
		"HC_HTTP_ADDR":   "127.0.0.1:9000",
		"HC_BASE_URL":    "https://hc.example.com/",
		"HC_STORAGE":     "memory",
		"HC_REPORT_TTL":  "7d",
		"HC_TRUST_PROXY": "true",
		"HC_LOG_FORMAT":  "json",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.BaseURL != "https://hc.example.com" || !cfg.HTTP.TrustProxy || cfg.Reports.TTL != 7*24*time.Hour || cfg.Storage.Driver != "memory" {
		t.Errorf("overrides: %+v", cfg)
	}
}

func TestInvalid(t *testing.T) {
	_, err := load(lookup(map[string]string{
		"HC_BASE_URL":        "hc.example.com",
		"HC_STORAGE":         "postgres",
		"HC_RATE_PER_MINUTE": "many",
		"HC_REPORT_TTL":      "forever",
	}))
	if err == nil {
		t.Fatal("invalid config accepted")
	}
	for _, want := range []string{"HC_RATE_PER_MINUTE", "HC_REPORT_TTL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
	_, err = load(lookup(map[string]string{"HC_BASE_URL": "hc.example.com", "HC_STORAGE": "postgres"}))
	for _, want := range []string{"HC_BASE_URL", "HC_STORAGE"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}
