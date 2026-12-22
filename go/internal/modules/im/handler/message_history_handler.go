package handler

import (
	"github.com/gin-gonic/gin"

	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/response"
)

func (h *Handler) handleListHistory(c *gin.Context) {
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

	query, err := requestQuery(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	afterSeq, beforeSeq, limit, err := parseMessageHistoryQuery(query)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	result, err := h.histories.ListHistory(c.Request.Context(), serviceim.ListHistoryInput{
		AppID:          identity.AppID,
		ParticipantID:  identity.ParticipantID,
		ConversationID: conversationID,
		AfterSeq:       afterSeq,
		BeforeSeq:      beforeSeq,
		Limit:          limit,
	})
	if err != nil {
		failOperation(c, op, err)
		return
	}
	payload, err := messageHistoryResponseFromDomain(result)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	response.OK(c.Writer, payload)
	op.finish("success", "")
}
