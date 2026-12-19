// Package httpserver wraps net/http.Server with sane timeouts and graceful shutdown.
package httpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// Server is an HTTP server that reports its terminal error on Notify.
type Server struct {
	srv             *http.Server
	notify          chan error
	shutdownTimeout time.Duration
}

// Option configures the server.
type Option func(*Server)

// Addr sets the listen address.
func Addr(addr string) Option { return func(s *Server) { s.srv.Addr = addr } }

// ReadTimeout sets the read timeout.
func ReadTimeout(d time.Duration) Option { return func(s *Server) { s.srv.ReadTimeout = d } }

// WriteTimeout sets the write timeout.
func WriteTimeout(d time.Duration) Option { return func(s *Server) { s.srv.WriteTimeout = d } }

// ShutdownTimeout sets how long Shutdown waits for active requests.
func ShutdownTimeout(d time.Duration) Option { return func(s *Server) { s.shutdownTimeout = d } }

// New creates a server; call Start to begin serving.
func New(handler http.Handler, opts ...Option) *Server {
	s := &Server{
		srv: &http.Server{
			Addr:              ":8080",
			Handler:           handler,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    64 << 10,
		},
		notify:          make(chan error, 1),
		shutdownTimeout: 10 * time.Second,
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Start listens on the configured address and serves in the background.
// It returns the listener address, useful when Addr is ":0".
func (s *Server) Start() (net.Addr, error) {
	ln, err := net.Listen("tcp", s.srv.Addr)
	if err != nil {
		return nil, err
	}
	go func() {
		err := s.srv.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		s.notify <- err
		close(s.notify)
	}()
	return ln.Addr(), nil
}

// Notify delivers the error that stopped the server (nil after Shutdown).
func (s *Server) Notify() <-chan error { return s.notify }

// Shutdown stops accepting connections and waits for active requests.
func (s *Server) Shutdown(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.shutdownTimeout)
	defer cancel()
	return s.srv.Shutdown(ctx)
}
