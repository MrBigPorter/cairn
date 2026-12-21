package adapter

import (
	"context"
	"errors"
	"testing"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

type fakeParticipantStore struct {
	ensureInput  imdomain.ParticipantProjectionInput
	ensureResult imdomain.ParticipantProjection
	ensureErr    error
	findResult   imdomain.ParticipantProjection
	findFound    bool
	findErr      error
}

func (f *fakeParticipantStore) EnsureParticipant(_ context.Context, input imdomain.ParticipantProjectionInput) (imdomain.ParticipantProjection, error) {
	f.ensureInput = input
	return f.ensureResult, f.ensureErr
}

func (f *fakeParticipantStore) FindParticipant(context.Context, string, string) (imdomain.ParticipantProjection, bool, error) {
	return f.findResult, f.findFound, f.findErr
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestParticipantAdapter_MapsEnsureParticipantProjection(t *testing.T) {
	store := &fakeParticipantStore{
		ensureResult: imdomain.ParticipantProjection{
			ID:          "participant-1",
			AppID:       "app-1",
			PrincipalID: "principal-1",
			Status:      imdomain.ParticipantStatusActive,
		},
	}
	adapter := NewParticipantAdapter(store)
	got, err := adapter.EnsureParticipant(context.Background(), identitydomain.ParticipantProjectionInput{
		AppID:           "app-1",
		PrincipalID:     "principal-1",
		ParticipantType: identitydomain.PrincipalTypeAgent,
	})
	if err != nil {
		t.Fatalf("EnsureParticipant() error = %v", err)
	}
	if store.ensureInput != (imdomain.ParticipantProjectionInput{
		AppID:           "app-1",
		PrincipalID:     "principal-1",
		ParticipantType: imdomain.ParticipantTypeAgent,
	}) {
		t.Fatalf("store input = %#v", store.ensureInput)
	}
	want := identitydomain.ParticipantProjection{
		ID:          "participant-1",
		AppID:       "app-1",
		PrincipalID: "principal-1",
		Status:      identitydomain.StatusActive,
	}
	if got != want {
		t.Fatalf("EnsureParticipant() = %#v, want %#v", got, want)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestParticipantAdapter_TranslatesStoreErrors(t *testing.T) {
	cases := []struct {
		name   string
		store  error
		target error
	}{
		{name: "invalid input", store: imdomain.ErrInvalidRequest, target: identitydomain.ErrInvalidIdentityInput},
		{name: "unavailable", store: imdomain.ErrServiceUnavailable, target: identitydomain.ErrPersistenceUnavailable},
		{name: "unexpected", store: errors.New("driver detail"), target: identitydomain.ErrPersistenceUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			adapter := NewParticipantAdapter(&fakeParticipantStore{ensureErr: tc.store, findErr: tc.store})
			if _, err := adapter.EnsureParticipant(context.Background(), identitydomain.ParticipantProjectionInput{}); !errors.Is(err, tc.target) {
				t.Fatalf("EnsureParticipant() error = %v, want %v", err, tc.target)
			}
			if _, _, err := adapter.FindParticipant(context.Background(), "app-1", "principal-1"); !errors.Is(err, tc.target) {
				t.Fatalf("FindParticipant() error = %v, want %v", err, tc.target)
			}
		})
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: negative
func TestParticipantAdapter_FindParticipantNotFound(t *testing.T) {
	adapter := NewParticipantAdapter(&fakeParticipantStore{})
	projection, found, err := adapter.FindParticipant(context.Background(), "app-1", "principal-1")
	if err != nil {
		t.Fatalf("FindParticipant() error = %v", err)
	}
	if found || projection != (identitydomain.ParticipantProjection{}) {
		t.Fatalf("FindParticipant() = (%#v, %v), want zero, false", projection, found)
	}
}
