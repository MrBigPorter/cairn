// Package imrepo implements IM persistence with GORM.
package imrepo

import (
	"context"

	"gorm.io/gorm"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

var _ imdomain.ParticipantReader = (*ParticipantRepository)(nil)

// ParticipantRepository implements the IM participant projection port using
// only the participants table.
type ParticipantRepository struct {
	base
}

// NewParticipantRepository creates a GORM-backed participant repository.
func NewParticipantRepository(db *gorm.DB) *ParticipantRepository {
	return &ParticipantRepository{base: base{db: db}}
}

// EnsureParticipant creates or reuses the B1 one-to-one participant projection
// for a principal. Concurrent creation is resolved by the principal unique
// constraint plus a reread.
func (r *ParticipantRepository) EnsureParticipant(ctx context.Context, input imdomain.ParticipantProjectionInput) (imdomain.ParticipantProjection, error) {
	appID, appOK := database.ParseUUID(input.AppID)
	principalID, principalOK := database.ParseUUID(input.PrincipalID)
	if !appOK || !principalOK || !input.ParticipantType.Valid() {
		return imdomain.ParticipantProjection{}, imdomain.ErrInvalidRequest
	}
	db, err := r.resolve(ctx, "ensure participant")
	if err != nil {
		return imdomain.ParticipantProjection{}, err
	}
	var row model.Participant
	result := db.Raw(`INSERT INTO participants
		(app_id, principal_id, participant_type)
		VALUES ($1, $2, $3)
		ON CONFLICT (principal_id) DO NOTHING
		RETURNING `+participantProjectionColumns,
		appID, principalID, string(input.ParticipantType)).
		WithContext(ctx).
		Scan(&row)
	if result.Error != nil {
		return imdomain.ParticipantProjection{}, imPersistenceError("ensure participant insert")
	}
	if result.RowsAffected > 0 {
		return participantProjectionFromModel(row), nil
	}

	var existing model.Participant
	err = db.Model(&model.Participant{}).
		Select(participantProjectionColumns).
		Where("principal_id = ?", principalID).
		Take(&existing).Error
	if database.IsNotFound(err) {
		return imdomain.ParticipantProjection{}, imPersistenceError("ensure participant conflict unresolved")
	}
	if err != nil {
		return imdomain.ParticipantProjection{}, imPersistenceError("ensure participant reread")
	}
	return participantProjectionFromModel(existing), nil
}

// FindParticipant loads the IM participant projection for app and principal.
func (r *ParticipantRepository) FindParticipant(ctx context.Context, appID, principalID string) (imdomain.ParticipantProjection, bool, error) {
	parsedAppID, appOK := database.ParseUUID(appID)
	parsedPrincipalID, principalOK := database.ParseUUID(principalID)
	if !appOK || !principalOK {
		return imdomain.ParticipantProjection{}, false, nil
	}
	db, err := r.resolve(ctx, "find participant")
	if err != nil {
		return imdomain.ParticipantProjection{}, false, err
	}
	var row model.Participant
	err = db.Model(&model.Participant{}).
		Select(participantProjectionColumns).
		Where("app_id = ? AND principal_id = ?", parsedAppID, parsedPrincipalID).
		Take(&row).Error
	if database.IsNotFound(err) {
		return imdomain.ParticipantProjection{}, false, nil
	}
	if err != nil {
		return imdomain.ParticipantProjection{}, false, imPersistenceError("find participant")
	}
	return participantProjectionFromModel(row), true, nil
}

// FindParticipantByID loads the IM participant projection for app and
// participant ID.
func (r *ParticipantRepository) FindParticipantByID(ctx context.Context, appID, participantID string) (imdomain.ParticipantProjection, bool, error) {
	parsedAppID, appOK := database.ParseUUID(appID)
	parsedParticipantID, participantOK := database.ParseUUID(participantID)
	if !appOK || !participantOK {
		return imdomain.ParticipantProjection{}, false, nil
	}
	db, err := r.resolve(ctx, "find participant by id")
	if err != nil {
		return imdomain.ParticipantProjection{}, false, err
	}
	var row model.Participant
	err = db.Model(&model.Participant{}).
		Select(participantProjectionColumns).
		Where("app_id = ? AND id = ?", parsedAppID, parsedParticipantID).
		Take(&row).Error
	if database.IsNotFound(err) {
		return imdomain.ParticipantProjection{}, false, nil
	}
	if err != nil {
		return imdomain.ParticipantProjection{}, false, imPersistenceError("find participant by id")
	}
	return participantProjectionFromModel(row), true, nil
}
