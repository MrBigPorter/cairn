// Package handler contains HTTP protocol adapters for platform identity
// endpoints.
package handler

import (
	"errors"

	"github.com/gin-gonic/gin"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
)

// ErrorFor maps an identity error to its contract error. Existing apperrors
// are preserved; identity sentinel errors map to the D3 table; unknown errors
// map to INTERNAL_ERROR with the cause withheld from the response.
func ErrorFor(err error) *apperror.Error {
	if err == nil {
		return apperror.New(apperror.CodeInternalError)
	}
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr
	}
	switch identitydomain.ErrorCategoryOf(err) {
	case identitydomain.ErrorCategoryInvalidRequest:
		return apperror.Wrap(apperror.CodeInvalidRequest, err)
	case identitydomain.ErrorCategoryUnauthorized:
		return apperror.Wrap(apperror.CodeUnauthorized, err)
	case identitydomain.ErrorCategoryForbidden:
		return apperror.Wrap(apperror.CodeForbidden, err)
	case identitydomain.ErrorCategoryNotFound:
		return apperror.Wrap(apperror.CodeNotFound, err)
	case identitydomain.ErrorCategoryServiceUnavailable:
		return apperror.Wrap(apperror.CodeServiceUnavailable, err)
	default:
		return apperror.FromError(err)
	}
}

// WriteError writes the unified error envelope using the request ID on c and
// records a safe internal log entry for 5xx responses.
func WriteError(c *gin.Context, err error) {
	httpx.WriteMappedError(c, err, ErrorFor(err))
}

func writeAuthError(c *gin.Context, err error) {
	WriteError(c, err)
	c.Abort()
}
