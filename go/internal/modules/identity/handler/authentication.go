package handler

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	serviceidentity "github.com/MrBigPorter/cairn/go/internal/modules/identity/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

const (
	// HeaderAppID carries the server-resolved app ID to internal handlers.
	HeaderAppID = "X-App-Id"
	// HeaderPrincipalID carries the server-resolved principal ID to internal handlers.
	HeaderPrincipalID = "X-Principal-Id"
	// HeaderPrincipalType carries the server-resolved principal type to internal handlers.
	HeaderPrincipalType = "X-Principal-Type"
	// HeaderScopes carries the token capability scopes to internal handlers.
	HeaderScopes = "X-Scopes"
)

// Authentication returns the Gin middleware adapter that extracts bearer
// credentials, delegates identity resolution to the authentication service,
// and writes the resolved neutral identity to the request context and internal
// propagation headers. Protected routes must be mounted after the global
// middleware and readiness gate.
func Authentication(service *serviceidentity.AuthenticationService) (gin.HandlerFunc, error) {
	if service == nil {
		return nil, fmt.Errorf("identity handler: authentication service is required")
	}
	return func(c *gin.Context) {
		token, err := extractBearerToken(c.Request)
		if err != nil {
			writeAuthError(c, err)
			service.RecordAuthRejection(c.Request.Context(), err)
			return
		}
		identity, err := service.Authenticate(c.Request.Context(), token)
		if err != nil {
			writeAuthError(c, err)
			return
		}
		setInternalHeaders(c.Request, identity)
		c.Request = c.Request.WithContext(requestcontext.WithIdentity(c.Request.Context(), requestcontext.Identity{
			AppID:         identity.AppID,
			PrincipalID:   identity.PrincipalID,
			PrincipalType: string(identity.PrincipalType),
			Scopes:        identity.Scopes,
			ParticipantID: identity.ParticipantID,
		}))
		c.Next()
	}, nil
}

func setInternalHeaders(r *http.Request, identity serviceidentity.AuthenticatedIdentity) {
	r.Header.Set(HeaderAppID, identity.AppID)
	r.Header.Set(HeaderPrincipalID, identity.PrincipalID)
	r.Header.Set(HeaderPrincipalType, string(identity.PrincipalType))
	r.Header.Set(HeaderScopes, strings.Join(identity.Scopes, ","))
}
