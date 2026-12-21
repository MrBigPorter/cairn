package identityrepo

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model"
)

type accountExternalIdentityRow struct {
	AccountID          string    `gorm:"column:account_id"`
	AccountStatus      string    `gorm:"column:account_status"`
	AccountCreatedAt   time.Time `gorm:"column:account_created_at"`
	AccountUpdatedAt   time.Time `gorm:"column:account_updated_at"`
	ExternalIdentityID string    `gorm:"column:external_identity_id"`
	ExternalAccountID  string    `gorm:"column:external_account_id"`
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
		ID:        row.ID,
		Code:      row.Code,
		Name:      row.Name,
		Status:    identity.Status(row.Status),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func accountFromModel(row model.Account) identity.Account {
	return identity.Account{
		ID:        row.ID,
		Status:    identity.Status(row.Status),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func principalFromModel(row model.Principal) identity.Principal {
	principal := identity.Principal{
		ID:            row.ID,
		AppID:         row.AppID,
		PrincipalType: identity.PrincipalType(row.PrincipalType),
		Status:        identity.Status(row.Status),
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
	if row.AccountID != "" {
		value := row.AccountID
		principal.AccountID = &value
	}
	if row.DisplayName != "" {
		value := row.DisplayName
		principal.DisplayName = &value
	}
	if row.AvatarURL != "" {
		value := row.AvatarURL
		principal.AvatarURL = &value
	}
	return principal
}

func externalIdentityFromModel(row model.ExternalIdentity) identity.ExternalIdentity {
	return identity.ExternalIdentity{
		ID:        row.ID,
		AccountID: row.AccountID,
		Provider:  row.Provider,
		Issuer:    row.Issuer,
		Subject:   row.Subject,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func apiKeyFromModel(row model.APIKey) (identity.APIKey, error) {
	scopes, err := decodeScopes(row.Scopes)
	if err != nil {
		return identity.APIKey{}, err
	}
	return identity.APIKey{
		ID:         row.ID,
		AppID:      row.AppID,
		Name:       row.Name,
		KeyPrefix:  row.KeyPrefix,
		KeyHash:    row.KeyHash,
		Scopes:     scopes,
		Status:     identity.APIKeyStatus(row.Status),
		LastUsedAt: row.LastUsedAt,
		CreatedAt:  row.CreatedAt,
		RevokedAt:  row.RevokedAt,
	}, nil
}

func decodeScopes(raw string) ([]string, error) {
	if raw == "" {
		return []string{}, nil
	}
	var scopes []string
	if err := json.Unmarshal([]byte(raw), &scopes); err != nil {
		return nil, fmt.Errorf("decode api key scopes: %w", err)
	}
	return scopes, nil
}

func appIdentitySourceFromModel(row model.AppIdentitySource) identity.AppIdentitySource {
	return identity.AppIdentitySource{
		AppID:     row.AppID,
		Provider:  row.Provider,
		Issuer:    row.Issuer,
		CreatedAt: row.CreatedAt,
	}
}

func apiKeyColumns(prefix string) string {
	return fmt.Sprintf(`%[1]sid::text AS id, %[1]sapp_id::text AS app_id, %[1]sname,
		%[1]skey_prefix, %[1]skey_hash, array_to_json(%[1]sscopes)::text AS scopes,
		%[1]sstatus, %[1]slast_used_at, %[1]screated_at, %[1]srevoked_at`, prefix)
}

const principalColumns = `id::text AS id, app_id::text AS app_id,
	COALESCE(account_id::text, '') AS account_id, principal_type,
	COALESCE(display_name, '') AS display_name, COALESCE(avatar_url, '') AS avatar_url,
	status, created_at, updated_at`
