package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
)

const panicMarkerKey = "cairn.panic_recovered"

// Recovery wraps Gin handlers, captures panics, logs only a sanitized panic
// type, and returns a unified INTERNAL_ERROR response when no response started.
// It must be the outermost middleware so request state is always available.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		state := &requestState{start: time.Now()}
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), requestStateKey{}, state))

		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			status := http.StatusInternalServerError
			if c.Writer.Written() {
				status = c.Writer.Status()
			}
			c.Set(panicMarkerKey, true)
			logger.Error("panic_recovered",
				"req_id", state.reqID,
				"error_code", string(apperror.CodeInternalError),
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"status", status,
				"duration_ms", time.Since(state.start).Milliseconds(),
				"panic_type", fmt.Sprintf("%T", recovered),
				"error_type", "panic",
			)
			if !c.Writer.Written() {
				apperror.WriteHTTP(c.Writer, state.reqID, apperror.New(apperror.CodeInternalError))
			}
			c.Abort()
		}()

		c.Next()
	}
}
