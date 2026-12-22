package im

import (
	"context"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// NoopMessageEventRecorder is the B2 MessageEventRecorder that discards events
// without spawning goroutines or retaining in-memory state. B4 replaces it
// with a durable outbox writer in the same database transaction.
type NoopMessageEventRecorder struct{}

var _ imdomain.MessageEventRecorder = NoopMessageEventRecorder{}

// RecordMessageCreated discards the event and always succeeds.
func (NoopMessageEventRecorder) RecordMessageCreated(_ context.Context, _ imdomain.MessageCreatedEvent) error {
	return nil
}
