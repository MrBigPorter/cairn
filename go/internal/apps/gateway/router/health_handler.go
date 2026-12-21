// Package router composes the gateway Gin engine, middleware chain, probes, and routes.
package router

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestid"
	"github.com/MrBigPorter/cairn/go/internal/platform/response"
)

// HealthHandler serves liveness and readiness probes.
type HealthHandler struct {
	serviceName      string
	version          string
	probe            middleware.ReadinessChecker
	readinessTimeout time.Duration
}

// NewHealthHandler constructs probe handlers for the gateway.
func NewHealthHandler(serviceName, version string, probe middleware.ReadinessChecker, readinessTimeout time.Duration) *HealthHandler {
	return &HealthHandler{
		serviceName:      serviceName,
		version:          version,
		probe:            probe,
		readinessTimeout: readinessTimeout,
	}
}

// Register registers GET /health and GET /ready on router. Unknown routes and
// methods are served by the engine's unified NoRoute/NoMethod handlers.
func (h *HealthHandler) Register(router gin.IRoutes) {
	router.GET("/health", h.handleHealth)
	router.GET("/ready", h.handleReady)
}

func (h *HealthHandler) handleHealth(c *gin.Context) {
	response.OK(c.Writer, map[string]string{
		"status":  "ok",
		"service": h.serviceName,
		"version": h.version,
	})
}

func (h *HealthHandler) handleReady(c *gin.Context) {
	requestID := requestid.FromContext(c.Request.Context())
	logger := logging.FromContext(c.Request.Context())

	var checkErr error
	if h.probe == nil {
		checkErr = context.Canceled
	} else {
		ctx, cancel := context.WithTimeout(c.Request.Context(), h.readinessTimeout)
		checkErr = h.probe.Check(ctx)
		if checkErr == nil && ctx.Err() != nil {
			checkErr = ctx.Err()
		}
		cancel()
	}
	if checkErr != nil {
		logger.Warn("readiness_check_failed",
			"error_code", string(apperror.CodeServiceUnavailable),
			"status", http.StatusServiceUnavailable,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error_type", "readiness_check_failed",
		)
		apperror.WriteHTTP(c.Writer, requestID, apperror.New(apperror.CodeServiceUnavailable).WithDetails(map[string]any{"status": "not_ready"}))
		return
	}
	response.OK(c.Writer, map[string]string{
		"status":  "ready",
		"service": h.serviceName,
		"version": h.version,
	})
}
