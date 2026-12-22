package imrepo

import (
	"context"

	"gorm.io/gorm"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// ConversationRepository implements the direct conversation lookup-or-create
// port within the caller-owned GORM transaction.
type ConversationRepository struct {
	base
}

// Compile-time check that ConversationRepository satisfies the direct
// conversation port.
var _ imdomain.DirectConversationEnsurer = (*ConversationRepository)(nil)

// NewConversationRepository creates a GORM-backed direct conversation
// repository.
func NewConversationRepository(db *gorm.DB) *ConversationRepository {
	return &ConversationRepository{base: base{db: db}}
}

// EnsureDirectConversation returns the active DIRECT conversation for the
// normalized participant pair, creating the conversation, its two members,
// and its sequence allocator row when absent. The caller owns the transaction
// so the conversation and its dependent rows commit or roll back together.
func (r *ConversationRepository) EnsureDirectConversation(ctx context.Context, input imdomain.DirectConversationCreate) (imdomain.Conversation, error) {
	conversationID, idOK := database.ParseUUID(input.ID)
	appID, appOK := database.ParseUUID(input.AppID)
	directAID, aOK := database.ParseUUID(input.DirectAParticipantID)
	directBID, bOK := database.ParseUUID(input.DirectBParticipantID)
	creatorID, creatorOK := database.ParseUUID(input.CreatedByParticipantID)
	if !idOK || !appOK || !aOK || !bOK || !creatorOK || input.CreatedAt.IsZero() {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}

	db, err := r.resolve(ctx, "ensure direct conversation")
	if err != nil {
		return imdomain.Conversation{}, err
	}

	// The partial unique index covers only ACTIVE DIRECT conversations, so a
	// concurrent lookup for the same pair waits and then takes the conflict path.
	var row model.Conversation

	result := db.WithContext(ctx).Raw(`
	    INSERT INTO conversations (id, app_id, type, status, direct_a_participant_id, direct_b_participant_id,
                               created_by_participant_id, created_at, updated_at)
		VALUES ($1, $2, 'DIRECT', 'ACTIVE', $3, $4, $5, $6, $6)
		ON CONFLICT (app_id, direct_a_participant_id, direct_b_participant_id)
		WHERE type = 'DIRECT' AND status = 'ACTIVE'
		DO NOTHING
		RETURNING `+conversationColumns(""),
		conversationID, appID, directAID, directBID, creatorID, input.CreatedAt).Scan(&row)
	if result.Error != nil {
		return imdomain.Conversation{}, imPersistenceError("insert direct conversation")
	}
	if result.RowsAffected > 0 {
		// New conversation: write both members and the zeroed sequence allocator
		// in the same transaction before returning the inserted row.
		members := []model.ConversationMember{
			{
				ConversationID: conversationID,
				ParticipantID:  directAID,
				AppID:          appID,
				Role:           "MEMBER",
				JoinedAt:       input.CreatedAt,
			},
			{
				ConversationID: conversationID,
				ParticipantID:  directBID,
				AppID:          appID,
				Role:           "MEMBER",
				JoinedAt:       input.CreatedAt,
			},
		}
		if err := db.WithContext(ctx).Create(&members).Error; err != nil {
			return imdomain.Conversation{}, imPersistenceError("insert direct conversation members")
		}

		sequence := model.ConversationSequence{
			ConversationID: conversationID,
			AppID:          appID,
			LastSeq:        0,
			LastActivityAt: input.CreatedAt,
		}
		if err := db.WithContext(ctx).Create(&sequence).Error; err != nil {
			return imdomain.Conversation{}, imPersistenceError("insert direct conversation sequence")
		}
		return conversationFromModel(row), nil
	}

	// Existing conversation: read back the committed ACTIVE direct row. Its
	// members and sequence allocator were written with it, so no writes occur.
	var existing model.Conversation
	err = db.WithContext(ctx).
		Model(&model.Conversation{}).
		Where(`app_id = ? AND direct_a_participant_id = ? AND direct_b_participant_id = ?
           AND type = ? AND status = ?`,
			appID, directAID, directBID, "DIRECT", "ACTIVE").
		Take(&existing).Error
	if database.IsNotFound(err) {
		return imdomain.Conversation{}, imPersistenceError("direct conversation conflict unresolved")
	}
	if err != nil {
		return imdomain.Conversation{}, imPersistenceError("find direct conversation")
	}
	return conversationFromModel(existing), nil

}
