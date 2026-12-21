// Package identityrepo implements platform identity persistence with pgx.
package identityrepo

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

type rowScanner interface {
	Scan(dest ...any) error
}

// IdentityRepository implements identity.IdentityRepository using PostgreSQL.
type IdentityRepository struct {
	pool *pgxpool.Pool
}

// NewIdentityRepository creates a pgx-backed identity repository.
func NewIdentityRepository(pool *pgxpool.Pool) *IdentityRepository {
	return &IdentityRepository{pool: pool}
}

func (r *IdentityRepository) executor(ctx context.Context) database.Executor {
	return database.ExecutorFromContext(ctx, r.pool)
}

// FindAppByID loads an app by UUID.
func (r *IdentityRepository) FindAppByID(ctx context.Context, appID string) (identity.App, bool, error) {
	if !database.IsUUID(appID) {
		return identity.App{}, false, nil
	}
	exec := r.executor(ctx)
	if exec == nil {
		return identity.App{}, false, persistenceError("find app")
	}
	var app identity.App
	var status string
	err := exec.QueryRow(ctx, `SELECT id::text, code, name, status, created_at, updated_at
		FROM apps WHERE id = $1::uuid`, appID).
		Scan(&app.ID, &app.Code, &app.Name, &status, &app.CreatedAt, &app.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.App{}, false, nil
	}
	if err != nil {
		return identity.App{}, false, persistenceError("find app")
	}
	app.Status = identity.Status(status)
	return app, true, nil
}

// FindAccountByID loads an account by UUID.
func (r *IdentityRepository) FindAccountByID(ctx context.Context, accountID string) (identity.Account, bool, error) {
	if !database.IsUUID(accountID) {
		return identity.Account{}, false, nil
	}
	exec := r.executor(ctx)
	if exec == nil {
		return identity.Account{}, false, persistenceError("find account")
	}
	var account identity.Account
	var status string
	err := exec.QueryRow(ctx, `SELECT id::text, status, created_at, updated_at
		FROM accounts WHERE id = $1::uuid`, accountID).
		Scan(&account.ID, &status, &account.CreatedAt, &account.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Account{}, false, nil
	}
	if err != nil {
		return identity.Account{}, false, persistenceError("find account")
	}
	account.Status = identity.Status(status)
	return account, true, nil
}

// FindPrincipalByID loads an app-scoped principal by app and principal ID.
func (r *IdentityRepository) FindPrincipalByID(ctx context.Context, appID, principalID string) (identity.Principal, bool, error) {
	if !database.IsUUID(appID) || !database.IsUUID(principalID) {
		return identity.Principal{}, false, nil
	}
	exec := r.executor(ctx)
	if exec == nil {
		return identity.Principal{}, false, persistenceError("find principal")
	}
	principal, err := scanPrincipal(exec.QueryRow(ctx, `SELECT id::text, app_id::text,
		COALESCE(account_id::text, ''), principal_type,
		COALESCE(display_name, ''), COALESCE(avatar_url, ''),
		status, created_at, updated_at
		FROM principals WHERE app_id = $1::uuid AND id = $2::uuid`, appID, principalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Principal{}, false, nil
	}
	if err != nil {
		return identity.Principal{}, false, persistenceError("find principal")
	}
	return principal, true, nil
}

// EnsureAccountForExternalIdentity returns the account bound to an external
// identity, creating account and mapping atomically when absent. Concurrent
// creation is resolved by the unique constraint plus a reread, never locks.
func (r *IdentityRepository) EnsureAccountForExternalIdentity(ctx context.Context, input identity.ExternalIdentityInput) (identity.Account, identity.ExternalIdentity, error) {
	exec := r.executor(ctx)
	if exec == nil {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity")
	}
	account, externalIdentity, found, err := findAccountAndExternalIdentity(ctx, exec, input)
	if err != nil {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity lookup")
	}
	if found {
		return account, externalIdentity, nil
	}

	account, externalIdentity, err = insertAccountAndExternalIdentity(ctx, exec, input)
	if err == nil {
		return account, externalIdentity, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity insert")
	}

	// A concurrent transaction inserted the same external identity first.
	account, externalIdentity, found, err = findAccountAndExternalIdentity(ctx, exec, input)
	if err != nil {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity reread")
	}
	if !found {
		return identity.Account{}, identity.ExternalIdentity{}, persistenceError("ensure external identity conflict unresolved")
	}
	return account, externalIdentity, nil
}

func findAccountAndExternalIdentity(ctx context.Context, exec database.Executor, input identity.ExternalIdentityInput) (identity.Account, identity.ExternalIdentity, bool, error) {
	var account identity.Account
	var externalIdentity identity.ExternalIdentity
	var accountStatus string
	err := exec.QueryRow(ctx, `SELECT a.id::text, a.status, a.created_at, a.updated_at,
		e.id::text, e.account_id::text, e.provider, e.issuer, e.subject, e.created_at, e.updated_at
		FROM external_identities e
		JOIN accounts a ON a.id = e.account_id
		WHERE e.provider = $1 AND e.issuer = $2 AND e.subject = $3`,
		input.Provider, input.Issuer, input.Subject).
		Scan(&account.ID, &accountStatus, &account.CreatedAt, &account.UpdatedAt,
			&externalIdentity.ID, &externalIdentity.AccountID, &externalIdentity.Provider,
			&externalIdentity.Issuer, &externalIdentity.Subject,
			&externalIdentity.CreatedAt, &externalIdentity.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Account{}, identity.ExternalIdentity{}, false, nil
	}
	if err != nil {
		return identity.Account{}, identity.ExternalIdentity{}, false, err
	}
	account.Status = identity.Status(accountStatus)
	return account, externalIdentity, true, nil
}

func insertAccountAndExternalIdentity(ctx context.Context, exec database.Executor, input identity.ExternalIdentityInput) (identity.Account, identity.ExternalIdentity, error) {
	var account identity.Account
	var accountStatus string
	if err := exec.QueryRow(ctx, `INSERT INTO accounts (status) VALUES ('ACTIVE')
		RETURNING id::text, status, created_at, updated_at`).
		Scan(&account.ID, &accountStatus, &account.CreatedAt, &account.UpdatedAt); err != nil {
		return identity.Account{}, identity.ExternalIdentity{}, err
	}
	account.Status = identity.Status(accountStatus)

	var externalIdentity identity.ExternalIdentity
	err := exec.QueryRow(ctx, `INSERT INTO external_identities (account_id, provider, issuer, subject)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT (provider, issuer, subject) DO NOTHING
		RETURNING id::text, account_id::text, provider, issuer, subject, created_at, updated_at`,
		account.ID, input.Provider, input.Issuer, input.Subject).
		Scan(&externalIdentity.ID, &externalIdentity.AccountID, &externalIdentity.Provider,
			&externalIdentity.Issuer, &externalIdentity.Subject,
			&externalIdentity.CreatedAt, &externalIdentity.UpdatedAt)
	if err == nil {
		return account, externalIdentity, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		// A concurrent transaction inserted the same external identity first.
		// Remove the unused candidate account in a separate statement so it is
		// visible to the DELETE, then let the caller reread the winner.
		if _, deleteErr := exec.Exec(ctx, `DELETE FROM accounts WHERE id = $1::uuid`, account.ID); deleteErr != nil {
			return identity.Account{}, identity.ExternalIdentity{}, deleteErr
		}
		return identity.Account{}, identity.ExternalIdentity{}, pgx.ErrNoRows
	}
	return identity.Account{}, identity.ExternalIdentity{}, err
}

// EnsurePrincipal returns the app-scoped account-backed principal, creating it
// when absent. Unique conflicts reread the existing row.
func (r *IdentityRepository) EnsurePrincipal(ctx context.Context, input identity.PrincipalUpsert) (identity.Principal, error) {
	if !database.IsUUID(input.AppID) || !database.IsUUID(input.AccountID) || !input.PrincipalType.Valid() {
		return identity.Principal{}, identity.ErrInvalidIdentityInput
	}
	exec := r.executor(ctx)
	if exec == nil {
		return identity.Principal{}, persistenceError("ensure principal")
	}
	displayName := nullableText(input.Profile.DisplayName)
	avatarURL := nullableText(input.Profile.AvatarURL)
	principal, err := scanPrincipal(exec.QueryRow(ctx, `INSERT INTO principals
		(app_id, account_id, principal_type, display_name, avatar_url)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)
		ON CONFLICT (app_id, account_id) WHERE account_id IS NOT NULL DO NOTHING
		RETURNING id::text, app_id::text,
		       COALESCE(account_id::text, ''), principal_type,
		       COALESCE(display_name, ''), COALESCE(avatar_url, ''),
		       status, created_at, updated_at`,
		input.AppID, input.AccountID, string(input.PrincipalType), displayName, avatarURL))
	if err == nil {
		return principal, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return identity.Principal{}, persistenceError("ensure principal insert")
	}

	principal, err = scanPrincipal(exec.QueryRow(ctx, `SELECT id::text, app_id::text,
		COALESCE(account_id::text, ''), principal_type,
		COALESCE(display_name, ''), COALESCE(avatar_url, ''),
		status, created_at, updated_at
		FROM principals WHERE app_id = $1::uuid AND account_id = $2::uuid`,
		input.AppID, input.AccountID))
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Principal{}, persistenceError("ensure principal conflict unresolved")
	}
	if err != nil {
		return identity.Principal{}, persistenceError("ensure principal reread")
	}
	return principal, nil
}

func scanPrincipal(row rowScanner) (identity.Principal, error) {
	var principal identity.Principal
	var accountID, displayName, avatarURL, principalType, status string
	if err := row.Scan(&principal.ID, &principal.AppID, &accountID, &principalType,
		&displayName, &avatarURL, &status, &principal.CreatedAt, &principal.UpdatedAt); err != nil {
		return identity.Principal{}, err
	}
	if accountID != "" {
		principal.AccountID = &accountID
	}
	if displayName != "" {
		principal.DisplayName = &displayName
	}
	if avatarURL != "" {
		principal.AvatarURL = &avatarURL
	}
	principal.PrincipalType = identity.PrincipalType(principalType)
	principal.Status = identity.Status(status)
	return principal, nil
}

func nullableText(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}
