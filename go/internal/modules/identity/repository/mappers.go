package identityrepo

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model"
)

type accountExternalIdentityRow struct {
	AccountID          uuid.UUID `gorm:"column:account_id"`
	AccountStatus      string    `gorm:"column:account_status"`
	AccountCreatedAt   time.Time `gorm:"column:account_created_at"`
	AccountUpdatedAt   time.Time `gorm:"column:account_updated_at"`
	ExternalIdentityID uuid.UUID `gorm:"column:external_identity_id"`
	ExternalAccountID  uuid.UUID `gorm:"column:external_account_id"`
	Provider           string    `gorm:"column:provider"`
	Issuer             string    `gorm:"column:issuer"`
	Subject            string    `gorm:"column:subject"`
	ExternalCreatedAt  time.Time `gorm:"column:external_created_at"`
	ExternalUpdatedAt  time.Time `gorm:"column:external_updated_at"`
}

func (row accountExternalIdentityRow) models() (model.Account, model.ExternalIdentity) {
	return model.Account{
		ID:        row.AccountID,
		Status:    row.AccountStatus,
		CreatedAt: row.AccountCreatedAt,
		UpdatedAt: row.AccountUpdatedAt,
	}, model.ExternalIdentity{
		ID:        row.ExternalIdentityID,
		AccountID: row.ExternalAccountID,
		Provider:  row.Provider,
		Issuer:    row.Issuer,
		Subject:   row.Subject,
		CreatedAt: row.ExternalCreatedAt,
		UpdatedAt: row.ExternalUpdatedAt,
	}
}

func appFromModel(row model.App) identity.App {
	return identity.App{
		ID:        row.ID.String(),
		Code:      row.Code,
		Name:      row.Name,
		Status:    identity.Status(row.Status),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func accountFromModel(row model.Account) identity.Account {
	return identity.Account{
		ID:        row.ID.String(),
		Status:    identity.Status(row.Status),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func principalFromModel(row model.Principal) identity.Principal {
	principal := identity.Principal{
		ID:            row.ID.String(),
		AppID:         row.AppID.String(),
		PrincipalType: identity.PrincipalType(row.PrincipalType),
		Status:        identity.Status(row.Status),
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
	if row.AccountID != nil {
		value := row.AccountID.String()
		principal.AccountID = &value
	}
	if row.DisplayName != nil {
		value := *row.DisplayName
		principal.DisplayName = &value
	}
	if row.AvatarURL != nil {
		value := *row.AvatarURL
		principal.AvatarURL = &value
	}
	return principal
}

func externalIdentityFromModel(row model.ExternalIdentity) identity.ExternalIdentity {
	return identity.ExternalIdentity{
		ID:        row.ID.String(),
		AccountID: row.AccountID.String(),
		Provider:  row.Provider,
		Issuer:    row.Issuer,
		Subject:   row.Subject,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func apiKeyFromModel(row model.APIKey) identity.APIKey {
	scopes := make([]string, len(row.Scopes))
	copy(scopes, row.Scopes)
	return identity.APIKey{
		ID:         row.ID.String(),
		AppID:      row.AppID.String(),
		Name:       row.Name,
		KeyPrefix:  row.KeyPrefix,
		KeyHash:    row.KeyHash,
		Scopes:     scopes,
		Status:     identity.APIKeyStatus(row.Status),
		LastUsedAt: row.LastUsedAt,
		CreatedAt:  row.CreatedAt,
		RevokedAt:  row.RevokedAt,
	}
}

func appIdentitySourceFromModel(row model.AppIdentitySource) identity.AppIdentitySource {
	return identity.AppIdentitySource{
		AppID:     row.AppID.String(),
		Provider:  row.Provider,
		Issuer:    row.Issuer,
		CreatedAt: row.CreatedAt,
	}
}

func apiKeyColumns(prefix string) string {
	return fmt.Sprintf(`%[1]sid AS id, %[1]sapp_id AS app_id, %[1]sname AS name,
		%[1]skey_prefix AS key_prefix, %[1]skey_hash AS key_hash, %[1]sscopes AS scopes,
		%[1]sstatus AS status, %[1]slast_used_at AS last_used_at,
		%[1]screated_at AS created_at, %[1]srevoked_at AS revoked_at`, prefix)
}

const principalColumns = `id, app_id, account_id, principal_type,
	display_name, avatar_url, status, created_at, updated_at`
