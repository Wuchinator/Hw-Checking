// Command server runs the HardCheck web service.
//
//	hardcheck-server              start the server (configured by HC_* variables)
//	hardcheck-server healthcheck  exit 0 if the local server answers /healthz (for Docker)
//	hardcheck-server version      print the version
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hardcheck-dev/hardcheck/internal/app"
	"github.com/hardcheck-dev/hardcheck/internal/config"
	"github.com/hardcheck-dev/hardcheck/pkg/logger"
)

func main() { os.Exit(run()) }

func run() int {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		return 2
	}
	switch cmd {
	case "":
	case "version", "-version", "--version":
		fmt.Println(app.Version)
		return 0
	case "healthcheck":
		return healthcheck(cfg.HTTP.Addr)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q (use: healthcheck, version)\n", cmd)
		return 2
	}

	log := logger.New(os.Stderr, cfg.Log.Level, cfg.Log.Format)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, cfg, log); err != nil {
		log.Error("server failed", "error", err)
		return 1
	}
	return 0
}

// healthcheck probes the server on loopback; distroless images have no curl.
func healthcheck(addr string) int {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: status", resp.StatusCode)
		return 1
	}
	return 0
}
