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

// CapabilityPolicy is the runtime capability decision port. Authorize ensures
// the app baseline, atomically reads the current policy version, and evaluates
// the supplied context. Policy denials return Allowed=false with the evaluated
// version and a nil error; unregistered features are denied the same way.
// Technical failures (missing input context, corrupted snapshot, storage
// failure) return ErrServiceUnavailable. Implementations must not query
// conversation membership and must not cache across versions.
type CapabilityPolicy interface {
	Authorize(ctx context.Context, input CapabilityPolicyInput) (CapabilityPolicyDecision, error)
}

// CapabilityPolicyCurrent is the current persisted policy for one app.
type CapabilityPolicyCurrent struct {
	AppID        string
	Version      int64
	Snapshot     CapabilityPolicySnapshot
	SnapshotHash [32]byte
}

// CapabilityPolicyUpdateInput describes an administrator policy update. The
// principal identity, type, and scopes come from server-side authentication
// context only.
type CapabilityPolicyUpdateInput struct {
	AppID           string
	PrincipalID     string
	PrincipalType   ParticipantType
	Scopes          []string
	RequestID       string
	ExpectedVersion int64
	Snapshot        CapabilityPolicySnapshot
}

// CapabilityPolicyUpdateResult is the newly persisted policy version.
type CapabilityPolicyUpdateResult struct {
	Version      int64
	Snapshot     CapabilityPolicySnapshot
	SnapshotHash [32]byte
}

// CapabilityPolicyManager reads and updates versioned capability policies.
type CapabilityPolicyManager interface {
	GetCurrentPolicy(ctx context.Context, appID string) (CapabilityPolicyCurrent, error)
	UpdatePolicy(ctx context.Context, input CapabilityPolicyUpdateInput) (CapabilityPolicyUpdateResult, error)
}

// CapabilityPolicyVersionRecord is one immutable persisted policy version.
// CreatedByPrincipalID, CreatedByPrincipalType, and RequestID are all nil for
// the system-generated baseline version and all non-nil for operator updates.
type CapabilityPolicyVersionRecord struct {
	AppID                  string
	Version                int64
	Snapshot               CapabilityPolicySnapshot
	SnapshotHash           [32]byte
	CreatedByPrincipalID   *string
	CreatedByPrincipalType *ParticipantType
	RequestID              *string
	CreatedAt              time.Time
}

// CapabilityPolicyRepository persists immutable policy versions and the
// per-app current version pointer. Implementations run only against the IM
// module tables and use the transaction carried by ctx.
type CapabilityPolicyRepository interface {
	// CreateBaselineIfAbsent inserts the immutable version 0 and head pointer when
	// absent, converging safely under concurrent callers.
	CreateBaselineIfAbsent(ctx context.Context, appID string, snapshot CapabilityPolicySnapshot, hash [32]byte, createdAt time.Time) error
	// GetCurrentVersionForUpdate locks the app's head row and returns the current version.
	GetCurrentVersionForUpdate(ctx context.Context, appID string) (version int64, found bool, err error)
	// GetCurrentVersion atomically reads the head version and immutable snapshot
	// from the same version in one query.
	GetCurrentVersion(ctx context.Context, appID string) (CapabilityPolicyVersionRecord, bool, error)
	// CreateVersionAndUpdateHead inserts one immutable policy version and updates
	// the app's head row (current_version and updated_at) from expectedVersion. It
	// returns ErrConflict when current_version no longer equals expectedVersion.
	CreateVersionAndUpdateHead(ctx context.Context, record CapabilityPolicyVersionRecord, expectedVersion int64, updatedAt time.Time) error
}

// PolicyAuditEvent is the neutral policy change audit summary. It carries
// hashes and changed feature names only, never full snapshots, rule contents,
// secrets, or PII.
type PolicyAuditEvent struct {
	AppID                string
	ActorPrincipalID     string
	ActorPrincipalType   ParticipantType
	RequestID            string
	PreviousVersion      int64
	Version              int64
	PreviousSnapshotHash [32]byte
	SnapshotHash         [32]byte
	ChangedFeatures      []CapabilityFeature
	CreatedAt            time.Time
}

// PolicyAuditEventCreator appends a policy change audit event inside the caller's
// transaction. Returning an error must roll back the policy update.
type PolicyAuditEventCreator interface {
	CreatePolicyAuditEvent(ctx context.Context, event PolicyAuditEvent) error
}

// PolicyAdminInput carries the server-side identity context checked before a
// policy administration action.
type PolicyAdminInput struct {
	AppID         string
	PrincipalID   string
	PrincipalType ParticipantType
	Scopes        []string
}

// PolicyAdminAuthorizer decides whether the authenticated caller may manage
// capability policy. Implementations must deny by default and must not grant
// access based on OPERATOR principal type, environment variables, or request
// payload.
type PolicyAdminAuthorizer interface {
	AuthorizePolicyAdmin(ctx context.Context, input PolicyAdminInput) error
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
