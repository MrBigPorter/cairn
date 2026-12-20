package gateway

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

type probeFunc func(ctx context.Context) error

func (f probeFunc) Check(ctx context.Context) error { return f(ctx) }

func testConfig() config.Config {
	return config.Config{
		AppEnv:      "test",
		ServiceName: "gateway",
		Version:     "0.1.0",
		LogLevel:    "debug",
		HTTP: config.HTTPConfig{
			Addr:              "127.0.0.1:0",
			ReadHeaderTimeout: 2 * time.Second,
			ReadTimeout:       4 * time.Second,
			WriteTimeout:      5 * time.Second,
			IdleTimeout:       8 * time.Second,
		},
		ReadinessTimeout: 2 * time.Second,
		ShutdownTimeout:  3 * time.Second,
	}
}

func testLogger(t *testing.T) *slog.Logger {
	t.Helper()
	logger, err := logging.New(logging.Options{
		Level:   "debug",
		Format:  "json",
		Service: "gateway",
		Output:  &bytes.Buffer{},
	})
	if err != nil {
		t.Fatalf("logging.New() error = %v", err)
	}
	return logger
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestNewServer_ConfiguresHTTPServerTimeouts(t *testing.T) {
	cfg := testConfig()
	srv := NewServer(cfg, testLogger(t), probeFunc(func(context.Context) error { return nil }), nil)

	if srv.httpServer.ReadHeaderTimeout != cfg.HTTP.ReadHeaderTimeout ||
		srv.httpServer.ReadTimeout != cfg.HTTP.ReadTimeout ||
		srv.httpServer.WriteTimeout != cfg.HTTP.WriteTimeout ||
		srv.httpServer.IdleTimeout != cfg.HTTP.IdleTimeout {
		t.Fatalf("http.Server timeouts = header:%v read:%v write:%v idle:%v",
			srv.httpServer.ReadHeaderTimeout, srv.httpServer.ReadTimeout,
			srv.httpServer.WriteTimeout, srv.httpServer.IdleTimeout)
	}
	if srv.httpServer.Handler == nil {
		t.Fatal("http.Server.Handler is nil")
	}
	if srv.Handler() == nil {
		t.Fatal("Server.Handler() is nil")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestServer_GracefulShutdownDrainsInflightRequest(t *testing.T) {
	probeStarted := make(chan struct{})
	release := make(chan struct{})
	probe := probeFunc(func(context.Context) error {
		close(probeStarted)
		<-release
		return nil
	})
	cfg := testConfig()
	cfg.HTTP.ReadTimeout = 5 * time.Second
	cfg.HTTP.WriteTimeout = 5 * time.Second
	cfg.ReadinessTimeout = 5 * time.Second
	cfg.ShutdownTimeout = 3 * time.Second

	var resourcesClosed atomic.Bool
	srv := NewServer(cfg, testLogger(t), probe, func() { resourcesClosed.Store(true) })

	shutdownStarted := make(chan struct{})
	srv.httpServer.RegisterOnShutdown(func() { close(shutdownStarted) })

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ctx, listener) }()

	client := &http.Client{Timeout: 5 * time.Second}
	respCh := make(chan *http.Response, 1)
	reqErrCh := make(chan error, 1)
	go func() {
		resp, err := client.Get("http://" + listener.Addr().String() + "/ready")
		if err != nil {
			reqErrCh <- err
			return
		}
		respCh <- resp
	}()

	select {
	case <-probeStarted:
	case err := <-reqErrCh:
		t.Fatalf("request failed before reaching handler: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for in-flight request")
	}

	cancel()
	select {
	case <-shutdownStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("Shutdown did not start after context cancellation")
	}

	select {
	case resp := <-respCh:
		_ = resp.Body.Close()
		t.Fatal("in-flight response completed before handler release; shutdown did not drain")
	default:
	}
	if resourcesClosed.Load() {
		t.Fatal("resources closed before in-flight request drained")
	}

	close(release)
	var resp *http.Response
	select {
	case resp = <-respCh:
	case err := <-reqErrCh:
		t.Fatalf("in-flight request failed during graceful shutdown: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight request did not complete")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	select {
	case err := <-serveErr:
		if err != nil {
			t.Fatalf("Serve() error = %v, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return after shutdown")
	}
	if !resourcesClosed.Load() {
		t.Fatal("resources were not closed after shutdown")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestServer_ShutdownTimeoutCancelsInflightRequests(t *testing.T) {
	probeStarted := make(chan struct{})
	probeCanceled := make(chan struct{})
	probe := probeFunc(func(ctx context.Context) error {
		close(probeStarted)
		<-ctx.Done()
		close(probeCanceled)
		return ctx.Err()
	})
	cfg := testConfig()
	cfg.HTTP.ReadTimeout = 5 * time.Second
	cfg.HTTP.WriteTimeout = 5 * time.Second
	cfg.ReadinessTimeout = 5 * time.Second
	cfg.ShutdownTimeout = 50 * time.Millisecond

	var resourcesClosed atomic.Bool
	srv := NewServer(cfg, testLogger(t), probe, func() { resourcesClosed.Store(true) })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ctx, listener) }()

	client := &http.Client{Timeout: 5 * time.Second}
	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := client.Get("http://" + listener.Addr().String() + "/ready")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	select {
	case <-probeStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for in-flight request")
	}
	cancel()

	select {
	case err := <-serveErr:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Serve() error = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return after shutdown timeout")
	}
	if !resourcesClosed.Load() {
		t.Fatal("resources were not closed after shutdown timeout")
	}
	select {
	case <-probeCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight handler context was not canceled on forced close")
	}
	select {
	case <-reqDone:
	case <-time.After(3 * time.Second):
		t.Fatal("client request did not finish after forced close")
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestListenAndServe_ClosesResourcesOnListenError(t *testing.T) {
	cfg := testConfig()
	cfg.HTTP.Addr = "invalid-address-without-port"
	var resourcesClosed atomic.Bool
	srv := NewServer(cfg, testLogger(t), probeFunc(func(context.Context) error { return nil }), func() {
		resourcesClosed.Store(true)
	})
	if err := srv.ListenAndServe(context.Background()); err == nil {
		t.Fatal("ListenAndServe() succeeded with invalid address")
	}
	if !resourcesClosed.Load() {
		t.Fatal("resources were not closed after listen failure")
	}
}
