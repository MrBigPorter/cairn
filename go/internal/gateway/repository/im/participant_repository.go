// Package imrepo implements IM persistence with pgx.
package imrepo

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

func persistenceError(operation string) error {
	return fmt.Errorf("%w: %s", identity.ErrPersistenceUnavailable, operation)
}

// ParticipantRepository implements the IM participant projection port using
// only the participants table.
type ParticipantRepository struct {
	pool *pgxpool.Pool
}

// NewParticipantRepository creates a pgx-backed participant repository.
func NewParticipantRepository(pool *pgxpool.Pool) *ParticipantRepository {
	return &ParticipantRepository{pool: pool}
}

func (r *ParticipantRepository) executor(ctx context.Context) database.Executor {
	return database.ExecutorFromContext(ctx, r.pool)
}

// EnsureParticipant creates or reuses the B1 one-to-one participant projection
// for a principal. Concurrent creation is resolved by the principal unique
// constraint plus a reread.
func (r *ParticipantRepository) EnsureParticipant(ctx context.Context, input identity.ParticipantProjectionInput) (identity.ParticipantProjection, error) {
	if !database.IsUUID(input.AppID) || !database.IsUUID(input.PrincipalID) || !input.ParticipantType.Valid() {
		return identity.ParticipantProjection{}, identity.ErrInvalidIdentityInput
	}
	exec := r.executor(ctx)
	if exec == nil {
		return identity.ParticipantProjection{}, persistenceError("ensure participant")
	}
	projection, err := scanProjection(exec.QueryRow(ctx, `INSERT INTO participants
		(app_id, principal_id, participant_type)
		VALUES ($1::uuid, $2::uuid, $3)
		ON CONFLICT (principal_id) DO NOTHING
		RETURNING id::text, app_id::text, principal_id::text, status`,
		input.AppID, input.PrincipalID, string(input.ParticipantType)))
	if err == nil {
		return projection, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return identity.ParticipantProjection{}, persistenceError("ensure participant insert")
	}

	projection, err = scanProjection(exec.QueryRow(ctx, `SELECT id::text, app_id::text, principal_id::text, status
		FROM participants WHERE principal_id = $1::uuid`, input.PrincipalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ParticipantProjection{}, persistenceError("ensure participant conflict unresolved")
	}
	if err != nil {
		return identity.ParticipantProjection{}, persistenceError("ensure participant reread")
	}
	return projection, nil
}

// FindParticipant loads the IM participant projection for app and principal.
func (r *ParticipantRepository) FindParticipant(ctx context.Context, appID, principalID string) (identity.ParticipantProjection, bool, error) {
	if !database.IsUUID(appID) || !database.IsUUID(principalID) {
		return identity.ParticipantProjection{}, false, nil
	}
	exec := r.executor(ctx)
	if exec == nil {
		return identity.ParticipantProjection{}, false, persistenceError("find participant")
	}
	projection, err := scanProjection(exec.QueryRow(ctx, `SELECT id::text, app_id::text, principal_id::text, status
		FROM participants WHERE app_id = $1::uuid AND principal_id = $2::uuid`, appID, principalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.ParticipantProjection{}, false, nil
	}
	if err != nil {
		return identity.ParticipantProjection{}, false, persistenceError("find participant")
	}
	return projection, true, nil
}

func scanProjection(row interface{ Scan(dest ...any) error }) (identity.ParticipantProjection, error) {
	var projection identity.ParticipantProjection
	var status string
	if err := row.Scan(&projection.ID, &projection.AppID, &projection.PrincipalID, &status); err != nil {
		return identity.ParticipantProjection{}, err
	}
	projection.Status = identity.Status(status)
	return projection, nil
}
