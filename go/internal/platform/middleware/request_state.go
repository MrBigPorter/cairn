package middleware

import (
	"context"
	"net/http"
	"time"
)

type requestStateKey struct{}

type requestState struct {
	reqID       string
	start       time.Time
	status      int
	wroteHeader bool
	bytes       int64
}

func stateFromContext(ctx context.Context) *requestState {
	state, _ := ctx.Value(requestStateKey{}).(*requestState)
	return state
}

type responseRecorder struct {
	w     http.ResponseWriter
	state *requestState
}

func (r *responseRecorder) Header() http.Header {
	return r.w.Header()
}

func (r *responseRecorder) WriteHeader(statusCode int) {
	if r.state.wroteHeader {
		return
	}
	r.state.status = statusCode
	r.state.wroteHeader = true
	r.w.WriteHeader(statusCode)
}

func (r *responseRecorder) Write(p []byte) (int, error) {
	if !r.state.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.w.Write(p)
	r.state.bytes += int64(n)
	return n, err
}

// Unwrap allows http.ResponseController to reach the underlying writer.
func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.w
}
