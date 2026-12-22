package handler

import (
	"errors"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
)

// ErrorFor maps an IM domain error to its contract error. Existing apperrors
// are preserved; IM domain error codes map to the shared HTTP envelope; unknown
// errors map to INTERNAL_ERROR without exposing their cause.
func ErrorFor(err error) *apperror.Error {
	if err == nil {
		return apperror.New(apperror.CodeInternalError)
	}
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr
	}
	code, ok := imdomain.CodeOf(err)
	if !ok {
		return apperror.FromError(err)
	}
	switch code {
	case imdomain.ErrorCodeInvalidRequest:
		return apperror.Wrap(apperror.CodeInvalidRequest, err)
	case imdomain.ErrorCodeForbidden:
		return apperror.Wrap(apperror.CodeForbidden, err)
	case imdomain.ErrorCodeNotFound:
		return apperror.Wrap(apperror.CodeNotFound, err)
	case imdomain.ErrorCodeConflict:
		return apperror.Wrap(apperror.CodeConflict, err)
	case imdomain.ErrorCodeServiceUnavailable:
		return apperror.Wrap(apperror.CodeServiceUnavailable, err)
	case imdomain.ErrorCodeCancelled:
		return apperror.Wrap(apperror.CodeCancelled, err)
	case imdomain.ErrorCodeUpstreamTimeout:
		return apperror.Wrap(apperror.CodeUpstreamTimeout, err)
	case imdomain.ErrorCodeInternal:
		return apperror.Wrap(apperror.CodeInternalError, err)
	default:
		return apperror.Wrap(apperror.CodeInternalError, err)
	}
}

// WriteError writes the unified error envelope using the request ID on c and
// records safe internal metadata for 5xx responses.
func WriteError(c *gin.Context, err error) {
	httpx.WriteMappedError(c, err, ErrorFor(err))
}

func invalidResponsePayload() error {
	return apperror.Wrap(apperror.CodeInternalError, imdomain.ErrInternal)
}
