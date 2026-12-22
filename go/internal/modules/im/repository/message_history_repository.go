package imrepo

import (
	"context"

	"gorm.io/gorm"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// MessageHistoryRepository implements bounded, exclusive-cursor message
// history reads.
type MessageHistoryRepository struct {
	base
}

var _ imdomain.MessageHistoryReader = (*MessageHistoryRepository)(nil)

// NewMessageHistoryRepository creates a GORM-backed message history repository.
func NewMessageHistoryRepository(db *gorm.DB) *MessageHistoryRepository {
	return &MessageHistoryRepository{base: base{db: db}}
}

// ListHistory returns one ascending page of messages. Without a cursor it
// returns the latest limit messages; AfterSeq selects newer messages; BeforeSeq
// selects the nearest limit older messages. HasMore reports overflow in the
// cursor direction (newer for AfterSeq, older otherwise).
func (r *MessageHistoryRepository) ListHistory(ctx context.Context, query imdomain.MessageHistoryQuery) (imdomain.MessageHistoryPage, error) {
	parsedAppID, appOK := database.ParseUUID(query.AppID)
	parsedConversationID, conversationOK := database.ParseUUID(query.ConversationID)
	if !appOK || !conversationOK ||
		query.Limit < imdomain.MinHistoryLimit || query.Limit > imdomain.MaxHistoryLimit {
		return imdomain.MessageHistoryPage{}, imdomain.ErrInvalidRequest
	}
	if query.AfterSeq != nil && query.BeforeSeq != nil {
		return imdomain.MessageHistoryPage{}, imdomain.ErrInvalidRequest
	}
	if query.AfterSeq != nil && *query.AfterSeq <= 0 {
		return imdomain.MessageHistoryPage{}, imdomain.ErrInvalidRequest
	}
	if query.BeforeSeq != nil && *query.BeforeSeq <= 0 {
		return imdomain.MessageHistoryPage{}, imdomain.ErrInvalidRequest
	}

	db, err := r.resolve(ctx, "list message history")
	if err != nil {
		return imdomain.MessageHistoryPage{}, err
	}

	sql := `SELECT ` + messageColumns("m.") + `
		FROM messages m
		WHERE m.app_id = $1 AND m.conversation_id = $2`
	args := []any{parsedAppID, parsedConversationID}
	descending := true
	switch {
	case query.AfterSeq != nil:
		sql += ` AND m.seq > $3 ORDER BY m.seq ASC LIMIT $4`
		args = append(args, *query.AfterSeq, query.Limit+1)
		descending = false
	case query.BeforeSeq != nil:
		sql += ` AND m.seq < $3 ORDER BY m.seq DESC LIMIT $4`
		args = append(args, *query.BeforeSeq, query.Limit+1)
	default:
		sql += ` ORDER BY m.seq DESC LIMIT $3`
		args = append(args, query.Limit+1)
	}

	var rows []model.Message
	if err := db.Raw(sql, args...).WithContext(ctx).Scan(&rows).Error; err != nil {
		return imdomain.MessageHistoryPage{}, imPersistenceError("list message history")
	}
	messages := make([]imdomain.Message, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, messageFromModel(row))
	}

	hasMore := len(messages) > query.Limit
	if hasMore {
		messages = messages[:query.Limit]
	}
	if descending {
		for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
			messages[left], messages[right] = messages[right], messages[left]
		}
	}
	return imdomain.MessageHistoryPage{Messages: messages, HasMore: hasMore}, nil
}
