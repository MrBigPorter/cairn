package imrepo

import (
	"fmt"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/im/repository/model"
)

type conversationRow struct {
	model.Conversation
	LastSeq        int64     `gorm:"column:last_seq"`
	LastActivityAt time.Time `gorm:"column:last_activity_at"`
}

func conversationColumns(prefix string) string {
	return fmt.Sprintf(`%[1]sid::text AS id, %[1]sapp_id::text AS app_id,
		%[1]stype AS type, %[1]sstatus AS status,
		COALESCE(%[1]sname, '') AS name,
		COALESCE(%[1]sexternal_ref_type, '') AS external_ref_type,
		COALESCE(%[1]sexternal_ref_id, '') AS external_ref_id,
		COALESCE(%[1]sdirect_a_participant_id::text, '') AS direct_a_participant_id,
		COALESCE(%[1]sdirect_b_participant_id::text, '') AS direct_b_participant_id,
		%[1]sis_mute_all AS is_mute_all,
		%[1]screated_by_participant_id::text AS created_by_participant_id,
		%[1]screated_at AS created_at, %[1]supdated_at AS updated_at`, prefix)
}

func messageColumns(prefix string) string {
	return fmt.Sprintf(`%[1]sid::text AS id, %[1]sapp_id::text AS app_id,
		%[1]sconversation_id::text AS conversation_id, %[1]sseq AS seq,
		COALESCE(%[1]ssender_participant_id::text, '') AS sender_participant_id,
		%[1]stype AS type, %[1]scontent AS content, %[1]smeta::text AS meta,
		%[1]screated_at AS created_at`, prefix)
}

const memberColumns = `conversation_id::text AS conversation_id,
	participant_id::text AS participant_id, app_id::text AS app_id,
	role, muted_until, joined_at`

func conversationFromModel(row model.Conversation) imdomain.Conversation {
	conversation := imdomain.Conversation{
		ID:                     row.ID,
		AppID:                  row.AppID,
		Type:                   imdomain.ConversationType(row.Type),
		Status:                 imdomain.ConversationStatus(row.Status),
		IsMuteAll:              row.IsMuteAll,
		CreatedByParticipantID: row.CreatedByParticipantID,
		CreatedAt:              row.CreatedAt.UTC(),
		UpdatedAt:              row.UpdatedAt.UTC(),
	}
	if row.Name != "" {
		value := row.Name
		conversation.Name = &value
	}
	if row.ExternalRefType != "" || row.ExternalRefID != "" {
		conversation.ExternalRef = &imdomain.ExternalReference{
			Type: row.ExternalRefType,
			ID:   row.ExternalRefID,
		}
	}
	if row.DirectAParticipantID != "" {
		value := row.DirectAParticipantID
		conversation.DirectAParticipantID = &value
	}
	if row.DirectBParticipantID != "" {
		value := row.DirectBParticipantID
		conversation.DirectBParticipantID = &value
	}
	return conversation
}

func messageFromModel(row model.Message) imdomain.Message {
	message := imdomain.Message{
		ID:             row.ID,
		AppID:          row.AppID,
		ConversationID: row.ConversationID,
		Seq:            row.Seq,
		Type:           imdomain.MessageType(row.Type),
		Content:        row.Content,
		Meta:           []byte(row.Meta),
		CreatedAt:      row.CreatedAt.UTC(),
	}
	if row.SenderParticipantID != "" {
		value := row.SenderParticipantID
		message.SenderParticipantID = &value
	}
	return message
}

func memberFromModel(row model.ConversationMember) imdomain.ConversationMember {
	member := imdomain.ConversationMember{
		ConversationID: row.ConversationID,
		ParticipantID:  row.ParticipantID,
		AppID:          row.AppID,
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
		ID:          row.ID,
		AppID:       row.AppID,
		PrincipalID: row.PrincipalID,
		Status:      imdomain.ParticipantStatus(row.Status),
	}
}

const participantProjectionColumns = `id::text AS id, app_id::text AS app_id,
	principal_id::text AS principal_id, participant_type, status`
