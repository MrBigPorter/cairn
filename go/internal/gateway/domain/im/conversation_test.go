package im

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Req: 会话基础与单聊唯一性
// Type: positive
func TestConversationType_ValidAndRules(t *testing.T) {
	cases := []struct {
		name              string
		conversationType  ConversationType
		wantValid         bool
		wantGeneralCreate bool
		wantExternalRef   bool
	}{
		{name: "direct", conversationType: ConversationTypeDirect, wantValid: true, wantGeneralCreate: false, wantExternalRef: false},
		{name: "group", conversationType: ConversationTypeGroup, wantValid: true, wantGeneralCreate: true, wantExternalRef: false},
		{name: "support", conversationType: ConversationTypeSupport, wantValid: true, wantGeneralCreate: true, wantExternalRef: false},
		{name: "business", conversationType: ConversationTypeBusiness, wantValid: true, wantGeneralCreate: true, wantExternalRef: true},
		{name: "lowercase", conversationType: "group", wantValid: false},
		{name: "unknown", conversationType: "CHANNEL", wantValid: false},
		{name: "empty", conversationType: "", wantValid: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.conversationType.Valid(); got != tc.wantValid {
				t.Errorf("%q.Valid() = %v, want %v", tc.conversationType, got, tc.wantValid)
			}
			if got := tc.conversationType.AllowsGeneralCreation(); got != tc.wantGeneralCreate {
				t.Errorf("%q.AllowsGeneralCreation() = %v, want %v", tc.conversationType, got, tc.wantGeneralCreate)
			}
			if got := tc.conversationType.AllowsExternalReference(); got != tc.wantExternalRef {
				t.Errorf("%q.AllowsExternalReference() = %v, want %v", tc.conversationType, got, tc.wantExternalRef)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestConversationStatus_ValidAndActive(t *testing.T) {
	cases := []struct {
		name       string
		status     ConversationStatus
		wantValid  bool
		wantActive bool
	}{
		{name: "active", status: ConversationStatusActive, wantValid: true, wantActive: true},
		{name: "archived", status: ConversationStatusArchived, wantValid: true, wantActive: false},
		{name: "disabled is not conversation status", status: "DISABLED", wantValid: false},
		{name: "empty", status: "", wantValid: false},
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

// Req: 会话基础与单聊唯一性
// Type: negative
func TestConversationValidation_ExternalReference(t *testing.T) {
	validRef := &ExternalReference{Type: "order", ID: "ord-123"}
	cases := []struct {
		name             string
		conversationType ConversationType
		ref              *ExternalReference
		wantErr          bool
	}{
		{name: "business valid ref", conversationType: ConversationTypeBusiness, ref: validRef},
		{
			name:             "business max ascii lengths",
			conversationType: ConversationTypeBusiness,
			ref:              &ExternalReference{Type: strings.Repeat("a", 64), ID: strings.Repeat("b", 255)},
		},
		{
			name:             "business max unicode lengths",
			conversationType: ConversationTypeBusiness,
			ref:              &ExternalReference{Type: strings.Repeat("界", 64), ID: strings.Repeat("单", 255)},
		},
		{name: "business nil ref", conversationType: ConversationTypeBusiness, ref: nil, wantErr: true},
		{name: "business empty type", conversationType: ConversationTypeBusiness, ref: &ExternalReference{Type: "", ID: "id-1"}, wantErr: true},
		{name: "business empty id", conversationType: ConversationTypeBusiness, ref: &ExternalReference{Type: "order", ID: ""}, wantErr: true},
		{
			name:             "business type over limit",
			conversationType: ConversationTypeBusiness,
			ref:              &ExternalReference{Type: strings.Repeat("a", 65), ID: "id-1"},
			wantErr:          true,
		},
		{
			name:             "business id over limit",
			conversationType: ConversationTypeBusiness,
			ref:              &ExternalReference{Type: "order", ID: strings.Repeat("b", 256)},
			wantErr:          true,
		},
		{name: "business padded type", conversationType: ConversationTypeBusiness, ref: &ExternalReference{Type: " order ", ID: "id-1"}, wantErr: true},
		{name: "business padded id", conversationType: ConversationTypeBusiness, ref: &ExternalReference{Type: "order", ID: " id-1 "}, wantErr: true},
		{name: "business control type", conversationType: ConversationTypeBusiness, ref: &ExternalReference{Type: "order\n", ID: "id-1"}, wantErr: true},
		{name: "business control id", conversationType: ConversationTypeBusiness, ref: &ExternalReference{Type: "order", ID: "id\x001"}, wantErr: true},
		{name: "group nil ref", conversationType: ConversationTypeGroup, ref: nil},
		{name: "support nil ref", conversationType: ConversationTypeSupport, ref: nil},
		{name: "direct nil ref", conversationType: ConversationTypeDirect, ref: nil},
		{name: "group with ref", conversationType: ConversationTypeGroup, ref: validRef, wantErr: true},
		{name: "support with ref", conversationType: ConversationTypeSupport, ref: validRef, wantErr: true},
		{name: "direct with ref", conversationType: ConversationTypeDirect, ref: validRef, wantErr: true},
		{name: "invalid conversation type", conversationType: ConversationType("CHANNEL"), ref: nil, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateConversationExternalReference(tc.conversationType, tc.ref)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidRequest) {
					t.Fatalf("ValidateConversationExternalReference() error = %v, want ErrInvalidRequest", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateConversationExternalReference() unexpected error: %v", err)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestConversationValidation_Name(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "simple name", value: "team alpha", want: true},
		{name: "max unicode length", value: strings.Repeat("界", MaxConversationNameLength), want: true},
		{name: "empty", value: "", want: false},
		{name: "spaces only", value: "   ", want: false},
		{name: "leading space", value: " team", want: false},
		{name: "trailing space", value: "team ", want: false},
		{name: "over limit", value: strings.Repeat("a", MaxConversationNameLength+1), want: false},
		{name: "newline control", value: "team\nname", want: false},
		{name: "nul byte", value: "team\x00name", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidConversationName(tc.value); got != tc.want {
				t.Fatalf("ValidConversationName() = %v, want %v", got, tc.want)
			}
		})
	}
}

// Req: 会话基础与单聊唯一性
// Type: positive
func TestConversationEntity_Active(t *testing.T) {
	if !(Conversation{Status: ConversationStatusActive}).Active() {
		t.Fatal("active conversation must report Active")
	}
	if (Conversation{Status: ConversationStatusArchived}).Active() {
		t.Fatal("archived conversation must not report Active")
	}
}

// Req: 会话基础与单聊唯一性
// Type: adversarial
func TestMessagingEntitiesStoreCoreFactsOnly(t *testing.T) {
	entities := []struct {
		name    string
		typ     reflect.Type
		allowed map[string]bool
	}{
		{
			name: "Conversation",
			typ:  reflect.TypeOf(Conversation{}),
			allowed: map[string]bool{
				"ID": true, "AppID": true, "Type": true, "Status": true, "Name": true,
				"ExternalRef": true, "DirectAParticipantID": true, "DirectBParticipantID": true,
				"IsMuteAll": true, "CreatedByParticipantID": true, "CreatedAt": true, "UpdatedAt": true,
			},
		},
		{
			name: "ConversationMember",
			typ:  reflect.TypeOf(ConversationMember{}),
			allowed: map[string]bool{
				"ConversationID": true, "ParticipantID": true, "AppID": true, "Role": true,
				"MutedUntil": true, "JoinedAt": true,
			},
		},
		{
			name: "ConversationSequence",
			typ:  reflect.TypeOf(ConversationSequence{}),
			allowed: map[string]bool{
				"ConversationID": true, "AppID": true, "LastSeq": true, "LastActivityAt": true,
			},
		},
		{
			name: "Message",
			typ:  reflect.TypeOf(Message{}),
			allowed: map[string]bool{
				"ID": true, "AppID": true, "ConversationID": true, "Seq": true,
				"SenderParticipantID": true, "Type": true, "Content": true, "Meta": true,
				"CreatedAt": true,
			},
		},
	}
	for _, entity := range entities {
		t.Run(entity.name, func(t *testing.T) {
			if entity.typ.NumField() != len(entity.allowed) {
				t.Fatalf("%s has %d fields, want %d core fields only", entity.name, entity.typ.NumField(), len(entity.allowed))
			}
			for i := 0; i < entity.typ.NumField(); i++ {
				field := entity.typ.Field(i)
				if !entity.allowed[field.Name] {
					t.Errorf("%s exposes unexpected field %q; snapshots and business attributes belong elsewhere", entity.name, field.Name)
				}
			}
		})
	}
}
