package imrepo

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
)

type conversationRow struct {
	model.Conversation
	LastSeq        int64     `gorm:"column:last_seq"`
	LastActivityAt time.Time `gorm:"column:last_activity_at"`
}

func conversationColumns(prefix string) string {
	return fmt.Sprintf(`%[1]sid AS id, %[1]sapp_id AS app_id,
		%[1]stype AS type, %[1]sstatus AS status,
		%[1]sname AS name,
		%[1]sexternal_ref_type AS external_ref_type,
		%[1]sexternal_ref_id AS external_ref_id,
		%[1]sdirect_a_participant_id AS direct_a_participant_id,
		%[1]sdirect_b_participant_id AS direct_b_participant_id,
		%[1]sis_mute_all AS is_mute_all,
		%[1]screated_by_participant_id AS created_by_participant_id,
		%[1]screated_at AS created_at, %[1]supdated_at AS updated_at`, prefix)
}

func messageColumns(prefix string) string {
	return fmt.Sprintf(`%[1]sid AS id, %[1]sapp_id AS app_id,
		%[1]sconversation_id AS conversation_id, %[1]sseq AS seq,
		%[1]ssender_participant_id AS sender_participant_id,
		%[1]stype AS type, %[1]scontent AS content, %[1]smeta AS meta,
		%[1]screated_at AS created_at`, prefix)
}

const memberColumns = `conversation_id, participant_id, app_id,
	role, muted_until, joined_at`

func conversationFromModel(row model.Conversation) imdomain.Conversation {
	conversation := imdomain.Conversation{
		ID:                     row.ID.String(),
		AppID:                  row.AppID.String(),
		Type:                   imdomain.ConversationType(row.Type),
		Status:                 imdomain.ConversationStatus(row.Status),
		IsMuteAll:              row.IsMuteAll,
		CreatedByParticipantID: row.CreatedByParticipantID.String(),
		CreatedAt:              row.CreatedAt.UTC(),
		UpdatedAt:              row.UpdatedAt.UTC(),
	}
	if row.Name != nil {
		value := *row.Name
		conversation.Name = &value
	}
	if row.ExternalRefType != nil || row.ExternalRefID != nil {
		conversation.ExternalRef = &imdomain.ExternalReference{
			Type: derefString(row.ExternalRefType),
			ID:   derefString(row.ExternalRefID),
		}
	}
	conversation.DirectAParticipantID = nullableUUIDString(row.DirectAParticipantID)
	conversation.DirectBParticipantID = nullableUUIDString(row.DirectBParticipantID)
	return conversation
}

func messageFromModel(row model.Message) imdomain.Message {
	meta := make([]byte, len(row.Meta))
	copy(meta, row.Meta)
	return imdomain.Message{
		ID:                  row.ID.String(),
		AppID:               row.AppID.String(),
		ConversationID:      row.ConversationID.String(),
		Seq:                 row.Seq,
		SenderParticipantID: nullableUUIDString(row.SenderParticipantID),
		Type:                imdomain.MessageType(row.Type),
		Content:             row.Content,
		Meta:                meta,
		CreatedAt:           row.CreatedAt.UTC(),
	}
}

func capabilityPolicyVersionFromModel(row model.CapabilityPolicyVersion) (imdomain.CapabilityPolicyVersionRecord, error) {
	if len(row.SnapshotHash) != 32 {
		return imdomain.CapabilityPolicyVersionRecord{}, imPersistenceError("decode capability policy snapshot hash")
	}
	var snapshot imdomain.CapabilityPolicySnapshot
	if err := json.Unmarshal(row.Snapshot, &snapshot); err != nil {
		return imdomain.CapabilityPolicyVersionRecord{}, imPersistenceError("decode capability policy snapshot")
	}
	var hash [32]byte
	copy(hash[:], row.SnapshotHash)

	var principalID *string
	if row.CreatedByPrincipalID != nil {
		value := row.CreatedByPrincipalID.String()
		principalID = &value
	}
	var principalType *imdomain.ParticipantType
	if row.CreatedByPrincipalType != nil {
		value := imdomain.ParticipantType(*row.CreatedByPrincipalType)
		principalType = &value
	}
	var requestID *string
	if row.RequestID != nil {
		value := *row.RequestID
		requestID = &value
	}

	return imdomain.CapabilityPolicyVersionRecord{
		AppID:                  row.AppID.String(),
		Version:                row.Version,
		Snapshot:               snapshot,
		SnapshotHash:           hash,
		CreatedByPrincipalID:   principalID,
		CreatedByPrincipalType: principalType,
		RequestID:              requestID,
		CreatedAt:              row.CreatedAt.UTC(),
	}, nil
}

func idempotencyRecordFromModel(row model.MessageIdempotency) imdomain.MessageIdempotencyRecord {
	msg := imdomain.MessageIdempotencyRecord{
		AppID:              row.AppID.String(),
		PrincipalID:        row.PrincipalID.String(),
		Operation:          row.Operation,
		IdempotencyKeyHash: row.IdempotencyKeyHash,
		RequestHash:        row.RequestHash,
		MessageID:          row.MessageID.String(),
		CreatedAt:          row.CreatedAt,
	}
	return msg
}

func memberFromModel(row model.ConversationMember) imdomain.ConversationMember {
	member := imdomain.ConversationMember{
		ConversationID: row.ConversationID.String(),
		ParticipantID:  row.ParticipantID.String(),
		AppID:          row.AppID.String(),
		Role:           imdomain.MemberRole(row.Role),
		JoinedAt:       row.JoinedAt.UTC(),
	}
	if row.MutedUntil != nil {
		value := row.MutedUntil.UTC()
		member.MutedUntil = &value
	}
	return member
}

func participantProjectionFromModel(row model.Participant) imdomain.ParticipantProjection {
	return imdomain.ParticipantProjection{
		ID:          row.ID.String(),
		AppID:       row.AppID.String(),
		PrincipalID: row.PrincipalID.String(),
		Status:      imdomain.ParticipantStatus(row.Status),
	}
}

const participantProjectionColumns = `id, app_id, principal_id, participant_type, status`

func nullableUUIDString(value *uuid.UUID) *string {
	if value == nil {
		return nil
	}
	formatted := value.String()
	return &formatted
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
