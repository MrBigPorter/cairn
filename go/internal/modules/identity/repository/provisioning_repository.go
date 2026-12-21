package identityrepo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// ProvisioningRepository implements identity.IdentityProvisioningRepository
// using PostgreSQL for controlled app, identity source, and API key changes.
type ProvisioningRepository struct {
	base
}

// NewProvisioningRepository creates a GORM-backed provisioning repository.
func NewProvisioningRepository(db *gorm.DB) *ProvisioningRepository {
	return &ProvisioningRepository{base: base{db: db}}
}

// CreateApp inserts a new active app.
func (r *ProvisioningRepository) CreateApp(ctx context.Context, input identity.AppCreateInput) (identity.App, error) {
	db, err := r.resolve(ctx, "create app")
	if err != nil {
		return identity.App{}, err
	}
	row := model.App{Code: input.Code, Name: input.Name}
	if err := db.WithContext(ctx).Clauses(clause.Returning{}).Create(&row).Error; err != nil {
		return identity.App{}, provisioningError("create app", err)
	}
	return appFromModel(row), nil
}

// SetAppStatus updates an app's lifecycle status.
func (r *ProvisioningRepository) SetAppStatus(ctx context.Context, appCode string, status identity.Status) (identity.App, error) {
	if !status.Valid() {
		return identity.App{}, fmt.Errorf("%w: invalid app status", identity.ErrInvalidIdentityInput)
	}
	db, err := r.resolve(ctx, "set app status")
	if err != nil {
		return identity.App{}, err
	}
	var row model.App
	result := db.Raw(`UPDATE apps
		SET status = $2, updated_at = now()
		WHERE code = $1
		RETURNING id::text AS id, code, name, status, created_at, updated_at`,
		appCode, string(status)).
		WithContext(ctx).
		Scan(&row)
	if result.Error != nil {
		return identity.App{}, provisioningError("set app status", result.Error)
	}
	if result.RowsAffected == 0 {
		return identity.App{}, fmt.Errorf("%w: app not found", identity.ErrNotFound)
	}
	return appFromModel(row), nil
}

// AddIdentitySource registers an allowed provider/issuer namespace for an app.
func (r *ProvisioningRepository) AddIdentitySource(ctx context.Context, appCode, provider, issuer string) (identity.AppIdentitySource, error) {
	db, err := r.resolve(ctx, "add identity source")
	if err != nil {
		return identity.AppIdentitySource{}, err
	}
	appID, found, err := findAppIDByCode(ctx, db, appCode)
	if err != nil {
		return identity.AppIdentitySource{}, persistenceError("add identity source app lookup")
	}
	if !found {
		return identity.AppIdentitySource{}, fmt.Errorf("%w: app not found", identity.ErrNotFound)
	}
	row := model.AppIdentitySource{AppID: appID, Provider: provider, Issuer: issuer}
	if err := db.WithContext(ctx).Clauses(clause.Returning{}).Create(&row).Error; err != nil {
		return identity.AppIdentitySource{}, provisioningError("add identity source", err)
	}
	return appIdentitySourceFromModel(row), nil
}

// CreateAPIKey stores a new named API key hash under an app. Plaintext never
// reaches this method.
func (r *ProvisioningRepository) CreateAPIKey(ctx context.Context, input identity.APIKeyCreateInput) (identity.APIKey, error) {
	db, err := r.resolve(ctx, "create api key")
	if err != nil {
		return identity.APIKey{}, err
	}
	appID, found, err := findAppIDByCode(ctx, db, input.AppCode)
	if err != nil {
		return identity.APIKey{}, persistenceError("create api key app lookup")
	}
	if !found {
		return identity.APIKey{}, fmt.Errorf("%w: app not found", identity.ErrNotFound)
	}
	var row model.APIKey
	result := db.Raw(`INSERT INTO api_keys
		(app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING `+apiKeyColumns(""),
		appID, input.Name, input.KeyPrefix, input.KeyHash, input.Scopes).
		WithContext(ctx).
		Scan(&row)
	if result.Error != nil {
		return identity.APIKey{}, provisioningError("create api key", result.Error)
	}
	key, err := apiKeyFromModel(row)
	if err != nil {
		return identity.APIKey{}, persistenceError("create api key")
	}
	return key, nil
}

// RevokeAPIKey marks a named key REVOKED with a paired revoked_at. Repeated
// revocation is idempotent and preserves the original revoked_at.
func (r *ProvisioningRepository) RevokeAPIKey(ctx context.Context, appCode, name string, revokedAt time.Time) (identity.APIKey, error) {
	db, err := r.resolve(ctx, "revoke api key")
	if err != nil {
		return identity.APIKey{}, err
	}
	var row model.APIKey
	result := db.Raw(`UPDATE api_keys k
		SET status = 'REVOKED', revoked_at = COALESCE(k.revoked_at, $3)
		FROM apps a
		WHERE a.id = k.app_id AND a.code = $1 AND k.name = $2
		RETURNING `+apiKeyColumns("k."),
		appCode, name, revokedAt.UTC()).
		WithContext(ctx).
		Scan(&row)
	if result.Error != nil {
		return identity.APIKey{}, provisioningError("revoke api key", result.Error)
	}
	if result.RowsAffected == 0 {
		return identity.APIKey{}, fmt.Errorf("%w: api key not found", identity.ErrNotFound)
	}
	key, err := apiKeyFromModel(row)
	if err != nil {
		return identity.APIKey{}, persistenceError("revoke api key")
	}
	return key, nil
}

func findAppIDByCode(ctx context.Context, db *gorm.DB, code string) (string, bool, error) {
	var row model.App
	err := db.WithContext(ctx).
		Model(&model.App{}).
		Select("id::text AS id").
		Where("code = ?", code).
		Take(&row).Error
	if database.IsNotFound(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return row.ID, true, nil
}

// provisioningError maps database constraint violations to typed domain errors
// without leaking driver details.
func provisioningError(operation string, err error) error {
	switch database.SQLState(err) {
	case "23505", "23503", "23514", "22P02":
		return fmt.Errorf("%w: %s rejected by database constraint", identity.ErrInvalidIdentityInput, operation)
	}
	if errors.Is(err, identity.ErrInvalidIdentityInput) {
		return err
	}
	return persistenceError(operation)
}
