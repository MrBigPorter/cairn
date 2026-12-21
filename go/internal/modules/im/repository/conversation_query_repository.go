package imrepo

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// ConversationQueryRepository implements read-only conversation, membership,
// and last-message queries over IM tables.
type ConversationQueryRepository struct {
	base
}

var _ imdomain.ConversationQueryReader = (*ConversationQueryRepository)(nil)

// NewConversationQueryRepository creates a GORM-backed conversation query
// repository.
func NewConversationQueryRepository(db *gorm.DB) *ConversationQueryRepository {
	return &ConversationQueryRepository{base: base{db: db}}
}

// FindConversation loads one conversation by app and ID. Archived
// conversations remain readable so the service can fold them into 404.
func (r *ConversationQueryRepository) FindConversation(ctx context.Context, appID, conversationID string) (imdomain.Conversation, bool, error) {
	if !database.IsUUID(appID) || !database.IsUUID(conversationID) {
		return imdomain.Conversation{}, false, nil
	}
	db, err := r.resolve(ctx, "find conversation")
	if err != nil {
		return imdomain.Conversation{}, false, err
	}
	var row model.Conversation
	err = db.Model(&model.Conversation{}).
		Select(conversationColumns("")).
		Where("app_id = ?::uuid AND id = ?::uuid", appID, conversationID).
		Take(&row).Error
	if database.IsNotFound(err) {
		return imdomain.Conversation{}, false, nil
	}
	if err != nil {
		return imdomain.Conversation{}, false, imPersistenceError("find conversation")
	}
	return conversationFromModel(row), true, nil
}

// FindMember loads one participant's membership in a conversation.
func (r *ConversationQueryRepository) FindMember(ctx context.Context, appID, conversationID, participantID string) (imdomain.ConversationMember, bool, error) {
	if !database.IsUUID(appID) || !database.IsUUID(conversationID) || !database.IsUUID(participantID) {
		return imdomain.ConversationMember{}, false, nil
	}
	db, err := r.resolve(ctx, "find conversation member")
	if err != nil {
		return imdomain.ConversationMember{}, false, err
	}
	var row model.ConversationMember
	err = db.Model(&model.ConversationMember{}).
		Select(memberColumns).
		Where("app_id = ?::uuid AND conversation_id = ?::uuid AND participant_id = ?::uuid",
			appID, conversationID, participantID).
		Take(&row).Error
	if database.IsNotFound(err) {
		return imdomain.ConversationMember{}, false, nil
	}
	if err != nil {
		return imdomain.ConversationMember{}, false, imPersistenceError("find conversation member")
	}
	return memberFromModel(row), true, nil
}

// ListConversationMembers returns every member of a conversation ordered by
// join time and participant ID.
func (r *ConversationQueryRepository) ListConversationMembers(ctx context.Context, appID, conversationID string) ([]imdomain.ConversationMember, error) {
	if !database.IsUUID(appID) || !database.IsUUID(conversationID) {
		return nil, nil
	}
	db, err := r.resolve(ctx, "list conversation members")
	if err != nil {
		return nil, err
	}
	var rows []model.ConversationMember
	if err := db.Model(&model.ConversationMember{}).
		Select(memberColumns).
		Where("app_id = ?::uuid AND conversation_id = ?::uuid", appID, conversationID).
		Order("joined_at ASC, participant_id ASC").
		Find(&rows).Error; err != nil {
		return nil, imPersistenceError("list conversation members")
	}
	members := make([]imdomain.ConversationMember, 0, len(rows))
	for _, row := range rows {
		members = append(members, memberFromModel(row))
	}
	return members, nil
}

// ListConversations returns active conversations visible to a participant with
// keyset pagination on (last_activity_at, conversation_id) descending.
func (r *ConversationQueryRepository) ListConversations(ctx context.Context, query imdomain.ConversationListQuery) (imdomain.ConversationListPage, error) {
	if !database.IsUUID(query.AppID) || !database.IsUUID(query.ParticipantID) ||
		query.Limit < imdomain.MinConversationListLimit || query.Limit > imdomain.MaxConversationListLimit {
		return imdomain.ConversationListPage{}, imdomain.ErrInvalidRequest
	}
	hasActivity := query.BeforeActivityAt != nil
	hasConversationID := query.BeforeConversationID != ""
	if hasActivity != hasConversationID {
		return imdomain.ConversationListPage{}, imdomain.ErrInvalidRequest
	}
	if hasConversationID && !database.IsUUID(query.BeforeConversationID) {
		return imdomain.ConversationListPage{}, imdomain.ErrInvalidRequest
	}

	db, err := r.resolve(ctx, "list conversations")
	if err != nil {
		return imdomain.ConversationListPage{}, err
	}

	sql := `SELECT ` + conversationColumns("c.") + `,
			cs.last_seq AS last_seq, cs.last_activity_at AS last_activity_at
		FROM conversation_members cm
		JOIN conversations c ON c.app_id = cm.app_id AND c.id = cm.conversation_id
		JOIN conversation_sequences cs ON cs.app_id = c.app_id AND cs.conversation_id = c.id
		WHERE cm.app_id = $1::uuid AND cm.participant_id = $2::uuid AND c.status = 'ACTIVE'`
	args := []any{query.AppID, query.ParticipantID}
	if hasActivity {
		sql += ` AND (cs.last_activity_at, cs.conversation_id) < ($3, $4::uuid)`
		args = append(args, *query.BeforeActivityAt, query.BeforeConversationID)
	}
	sql += fmt.Sprintf(` ORDER BY cs.last_activity_at DESC, cs.conversation_id DESC LIMIT $%d`, len(args)+1)
	args = append(args, query.Limit+1)

	var rows []conversationRow
	if err := db.Raw(sql, args...).WithContext(ctx).Scan(&rows).Error; err != nil {
		return imdomain.ConversationListPage{}, imPersistenceError("list conversations")
	}

	items := make([]imdomain.ConversationListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, imdomain.ConversationListItem{
			Conversation:   conversationFromModel(row.Conversation),
			LastSeq:        row.LastSeq,
			LastActivityAt: row.LastActivityAt.UTC(),
		})
	}
	hasMore := len(items) > query.Limit
	if hasMore {
		items = items[:query.Limit]
	}
	return imdomain.ConversationListPage{Items: items, HasMore: hasMore}, nil
}

// FindLastMessages batch-loads the last message for each (conversation_id, seq)
// reference within one app. References with Seq <= 0 are ignored.
func (r *ConversationQueryRepository) FindLastMessages(ctx context.Context, appID string, refs []imdomain.LastMessageRef) (map[string]imdomain.Message, error) {
	if !database.IsUUID(appID) {
		return nil, imdomain.ErrInvalidRequest
	}
	conversationIDs := make([]string, 0, len(refs))
	seqs := make([]int64, 0, len(refs))
	for _, ref := range refs {
		if ref.Seq <= 0 {
			continue
		}
		if !database.IsUUID(ref.ConversationID) {
			return nil, imdomain.ErrInvalidRequest
		}
		conversationIDs = append(conversationIDs, ref.ConversationID)
		seqs = append(seqs, ref.Seq)
	}
	if len(conversationIDs) == 0 {
		return map[string]imdomain.Message{}, nil
	}

	db, err := r.resolve(ctx, "find last messages")
	if err != nil {
		return nil, err
	}
	var rows []model.Message
	if err := db.Raw(`SELECT `+messageColumns("m.")+`
		FROM messages m
		JOIN unnest($2::text[], $3::bigint[]) AS refs(conversation_id, seq)
			ON m.conversation_id = refs.conversation_id::uuid AND m.seq = refs.seq
		WHERE m.app_id = $1::uuid`, appID, conversationIDs, seqs).
		WithContext(ctx).
		Scan(&rows).Error; err != nil {
		return nil, imPersistenceError("find last messages")
	}

	result := make(map[string]imdomain.Message, len(rows))
	for _, row := range rows {
		message := messageFromModel(row)
		result[message.ConversationID] = message
	}
	return result, nil
}
