package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
)

// ReadinessChecker reports whether current profile dependencies are ready.
type ReadinessChecker interface {
	Check(ctx context.Context) error
}

// ReadinessGate rejects non-probe requests with a unified 503 when the service
// is not ready, preventing business handlers from producing side effects.
func ReadinessGate(logger *slog.Logger, checker ReadinessChecker, timeout time.Duration) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" || r.URL.Path == "/ready" {
				next.ServeHTTP(w, r)
				return
			}
			if checker != nil {
				ctx, cancel := context.WithTimeout(r.Context(), timeout)
				err := checker.Check(ctx)
				cancel()
				if err != nil {
					requestID := RequestIDFromContext(r.Context())
					logging.FromContextOrDefault(r.Context(), logger).Warn("readiness_gate_rejected",
						"method", r.Method,
						"path", r.URL.Path,
						"reason", err.Error(),
					)
					apperror.WriteHTTP(w, requestID, apperror.New(apperror.CodeServiceUnavailable))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
