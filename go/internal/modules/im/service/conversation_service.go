package im

import (
	"context"
	"strings"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// GetOrCreateDirectConversationInput carries an authenticated DIRECT
// conversation request. ParticipantID is the current user's participant and
// TargetParticipantID is the peer to resolve or create the conversation with.
type GetOrCreateDirectConversationInput struct {
	AppID               string
	ParticipantID       string
	TargetParticipantID string
}

// ConversationService owns the IM conversation use cases.
type ConversationService struct {
	participants  imdomain.ParticipantReader
	conversations imdomain.DirectConversationEnsurer
	transactor    imdomain.Transactor
	clock         imdomain.Clock
	ids           imdomain.UUIDv7Generator
}

// NewConversationService constructs the conversation service from its domain
// ports.
func NewConversationService(
	participants imdomain.ParticipantReader,
	conversations imdomain.DirectConversationEnsurer,
	transactor imdomain.Transactor,
	clock imdomain.Clock,
	ids imdomain.UUIDv7Generator,
) *ConversationService {
	return &ConversationService{
		participants:  participants,
		conversations: conversations,
		transactor:    transactor,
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
