// Package gateway composes the gateway HTTP server and lifecycle.
package gateway

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/gateway/handler"
	identityhandler "github.com/MrBigPorter/cairn/go/internal/gateway/handler/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

// ServerOptions configures optional routes composed after the global middleware
// chain. Protected routes are always mounted behind ProtectedAuth.
type ServerOptions struct {
	TokenExchanger  identityhandler.TokenExchanger
	ProtectedAuth   gin.HandlerFunc
	ProtectedRoutes []func(*gin.RouterGroup)
}

// Server owns the gateway HTTP listener and lifecycle.
type Server struct {
	cfg            config.Config
	logger         *slog.Logger
	httpServer     *http.Server
	handler        http.Handler
	closeResources func()
	closeOnce      sync.Once
}

// NewServer composes middleware, probe handlers, and HTTP server timeouts.
func NewServer(cfg config.Config, logger *slog.Logger, probe middleware.ReadinessChecker, closeResources func()) *Server {
	server, _ := NewServerWithOptions(cfg, logger, probe, closeResources, ServerOptions{})
	return server
}

// NewServerWithOptions composes the gateway server with optional token
// exchange and protected route groups. The global middleware chain (including
// the readiness gate) is registered once before any routes; protected routes
// are mounted behind opts.ProtectedAuth.
func NewServerWithOptions(cfg config.Config, logger *slog.Logger, probe middleware.ReadinessChecker, closeResources func(), opts ServerOptions) (*Server, error) {
	if len(opts.ProtectedRoutes) > 0 && opts.ProtectedAuth == nil {
		return nil, errors.New("gateway: protected routes require authentication middleware")
	}
	if logger == nil {
		logger = slog.Default()
	}
	router := httpx.NewEngine()
	router.Use(
		middleware.Recovery(logger),
		middleware.RequestID,
		middleware.AccessLog(logger),
		middleware.ReadinessGate(logger, probe, cfg.ReadinessTimeout),
	)
	handler.NewHealthHandler(cfg.ServiceName, cfg.Version, probe, cfg.ReadinessTimeout).Register(router)
	if opts.TokenExchanger != nil {
		identityhandler.NewTokenHandler(opts.TokenExchanger).Register(router)
	}
	if len(opts.ProtectedRoutes) > 0 {
		protected := router.Group("", opts.ProtectedAuth)
		for _, register := range opts.ProtectedRoutes {
			if register != nil {
				register(protected)
			}
		}
	}
	httpHandler := http.Handler(router)
	httpServer := &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           httpHandler,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	return &Server{
		cfg:            cfg,
		logger:         logger,
		httpServer:     httpServer,
		handler:        httpHandler,
		closeResources: closeResources,
	}, nil
}

// Handler returns the composed HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ListenAndServe listens on the configured address and serves until ctx is
// canceled or a listener error occurs.
func (s *Server) ListenAndServe(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.cfg.HTTP.Addr)
	if err != nil {
		s.closeResourcesOnce()
		return err
	}
	s.logger.Info("server_started",
		"addr", listener.Addr().String(),
		"version", s.cfg.Version,
	)
	return s.Serve(ctx, listener)
}

// Serve serves HTTP on listener and gracefully shuts down on ctx cancellation.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- s.httpServer.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		s.closeResourcesOnce()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	s.logger.Info("server_stopping")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout)
	defer cancel()
	if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
		s.logger.Error("graceful_shutdown_timeout", "reason", err.Error())
		_ = s.httpServer.Close()
		<-serveErr
		s.closeResourcesOnce()
		return err
	}
	s.closeResourcesOnce()
	err := <-serveErr
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) closeResourcesOnce() {
	if s.closeResources == nil {
		return
	}
	s.closeOnce.Do(s.closeResources)
}
