package middleware

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

// ReadinessChecker reports whether current profile dependencies are ready.
type ReadinessChecker interface {
	Check(ctx context.Context) error
}

// ReadinessGate rejects non-probe requests with a unified 503 when the service
// is not ready, preventing business handlers from producing side effects.
func ReadinessGate(logger *slog.Logger, checker ReadinessChecker, timeout time.Duration) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if path == "/health" || path == "/ready" {
			c.Next()
			return
		}
		if checker != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
			err := checker.Check(ctx)
			cancel()
			if err != nil {
				requestID := RequestIDFromContext(c.Request.Context())
				logging.FromContextOrDefault(c.Request.Context(), logger).Warn("readiness_gate_rejected",
					"method", c.Request.Method,
					"path", path,
					"reason", err.Error(),
				)
				apperror.WriteHTTP(c.Writer, requestID, apperror.New(apperror.CodeServiceUnavailable))
				c.Abort()
				return
			}
		}
		c.Next()
	}
}
