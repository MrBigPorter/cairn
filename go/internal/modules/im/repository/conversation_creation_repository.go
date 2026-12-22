package imrepo

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// ConversationCreationRepository implements general GROUP, SUPPORT, and
// BUSINESS conversation creation within the caller's transaction.
type ConversationCreationRepository struct {
	base
}

var _ imdomain.ConversationCreator = (*ConversationCreationRepository)(nil)

// NewConversationCreationRepository creates a GORM-backed conversation creation
// repository.
func NewConversationCreationRepository(db *gorm.DB) *ConversationCreationRepository {
	return &ConversationCreationRepository{base: base{db: db}}
}

// CreateConversation validates initial participants and writes the
// conversation, deduplicated members, and sequence allocator row using the
// transaction carried by ctx. GROUP assigns OWNER to the creator; SUPPORT and
// BUSINESS assign MEMBER to every initial participant.
func (r *ConversationCreationRepository) CreateConversation(ctx context.Context, input imdomain.ConversationCreate) (imdomain.Conversation, error) {
	conversationID, idOK := database.ParseUUID(input.ID)
	appID, appOK := database.ParseUUID(input.AppID)
	creatorID, creatorOK := database.ParseUUID(input.CreatedByParticipantID)
	if !idOK || !appOK || !creatorOK || input.CreatedAt.IsZero() ||
		!input.Type.AllowsGeneralCreation() {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}
	if input.Name != nil && !imdomain.ValidConversationName(*input.Name) {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}
	if err := imdomain.ValidateConversationExternalReference(input.Type, input.ExternalRef); err != nil {
		return imdomain.Conversation{}, err
	}
	members, ok := buildInitialMembers(input)
	if !ok {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}
	memberIDs := make([]uuid.UUID, 0, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.ParticipantID)
	}

	db, err := r.resolve(ctx, "create conversation")
	if err != nil {
		return imdomain.Conversation{}, err
	}

	var activeCount int64
	// The uuid[] cast is required because PostgreSQL cannot infer unnest() parameter types.
	if err := db.Raw(`SELECT count(*)
		FROM participants p
		JOIN unnest($2::uuid[]) AS requested(id) ON p.id = requested.id
		WHERE p.app_id = $1 AND p.status = 'ACTIVE'`,
		appID, memberIDs).
		WithContext(ctx).
		Scan(&activeCount).Error; err != nil {
		return imdomain.Conversation{}, imPersistenceError("validate conversation participants")
	}
	if activeCount != int64(len(memberIDs)) {
		return imdomain.Conversation{}, imdomain.ErrInvalidRequest
	}

	var name, refType, refID any
	if input.Name != nil {
		name = *input.Name
	}
	if input.ExternalRef != nil {
		refType = input.ExternalRef.Type
		refID = input.ExternalRef.ID
	}

	var row model.Conversation
	if err := db.Raw(`INSERT INTO conversations
		(id, app_id, type, status, name, external_ref_type, external_ref_id,
		 created_by_participant_id, created_at, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', $4, $5, $6, $7, $8, $8)
		RETURNING `+conversationColumns(""),
		conversationID, appID, string(input.Type), name, refType, refID,
		creatorID, input.CreatedAt).
		WithContext(ctx).
		Scan(&row).Error; err != nil {
		return imdomain.Conversation{}, imPersistenceError("insert conversation")
	}

	if err := db.WithContext(ctx).Create(&members).Error; err != nil {
		return imdomain.Conversation{}, imPersistenceError("insert conversation member")
	}

	sequence := model.ConversationSequence{
		ConversationID: conversationID,
		AppID:          appID,
		LastSeq:        0,
		LastActivityAt: input.CreatedAt,
	}
	if err := db.WithContext(ctx).Create(&sequence).Error; err != nil {
		return imdomain.Conversation{}, imPersistenceError("insert conversation sequence")
	}
	return conversationFromModel(row), nil
}

// buildInitialMembers validates, normalizes, and deduplicates initial
// participant UUIDs and assigns roles. UUID values compare case-insensitively
// to match PostgreSQL's uuid type.
func buildInitialMembers(input imdomain.ConversationCreate) ([]model.ConversationMember, bool) {
	if len(input.MemberParticipantIDs) > imdomain.MaxInitialMembers {
		return nil, false
	}
	conversationID, idOK := database.ParseUUID(input.ID)
	appID, appOK := database.ParseUUID(input.AppID)
	creatorID, creatorOK := database.ParseUUID(input.CreatedByParticipantID)
	if !idOK || !appOK || !creatorOK {
		return nil, false
	}
	ids := make([]uuid.UUID, 0, len(input.MemberParticipantIDs)+1)
	seen := make(map[uuid.UUID]struct{}, len(input.MemberParticipantIDs)+1)
	addMember := func(raw string) bool {
		parsed, ok := database.ParseUUID(raw)
		if !ok {
			return false
		}
		if _, exists := seen[parsed]; exists {
			return true
		}
		if len(ids) >= imdomain.MaxInitialMembers {
			return false
		}
		seen[parsed] = struct{}{}
		ids = append(ids, parsed)
		return true
	}
	if !addMember(input.CreatedByParticipantID) {
		return nil, false
	}
	for _, raw := range input.MemberParticipantIDs {
		if !addMember(raw) {
			return nil, false
		}
	}

	members := make([]model.ConversationMember, 0, len(ids))
	for _, participantID := range ids {
		role := imdomain.MemberRoleMember
		if input.Type == imdomain.ConversationTypeGroup && participantID == creatorID {
			role = imdomain.MemberRoleOwner
		}
		members = append(members, model.ConversationMember{
			ConversationID: conversationID,
			ParticipantID:  participantID,
			AppID:          appID,
			Role:           string(role),
			JoinedAt:       input.CreatedAt,
		})
	}
	return members, true
}
