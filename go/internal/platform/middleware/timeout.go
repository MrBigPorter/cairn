package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestid"
)

// Timeout derives a request deadline so downstream database and HTTP calls are
// canceled when the route budget expires. A deadline that fires before any
// response is written produces a unified 504; client cancellation writes
// nothing.
func Timeout(logger *slog.Logger, timeout time.Duration) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)

		c.Next()

		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return
		}
		requestID := requestid.FromContext(ctx)
		status := http.StatusGatewayTimeout
		if c.Writer.Written() {
			status = c.Writer.Status()
		} else {
			logger.Error("request_timeout",
				"req_id", requestID,
				"error_code", string(apperror.CodeUpstreamTimeout),
				"status", status,
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"error_type", "deadline_exceeded",
			)
			apperror.WriteHTTP(c.Writer, requestID, apperror.New(apperror.CodeUpstreamTimeout))
			c.Abort()
			return
		}
		logger.Error("request_timeout",
			"req_id", requestID,
			"error_code", string(apperror.CodeUpstreamTimeout),
			"status", status,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error_type", "deadline_exceeded",
		)
	}
}
