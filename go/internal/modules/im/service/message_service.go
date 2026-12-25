// Package im implements IM use cases over the domain ports.
package im

import (
	"bytes"
	"context"
	"fmt"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// sendMessageOperation is the idempotency scope operation for public sends.
// The same value is used for both the initial request and replays.
const sendMessageOperation = "SEND_MESSAGE"

// SendMessageInput carries an authenticated public send request. Meta is the
// decoded typed metadata; the service validates the message type, content, and
// metadata before entering the transaction.
type SendMessageInput struct {
	AppID          string
	PrincipalID    string
	ParticipantID  string
	ConversationID string
	IdempotencyKey string
	Type           imdomain.MessageType
	Content        string
	Meta           imdomain.MessageMeta
	PrincipalType  imdomain.ParticipantType
}

// SendMessageResult is the persisted or replayed message plus whether this
// call created it. Replayed is false for a first send (HTTP 201) and true for
// an idempotent replay (HTTP 200).
type SendMessageResult struct {
	Message  imdomain.Message
	Replayed bool
}

// MessageService owns the IM message send use case and its transaction
// boundary.
type MessageService struct {
	messages      imdomain.MessageCommandRepository
	conversations imdomain.ConversationQueryReader
	transactor    imdomain.Transactor
	policy        imdomain.CapabilityPolicy
	recorder      imdomain.MessageEventRecorder
	clock         imdomain.Clock
	ids           imdomain.UUIDv7Generator
}

// NewMessageService constructs the message send service from its domain ports.
func NewMessageService(
	messages imdomain.MessageCommandRepository,
	conversations imdomain.ConversationQueryReader,
	transactor imdomain.Transactor,
	policy imdomain.CapabilityPolicy,
	recorder imdomain.MessageEventRecorder,
	clock imdomain.Clock,
	ids imdomain.UUIDv7Generator,
) *MessageService {
	return &MessageService{
		messages:      messages,
		conversations: conversations,
		transactor:    transactor,
		policy:        policy,
		recorder:      recorder,
		clock:         clock,
		ids:           ids,
	}
}

// SendMessage validates and sends one public message.
func (s *MessageService) SendMessage(ctx context.Context, input SendMessageInput) (SendMessageResult, error) {
	ok := imdomain.ValidIdempotencyKey(input.IdempotencyKey)
	if !ok {
		return SendMessageResult{}, imdomain.ErrInvalidRequest
	}
	canonicalMeta, err := imdomain.ValidatePublicMessagePayload(input.Type, input.Content, input.Meta)
	if err != nil {
		return SendMessageResult{}, imdomain.ErrInvalidRequest
	}
	requestHash := hashSendRequest(input.ConversationID, input.Type, input.Content, canonicalMeta)
	keyHash := hashIdempotencyKey(input.IdempotencyKey)
	messageID, err := s.ids.NewUUIDv7()
	if err != nil {
		return SendMessageResult{}, err
	}
	now := s.clock.Now()

	var result SendMessageResult
	err = s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		conversation, found, err := s.conversations.FindConversation(txCtx, input.AppID, input.ConversationID)
		if err != nil {
			return err
		}
		if !found || !conversation.Active() {
			return imdomain.ErrNotFound
		}
		member, found, err := s.conversations.FindMember(txCtx, input.AppID, input.ConversationID, input.ParticipantID)
		if err != nil {
			return err
		}
		if !found {
			return imdomain.ErrNotFound
		}

		record, inserted, err := s.messages.InsertIdempotency(txCtx, imdomain.MessageIdempotencyInsert{
			AppID:              input.AppID,
			PrincipalID:        input.PrincipalID,
			Operation:          sendMessageOperation,
			IdempotencyKeyHash: keyHash,
			RequestHash:        requestHash,
			MessageID:          messageID,
			CreatedAt:          now,
		})
		if err != nil {
			return err
		}
		if !inserted {
			if !bytes.Equal(record.RequestHash, requestHash) {
				return imdomain.ErrConflict
			}
			message, found, err := s.messages.FindMessageByID(txCtx, input.AppID, record.MessageID)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("%w: find idempotent message", imdomain.ErrServiceUnavailable)
			}
			result = SendMessageResult{Message: message, Replayed: true}
			return nil
		}

		if member.MutedAt(now) {
			return imdomain.ErrForbidden
		}
		if conversation.IsMuteAll && member.Role == imdomain.MemberRoleMember {
			return imdomain.ErrForbidden
		}
		decision, err := s.policy.Authorize(txCtx, imdomain.CapabilityPolicyInput{
			AppID:            input.AppID,
			PrincipalID:      input.PrincipalID,
			ParticipantID:    input.ParticipantID,
			PrincipalType:    input.PrincipalType,
			ConversationID:   input.ConversationID,
			ConversationRole: member.Role,
			ConversationType: conversation.Type,
			Feature:          imdomain.CapabilityFeatureMessageSend,
			MessageType:      input.Type,
		})
		if err != nil {
			return err
		}

		if !decision.Allowed {
			return imdomain.ErrForbidden
		}

		seq, err := s.messages.AllocateSequence(txCtx, input.AppID, input.ConversationID, now)
		if err != nil {
			return err
		}
		sender := input.ParticipantID
		message, err := s.messages.InsertMessage(txCtx, imdomain.MessageInsert{
			ID:                  messageID,
			AppID:               input.AppID,
			ConversationID:      input.ConversationID,
			Seq:                 seq,
			SenderParticipantID: &sender,
			Type:                input.Type,
			Content:             input.Content,
			Meta:                canonicalMeta,
			CreatedAt:           now,
		})
		if err != nil {
			return err
		}
		if err := s.recorder.RecordMessageCreated(txCtx, imdomain.MessageCreatedEvent{
			MessageID:           message.ID,
			AppID:               input.AppID,
			ConversationID:      input.ConversationID,
			Seq:                 message.Seq,
			SenderParticipantID: message.SenderParticipantID,
			Type:                message.Type,
			Content:             message.Content,
			Meta:                message.Meta,
			CreatedAt:           message.CreatedAt,
		}); err != nil {
			return err
		}

		result = SendMessageResult{Message: message, Replayed: false}
		return nil
	})
	if err != nil {
		return SendMessageResult{}, err
	}
	return result, nil
}
