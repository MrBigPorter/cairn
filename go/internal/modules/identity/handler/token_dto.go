package handler

import (
	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
)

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

func (req tokenExchangeRequest) toInput(apiKey string) serviceidentity.ExchangeInput {
	return serviceidentity.ExchangeInput{
		APIKey:        apiKey,
		Provider:      req.Provider,
		Issuer:        req.Issuer,
		Subject:       req.Subject,
		PrincipalType: req.PrincipalType,
		Scopes:        append([]string(nil), req.Scopes...),
		Profile:       profileFromRequest(req.Profile),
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

func responseFromResult(result serviceidentity.ExchangeResult) tokenExchangeResponse {
	scopes := make([]string, len(result.Token.Scopes))
	copy(scopes, result.Token.Scopes)
	return tokenExchangeResponse{
		AccessToken: result.Token.AccessToken,
		TokenType:   result.Token.TokenType,
		ExpiresIn:   result.Token.ExpiresIn,
		Scopes:      scopes,
	}
}
