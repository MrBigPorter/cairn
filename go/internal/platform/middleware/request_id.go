package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/requestid"
)

const requestIDHeader = "X-Request-Id"

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

var fallbackRequestIDCounter atomic.Uint64

// RequestID preserves a valid client request ID or generates an 8-byte hex ID
// (16 characters), exposing it on the request context and response header.
func RequestID(c *gin.Context) {
	id := c.GetHeader(requestIDHeader)
	if !requestIDPattern.MatchString(id) {
		id = generateRequestID()
	}
	if state := stateFromContext(c.Request.Context()); state != nil {
		state.reqID = id
	}
	c.Header(requestIDHeader, id)
	ctx := requestid.WithContext(c.Request.Context(), id)
	c.Request = c.Request.WithContext(ctx)
	c.Next()
}

// WithRequestID stores a request ID in ctx and returns the derived context.
func WithRequestID(ctx context.Context, id string) context.Context {
	return requestid.WithContext(ctx, id)
}

// RequestIDFromContext returns the request ID stored in ctx, or empty string.
func RequestIDFromContext(ctx context.Context) string {
	return requestid.FromContext(ctx)
}

func generateRequestID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}
	return fmt.Sprintf("%016x", time.Now().UnixNano()^int64(fallbackRequestIDCounter.Add(1)))
}
