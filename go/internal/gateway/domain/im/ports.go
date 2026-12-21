package im

import (
	"context"
	"time"
)

// Clock provides the current time to IM use cases so mute boundaries and
// timestamps are testable with a fake clock.
type Clock interface {
	Now() time.Time
}

// SystemClock is the production UTC clock.
type SystemClock struct{}

// Now returns the current UTC time.
func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}

// UUIDv7Generator produces server-side UUIDv7 identifiers for conversations
// and messages. Implementations belong to the composition adapter layer.
type UUIDv7Generator interface {
	NewUUIDv7() (string, error)
}

// SendPolicyInput carries the neutral identity and message routing context
// passed to the capability policy port.
type SendPolicyInput struct {
	AppID            string
	PrincipalID      string
	ParticipantID    string
	ConversationID   string
	ConversationType ConversationType
	MessageType      MessageType
}

// SendPolicy is the neutral B3 policy port. AuthorizeSend returns nil when the
// send is allowed, ErrForbidden for a policy denial, or another typed domain
// error for technical failures. B2 only defines this port; it does not
// implement a policy.
type SendPolicy interface {
	AuthorizeSend(ctx context.Context, input SendPolicyInput) error
}

// MessageCreatedEvent is the transaction-scoped event emitted after a message
// is inserted. In B2 the recorder is a no-op; B4 replaces it with a durable
// outbox writer in the same database transaction.
type MessageCreatedEvent struct {
	MessageID           string
	AppID               string
	ConversationID      string
	Seq                 int64
	SenderParticipantID *string
	Type                MessageType
	Content             string
	Meta                []byte
	CreatedAt           time.Time
}

// MessageEventRecorder records message creation inside the send transaction.
// Returning an error must roll back the message, sequence, and idempotency
// writes. B2 does not implement a durable outbox or in-memory emitter.
type MessageEventRecorder interface {
	RecordMessageCreated(ctx context.Context, event MessageCreatedEvent) error
}
