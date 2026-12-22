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

// Transactor owns database transaction boundaries for IM use cases. Services
// pass a callback that receives a context carrying the active transaction.
type Transactor interface {
	WithinTransaction(ctx context.Context, fn func(context.Context) error) error
}

// MessageIdempotencyInsert is the placeholder written before sequence
// allocation and message insertion.
type MessageIdempotencyInsert struct {
	AppID              string
	PrincipalID        string
	Operation          string
	IdempotencyKeyHash []byte
	RequestHash        []byte
	MessageID          string
	CreatedAt          time.Time
}

// MessageIdempotencyRecord is the stored idempotency mapping used to replay or
// reject a repeated request.
type MessageIdempotencyRecord struct {
	AppID              string
	PrincipalID        string
	Operation          string
	IdempotencyKeyHash []byte
	RequestHash        []byte
	MessageID          string
	CreatedAt          time.Time
}

// MessageInsert carries a fully validated immutable message to persist.
type MessageInsert struct {
	ID                  string
	AppID               string
	ConversationID      string
	Seq                 int64
	SenderParticipantID *string
	Type                MessageType
	Content             string
	Meta                []byte
	CreatedAt           time.Time
}

// MessageHistoryQuery selects one bounded, exclusive-cursor page of history.
// AfterSeq and BeforeSeq are mutually exclusive; Limit is 1..MaxHistoryLimit.
type MessageHistoryQuery struct {
	AppID          string
	ConversationID string
	AfterSeq       *int64
	BeforeSeq      *int64
	Limit          int
}

// MessageHistoryPage is an ascending history page with older/newer overflow
// relative to the cursor direction.
type MessageHistoryPage struct {
	Messages []Message
	HasMore  bool
}

// ConversationListQuery selects active conversations visible to a participant
// using a keyset cursor on (last_activity_at, conversation_id).
type ConversationListQuery struct {
	AppID                string
	ParticipantID        string
	BeforeActivityAt     *time.Time
	BeforeConversationID string
	Limit                int
}

// ConversationListItem pairs a conversation with its sequence summary.
type ConversationListItem struct {
	Conversation   Conversation
	LastSeq        int64
	LastActivityAt time.Time
}

// ConversationListPage is one keyset page of conversations.
type ConversationListPage struct {
	Items   []ConversationListItem
	HasMore bool
}

// LastMessageRef identifies the last message of a conversation by sequence.
type LastMessageRef struct {
	ConversationID string
	Seq            int64
}

// DirectConversationCreate carries a normalized DIRECT conversation pair where
// DirectAParticipantID < DirectBParticipantID.
type DirectConversationCreate struct {
	ID                     string
	AppID                  string
	DirectAParticipantID   string
	DirectBParticipantID   string
	CreatedByParticipantID string
	CreatedAt              time.Time
}

// ConversationCreate carries a validated general conversation creation
// request. MemberParticipantIDs is deduplicated by the repository and may
// include the creator.
type ConversationCreate struct {
	ID                     string
	AppID                  string
	Type                   ConversationType
	Name                   *string
	ExternalRef            *ExternalReference
	CreatedByParticipantID string
	MemberParticipantIDs   []string
	CreatedAt              time.Time
}

// MessageCommandRepository is the transactional write port used by the send
// use case.
type MessageCommandRepository interface {
	InsertIdempotency(ctx context.Context, input MessageIdempotencyInsert) (MessageIdempotencyRecord, bool, error)
	FindMessageByID(ctx context.Context, appID, messageID string) (Message, bool, error)
	AllocateSequence(ctx context.Context, appID, conversationID string, at time.Time) (int64, error)
	InsertMessage(ctx context.Context, input MessageInsert) (Message, error)
}

// MessageHistoryReader reads bounded message history pages.
type MessageHistoryReader interface {
	ListHistory(ctx context.Context, query MessageHistoryQuery) (MessageHistoryPage, error)
}

// MessageRepository is the complete IM message persistence port.
type MessageRepository interface {
	MessageCommandRepository
	MessageHistoryReader
}

// ParticipantReader reads IM participant projections for use cases such as
// DIRECT conversation target validation.
type ParticipantReader interface {
	FindParticipantByID(ctx context.Context, appID, participantID string) (ParticipantProjection, bool, error)
}

// ConversationQueryReader reads conversations, members, and last-message
// summaries.
type ConversationQueryReader interface {
	FindConversation(ctx context.Context, appID, conversationID string) (Conversation, bool, error)
	FindMember(ctx context.Context, appID, conversationID, participantID string) (ConversationMember, bool, error)
	ListConversations(ctx context.Context, query ConversationListQuery) (ConversationListPage, error)
	ListConversationMembers(ctx context.Context, appID, conversationID string) ([]ConversationMember, error)
	FindLastMessages(ctx context.Context, appID string, refs []LastMessageRef) (map[string]Message, error)
}

// ConversationCreator creates general conversations atomically.
type ConversationCreator interface {
	CreateConversation(ctx context.Context, input ConversationCreate) (Conversation, error)
}

// DirectConversationEnsurer gets or creates the single active DIRECT
// conversation for a normalized participant pair.
type DirectConversationEnsurer interface {
	EnsureDirectConversation(ctx context.Context, input DirectConversationCreate) (Conversation, error)
}

// ConversationRepository is the complete IM conversation persistence port.
type ConversationRepository interface {
	ConversationQueryReader
	ConversationCreator
	DirectConversationEnsurer
}
