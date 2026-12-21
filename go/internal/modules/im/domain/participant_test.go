package im

import (
	"reflect"
	"testing"
	"time"
)

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestParticipantType_Valid(t *testing.T) {
	cases := []struct {
		name  string
		value ParticipantType
		want  bool
	}{
		{name: "human", value: ParticipantTypeHuman, want: true},
		{name: "bot", value: ParticipantTypeBot, want: true},
		{name: "agent", value: ParticipantTypeAgent, want: true},
		{name: "operator", value: ParticipantTypeOperator, want: true},
		{name: "service", value: ParticipantTypeService, want: true},
		{name: "lowercase", value: "human", want: false},
		{name: "magic awaiting human", value: "awaiting_human", want: false},
		{name: "empty", value: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.value.Valid(); got != tc.want {
				t.Fatalf("%q.Valid() = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestParticipantStatus_ValidAndActive(t *testing.T) {
	cases := []struct {
		name       string
		status     ParticipantStatus
		wantValid  bool
		wantActive bool
	}{
		{name: "active", status: ParticipantStatusActive, wantValid: true, wantActive: true},
		{name: "disabled", status: ParticipantStatusDisabled, wantValid: true, wantActive: false},
		{name: "revoked is not participant status", status: "REVOKED", wantValid: false, wantActive: false},
		{name: "empty", status: "", wantValid: false, wantActive: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.status.Valid(); got != tc.wantValid {
				t.Errorf("%q.Valid() = %v, want %v", tc.status, got, tc.wantValid)
			}
			if got := tc.status.Active(); got != tc.wantActive {
				t.Errorf("%q.Active() = %v, want %v", tc.status, got, tc.wantActive)
			}
		})
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestParticipantEntityHasProjectionFieldsOnly(t *testing.T) {
	typ := reflect.TypeOf(Participant{})
	allowed := map[string]bool{
		"ID": true, "AppID": true, "PrincipalID": true,
		"ParticipantType": true, "Status": true,
		"CreatedAt": true, "UpdatedAt": true,
	}
	if typ.NumField() != len(allowed) {
		t.Fatalf("Participant has %d fields, want %d projection fields only", typ.NumField(), len(allowed))
	}
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !allowed[field.Name] {
			t.Errorf("Participant exposes unexpected field %q; display and business fields belong elsewhere", field.Name)
		}
	}

	now := time.Now().UTC()
	participant := Participant{
		ID: "p-1", AppID: "app-1", PrincipalID: "pr-1",
		ParticipantType: ParticipantTypeHuman, Status: ParticipantStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}
	if !participant.Active() {
		t.Fatal("active participant must report Active")
	}
	participant.Status = ParticipantStatusDisabled
	if participant.Active() {
		t.Fatal("disabled participant must not report Active")
	}
}
