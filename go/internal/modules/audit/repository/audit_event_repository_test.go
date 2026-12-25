package auditrepo

import (
	"errors"
	"testing"
	"time"
)

const (
	validAuditAppID       = "019a4d8e-0000-7000-8000-000000000001"
	validAuditPrincipalID = "019a4d8e-0000-7000-8000-000000000002"
	validAuditResourceID  = "019a4d8e-0000-7000-8000-000000000003"
)

func validAuditEventInput() CreateAuditEventInput {
	return CreateAuditEventInput{
		AppID:              validAuditAppID,
		EventType:          "im_capability_policy_updated",
		ActorPrincipalID:   validAuditPrincipalID,
		ActorPrincipalType: "HUMAN",
		RequestID:          "req-audit-1",
		ResourceType:       "im_capability_policy",
		ResourceID:         validAuditResourceID,
		Metadata:           []byte(`{"version":1}`),
		CreatedAt:          time.Date(2030, 2, 3, 4, 5, 6, 0, time.UTC),
	}
}

// Req: 策略变更审计
// Type: adversarial
func TestAuditEventRepository_CreateAuditEventRejectsInvalidInput(t *testing.T) {
	repo := NewAuditEventRepository(nil)
	cases := []struct {
		name   string
		mutate func(*CreateAuditEventInput)
	}{
		{
			name: "invalid app id",
			mutate: func(input *CreateAuditEventInput) {
				input.AppID = "not-a-uuid"
			},
		},
		{
			name: "invalid actor principal id",
			mutate: func(input *CreateAuditEventInput) {
				input.ActorPrincipalID = "not-a-uuid"
			},
		},
		{
			name: "actor id without type",
			mutate: func(input *CreateAuditEventInput) {
				input.ActorPrincipalType = ""
			},
		},
		{
			name: "actor type without id",
			mutate: func(input *CreateAuditEventInput) {
				input.ActorPrincipalID = ""
			},
		},
		{
			name: "invalid resource id",
			mutate: func(input *CreateAuditEventInput) {
				input.ResourceID = "not-a-uuid"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := validAuditEventInput()
			tc.mutate(&input)
			err := repo.CreateAuditEvent(t.Context(), input)
			if !errors.Is(err, ErrInvalidAuditEvent) {
				t.Fatalf("CreateAuditEvent() error = %v, want ErrInvalidAuditEvent", err)
			}
		})
	}
}

// Req: 策略变更审计
// Type: adversarial
func TestAuditEventRepository_CreateAuditEventReturnsUnavailableWithoutDatabase(t *testing.T) {
	repo := NewAuditEventRepository(nil)

	cases := []struct {
		name   string
		mutate func(*CreateAuditEventInput)
	}{
		{name: "all fields", mutate: func(*CreateAuditEventInput) {}},
		{
			name: "optional fields empty",
			mutate: func(input *CreateAuditEventInput) {
				input.ActorPrincipalID = ""
				input.ActorPrincipalType = ""
				input.RequestID = ""
				input.ResourceID = ""
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := validAuditEventInput()
			tc.mutate(&input)
			err := repo.CreateAuditEvent(t.Context(), input)
			if !errors.Is(err, ErrAuditPersistenceUnavailable) {
				t.Fatalf("CreateAuditEvent() error = %v, want ErrAuditPersistenceUnavailable", err)
			}
		})
	}
}
