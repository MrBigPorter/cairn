package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestid"
)

// AccessLog logs one request_completed event per completed request and injects
// a request-scoped logger into the request context.
func AccessLog(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		requestID := requestid.FromContext(c.Request.Context())
		start := time.Now()
		if state := stateFromContext(c.Request.Context()); state != nil && !state.start.IsZero() {
			start = state.start
		}

		ctx := logging.WithLogger(c.Request.Context(), logger.With("req_id", requestID))
		c.Request = c.Request.WithContext(ctx)

		completed := false
		defer func() {
			if !completed {
				return
			}
			status := c.Writer.Status()
			logger.Info("request_completed",
				"req_id", requestID,
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"status", status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}()

		c.Next()
		completed = true
	}
}
