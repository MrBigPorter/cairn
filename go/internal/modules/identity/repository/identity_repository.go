// Package identityrepo implements platform identity persistence with GORM.
package identityrepo

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// IdentityRepository implements identity.IdentityRepository using PostgreSQL.
type IdentityRepository struct {
	base
}

// NewIdentityRepository creates a GORM-backed identity repository.
func NewIdentityRepository(db *gorm.DB) *IdentityRepository {
	return &IdentityRepository{base: base{db: db}}
}

// FindAppByID loads an app by UUID.
func (r *IdentityRepository) FindAppByID(ctx context.Context, appID string) (identity.App, bool, error) {
	parsedAppID, ok := database.ParseUUID(appID)
	if !ok {
		return identity.App{}, false, nil
	}
	db, err := r.resolve(ctx, "find app")
	if err != nil {
		return identity.App{}, false, err
	}
	var row model.App
	err = db.Model(&model.App{}).
		Select("id, code, name, status, created_at, updated_at").
		Where("id = ?", parsedAppID).
		Take(&row).Error
	if database.IsNotFound(err) {
		return identity.App{}, false, nil
	}
	if err != nil {
		return identity.App{}, false, persistenceError("find app")
	}
	return appFromModel(row), true, nil
}

// FindAccountByID loads an account by UUID.
func (r *IdentityRepository) FindAccountByID(ctx context.Context, accountID string) (identity.Account, bool, error) {
	parsedAccountID, ok := database.ParseUUID(accountID)
	if !ok {
		return identity.Account{}, false, nil
	}
	db, err := r.resolve(ctx, "find account")
	if err != nil {
		return identity.Account{}, false, err
	}
	var row model.Account
	err = db.Model(&model.Account{}).
		Select("id, status, created_at, updated_at").
		Where("id = ?", parsedAccountID).
		Take(&row).Error
	if database.IsNotFound(err) {
		return identity.Account{}, false, nil
	}
	if err != nil {
		return identity.Account{}, false, persistenceError("find account")
	}
	return accountFromModel(row), true, nil
}

// FindPrincipalByID loads an app-scoped principal by app and principal ID.
func (r *IdentityRepository) FindPrincipalByID(ctx context.Context, appID, principalID string) (identity.Principal, bool, error) {
	parsedAppID, appOK := database.ParseUUID(appID)
	parsedPrincipalID, principalOK := database.ParseUUID(principalID)
	if !appOK || !principalOK {
		return identity.Principal{}, false, nil
	}
	db, err := r.resolve(ctx, "find principal")
	if err != nil {
		return identity.Principal{}, false, err
	}
	var row model.Principal
	err = db.Model(&model.Principal{}).
		Select(principalColumns).
		Where("app_id = ? AND id = ?", parsedAppID, parsedPrincipalID).
		Take(&row).Error
	if database.IsNotFound(err) {
		return identity.Principal{}, false, nil
	}
	if err != nil {
		return identity.Principal{}, false, persistenceError("find principal")
	}
	return principalFromModel(row), true, nil
}

// EnsureAccountForExternalIdentity returns the account bound to an external
// identity, creating account and mapping atomically when absent. Concurrent
// creation is resolved by the unique constraint plus a reread, never locks.
func (r *IdentityRepository) EnsureAccountForExternalIdentity(ctx context.Context, input identity.ExternalIdentityInput) (identity.Account, identity.ExternalIdentity, error) {
	db, err := r.resolve(ctx, "ensure external identity")
	if err != nil {
		return identity.Account{}, identity.ExternalIdentity{}, err
	}
	account, externalIdentity, found, err := findAccountAndExternalIdentity(ctx, db, input)
	if err != nil {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity lookup")
	}
	if found {
		return account, externalIdentity, nil
	}

	account, externalIdentity, err = insertAccountAndExternalIdentity(ctx, db, input)
	if err == nil {
		return account, externalIdentity, nil
	}
	if !database.IsNotFound(err) {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity insert")
	}

	// A concurrent transaction inserted the same external identity first.
	account, externalIdentity, found, err = findAccountAndExternalIdentity(ctx, db, input)
	if err != nil {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity reread")
	}
	if !found {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity conflict unresolved")
	}
	return account, externalIdentity, nil
}

func findAccountAndExternalIdentity(ctx context.Context, db *gorm.DB, input identity.ExternalIdentityInput) (identity.Account, identity.ExternalIdentity, bool, error) {
	var row accountExternalIdentityRow
	result := db.Raw(`SELECT a.id AS account_id, a.status AS account_status,
		a.created_at AS account_created_at, a.updated_at AS account_updated_at,
		e.id AS external_identity_id, e.account_id AS external_account_id,
		e.provider, e.issuer, e.subject,
		e.created_at AS external_created_at, e.updated_at AS external_updated_at
		FROM external_identities e
		JOIN accounts a ON a.id = e.account_id
		WHERE e.provider = $1 AND e.issuer = $2 AND e.subject = $3`,
		input.Provider, input.Issuer, input.Subject).
		WithContext(ctx).
		Scan(&row)
	if result.Error != nil {
		return identity.Account{}, identity.ExternalIdentity{}, false, result.Error
	}
	if result.RowsAffected == 0 {
		return identity.Account{}, identity.ExternalIdentity{}, false, nil
	}
	accountRow, externalRow := row.models()
	return accountFromModel(accountRow), externalIdentityFromModel(externalRow), true, nil
}

func insertAccountAndExternalIdentity(ctx context.Context, db *gorm.DB, input identity.ExternalIdentityInput) (identity.Account, identity.ExternalIdentity, error) {
	accountRow := model.Account{}
	if err := db.WithContext(ctx).Clauses(clause.Returning{}).Create(&accountRow).Error; err != nil {
		return identity.Account{}, identity.ExternalIdentity{}, err
	}

	externalRow := model.ExternalIdentity{
		AccountID: accountRow.ID,
		Provider:  input.Provider,
		Issuer:    input.Issuer,
		Subject:   input.Subject,
	}
	result := db.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns:   []clause.Column{{Name: "provider"}, {Name: "issuer"}, {Name: "subject"}},
				DoNothing: true,
			},
			clause.Returning{},
		).
		Create(&externalRow)
	if result.Error != nil {
		return identity.Account{}, identity.ExternalIdentity{}, result.Error
	}
	if result.RowsAffected == 0 {
		// A concurrent transaction inserted the same external identity first.
		// Remove the unused candidate account in a separate statement so it is
		// visible to the DELETE, then let the caller reread the winner.
		if deleteErr := db.WithContext(ctx).
			Where("id = ?", accountRow.ID).
			Delete(&model.Account{}).Error; deleteErr != nil {
			return identity.Account{}, identity.ExternalIdentity{}, deleteErr
		}
		return identity.Account{}, identity.ExternalIdentity{}, gorm.ErrRecordNotFound
	}
	return accountFromModel(accountRow), externalIdentityFromModel(externalRow), nil
}

// EnsurePrincipal returns the app-scoped account-backed principal, creating it
// when absent. Unique conflicts reread the existing row.
func (r *IdentityRepository) EnsurePrincipal(ctx context.Context, input identity.PrincipalUpsert) (identity.Principal, error) {
	appID, appOK := database.ParseUUID(input.AppID)
	accountID, accountOK := database.ParseUUID(input.AccountID)
	if !appOK || !accountOK || !input.PrincipalType.Valid() {
		return identity.Principal{}, identity.ErrInvalidIdentityInput
	}
	db, err := r.resolve(ctx, "ensure principal")
	if err != nil {
		return identity.Principal{}, err
	}
	var displayName, avatarURL any
	if value := nullableText(input.Profile.DisplayName); value != nil {
		displayName = *value
	}
	if value := nullableText(input.Profile.AvatarURL); value != nil {
		avatarURL = *value
	}
	var row model.Principal
	result := db.Raw(`INSERT INTO principals
		(app_id, account_id, principal_type, display_name, avatar_url)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (app_id, account_id) WHERE account_id IS NOT NULL DO NOTHING
		RETURNING `+principalColumns,
		appID, accountID, string(input.PrincipalType), displayName, avatarURL).
		WithContext(ctx).
		Scan(&row)
	if result.Error != nil {
		return identity.Principal{}, persistenceError("ensure principal insert")
	}
	if result.RowsAffected > 0 {
		return principalFromModel(row), nil
	}

	var existing model.Principal
	err = db.Model(&model.Principal{}).
		Select(principalColumns).
		Where("app_id = ? AND account_id = ?", appID, accountID).
		Take(&existing).Error
	if database.IsNotFound(err) {
		return identity.Principal{}, persistenceError("ensure principal conflict unresolved")
	}
	if err != nil {
		return identity.Principal{}, persistenceError("ensure principal reread")
	}
	return principalFromModel(existing), nil
}

func nullableText(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}
