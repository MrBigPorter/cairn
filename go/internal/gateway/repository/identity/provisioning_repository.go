package identityrepo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// ProvisioningRepository implements identity.IdentityProvisioningRepository
// using PostgreSQL for controlled app, identity source, and API key changes.
type ProvisioningRepository struct {
	pool *pgxpool.Pool
}

// NewProvisioningRepository creates a pgx-backed provisioning repository.
func NewProvisioningRepository(pool *pgxpool.Pool) *ProvisioningRepository {
	return &ProvisioningRepository{pool: pool}
}

func (r *ProvisioningRepository) executor(ctx context.Context) database.Executor {
	return database.ExecutorFromContext(ctx, r.pool)
}

// CreateApp inserts a new active app.
func (r *ProvisioningRepository) CreateApp(ctx context.Context, input identity.AppCreateInput) (identity.App, error) {
	exec := r.executor(ctx)
	if exec == nil {
		return identity.App{}, persistenceError("create app")
	}
	var app identity.App
	var status string
	err := exec.QueryRow(ctx, `INSERT INTO apps (code, name)
		VALUES ($1, $2)
		RETURNING id::text, code, name, status, created_at, updated_at`,
		input.Code, input.Name).
		Scan(&app.ID, &app.Code, &app.Name, &status, &app.CreatedAt, &app.UpdatedAt)
	if err != nil {
		return identity.App{}, provisioningError("create app", err)
	}
	app.Status = identity.Status(status)
	return app, nil
}

// SetAppStatus updates an app's lifecycle status.
func (r *ProvisioningRepository) SetAppStatus(ctx context.Context, appCode string, status identity.Status) (identity.App, error) {
	if !status.Valid() {
		return identity.App{}, fmt.Errorf("%w: invalid app status", identity.ErrInvalidIdentityInput)
	}
	exec := r.executor(ctx)
	if exec == nil {
		return identity.App{}, persistenceError("set app status")
	}
	var app identity.App
	var scannedStatus string
	err := exec.QueryRow(ctx, `UPDATE apps
		SET status = $2, updated_at = now()
		WHERE code = $1
		RETURNING id::text, code, name, status, created_at, updated_at`,
		appCode, string(status)).
		Scan(&app.ID, &app.Code, &app.Name, &scannedStatus, &app.CreatedAt, &app.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.App{}, fmt.Errorf("%w: app not found", identity.ErrNotFound)
	}
	if err != nil {
		return identity.App{}, provisioningError("set app status", err)
	}
	app.Status = identity.Status(scannedStatus)
	return app, nil
}

// AddIdentitySource registers an allowed provider/issuer namespace for an app.
func (r *ProvisioningRepository) AddIdentitySource(ctx context.Context, appCode, provider, issuer string) (identity.AppIdentitySource, error) {
	exec := r.executor(ctx)
	if exec == nil {
		return identity.AppIdentitySource{}, persistenceError("add identity source")
	}
	appID, found, err := findAppIDByCode(ctx, exec, appCode)
	if err != nil {
		return identity.AppIdentitySource{}, persistenceError("add identity source app lookup")
	}
	if !found {
		return identity.AppIdentitySource{}, fmt.Errorf("%w: app not found", identity.ErrNotFound)
	}
	var source identity.AppIdentitySource
	err = exec.QueryRow(ctx, `INSERT INTO app_identity_sources (app_id, provider, issuer)
		VALUES ($1::uuid, $2, $3)
		RETURNING app_id::text, provider, issuer, created_at`,
		appID, provider, issuer).
		Scan(&source.AppID, &source.Provider, &source.Issuer, &source.CreatedAt)
	if err != nil {
		return identity.AppIdentitySource{}, provisioningError("add identity source", err)
	}
	return source, nil
}

// CreateAPIKey stores a new named API key hash under an app. Plaintext never
// reaches this method.
func (r *ProvisioningRepository) CreateAPIKey(ctx context.Context, input identity.APIKeyCreateInput) (identity.APIKey, error) {
	exec := r.executor(ctx)
	if exec == nil {
		return identity.APIKey{}, persistenceError("create api key")
	}
	appID, found, err := findAppIDByCode(ctx, exec, input.AppCode)
	if err != nil {
		return identity.APIKey{}, persistenceError("create api key app lookup")
	}
	if !found {
		return identity.APIKey{}, fmt.Errorf("%w: app not found", identity.ErrNotFound)
	}
	key, err := scanProvisionedAPIKey(exec.QueryRow(ctx, `INSERT INTO api_keys
		(app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING id::text, app_id::text, name, key_prefix, key_hash, scopes, status,
			last_used_at, created_at, revoked_at`,
		appID, input.Name, input.KeyPrefix, input.KeyHash, input.Scopes))
	if err != nil {
		return identity.APIKey{}, provisioningError("create api key", err)
	}
	return key, nil
}

// RevokeAPIKey marks a named key REVOKED with a paired revoked_at. Repeated
// revocation is idempotent and preserves the original revoked_at.
func (r *ProvisioningRepository) RevokeAPIKey(ctx context.Context, appCode, name string, revokedAt time.Time) (identity.APIKey, error) {
	exec := r.executor(ctx)
	if exec == nil {
		return identity.APIKey{}, persistenceError("revoke api key")
	}
	key, err := scanProvisionedAPIKey(exec.QueryRow(ctx, `UPDATE api_keys k
		SET status = 'REVOKED', revoked_at = COALESCE(k.revoked_at, $3)
		FROM apps a
		WHERE a.id = k.app_id AND a.code = $1 AND k.name = $2
		RETURNING k.id::text, k.app_id::text, k.name, k.key_prefix, k.key_hash, k.scopes,
			k.status, k.last_used_at, k.created_at, k.revoked_at`,
		appCode, name, revokedAt.UTC()))
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.APIKey{}, fmt.Errorf("%w: api key not found", identity.ErrNotFound)
	}
	if err != nil {
		return identity.APIKey{}, provisioningError("revoke api key", err)
	}
	return key, nil
}

func findAppIDByCode(ctx context.Context, exec database.Executor, code string) (string, bool, error) {
	var id string
	err := exec.QueryRow(ctx, `SELECT id::text FROM apps WHERE code = $1`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

func scanProvisionedAPIKey(row rowScanner) (identity.APIKey, error) {
	var key identity.APIKey
	var status string
	var lastUsedAt, revokedAt pgtype.Timestamptz
	if err := row.Scan(&key.ID, &key.AppID, &key.Name, &key.KeyPrefix, &key.KeyHash,
		&key.Scopes, &status, &lastUsedAt, &key.CreatedAt, &revokedAt); err != nil {
		return identity.APIKey{}, err
	}
	key.Status = identity.APIKeyStatus(status)
	if lastUsedAt.Valid {
		value := lastUsedAt.Time
		key.LastUsedAt = &value
	}
	if revokedAt.Valid {
		value := revokedAt.Time
		key.RevokedAt = &value
	}
	return key, nil
}

// provisioningError maps database constraint violations to typed domain errors
// without leaking driver details.
func provisioningError(operation string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505", "23503", "23514", "22P02":
			return fmt.Errorf("%w: %s rejected by database constraint", identity.ErrInvalidIdentityInput, operation)
		}
	}
	if errors.Is(err, identity.ErrInvalidIdentityInput) {
		return err
	}
	return persistenceError(operation)
}
