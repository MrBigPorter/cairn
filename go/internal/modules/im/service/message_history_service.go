package im

import (
	"context"
	"strings"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// ListHistoryInput carries an authenticated message history request. AfterSeq
// and BeforeSeq are optional exclusive cursors and are mutually exclusive.
type ListHistoryInput struct {
	AppID          string
	ParticipantID  string
	ConversationID string
	AfterSeq       *int64
	BeforeSeq      *int64
	Limit          int
}

// MessageHistoryItem pairs one immutable message with the caller's is_self
// flag. It intentionally contains no unread counter or conversation snapshot.
type MessageHistoryItem struct {
	Message imdomain.Message
	IsSelf  bool
}

// ListHistoryResult is one ascending message history page.
type ListHistoryResult struct {
	Items   []MessageHistoryItem
	HasMore bool
}

// MessageHistoryService owns the IM message history query use case.
type MessageHistoryService struct {
	histories     imdomain.MessageHistoryReader
	conversations imdomain.ConversationQueryReader
}

// NewMessageHistoryService constructs the message history service from its
// domain ports.
func NewMessageHistoryService(
	histories imdomain.MessageHistoryReader,
	conversations imdomain.ConversationQueryReader,
) *MessageHistoryService {
	return &MessageHistoryService{
		histories:     histories,
		conversations: conversations,
	}
}

// ListHistory returns one ascending history page to an active member. Unknown,
// archived, and non-member requests all fold to ErrNotFound.
func (s *MessageHistoryService) ListHistory(ctx context.Context, input ListHistoryInput) (ListHistoryResult, error) {
	// 1. Validate exclusive cursors: AfterSeq and BeforeSeq cannot both be set
	//    and must be positive when provided.
	if input.AfterSeq != nil && input.BeforeSeq != nil {
		return ListHistoryResult{}, imdomain.ErrInvalidRequest
	}
	if input.AfterSeq != nil && *input.AfterSeq <= 0 {
		return ListHistoryResult{}, imdomain.ErrInvalidRequest
	}
	if input.BeforeSeq != nil && *input.BeforeSeq <= 0 {
		return ListHistoryResult{}, imdomain.ErrInvalidRequest
	}
	// 2. Apply the default limit and enforce MinHistoryLimit through
	//    MaxHistoryLimit.
	limit := input.Limit
	if limit == 0 {
		limit = imdomain.DefaultHistoryLimit
	}
	if limit < imdomain.MinHistoryLimit || limit > imdomain.MaxHistoryLimit {
		return ListHistoryResult{}, imdomain.ErrInvalidRequest
	}
	// 3. Verify the conversation exists and is ACTIVE; fold missing or archived
	//    conversations to ErrNotFound.
	conversation, found, err := s.conversations.FindConversation(ctx, input.AppID, input.ConversationID)
	if err != nil {
		return ListHistoryResult{}, err
	}
	if !found || !conversation.Active() {
		return ListHistoryResult{}, imdomain.ErrNotFound
	}
	// 4. Verify the caller is a member; fold non-members to ErrNotFound.
	_, found, err = s.conversations.FindMember(ctx, input.AppID, input.ConversationID, input.ParticipantID)
	if err != nil {
		return ListHistoryResult{}, err
	}
	if !found {
		return ListHistoryResult{}, imdomain.ErrNotFound
	}
	// 5. Read one ascending page with the computed limit and preserve HasMore.
	page, err := s.histories.ListHistory(ctx, imdomain.MessageHistoryQuery{
		AppID:          input.AppID,
		ConversationID: input.ConversationID,
		AfterSeq:       input.AfterSeq,
		BeforeSeq:      input.BeforeSeq,
		Limit:          limit,
	})
	if err != nil {
		return ListHistoryResult{}, err
	}
	// 6. Derive is_self for each message without adding totals or unread state.
	items := make([]MessageHistoryItem, 0, len(page.Messages))
	for _, message := range page.Messages {
		isSelf := message.SenderParticipantID != nil &&
			strings.EqualFold(*message.SenderParticipantID, input.ParticipantID)
		items = append(items, MessageHistoryItem{
			Message: message,
			IsSelf:  isSelf,
		})
	}
	return ListHistoryResult{
		Items:   items,
		HasMore: page.HasMore,
	}, nil
}
