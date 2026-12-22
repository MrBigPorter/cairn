package handler

import (
	"github.com/gin-gonic/gin"

	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/response"
)

func (h *Handler) handleCreateConversation(c *gin.Context) {
	op := beginOperation(c)
	identity, err := requireIdentity(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.setIdentity(identity)

	req, err := httpx.BindJSON[createConversationRequest](c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	if err := req.validate(); err != nil {
		failOperation(c, op, err)
		return
	}
	conversation, err := h.conversations.CreateConversation(c.Request.Context(), req.toInput(identity))
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.conversationID = conversation.ID
	response.Created(c.Writer, conversationResponseFromDomain(conversation))
	op.finish("success", "")
}

func (h *Handler) handleDirectConversation(c *gin.Context) {
	op := beginOperation(c)
	identity, err := requireIdentity(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.setIdentity(identity)

	req, err := httpx.BindJSON[directConversationRequest](c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	if err := req.validate(); err != nil {
		failOperation(c, op, err)
		return
	}
	conversation, err := h.conversations.GetOrCreateDirectConversation(c.Request.Context(), req.toInput(identity))
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.conversationID = conversation.ID
	response.OK(c.Writer, conversationResponseFromDomain(conversation))
	op.finish("success", "")
}

func (h *Handler) handleListConversations(c *gin.Context) {
	op := beginOperation(c)
	identity, err := requireIdentity(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.setIdentity(identity)

	query, err := requestQuery(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	beforeActivityAt, beforeConversationID, limit, err := parseConversationListQuery(query)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	result, err := h.conversations.ListConversations(c.Request.Context(), serviceim.ListConversationsInput{
		AppID:                identity.AppID,
		ParticipantID:        identity.ParticipantID,
		BeforeActivityAt:     beforeActivityAt,
		BeforeConversationID: beforeConversationID,
		Limit:                limit,
	})
	if err != nil {
		failOperation(c, op, err)
		return
	}
	payload, err := conversationListResponseFromDomain(result, identity.ParticipantID)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	response.OK(c.Writer, payload)
	op.finish("success", "")
}

func (h *Handler) handleGetConversation(c *gin.Context) {
	op := beginOperation(c)
	identity, err := requireIdentity(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.setIdentity(identity)

	conversationID, err := conversationIDFromPath(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.conversationID = conversationID

	result, err := h.conversations.GetConversation(c.Request.Context(), serviceim.GetConversationInput{
		AppID:          identity.AppID,
		ParticipantID:  identity.ParticipantID,
		ConversationID: conversationID,
	})
	if err != nil {
		failOperation(c, op, err)
		return
	}
	response.OK(c.Writer, conversationDetailResponseFromDomain(result))
	op.finish("success", "")
}
