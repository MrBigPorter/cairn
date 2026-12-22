package identityrepo

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// APIKeyRepository implements identity.APIKeyRepository using PostgreSQL.
type APIKeyRepository struct {
	base
}

// NewAPIKeyRepository creates a GORM-backed API key repository.
func NewAPIKeyRepository(db *gorm.DB) *APIKeyRepository {
	return &APIKeyRepository{base: base{db: db}}
}

// FindByPrefix loads the API key identified by its unique prefix.
func (r *APIKeyRepository) FindByPrefix(ctx context.Context, keyPrefix string) (identity.APIKey, bool, error) {
	db, err := r.resolve(ctx, "find api key")
	if err != nil {
		return identity.APIKey{}, false, err
	}
	var row model.APIKey
	err = db.Model(&model.APIKey{}).
		Select(apiKeyColumns("")).
		Where("key_prefix = ?", keyPrefix).
		Take(&row).Error
	if database.IsNotFound(err) {
		return identity.APIKey{}, false, nil
	}
	if err != nil {
		return identity.APIKey{}, false, persistenceError("find api key")
	}
	return apiKeyFromModel(row), true, nil
}

// TouchLastUsedAt atomically advances last_used_at for an active key only.
// Revoked or missing keys return ErrCredentialDisabled.
func (r *APIKeyRepository) TouchLastUsedAt(ctx context.Context, apiKeyID string, at time.Time) error {
	parsedID, ok := database.ParseUUID(apiKeyID)
	if !ok {
		return identity.ErrCredentialDisabled
	}
	db, err := r.resolve(ctx, "touch api key")
	if err != nil {
		return err
	}
	at = at.UTC()
	// GREATEST keeps last_used_at monotonic when concurrent requests finish out of order.
	result := db.Model(&model.APIKey{}).
		Where("id = ? AND status = 'ACTIVE' AND revoked_at IS NULL", parsedID).
		UpdateColumn("last_used_at", gorm.Expr("GREATEST(COALESCE(last_used_at, ?), ?)", at, at))
	if result.Error != nil {
		return persistenceError("touch api key")
	}
	if result.RowsAffected == 0 {
		return identity.ErrCredentialDisabled
	}
	return nil
}
