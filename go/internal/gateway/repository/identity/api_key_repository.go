package identityrepo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// APIKeyRepository implements identity.APIKeyRepository using PostgreSQL.
type APIKeyRepository struct {
	pool *pgxpool.Pool
}

// NewAPIKeyRepository creates a pgx-backed API key repository.
func NewAPIKeyRepository(pool *pgxpool.Pool) *APIKeyRepository {
	return &APIKeyRepository{pool: pool}
}

func (r *APIKeyRepository) executor(ctx context.Context) database.Executor {
	return database.ExecutorFromContext(ctx, r.pool)
}

// FindByPrefix loads the API key identified by its unique prefix.
func (r *APIKeyRepository) FindByPrefix(ctx context.Context, keyPrefix string) (identity.APIKey, bool, error) {
	exec := r.executor(ctx)
	if exec == nil {
		return identity.APIKey{}, false, persistenceError("find api key")
	}
	var key identity.APIKey
	var status string
	var lastUsedAt, revokedAt pgtype.Timestamptz
	err := exec.QueryRow(ctx, `SELECT id::text, app_id::text, name, key_prefix, key_hash,
		scopes, status, last_used_at, created_at, revoked_at
		FROM api_keys WHERE key_prefix = $1`, keyPrefix).
		Scan(&key.ID, &key.AppID, &key.Name, &key.KeyPrefix, &key.KeyHash,
			&key.Scopes, &status, &lastUsedAt, &key.CreatedAt, &revokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.APIKey{}, false, nil
	}
	if err != nil {
		return identity.APIKey{}, false, persistenceError("find api key")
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
	return key, true, nil
}

// TouchLastUsedAt atomically advances last_used_at for an active key only.
// Revoked or missing keys return ErrCredentialDisabled.
func (r *APIKeyRepository) TouchLastUsedAt(ctx context.Context, apiKeyID string, at time.Time) error {
	if !database.IsUUID(apiKeyID) {
		return identity.ErrCredentialDisabled
	}
	exec := r.executor(ctx)
	if exec == nil {
		return persistenceError("touch api key")
	}
	tag, err := exec.Exec(ctx, `UPDATE api_keys
		SET last_used_at = GREATEST(COALESCE(last_used_at, $2), $2)
		WHERE id = $1::uuid AND status = 'ACTIVE' AND revoked_at IS NULL`,
		apiKeyID, at.UTC())
	if err != nil {
		return persistenceError("touch api key")
	}
	if tag.RowsAffected() == 0 {
		return identity.ErrCredentialDisabled
	}
	return nil
}
