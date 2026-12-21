// Package app composes the gateway process dependencies, HTTP server, and
// lifecycle.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/apps/gateway/router"
	identityhandler "github.com/MrBigPorter/cairn/go/internal/modules/identity/handler"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

// ServerOptions configures optional routes composed after the global middleware
// chain. Protected routes are always mounted behind ProtectedAuth.
type ServerOptions struct {
	TokenExchanger  identityhandler.TokenExchanger
	ProtectedAuth   gin.HandlerFunc
	ProtectedRoutes []func(*gin.RouterGroup)
}

// Server owns the gateway HTTP listener, rate limiter, and lifecycle.
type Server struct {
	cfg            config.Config
	logger         *slog.Logger
	httpServer     *http.Server
	handler        http.Handler
	rateLimiter    *middleware.RateLimiter
	closeResources func()
	closeOnce      sync.Once
}

// NewServer composes middleware, probe handlers, and HTTP server timeouts.
func NewServer(cfg config.Config, logger *slog.Logger, probe middleware.ReadinessChecker, closeResources func()) *Server {
	server, _ := NewServerWithOptions(cfg, logger, probe, closeResources, ServerOptions{})
	return server
}

// NewServerWithOptions composes the gateway server with optional token
// exchange and protected route groups.
func NewServerWithOptions(cfg config.Config, logger *slog.Logger, probe middleware.ReadinessChecker, closeResources func(), opts ServerOptions) (*Server, error) {
	if len(opts.ProtectedRoutes) > 0 && opts.ProtectedAuth == nil {
		return nil, errors.New("gateway: protected routes require authentication middleware")
	}
	if logger == nil {
		logger = slog.Default()
	}
	limiter, err := middleware.NewRateLimiter(cfg.HTTP.RateLimitRPS, cfg.HTTP.RateLimitBurst)
	if err != nil {
		return nil, err
	}
	engine, err := router.New(router.Options{
		Config:          cfg,
		Logger:          logger,
		Probe:           probe,
		RateLimiter:     limiter,
		TokenExchanger:  opts.TokenExchanger,
		ProtectedAuth:   opts.ProtectedAuth,
		ProtectedRoutes: opts.ProtectedRoutes,
	})
	if err != nil {
		limiter.Close()
		return nil, err
	}
	httpHandler := http.Handler(engine)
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
		rateLimiter:    limiter,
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

// closeResourcesOnce stops the rate limiter cleanup loop before releasing
// process resources such as database connections.
func (s *Server) closeResourcesOnce() {
	s.closeOnce.Do(func() {
		if s.rateLimiter != nil {
			s.rateLimiter.Close()
		}
		if s.closeResources != nil {
			s.closeResources()
		}
	})
}
