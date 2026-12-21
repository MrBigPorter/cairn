// Package router composes the gateway Gin engine, the fixed global middleware
// chain, probe endpoints, and route groups.
package router

import (
	"errors"
	"log/slog"

	"github.com/gin-gonic/gin"

	identityhandler "github.com/MrBigPorter/cairn/go/internal/modules/identity/handler"
	"github.com/MrBigPorter/cairn/go/internal/platform/config"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

// Options configures the gateway router. RateLimiter is owned by the process
// app so its cleanup goroutine is closed during graceful shutdown.
type Options struct {
	Config          config.Config
	Logger          *slog.Logger
	Probe           middleware.ReadinessChecker
	RateLimiter     *middleware.RateLimiter
	TokenExchanger  identityhandler.TokenExchanger
	ProtectedAuth   gin.HandlerFunc
	ProtectedRoutes []func(*gin.RouterGroup)
}

// New builds the gateway Gin engine with the fixed middleware order:
// Recovery -> RequestID -> AccessLog -> CORS -> RateLimit -> Timeout ->
// BodyLimit -> ReadinessGate -> auth -> handler.
func New(opts Options) (*gin.Engine, error) {
	if len(opts.ProtectedRoutes) > 0 && opts.ProtectedAuth == nil {
		return nil, errors.New("gateway router: protected routes require authentication middleware")
	}
	if opts.RateLimiter == nil {
		return nil, errors.New("gateway router: rate limiter is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	engine := httpx.NewEngine()
	engine.Use(
		middleware.Recovery(logger),
		middleware.RequestID,
		middleware.AccessLog(logger),
		middleware.CORS(opts.Config.HTTP.CORSAllowedOrigins),
		middleware.RateLimit(opts.RateLimiter),
		middleware.Timeout(logger, opts.Config.HTTP.RequestTimeout),
		middleware.BodyLimit(opts.Config.HTTP.MaxBodyBytes),
		middleware.ReadinessGate(logger, opts.Probe, opts.Config.ReadinessTimeout),
	)
	NewHealthHandler(opts.Config.ServiceName, opts.Config.Version, opts.Probe, opts.Config.ReadinessTimeout).Register(engine)
	if opts.TokenExchanger != nil {
		identityhandler.NewTokenHandler(opts.TokenExchanger).Register(engine)
	}
	if len(opts.ProtectedRoutes) > 0 {
		protected := engine.Group("", opts.ProtectedAuth)
		for _, register := range opts.ProtectedRoutes {
			if register != nil {
				register(protected)
			}
		}
	}
	return engine, nil
}
