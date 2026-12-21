package identityrepo

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// AppIdentitySourceRepository implements identity.AppIdentitySourceRepository.
type AppIdentitySourceRepository struct {
	pool *pgxpool.Pool
}

// NewAppIdentitySourceRepository creates a pgx-backed source allowlist repository.
func NewAppIdentitySourceRepository(pool *pgxpool.Pool) *AppIdentitySourceRepository {
	return &AppIdentitySourceRepository{pool: pool}
}

func (r *AppIdentitySourceRepository) executor(ctx context.Context) database.Executor {
	return database.ExecutorFromContext(ctx, r.pool)
}

// Exists reports whether the app registered the provider/issuer namespace.
func (r *AppIdentitySourceRepository) Exists(ctx context.Context, appID, provider, issuer string) (bool, error) {
	if !database.IsUUID(appID) {
		return false, nil
	}
	exec := r.executor(ctx)
	if exec == nil {
		return false, persistenceError("check identity source")
	}
	var exists bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM app_identity_sources
		WHERE app_id = $1::uuid AND provider = $2 AND issuer = $3
	)`, appID, provider, issuer).Scan(&exists); err != nil {
		return false, persistenceError("check identity source")
	}
	return exists, nil
}
