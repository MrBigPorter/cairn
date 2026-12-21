// Package transport translates gateway domain errors into the unified HTTP
// error contract without exposing internal causes.
package transport

import (
	"errors"

	"github.com/gin-gonic/gin"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

// ErrorFor maps a gateway error to its contract error. Existing apperrors are
// preserved; identity sentinel errors map to the D3 table; unknown errors map
// to INTERNAL_ERROR with the cause withheld from the response.
func ErrorFor(err error) *apperror.Error {
	if err == nil {
		return apperror.New(apperror.CodeInternalError)
	}
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr
	}
	switch {
	case errors.Is(err, identitydomain.ErrInvalidIdentityInput):
		return apperror.Wrap(apperror.CodeInvalidRequest, err)
	case errors.Is(err, identitydomain.ErrInvalidCredential),
		errors.Is(err, identitydomain.ErrCredentialDisabled):
		return apperror.Wrap(apperror.CodeUnauthorized, err)
	case errors.Is(err, identitydomain.ErrForbidden),
		errors.Is(err, identitydomain.ErrScopeNotAllowed),
		errors.Is(err, identitydomain.ErrIdentitySourceNotAllowed):
		return apperror.Wrap(apperror.CodeForbidden, err)
	case errors.Is(err, identitydomain.ErrNotFound):
		return apperror.Wrap(apperror.CodeNotFound, err)
	case errors.Is(err, identitydomain.ErrPersistenceUnavailable):
		return apperror.Wrap(apperror.CodeServiceUnavailable, err)
	default:
		return apperror.FromError(err)
	}
}

// WriteError writes the unified error envelope using the request ID on c.
func WriteError(c *gin.Context, err error) {
	requestID := middleware.RequestIDFromContext(c.Request.Context())
	apperror.WriteHTTP(c.Writer, requestID, ErrorFor(err))
}
