package imrepo

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

const (
	mapperIDUpper      = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"
	mapperAppUpper     = "BBBBBBBB-BBBB-4BBB-8BBB-BBBBBBBBBBBB"
	mapperCreatorUpper = "CCCCCCCC-CCCC-4CCC-8CCC-CCCCCCCCCCCC"
	mapperOtherUpper   = "DDDDDDDD-DDDD-4DDD-8DDD-DDDDDDDDDDDD"
)

// Req: 会话基础与单聊唯一性
// Type: positive
func TestConversationFromModel_MapsUUIDAndNullableColumns(t *testing.T) {
	directA := uuid.MustParse(mapperOtherUpper)
	createdAt := time.Date(2030, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+8", 8*3600))
	row := model.Conversation{
		ID:                     uuid.MustParse(mapperIDUpper),
		AppID:                  uuid.MustParse(mapperAppUpper),
		Type:                   string(imdomain.ConversationTypeDirect),
		Status:                 string(imdomain.ConversationStatusActive),
		DirectAParticipantID:   &directA,
		CreatedByParticipantID: uuid.MustParse(mapperCreatorUpper),
		CreatedAt:              createdAt,
		UpdatedAt:              createdAt,
	}

	got := conversationFromModel(row)
	if got.ID != strings.ToLower(mapperIDUpper) || got.AppID != strings.ToLower(mapperAppUpper) {
		t.Fatalf("conversation IDs = %q/%q, want lowercase UUIDs", got.ID, got.AppID)
	}
	if got.CreatedByParticipantID != strings.ToLower(mapperCreatorUpper) {
		t.Fatalf("conversation CreatedByParticipantID = %q, want %q", got.CreatedByParticipantID, strings.ToLower(mapperCreatorUpper))
	}
	if got.DirectAParticipantID == nil || *got.DirectAParticipantID != strings.ToLower(mapperOtherUpper) {
		t.Fatalf("conversation DirectAParticipantID = %v, want %q", got.DirectAParticipantID, strings.ToLower(mapperOtherUpper))
	}
	if got.Name != nil || got.ExternalRef != nil || got.DirectBParticipantID != nil {
		t.Fatalf("conversation nil columns = %v/%v/%v, want nil/nil/nil",
			got.Name, got.ExternalRef, got.DirectBParticipantID)
	}
	if got.CreatedAt.Location() != time.UTC || !got.CreatedAt.Equal(createdAt) {
		t.Fatalf("conversation CreatedAt = %s (%s), want UTC %s", got.CreatedAt, got.CreatedAt.Location(), createdAt)
	}

	name := "Synthetic Room"
	refType := "ticket"
	refID := "ref-100"
	row.Name = &name
	row.ExternalRefType = &refType
	row.ExternalRefID = &refID
	got = conversationFromModel(row)
	if got.Name == nil || *got.Name != name {
		t.Fatalf("conversation Name = %v, want %q", got.Name, name)
	}
	if got.ExternalRef == nil || got.ExternalRef.Type != refType || got.ExternalRef.ID != refID {
		t.Fatalf("conversation ExternalRef = %+v, want %s/%s", got.ExternalRef, refType, refID)
	}
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestMessageFromModel_CopiesJSONBAndMapsNullableSender(t *testing.T) {
	sender := uuid.MustParse(mapperOtherUpper)
	row := model.Message{
		ID:                  uuid.MustParse(mapperIDUpper),
		AppID:               uuid.MustParse(mapperAppUpper),
		ConversationID:      uuid.MustParse(mapperCreatorUpper),
		Seq:                 7,
		SenderParticipantID: &sender,
		Type:                string(imdomain.MessageTypeText),
		Content:             "synthetic message",
		Meta:                database.JSONB(`{"width":640,"height":480}`),
		CreatedAt:           time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
	}

	got := messageFromModel(row)
	if got.ID != strings.ToLower(mapperIDUpper) ||
		got.AppID != strings.ToLower(mapperAppUpper) ||
		got.ConversationID != strings.ToLower(mapperCreatorUpper) {
		t.Fatalf("message IDs = %q/%q/%q, want lowercase UUIDs", got.ID, got.AppID, got.ConversationID)
	}
	if got.SenderParticipantID == nil || *got.SenderParticipantID != strings.ToLower(mapperOtherUpper) {
		t.Fatalf("message SenderParticipantID = %v, want %q", got.SenderParticipantID, strings.ToLower(mapperOtherUpper))
	}
	if !bytes.Equal(got.Meta, []byte(`{"width":640,"height":480}`)) {
		t.Fatalf("message Meta = %s", got.Meta)
	}
	row.Meta[0] = '['
	if !bytes.Equal(got.Meta, []byte(`{"width":640,"height":480}`)) {
		t.Fatalf("message Meta aliased model JSONB buffer: %s", got.Meta)
	}

	row.SenderParticipantID = nil
	got = messageFromModel(row)
	if got.SenderParticipantID != nil {
		t.Fatalf("message SenderParticipantID = %v, want nil", got.SenderParticipantID)
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储
// Type: positive
func TestMemberAndParticipantMappers_MapUUIDs(t *testing.T) {
	mutedUntil := time.Date(2030, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+8", 8*3600))
	member := memberFromModel(model.ConversationMember{
		ConversationID: uuid.MustParse(mapperIDUpper),
		ParticipantID:  uuid.MustParse(mapperOtherUpper),
		AppID:          uuid.MustParse(mapperAppUpper),
		Role:           string(imdomain.MemberRoleMember),
		MutedUntil:     &mutedUntil,
		JoinedAt:       mutedUntil,
	})
	if member.ConversationID != strings.ToLower(mapperIDUpper) ||
		member.ParticipantID != strings.ToLower(mapperOtherUpper) ||
		member.AppID != strings.ToLower(mapperAppUpper) {
		t.Fatalf("member IDs = %q/%q/%q, want lowercase UUIDs",
			member.ConversationID, member.ParticipantID, member.AppID)
	}
	if member.MutedUntil == nil || member.MutedUntil.Location() != time.UTC || !member.MutedUntil.Equal(mutedUntil) {
		t.Fatalf("member MutedUntil = %v (want UTC %s)", member.MutedUntil, mutedUntil)
	}

	participant := participantProjectionFromModel(model.Participant{
		ID:          uuid.MustParse(mapperIDUpper),
		AppID:       uuid.MustParse(mapperAppUpper),
		PrincipalID: uuid.MustParse(mapperCreatorUpper),
		Status:      string(imdomain.ParticipantStatusActive),
	})
	if participant.ID != strings.ToLower(mapperIDUpper) ||
		participant.AppID != strings.ToLower(mapperAppUpper) ||
		participant.PrincipalID != strings.ToLower(mapperCreatorUpper) {
		t.Fatalf("participant IDs = %q/%q/%q, want lowercase UUIDs",
			participant.ID, participant.AppID, participant.PrincipalID)
	}
	if !slices.Equal([]string{string(participant.Status)}, []string{string(imdomain.ParticipantStatusActive)}) {
		t.Fatalf("participant Status = %s, want ACTIVE", participant.Status)
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储
// Type: positive
func TestIMColumnProjections_UseBareDatabaseColumns(t *testing.T) {
	forbidden := []string{"::text", "COALESCE(", "meta::text", "array_to_json"}
	columns := map[string]string{
		"conversationColumns":          conversationColumns("c."),
		"messageColumns":               messageColumns("m."),
		"memberColumns":                memberColumns,
		"participantProjectionColumns": participantProjectionColumns,
	}
	for name, projection := range columns {
		for _, token := range forbidden {
			if strings.Contains(projection, token) {
				t.Fatalf("%s projection contains %q: %s", name, token, projection)
			}
		}
	}
}

// Req: 策略版本化与并发更新
// Type: positive
func TestCapabilityPolicyVersionFromModel_MapsSnapshotAndActor(t *testing.T) {
	appID := uuid.MustParse(mapperAppUpper)
	principalID := uuid.MustParse(mapperCreatorUpper)
	principalType := string(imdomain.ParticipantTypeOperator)
	requestID := "req-policy-update-1"
	createdAt := time.Date(2030, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+8", 8*3600))
	raw, hash, err := imdomain.ValidateAndHashPolicySnapshot(imdomain.NewDefaultPolicySnapshot())
	if err != nil {
		t.Fatalf("canonicalize baseline snapshot: %v", err)
	}

	got, err := capabilityPolicyVersionFromModel(model.CapabilityPolicyVersion{
		AppID:                  appID,
		Version:                3,
		Snapshot:               database.JSONB(raw),
		SnapshotHash:           hash[:],
		CreatedByPrincipalID:   &principalID,
		CreatedByPrincipalType: &principalType,
		RequestID:              &requestID,
		CreatedAt:              createdAt,
	})
	if err != nil {
		t.Fatalf("capabilityPolicyVersionFromModel() error = %v", err)
	}
	if got.AppID != strings.ToLower(mapperAppUpper) || got.Version != 3 {
		t.Fatalf("record AppID/Version = %q/%d, want %q/3", got.AppID, got.Version, strings.ToLower(mapperAppUpper))
	}
	if got.SnapshotHash != hash {
		t.Fatalf("record SnapshotHash = %x, want %x", got.SnapshotHash, hash)
	}
	gotCanonical, gotHash, err := imdomain.ValidateAndHashPolicySnapshot(got.Snapshot)
	if err != nil {
		t.Fatalf("canonicalize mapped snapshot: %v", err)
	}
	if !bytes.Equal(gotCanonical, raw) || gotHash != hash {
		t.Fatalf("mapped snapshot = %s, want %s", gotCanonical, raw)
	}
	if got.CreatedByPrincipalID == nil || *got.CreatedByPrincipalID != strings.ToLower(mapperCreatorUpper) {
		t.Fatalf("record CreatedByPrincipalID = %v, want %q", got.CreatedByPrincipalID, strings.ToLower(mapperCreatorUpper))
	}
	if got.CreatedByPrincipalType == nil || *got.CreatedByPrincipalType != imdomain.ParticipantTypeOperator {
		t.Fatalf("record CreatedByPrincipalType = %v, want OPERATOR", got.CreatedByPrincipalType)
	}
	if got.RequestID == nil || *got.RequestID != requestID {
		t.Fatalf("record RequestID = %v, want %q", got.RequestID, requestID)
	}
	if got.CreatedAt.Location() != time.UTC || !got.CreatedAt.Equal(createdAt) {
		t.Fatalf("record CreatedAt = %s (%s), want UTC %s", got.CreatedAt, got.CreatedAt.Location(), createdAt)
	}
}

// Req: 基线版本与判定结果
// Type: positive
func TestCapabilityPolicyVersionFromModel_KeepsBaselineActorNil(t *testing.T) {
	raw, hash, err := imdomain.ValidateAndHashPolicySnapshot(imdomain.NewDefaultPolicySnapshot())
	if err != nil {
		t.Fatalf("canonicalize baseline snapshot: %v", err)
	}
	got, err := capabilityPolicyVersionFromModel(model.CapabilityPolicyVersion{
		AppID:        uuid.MustParse(mapperAppUpper),
		Version:      0,
		Snapshot:     database.JSONB(raw),
		SnapshotHash: hash[:],
		CreatedAt:    time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("capabilityPolicyVersionFromModel() error = %v", err)
	}
	if got.CreatedByPrincipalID != nil || got.CreatedByPrincipalType != nil || got.RequestID != nil {
		t.Fatalf("baseline actor fields = %v/%v/%v, want nil/nil/nil",
			got.CreatedByPrincipalID, got.CreatedByPrincipalType, got.RequestID)
	}
}

// Req: 策略版本化与并发更新
// Type: negative
func TestCapabilityPolicyVersionFromModel_RejectsCorruptRows(t *testing.T) {
	raw, hash, err := imdomain.ValidateAndHashPolicySnapshot(imdomain.NewDefaultPolicySnapshot())
	if err != nil {
		t.Fatalf("canonicalize baseline snapshot: %v", err)
	}
	cases := []struct {
		name string
		row  model.CapabilityPolicyVersion
	}{
		{
			name: "short snapshot hash",
			row: model.CapabilityPolicyVersion{
				AppID:        uuid.MustParse(mapperAppUpper),
				Snapshot:     database.JSONB(raw),
				SnapshotHash: hash[:31],
			},
		},
		{
			name: "invalid snapshot json",
			row: model.CapabilityPolicyVersion{
				AppID:        uuid.MustParse(mapperAppUpper),
				Snapshot:     database.JSONB(`{"schema_version":`),
				SnapshotHash: hash[:],
			},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := capabilityPolicyVersionFromModel(tt.row)
			if !errors.Is(err, imdomain.ErrServiceUnavailable) {
				t.Fatalf("error = %v, want ErrServiceUnavailable", err)
			}
		})
	}
}
