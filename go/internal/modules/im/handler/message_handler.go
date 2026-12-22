package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/response"
)

func (h *Handler) handleSendMessage(c *gin.Context) {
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

	idempotencyKey, err := extractIdempotencyKey(c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	req, err := httpx.BindJSON[sendMessageRequest](c)
	if err != nil {
		failOperation(c, op, err)
		return
	}
	if err := req.validate(); err != nil {
		failOperation(c, op, err)
		return
	}
	op.messageType = string(req.Type)

	result, err := h.messages.SendMessage(c.Request.Context(), req.toInput(identity, conversationID, idempotencyKey))
	if err != nil {
		failOperation(c, op, err)
		return
	}
	op.messageID = result.Message.ID
	op.seq = result.Message.Seq
	payload, err := messageResponseFromDomain(result.Message, isSelfMessage(result.Message, identity.ParticipantID))
	if err != nil {
		failOperation(c, op, err)
		return
	}
	if result.Replayed {
		response.OK(c.Writer, payload)
	} else {
		response.Created(c.Writer, payload)
	}
	op.finish("success", "")
}
