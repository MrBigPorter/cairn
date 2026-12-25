package im

import (
	"context"
	"strings"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// GetOrCreateDirectConversationInput carries an authenticated DIRECT
// conversation request. ParticipantID is the current user's participant and
// TargetParticipantID is the peer to resolve or create the conversation with.
type GetOrCreateDirectConversationInput struct {
	AppID               string
	PrincipalID         string
	ParticipantID       string
	PrincipalType       imdomain.ParticipantType
	TargetParticipantID string
}

// CreateConversationInput carries an authenticated general conversation
// creation request. ParticipantID is the current user and becomes the
// conversation creator.
type CreateConversationInput struct {
	AppID                string
	PrincipalID          string
	ParticipantID        string
	PrincipalType        imdomain.ParticipantType
	Type                 imdomain.ConversationType
	Name                 *string
	ExternalRef          *imdomain.ExternalReference
	MemberParticipantIDs []string
}

// GetConversationInput carries an authenticated conversation detail request.
type GetConversationInput struct {
	AppID          string
	ConversationID string
	ParticipantID  string
}

// GetConversationResult is a visible conversation with the caller's membership
// and the full member list.
type GetConversationResult struct {
	Conversation imdomain.Conversation
	Member       imdomain.ConversationMember
	Members      []imdomain.ConversationMember
}

// ListConversationsInput carries an authenticated conversation list request.
// BeforeActivityAt and BeforeConversationID form an optional keyset cursor and
// must be provided together.
type ListConversationsInput struct {
	AppID                string
	ParticipantID        string
	BeforeActivityAt     *time.Time
	BeforeConversationID string
	Limit                int
}

// ConversationSummary is one visible conversation with its derived last message
// and activity fields. It intentionally has no unread counter or snapshot.
type ConversationSummary struct {
	Conversation   imdomain.Conversation
	LastSeq        int64
	LastActivityAt time.Time
	LastMessage    *imdomain.Message
}

// ListConversationsResult is one keyset page of visible conversations.
type ListConversationsResult struct {
	Items   []ConversationSummary
	HasMore bool
}

// ConversationService owns the IM conversation use cases.
type ConversationService struct {
	participants  imdomain.ParticipantReader
	conversations imdomain.DirectConversationEnsurer
	creator       imdomain.ConversationCreator
	queries       imdomain.ConversationQueryReader
	transactor    imdomain.Transactor
	policy        imdomain.CapabilityPolicy
	clock         imdomain.Clock
	ids           imdomain.UUIDv7Generator
}

// NewConversationService constructs the conversation service from its domain
// ports.
func NewConversationService(
	participants imdomain.ParticipantReader,
	conversations imdomain.DirectConversationEnsurer,
	creator imdomain.ConversationCreator,
	queries imdomain.ConversationQueryReader,
	transactor imdomain.Transactor,
	policy imdomain.CapabilityPolicy,
	clock imdomain.Clock,
	ids imdomain.UUIDv7Generator,
) *ConversationService {
	return &ConversationService{
		participants:  participants,
		conversations: conversations,
		creator:       creator,
		queries:       queries,
		transactor:    transactor,
		policy:        policy,
		clock:         clock,
		ids:           ids,
	}
}

// GetOrCreateDirectConversation validates the target participant, normalizes
// the participant pair, and returns the single ACTIVE DIRECT conversation for
// the pair.
func (s *ConversationService) GetOrCreateDirectConversation(ctx context.Context, input GetOrCreateDirectConversationInput) (imdomain.Conversation, error) {
	// 1. Reject self-chat and validate the target participant is in the same
	target, found, err := s.participants.FindParticipantByID(ctx, input.AppID, input.TargetParticipantID)
	if err != nil {
		return imdomain.Conversation{}, err
	}
	//  Validate the target participant is in the same app and ACTIVE.
	if !found || !strings.EqualFold(target.AppID, input.AppID) || !target.Status.Active() {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}
	//Normalize the participant pair so DirectAParticipantID < DirectBParticipantID.
	callerID := strings.ToLower(input.ParticipantID)
	targetID := strings.ToLower(target.ID)
	if callerID == targetID {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}
	a, b := callerID, targetID
	if a > b {
		a, b = b, a
	}
	// 3. Generate the conversation UUIDv7 and capture now from Clock.
	conversationID, err := s.ids.NewUUIDv7()
	if err != nil {
		return imdomain.Conversation{}, err
	}
	now := s.clock.Now()
	var conversation imdomain.Conversation
	err = s.transactor.WithinTransaction(ctx, func(txtx context.Context) error {
		decision, authorizeErr := s.policy.Authorize(txtx, imdomain.CapabilityPolicyInput{
			AppID:            input.AppID,
			PrincipalID:      input.PrincipalID,
			ParticipantID:    input.ParticipantID,
			PrincipalType:    input.PrincipalType,
			ConversationRole: "",
			ConversationType: imdomain.ConversationTypeDirect,
			Feature:          imdomain.CapabilityFeatureConversationCreate,
		})
		if authorizeErr != nil {
			return authorizeErr
		}
		if !decision.Allowed {
			return imdomain.ErrForbidden
		}
		// 4. Call DirectConversationEnsurer.EnsureDirectConversation with txCtx
		var ensureErr error
		conversation, ensureErr = s.conversations.EnsureDirectConversation(txtx, imdomain.DirectConversationCreate{
			ID:                     conversationID,
			AppID:                  input.AppID,
			DirectAParticipantID:   a,
			DirectBParticipantID:   b,
			CreatedByParticipantID: callerID,
			CreatedAt:              now,
		})
		return ensureErr
	})
	if err != nil {
		return imdomain.Conversation{}, err
	}
	return conversation, nil

}

// CreateConversation creates a GROUP, SUPPORT, or BUSINESS conversation with
// the caller and the requested initial members.
func (s *ConversationService) CreateConversation(ctx context.Context, input CreateConversationInput) (imdomain.Conversation, error) {
	// 1. Validate that input.Type allows general creation (GROUP/SUPPORT/BUSINESS).
	if !input.Type.AllowsGeneralCreation() {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}
	// 2. Validate the optional name and the type/external reference pairing.
	if input.Name != nil && !imdomain.ValidConversationName(*input.Name) {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}
	if err := imdomain.ValidateConversationExternalReference(input.Type, input.ExternalRef); err != nil {
		return imdomain.Conversation{}, err
	}
	// 3. Validate and deduplicate initial members, including the creator, and enforce imdomain.MaxInitialMembers.
	members, ok := normalizeInitialMembers(input.ParticipantID, input.MemberParticipantIDs)
	if !ok {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}
	// 4. Generate the conversation UUIDv7 and capture now from Clock before the transaction.
	conversationID, err := s.ids.NewUUIDv7()
	if err != nil {
		return imdomain.Conversation{}, err
	}
	now := s.clock.Now()
	// 5. Run s.creator.CreateConversation inside s.transactor.WithinTransaction
	//    with imdomain.ConversationCreate.
	var conversation imdomain.Conversation
	err = s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		decision, authorizeErr := s.policy.Authorize(txCtx, imdomain.CapabilityPolicyInput{
			AppID:            input.AppID,
			PrincipalID:      input.PrincipalID,
			ParticipantID:    input.ParticipantID,
			PrincipalType:    input.PrincipalType,
			ConversationRole: "",
			ConversationType: input.Type,
			Feature:          imdomain.CapabilityFeatureConversationCreate,
		})
		if authorizeErr != nil {
			return authorizeErr
		}
		if !decision.Allowed {
			return imdomain.ErrForbidden
		}
		var createErr error
		conversation, createErr = s.creator.CreateConversation(txCtx, imdomain.ConversationCreate{
			ID:                     conversationID,
			AppID:                  input.AppID,
			Type:                   input.Type,
			Name:                   input.Name,
			ExternalRef:            input.ExternalRef,
			CreatedByParticipantID: strings.ToLower(input.ParticipantID),
			MemberParticipantIDs:   members,
			CreatedAt:              now,
		})
		return createErr
	})
	if err != nil {
		return imdomain.Conversation{}, err
	}
	// 6. Return the created conversation.
	return conversation, nil
}

// GetConversation returns a conversation detail to an active member. Unknown,
// archived, and non-member requests all fold to ErrNotFound.
func (s *ConversationService) GetConversation(ctx context.Context, input GetConversationInput) (GetConversationResult, error) {
	// 1. Find the conversation by app and conversation ID; fold missing or
	//    non-ACTIVE conversations to ErrNotFound.
	conversation, found, err := s.queries.FindConversation(ctx, input.AppID, input.ConversationID)
	if err != nil {
		return GetConversationResult{}, err
	}
	if !found {
		return GetConversationResult{}, imdomain.ErrNotFound
	}
	if conversation.Status != imdomain.ConversationStatusActive {
		return GetConversationResult{}, imdomain.ErrNotFound
	}
	// 2. Find the caller's membership; fold a non-member to ErrNotFound.
	member, found, err := s.queries.FindMember(ctx, input.AppID, input.ConversationID, input.ParticipantID)
	if err != nil {
		return GetConversationResult{}, err
	}
	if !found {
		return GetConversationResult{}, imdomain.ErrNotFound
	}
	// 3. List members for role and muted_until details.
	members, err := s.queries.ListConversationMembers(ctx, input.AppID, input.ConversationID)
	if err != nil {
		return GetConversationResult{}, err
	}
	// 4. Return the conversation, caller membership, and member list.
	return GetConversationResult{
		Conversation: conversation,
		Members:      members,
		Member:       member,
	}, nil
}

// ListConversations returns one keyset page of the caller's visible
// conversations with last messages fetched in a single batch.
func (s *ConversationService) ListConversations(ctx context.Context, input ListConversationsInput) (ListConversationsResult, error) {
	// 1. Validate the keyset cursor: BeforeActivityAt and BeforeConversationID
	//    must be both set or both empty.
	hasActivity := input.BeforeActivityAt != nil
	hasConversationID := input.BeforeConversationID != ""
	if hasActivity != hasConversationID {
		return ListConversationsResult{}, imdomain.ErrInvalidRequest
	}
	// 2. Apply the default limit and enforce MinConversationListLimit through
	//    MaxConversationListLimit.
	limit := input.Limit
	if limit == 0 {
		limit = imdomain.DefaultConversationListLimit
	}
	if limit < imdomain.MinConversationListLimit || limit > imdomain.MaxConversationListLimit {
		return ListConversationsResult{}, imdomain.ErrInvalidRequest
	}
	// 3. Call queries.ListConversations and preserve its order and HasMore.
	page, err := s.queries.ListConversations(ctx, imdomain.ConversationListQuery{
		AppID:                input.AppID,
		ParticipantID:        input.ParticipantID,
		BeforeActivityAt:     input.BeforeActivityAt,
		BeforeConversationID: input.BeforeConversationID,
		Limit:                limit,
	})
	if err != nil {
		return ListConversationsResult{}, err
	}
	// 4. Batch queries.FindLastMessages for items with LastSeq > 0.
	refs := make([]imdomain.LastMessageRef, 0, len(page.Items))
	for _, item := range page.Items {
		if item.LastSeq > 0 {
			refs = append(refs, imdomain.LastMessageRef{
				ConversationID: item.Conversation.ID,
				Seq:            item.LastSeq,
			})
		}
	}
	lastMessages := make(map[string]imdomain.Message)
	if len(refs) > 0 {
		var err error
		lastMessages, err = s.queries.FindLastMessages(ctx, input.AppID, refs)
		if err != nil {
			return ListConversationsResult{}, err
		}
	}

	items := make([]ConversationSummary, 0, len(page.Items))
	for _, item := range page.Items {
		summary := ConversationSummary{
			Conversation:   item.Conversation,
			LastSeq:        item.LastSeq,
			LastActivityAt: item.LastActivityAt,
		}
		if message, ok := lastMessages[item.Conversation.ID]; ok {
			summary.LastMessage = &message
		}
		items = append(items, summary)
	}
	// 5. Assemble summaries without unread counters or snapshots.
	return ListConversationsResult{
		Items:   items,
		HasMore: page.HasMore,
	}, nil
}

// normalizeInitialMembers returns the deduplicated initial member list,
// including the creator, or false when it is invalid or exceeds the limit.
func normalizeInitialMembers(creatorID string, requested []string) ([]string, bool) {
	seen := make(map[string]struct{}, len(requested)+1)
	members := make([]string, 0, len(requested)+1)

	addMember := func(raw string) bool {
		normalized := strings.ToLower(raw)
		if normalized == "" {
			return false
		}
		if _, exists := seen[normalized]; exists {
			return true
		}
		if len(members) >= imdomain.MaxInitialMembers {
			return false
		}
		seen[normalized] = struct{}{}
		members = append(members, normalized)
		return true
	}

	if !addMember(creatorID) {
		return nil, false
	}
	for _, participantID := range requested {
		if !addMember(participantID) {
			return nil, false
		}
	}
	return members, true
}
