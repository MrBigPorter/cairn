package identityrepo

import (
	"context"

	"gorm.io/gorm"

	"github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// AppIdentitySourceRepository implements identity.AppIdentitySourceRepository.
type AppIdentitySourceRepository struct {
	base
}

// NewAppIdentitySourceRepository creates a GORM-backed source allowlist repository.
func NewAppIdentitySourceRepository(db *gorm.DB) *AppIdentitySourceRepository {
	return &AppIdentitySourceRepository{base: base{db: db}}
}

// Exists reports whether the app registered the provider/issuer namespace.
func (r *AppIdentitySourceRepository) Exists(ctx context.Context, appID, provider, issuer string) (bool, error) {
	parsedAppID, ok := database.ParseUUID(appID)
	if !ok {
		return false, nil
	}
	db, err := r.resolve(ctx, "check identity source")
	if err != nil {
		return false, err
	}
	var count int64
	if err := db.Model(&model.AppIdentitySource{}).
		Where("app_id = ? AND provider = ? AND issuer = ?", parsedAppID, provider, issuer).
		Count(&count).Error; err != nil {
		return false, persistenceError("check identity source")
	}
	return count > 0, nil
}
