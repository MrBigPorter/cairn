package handler

import (
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

type externalReferenceRequest struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type createConversationRequest struct {
	Type                 imdomain.ConversationType `json:"type" binding:"required"`
	Name                 *string                   `json:"name"`
	ExternalRef          *externalReferenceRequest `json:"external_ref"`
	MemberParticipantIDs []string                  `json:"member_participant_ids"`
}

func (req createConversationRequest) validate() error {
	if !req.Type.AllowsGeneralCreation() {
		return invalidRequest()
	}
	for _, participantID := range req.MemberParticipantIDs {
		if !database.IsUUID(participantID) {
			return invalidRequest()
		}
	}
	return nil
}

func (req createConversationRequest) toInput(identity requestcontext.Identity) serviceim.CreateConversationInput {
	input := serviceim.CreateConversationInput{
		AppID:                identity.AppID,
		PrincipalID:          identity.PrincipalID,
		ParticipantID:        identity.ParticipantID,
		PrincipalType:        imdomain.ParticipantType(identity.PrincipalType),
		Type:                 req.Type,
		MemberParticipantIDs: append([]string(nil), req.MemberParticipantIDs...),
	}
	if req.Name != nil {
		name := *req.Name
		input.Name = &name
	}
	if req.ExternalRef != nil {
		input.ExternalRef = &imdomain.ExternalReference{
			Type: req.ExternalRef.Type,
			ID:   req.ExternalRef.ID,
		}
	}
	return input
}

type directConversationRequest struct {
	TargetParticipantID string `json:"target_participant_id" binding:"required"`
}

func (req directConversationRequest) validate() error {
	if !database.IsUUID(req.TargetParticipantID) {
		return invalidRequest()
	}
	return nil
}

func (req directConversationRequest) toInput(identity requestcontext.Identity) serviceim.GetOrCreateDirectConversationInput {
	return serviceim.GetOrCreateDirectConversationInput{
		AppID:               identity.AppID,
		PrincipalID:         identity.PrincipalID,
		ParticipantID:       identity.ParticipantID,
		PrincipalType:       imdomain.ParticipantType(identity.PrincipalType),
		TargetParticipantID: req.TargetParticipantID,
	}
}

type externalReferenceResponse struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type conversationResponse struct {
	ID                     string                     `json:"id"`
	Type                   string                     `json:"type"`
	Status                 string                     `json:"status"`
	Name                   *string                    `json:"name"`
	ExternalRef            *externalReferenceResponse `json:"external_ref"`
	DirectAParticipantID   *string                    `json:"direct_a_participant_id"`
	DirectBParticipantID   *string                    `json:"direct_b_participant_id"`
	IsMuteAll              bool                       `json:"is_mute_all"`
	CreatedByParticipantID string                     `json:"created_by_participant_id"`
	CreatedAt              string                     `json:"created_at"`
	UpdatedAt              string                     `json:"updated_at"`
}

func conversationResponseFromDomain(conversation imdomain.Conversation) conversationResponse {
	response := conversationResponse{
		ID:                     conversation.ID,
		Type:                   string(conversation.Type),
		Status:                 string(conversation.Status),
		IsMuteAll:              conversation.IsMuteAll,
		CreatedByParticipantID: conversation.CreatedByParticipantID,
		CreatedAt:              formatTime(conversation.CreatedAt),
		UpdatedAt:              formatTime(conversation.UpdatedAt),
	}
	if conversation.Name != nil {
		name := *conversation.Name
		response.Name = &name
	}
	if conversation.ExternalRef != nil {
		response.ExternalRef = &externalReferenceResponse{
			Type: conversation.ExternalRef.Type,
			ID:   conversation.ExternalRef.ID,
		}
	}
	response.DirectAParticipantID = copyStringPointer(conversation.DirectAParticipantID)
	response.DirectBParticipantID = copyStringPointer(conversation.DirectBParticipantID)
	return response
}

type memberResponse struct {
	ParticipantID string  `json:"participant_id"`
	Role          string  `json:"role"`
	MutedUntil    *string `json:"muted_until"`
	JoinedAt      string  `json:"joined_at"`
}

func memberResponseFromDomain(member imdomain.ConversationMember) memberResponse {
	response := memberResponse{
		ParticipantID: member.ParticipantID,
		Role:          string(member.Role),
		JoinedAt:      formatTime(member.JoinedAt),
	}
	if member.MutedUntil != nil {
		mutedUntil := formatTime(*member.MutedUntil)
		response.MutedUntil = &mutedUntil
	}
	return response
}

type conversationDetailResponse struct {
	Conversation conversationResponse `json:"conversation"`
	Member       memberResponse       `json:"member"`
	Members      []memberResponse     `json:"members"`
}

func conversationDetailResponseFromDomain(result serviceim.GetConversationResult) conversationDetailResponse {
	members := make([]memberResponse, 0, len(result.Members))
	for _, member := range result.Members {
		members = append(members, memberResponseFromDomain(member))
	}
	return conversationDetailResponse{
		Conversation: conversationResponseFromDomain(result.Conversation),
		Member:       memberResponseFromDomain(result.Member),
		Members:      members,
	}
}

type conversationSummaryResponse struct {
	Conversation   conversationResponse `json:"conversation"`
	LastSeq        int64                `json:"last_seq"`
	LastActivityAt string               `json:"last_activity_at"`
	LastMessage    *messageResponse     `json:"last_message"`
}

type conversationListResponse struct {
	Items   []conversationSummaryResponse `json:"items"`
	HasMore bool                          `json:"has_more"`
}

func conversationListResponseFromDomain(result serviceim.ListConversationsResult, participantID string) (conversationListResponse, error) {
	items := make([]conversationSummaryResponse, 0, len(result.Items))
	for _, item := range result.Items {
		response := conversationSummaryResponse{
			Conversation:   conversationResponseFromDomain(item.Conversation),
			LastSeq:        item.LastSeq,
			LastActivityAt: formatTime(item.LastActivityAt),
		}
		if item.LastMessage != nil {
			message, err := messageResponseFromDomain(*item.LastMessage, isSelfMessage(*item.LastMessage, participantID))
			if err != nil {
				return conversationListResponse{}, err
			}
			response.LastMessage = &message
		}
		items = append(items, response)
	}
	return conversationListResponse{Items: items, HasMore: result.HasMore}, nil
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func copyStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
