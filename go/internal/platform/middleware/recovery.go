package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
)

// Recovery wraps an http.Handler, captures panics, logs only a sanitized panic
// type, and returns a unified INTERNAL_ERROR response when no response started.
// It must be the outermost middleware so request state is always available.
func Recovery(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			state := &requestState{start: time.Now()}
			recorder := &responseRecorder{w: w, state: state}
			r = r.WithContext(context.WithValue(r.Context(), requestStateKey{}, state))

			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}
				status := http.StatusInternalServerError
				if state.wroteHeader {
					status = state.status
				}
				logger.Error("panic_recovered",
					"req_id", state.reqID,
					"method", r.Method,
					"path", r.URL.Path,
					"status", status,
					"duration_ms", time.Since(state.start).Milliseconds(),
					"panic_type", fmt.Sprintf("%T", recovered),
				)
				if !state.wroteHeader {
					apperror.WriteHTTP(recorder, state.reqID, apperror.New(apperror.CodeInternalError))
				}
			}()

			next.ServeHTTP(recorder, r)
		})
	}
}
