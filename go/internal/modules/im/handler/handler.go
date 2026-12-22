// Package handler contains HTTP protocol adapters for IM endpoints.
package handler

import (
	"context"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
)

const (
	conversationsPath        = "/v1/im/conversations"
	directConversationsPath  = "/v1/im/conversations/direct"
	conversationDetailPath   = "/v1/im/conversations/:conversation_id"
	conversationMessagesPath = "/v1/im/conversations/:conversation_id/messages"
	conversationIDParam      = "conversation_id"
)

// ConversationService is the conversation use-case port consumed by the
// handler.
type ConversationService interface {
	CreateConversation(ctx context.Context, input serviceim.CreateConversationInput) (imdomain.Conversation, error)
	GetOrCreateDirectConversation(ctx context.Context, input serviceim.GetOrCreateDirectConversationInput) (imdomain.Conversation, error)
	ListConversations(ctx context.Context, input serviceim.ListConversationsInput) (serviceim.ListConversationsResult, error)
	GetConversation(ctx context.Context, input serviceim.GetConversationInput) (serviceim.GetConversationResult, error)
}

// MessageService is the message send use-case port consumed by the handler.
type MessageService interface {
	SendMessage(ctx context.Context, input serviceim.SendMessageInput) (serviceim.SendMessageResult, error)
}

// MessageHistoryService is the message history use-case port consumed by the
// handler.
type MessageHistoryService interface {
	ListHistory(ctx context.Context, input serviceim.ListHistoryInput) (serviceim.ListHistoryResult, error)
}

// Handler serves the IM conversation, message send, and message history HTTP
// endpoints.
type Handler struct {
	conversations ConversationService
	messages      MessageService
	histories     MessageHistoryService
}

// NewHandler constructs the IM HTTP handler from its use-case ports.
func NewHandler(
	conversations ConversationService,
	messages MessageService,
	histories MessageHistoryService,
) *Handler {
	return &Handler{
		conversations: conversations,
		messages:      messages,
		histories:     histories,
	}
}

// Register registers the six IM routes on router.
func (h *Handler) Register(router gin.IRoutes) {
	router.POST(conversationsPath, h.handleCreateConversation)
	router.POST(directConversationsPath, h.handleDirectConversation)
	router.GET(conversationsPath, h.handleListConversations)
	router.GET(conversationDetailPath, h.handleGetConversation)
	router.POST(conversationMessagesPath, h.handleSendMessage)
	router.GET(conversationMessagesPath, h.handleListHistory)
}
