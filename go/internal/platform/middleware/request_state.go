package middleware

import (
	"context"
	"time"
)

type requestStateKey struct{}

type requestState struct {
	reqID string
	start time.Time
}

func stateFromContext(ctx context.Context) *requestState {
	state, _ := ctx.Value(requestStateKey{}).(*requestState)
	return state
}
