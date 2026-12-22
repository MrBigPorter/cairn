package imrepo

import (
	"context"
	"time"

	im "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// MessageRepository implements the IM message command port inside the
// caller-owned GORM transaction.
type MessageRepository struct {
	base
}

// Compile-time check that MessageRepository satisfies the IM message port.
var _ im.MessageCommandRepository = (*MessageRepository)(nil)

// NewMessageRepository creates a GORM-backed message command repository.
func NewMessageRepository(db *gorm.DB) *MessageRepository {
	return &MessageRepository{
		base: base{db: db},
	}
}

// InsertIdempotency writes the idempotency placeholder for a send request.
// It returns the stored record and true when this call inserted it, or the
// existing record and false when the composite primary key already exists.
// The service compares request hashes on conflict to replay or reject.
func (r *MessageRepository) InsertIdempotency(ctx context.Context, input im.MessageIdempotencyInsert) (im.MessageIdempotencyRecord, bool, error) {
	appID, appOK := database.ParseUUID(input.AppID)
	principalID, principalOK := database.ParseUUID(input.PrincipalID)
	messageID, messageOK := database.ParseUUID(input.MessageID)
	if !appOK || !principalOK || !messageOK {
		return im.MessageIdempotencyRecord{}, false, im.ErrInvalidRequest
	}

	db, err := r.resolve(ctx, "insert idempotency")
	if err != nil {
		return im.MessageIdempotencyRecord{}, false, err
	}

	// ON CONFLICT DO NOTHING returns zero rows on an existing key; reread below
	// so the service still receives the winning record for hash comparison.
	var row = model.MessageIdempotency{}
	result := db.WithContext(ctx).
		Model(&model.MessageIdempotency{}).Raw(`
		        INSERT INTO message_idempotency (app_id,principal_id,operation,idempotency_key_hash,request_hash,message_id,created_at)
				VALUES (?,?,?,?,?,?,?)
				ON CONFLICT (app_id,principal_id,operation,idempotency_key_hash)
				DO NOTHING
				RETURNING app_id, principal_id, operation,idempotency_key_hash, request_hash, message_id, created_at
		   `, appID, principalID, input.Operation, input.IdempotencyKeyHash, input.RequestHash, messageID, input.CreatedAt).
		Scan(&row)
	if result.Error != nil {
		return im.MessageIdempotencyRecord{}, false, imPersistenceError("insert idempotency")
	}
	if result.RowsAffected > 0 {
		return idempotencyRecordFromModel(row), true, nil
	}

	// The conflicting row is already committed or visible to this transaction;
	// missing it here means the conflict could not be resolved.
	var existing model.MessageIdempotency
	err = db.Model(&model.MessageIdempotency{}).
		Where("app_id = ? AND principal_id = ? AND operation = ? AND idempotency_key_hash = ?", appID, principalID, input.Operation, input.IdempotencyKeyHash).
		Take(&existing).Error
	if database.IsNotFound(err) {
		return im.MessageIdempotencyRecord{}, false, imPersistenceError("insert idempotency conflict unresolved")
	}
	if err != nil {
		return im.MessageIdempotencyRecord{}, false, imPersistenceError("insert idempotency reread")
	}
	return idempotencyRecordFromModel(existing), false, nil
}

// FindMessageByID loads a message by app and message ID. Invalid UUIDs and
// missing rows both return found=false without an error.
func (r *MessageRepository) FindMessageByID(ctx context.Context, appID, messageID string) (im.Message, bool, error) {
	parsedAppID, appOK := database.ParseUUID(appID)
	parsedMessageID, messageOK := database.ParseUUID(messageID)
	if !appOK || !messageOK {
		return im.Message{}, false, nil
	}

	db, err := r.resolve(ctx, "find message by id")
	if err != nil {
		return im.Message{}, false, err
	}

	var row model.Message
	if err := db.WithContext(ctx).
		Model(&model.Message{}).
		Where("app_id = ? AND id = ?", parsedAppID, parsedMessageID).
		Take(&row).Error; err != nil {
		if database.IsNotFound(err) {
			return im.Message{}, false, nil
		}
		return im.Message{}, false, imPersistenceError("find message by id")
	}
	return messageFromModel(row), true, nil
}

// AllocateSequence atomically increments the per-conversation sequence and
// updates its last activity time. It returns the new sequence number; a
// missing allocator row is treated as a persistence error.
func (r *MessageRepository) AllocateSequence(ctx context.Context, appID, conversationID string, at time.Time) (int64, error) {
	parsedAppID, appOK := database.ParseUUID(appID)
	parsedConversationID, conversationOK := database.ParseUUID(conversationID)
	if !appOK || !conversationOK {
		return 0, im.ErrInvalidRequest
	}

	db, err := r.resolve(ctx, "allocate sequence")
	if err != nil {
		return 0, err
	}

	// The UPDATE locks the allocator row, serializing concurrent sends in the
	// same conversation; the increment rolls back with the caller's transaction.
	var seq int64
	result := db.WithContext(ctx).Raw(`
	   UPDATE conversation_sequences
	   SET last_seq = last_seq + 1,
	       last_activity_at = ?
	   WHERE app_id = ? AND conversation_id = ?
	   RETURNING last_seq
	`, at, parsedAppID, parsedConversationID).Scan(&seq)
	if result.Error != nil {
		return 0, imPersistenceError("allocate sequence")
	}
	if result.RowsAffected == 0 {
		return 0, imPersistenceError("allocate sequence missing row")
	}
	return seq, nil
}

// InsertMessage inserts an immutable message using its pre-generated ID and
// already-allocated sequence number. It does not allocate the sequence or
// perform idempotency handling.
func (r *MessageRepository) InsertMessage(ctx context.Context, input im.MessageInsert) (im.Message, error) {
	parsedAppID, appOK := database.ParseUUID(input.AppID)
	parsedMessageID, messageOK := database.ParseUUID(input.ID)
	parsedConversationID, conversationOK := database.ParseUUID(input.ConversationID)
	if !appOK || !messageOK || !conversationOK {
		return im.Message{}, im.ErrInvalidRequest
	}
	// SenderParticipantID is NULL for system messages.
	var senderID *uuid.UUID
	if input.SenderParticipantID != nil {
		parsed, ok := database.ParseUUID(*input.SenderParticipantID)
		if !ok {
			return im.Message{}, im.ErrInvalidRequest
		}
		senderID = &parsed
	}

	db, err := r.resolve(ctx, "insert message")
	if err != nil {
		return im.Message{}, err
	}

	row := model.Message{
		ID:                  parsedMessageID,
		AppID:               parsedAppID,
		ConversationID:      parsedConversationID,
		Seq:                 input.Seq,
		SenderParticipantID: senderID,
		Type:                string(input.Type),
		Content:             input.Content,
		Meta:                database.JSONB(input.Meta),
		CreatedAt:           input.CreatedAt,
	}

	if err := db.WithContext(ctx).Create(&row).Error; err != nil {
		return im.Message{}, imPersistenceError("insert message")
	}
	return messageFromModel(row), nil

}
