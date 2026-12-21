package imrepo

import (
	"context"
	"strings"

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
	if !database.IsUUID(input.ID) || !database.IsUUID(input.AppID) ||
		!database.IsUUID(input.CreatedByParticipantID) || input.CreatedAt.IsZero() ||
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
	memberIDs := make([]string, 0, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.ParticipantID)
	}

	db, err := r.resolve(ctx, "create conversation")
	if err != nil {
		return imdomain.Conversation{}, err
	}

	var activeCount int64
	if err := db.Raw(`SELECT count(*)
		FROM participants p
		JOIN unnest($2::text[]) AS requested(id) ON p.id = requested.id::uuid
		WHERE p.app_id = $1::uuid AND p.status = 'ACTIVE'`,
		input.AppID, memberIDs).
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
		VALUES ($1::uuid, $2::uuid, $3, 'ACTIVE', $4, $5, $6, $7::uuid, $8, $8)
		RETURNING `+conversationColumns(""),
		input.ID, input.AppID, string(input.Type), name, refType, refID,
		input.CreatedByParticipantID, input.CreatedAt).
		WithContext(ctx).
		Scan(&row).Error; err != nil {
		return imdomain.Conversation{}, imPersistenceError("insert conversation")
	}

	if err := db.WithContext(ctx).Create(&members).Error; err != nil {
		return imdomain.Conversation{}, imPersistenceError("insert conversation member")
	}

	sequence := model.ConversationSequence{
		ConversationID: input.ID,
		AppID:          input.AppID,
		LastSeq:        0,
		LastActivityAt: input.CreatedAt,
	}
	if err := db.WithContext(ctx).Create(&sequence).Error; err != nil {
		return imdomain.Conversation{}, imPersistenceError("insert conversation sequence")
	}
	return conversationFromModel(row), nil
}

// buildInitialMembers validates, lowercases, and deduplicates initial
// participant UUIDs and assigns roles. UUIDs are compared case-insensitively
// to match PostgreSQL's uuid type.
func buildInitialMembers(input imdomain.ConversationCreate) ([]model.ConversationMember, bool) {
	if len(input.MemberParticipantIDs) > imdomain.MaxInitialMembers {
		return nil, false
	}
	creatorID := strings.ToLower(input.CreatedByParticipantID)
	ids := make([]string, 0, len(input.MemberParticipantIDs)+1)
	seen := make(map[string]struct{}, len(input.MemberParticipantIDs)+1)
	addMember := func(id string) bool {
		normalized := strings.ToLower(id)
		if !database.IsUUID(normalized) {
			return false
		}
		if _, ok := seen[normalized]; ok {
			return true
		}
		if len(ids) >= imdomain.MaxInitialMembers {
			return false
		}
		seen[normalized] = struct{}{}
		ids = append(ids, normalized)
		return true
	}
	if !addMember(creatorID) {
		return nil, false
	}
	for _, id := range input.MemberParticipantIDs {
		if !addMember(id) {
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
			ConversationID: input.ID,
			ParticipantID:  participantID,
			AppID:          input.AppID,
			Role:           string(role),
			JoinedAt:       input.CreatedAt,
		})
	}
	return members, true
}
