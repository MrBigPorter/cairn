// Package identity contains HTTP handlers for platform identity endpoints.
package identity

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/gateway/service/identity"
	"github.com/MrBigPorter/cairn/go/internal/gateway/transport"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
)

const tokenExchangePath = "/v1/auth/token"

// TokenExchanger is the use case invoked by the token exchange handler.
type TokenExchanger interface {
	Exchange(ctx context.Context, input serviceidentity.ExchangeInput) (serviceidentity.ExchangeResult, error)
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

type profileRequest struct {
	DisplayName *string `json:"display_name"`
	AvatarURL   *string `json:"avatar_url"`
}

type tokenExchangeRequest struct {
	Provider      string                       `json:"provider" binding:"required"`
	Issuer        string                       `json:"issuer" binding:"required"`
	Subject       string                       `json:"subject" binding:"required"`
	PrincipalType identitydomain.PrincipalType `json:"principal_type" binding:"required"`
	Scopes        []string                     `json:"scopes" binding:"required,min=1,dive,required"`
	Profile       *profileRequest              `json:"profile"`
}

type tokenExchangeResponse struct {
	AccessToken string   `json:"access_token"`
	TokenType   string   `json:"token_type"`
	ExpiresIn   int      `json:"expires_in"`
	Scopes      []string `json:"scopes"`
}

func (h *TokenHandler) handleExchange(c *gin.Context) {
	start := time.Now()
	c.Header("Cache-Control", "no-store")

	apiKey, err := extractAPIKey(c.Request)
	if err != nil {
		transport.WriteError(c, err)
		transport.LogTokenExchange(c.Request.Context(), start, transport.AuditFields{}, err)
		return
	}
	req, err := httpx.BindJSON[tokenExchangeRequest](c)
	if err != nil {
		transport.WriteError(c, err)
		transport.LogTokenExchange(c.Request.Context(), start, transport.AuditFields{}, err)
		return
	}
	result, err := h.exchanger.Exchange(c.Request.Context(), serviceidentity.ExchangeInput{
		APIKey:        apiKey,
		Provider:      req.Provider,
		Issuer:        req.Issuer,
		Subject:       req.Subject,
		PrincipalType: req.PrincipalType,
		Scopes:        append([]string(nil), req.Scopes...),
		Profile:       profileFromRequest(req.Profile),
	})
	if err != nil {
		transport.WriteError(c, err)
		transport.LogTokenExchange(c.Request.Context(), start, auditFieldsFromResult(result), err)
		return
	}
	transport.LogTokenExchange(c.Request.Context(), start, auditFieldsFromResult(result), nil)
	c.JSON(http.StatusOK, tokenExchangeResponse{
		AccessToken: result.Token.AccessToken,
		TokenType:   result.Token.TokenType,
		ExpiresIn:   result.Token.ExpiresIn,
		Scopes:      append([]string(nil), result.Token.Scopes...),
	})
}

func auditFieldsFromResult(result serviceidentity.ExchangeResult) transport.AuditFields {
	return transport.AuditFields{
		AppID:         result.AppID,
		APIKeyID:      result.APIKeyID,
		PrincipalID:   result.PrincipalID,
		ParticipantID: result.ParticipantID,
		PrincipalType: result.PrincipalType,
		Provider:      result.Provider,
		Issuer:        result.Issuer,
		Scopes:        append([]string(nil), result.Scopes...),
	}
}

func profileFromRequest(req *profileRequest) identitydomain.Profile {
	if req == nil {
		return identitydomain.Profile{}
	}
	profile := identitydomain.Profile{}
	if req.DisplayName != nil {
		value := *req.DisplayName
		profile.DisplayName = &value
	}
	if req.AvatarURL != nil {
		value := *req.AvatarURL
		profile.AvatarURL = &value
	}
	return profile
}

func extractAPIKey(r *http.Request) (string, error) {
	if transport.HasQueryCredential(r.URL) {
		return "", fmt.Errorf("%w: credentials are not accepted in query", identitydomain.ErrInvalidCredential)
	}
	if len(r.Header.Values("Authorization")) > 0 {
		return "", fmt.Errorf("%w: Authorization header is not accepted for token exchange", identitydomain.ErrInvalidCredential)
	}
	values := r.Header.Values("X-API-Key")
	if len(values) != 1 || values[0] == "" {
		return "", fmt.Errorf("%w: X-API-Key header is required", identitydomain.ErrInvalidCredential)
	}
	return values[0], nil
}
