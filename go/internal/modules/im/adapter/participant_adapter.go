// Package adapter exposes IM capabilities to other modules through their
// domain ports.
package adapter

import (
	"context"
	"errors"
	"fmt"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// ParticipantStore is the IM-owned persistence boundary used by the adapter.
type ParticipantStore interface {
	EnsureParticipant(ctx context.Context, input imdomain.ParticipantProjectionInput) (imdomain.ParticipantProjection, error)
	FindParticipant(ctx context.Context, appID, principalID string) (imdomain.ParticipantProjection, bool, error)
}

// ParticipantAdapter implements the identity participant ports using IM-owned
// repository types and translates errors back to the identity domain.
type ParticipantAdapter struct {
	store ParticipantStore
}

// NewParticipantAdapter creates an adapter over an IM participant store.
func NewParticipantAdapter(store ParticipantStore) *ParticipantAdapter {
	return &ParticipantAdapter{store: store}
}

// EnsureParticipant creates or reuses the IM participant projection.
func (a *ParticipantAdapter) EnsureParticipant(ctx context.Context, input identitydomain.ParticipantProjectionInput) (identitydomain.ParticipantProjection, error) {
	projection, err := a.store.EnsureParticipant(ctx, imdomain.ParticipantProjectionInput{
		AppID:           input.AppID,
		PrincipalID:     input.PrincipalID,
		ParticipantType: imdomain.ParticipantType(input.ParticipantType),
	})
	if err != nil {
		return identitydomain.ParticipantProjection{}, translateParticipantError(err)
	}
	return participantProjectionToIdentity(projection), nil
}

// FindParticipant loads the IM participant projection for authentication.
func (a *ParticipantAdapter) FindParticipant(ctx context.Context, appID, principalID string) (identitydomain.ParticipantProjection, bool, error) {
	projection, found, err := a.store.FindParticipant(ctx, appID, principalID)
	if err != nil {
		return identitydomain.ParticipantProjection{}, false, translateParticipantError(err)
	}
	if !found {
		return identitydomain.ParticipantProjection{}, false, nil
	}
	return participantProjectionToIdentity(projection), true, nil
}

func participantProjectionToIdentity(projection imdomain.ParticipantProjection) identitydomain.ParticipantProjection {
	return identitydomain.ParticipantProjection{
		ID:          projection.ID,
		AppID:       projection.AppID,
		PrincipalID: projection.PrincipalID,
		Status:      identitydomain.Status(projection.Status),
	}
}

func translateParticipantError(err error) error {
	switch {
	case errors.Is(err, imdomain.ErrInvalidRequest):
		return fmt.Errorf("%w: %w", identitydomain.ErrInvalidIdentityInput, err)
	case errors.Is(err, imdomain.ErrServiceUnavailable):
		return fmt.Errorf("%w: %w", identitydomain.ErrPersistenceUnavailable, err)
	default:
		return fmt.Errorf("%w: %w", identitydomain.ErrPersistenceUnavailable, err)
	}
}
