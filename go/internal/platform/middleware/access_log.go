package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

// AccessLog logs one request_completed event per completed request and injects
// a request-scoped logger into the request context.
func AccessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := RequestIDFromContext(r.Context())
			state := stateFromContext(r.Context())
			start := time.Now()
			if state != nil && !state.start.IsZero() {
				start = state.start
			}

			ctx := logging.WithLogger(r.Context(), logger.With("req_id", requestID))
			r = r.WithContext(ctx)

			completed := false
			defer func() {
				if !completed {
					return
				}
				status := http.StatusOK
				if state != nil {
					if state.wroteHeader {
						status = state.status
					}
				}
				logger.Info("request_completed",
					"req_id", requestID,
					"method", r.Method,
					"path", r.URL.Path,
					"status", status,
					"duration_ms", time.Since(start).Milliseconds(),
				)
			}()

			next.ServeHTTP(w, r)
			completed = true
		})
	}
}
