// Package config reads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the server configuration.
type Config struct {
	HTTP      HTTP
	Storage   Storage
	Reports   Reports
	Log       Log
	Downloads string // directory with hardcheck-agent.exe; empty disables the download
}

// HTTP settings.
type HTTP struct {
	Addr            string        // HC_HTTP_ADDR
	BaseURL         string        // HC_BASE_URL: public URL, used in links and in the served script
	TrustProxy      bool          // HC_TRUST_PROXY: take client IP and scheme from X-Forwarded-* headers
	ReadTimeout     time.Duration // HC_HTTP_READ_TIMEOUT
	WriteTimeout    time.Duration // HC_HTTP_WRITE_TIMEOUT
	ShutdownTimeout time.Duration // HC_HTTP_SHUTDOWN_TIMEOUT
	MaxBodyBytes    int64         // HC_MAX_BODY_BYTES
	RatePerMinute   int           // HC_RATE_PER_MINUTE: report submissions per client IP
}

// Storage settings.
type Storage struct {
	Driver string // HC_STORAGE: "fs" or "memory"
	Dir    string // HC_DATA_DIR
}

// Reports settings.
type Reports struct {
	TTL             time.Duration // HC_REPORT_TTL
	CleanupInterval time.Duration // HC_CLEANUP_INTERVAL
}

// Log settings.
type Log struct {
	Level  string // HC_LOG_LEVEL: debug, info, warn, error
	Format string // HC_LOG_FORMAT: text or json
}

// Load reads the configuration from the environment.
func Load() (Config, error) { return load(os.LookupEnv) }

func load(lookup func(string) (string, bool)) (Config, error) {
	e := env{lookup: lookup}
	cfg := Config{
		HTTP: HTTP{
			Addr:            e.str("HC_HTTP_ADDR", ":8080"),
			BaseURL:         strings.TrimRight(e.str("HC_BASE_URL", ""), "/"),
			TrustProxy:      e.bool("HC_TRUST_PROXY", false),
			ReadTimeout:     e.dur("HC_HTTP_READ_TIMEOUT", 10*time.Second),
			WriteTimeout:    e.dur("HC_HTTP_WRITE_TIMEOUT", 15*time.Second),
			ShutdownTimeout: e.dur("HC_HTTP_SHUTDOWN_TIMEOUT", 10*time.Second),
			MaxBodyBytes:    int64(e.int("HC_MAX_BODY_BYTES", 512<<10)),
			RatePerMinute:   e.int("HC_RATE_PER_MINUTE", 20),
		},
		Storage: Storage{
			Driver: e.str("HC_STORAGE", "fs"),
			Dir:    e.str("HC_DATA_DIR", "./data"),
		},
		Reports: Reports{
			TTL:             e.dur("HC_REPORT_TTL", 30*24*time.Hour),
			CleanupInterval: e.dur("HC_CLEANUP_INTERVAL", time.Hour),
		},
		Log: Log{
			Level:  e.str("HC_LOG_LEVEL", "info"),
			Format: e.str("HC_LOG_FORMAT", "text"),
		},
		Downloads: e.str("HC_DOWNLOADS_DIR", ""),
	}
	if len(e.errs) > 0 {
		return Config{}, errors.Join(e.errs...)
	}
	return cfg, cfg.validate()
}

func (c Config) validate() error {
	var errs []error
	if c.HTTP.BaseURL != "" {
		u, err := url.Parse(c.HTTP.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, fmt.Errorf("HC_BASE_URL must be an absolute http(s) URL, got %q", c.HTTP.BaseURL))
		}
	}
	switch c.Storage.Driver {
	case "fs":
		if c.Storage.Dir == "" {
			errs = append(errs, errors.New("HC_DATA_DIR is required for HC_STORAGE=fs"))
		}
	case "memory":
	default:
		errs = append(errs, fmt.Errorf("HC_STORAGE must be fs or memory, got %q", c.Storage.Driver))
	}
	if c.Reports.TTL < time.Minute {
		errs = append(errs, errors.New("HC_REPORT_TTL must be at least 1m"))
	}
	if c.HTTP.MaxBodyBytes < 1024 {
		errs = append(errs, errors.New("HC_MAX_BODY_BYTES must be at least 1024"))
	}
	if c.HTTP.RatePerMinute < 0 {
		errs = append(errs, errors.New("HC_RATE_PER_MINUTE must not be negative"))
	}
	return errors.Join(errs...)
}

type env struct {
	lookup func(string) (string, bool)
	errs   []error
}

func (e *env) str(key, def string) string {
	if v, ok := e.lookup(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func (e *env) int(key string, def int) int {
	v := e.str(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("%s: not an integer: %q", key, v))
		return def
	}
	return n
}

func (e *env) bool(key string, def bool) bool {
	v := e.str(key, "")
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("%s: not a boolean: %q", key, v))
		return def
	}
	return b
}

func (e *env) dur(key string, def time.Duration) time.Duration {
	v := e.str(key, "")
	if v == "" {
		return def
	}
	// Allow days for TTLs: "30d".
	if strings.HasSuffix(v, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(v, "d")); err == nil {
			return time.Duration(n) * 24 * time.Hour
		}
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("%s: not a duration: %q", key, v))
		return def
	}
	return d
}
