package handler

import (
	"context"

	"github.com/gin-gonic/gin"

	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/response"
)

const tokenExchangePath = "/v1/auth/token"

// TokenExchanger is the use case invoked by the token exchange handler.
type TokenExchanger interface {
	Exchange(ctx context.Context, input serviceidentity.ExchangeInput) (serviceidentity.ExchangeResult, error)
	RecordTokenExchangeRejection(ctx context.Context, err error)
}

// TokenHandler serves POST /v1/auth/token. It accepts only X-API-Key at this
// endpoint and never reads credentials from query parameters.
type TokenHandler struct {
	exchanger TokenExchanger
}

// NewTokenHandler constructs the token exchange handler.
func NewTokenHandler(exchanger TokenExchanger) *TokenHandler {
	return &TokenHandler{exchanger: exchanger}
}

// Register registers the token exchange endpoint on router.
func (h *TokenHandler) Register(router gin.IRoutes) {
	router.POST(tokenExchangePath, h.handleExchange)
}

func (h *TokenHandler) handleExchange(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()

	apiKey, err := extractAPIKey(c.Request)
	if err != nil {
		WriteError(c, err)
		h.exchanger.RecordTokenExchangeRejection(ctx, err)
		return
	}
	req, err := httpx.BindJSON[tokenExchangeRequest](c)
	if err != nil {
		WriteError(c, err)
		h.exchanger.RecordTokenExchangeRejection(ctx, err)
		return
	}
	result, err := h.exchanger.Exchange(ctx, req.toInput(apiKey))
	if err != nil {
		WriteError(c, err)
		return
	}
	response.OK(c.Writer, responseFromResult(result))
}
