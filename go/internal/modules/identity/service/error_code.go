package identity

import (
	"errors"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
)

// ErrorCode maps an error to its stable contract code using the same
// precedence as HTTP error mapping: existing apperrors first, then identity
// sentinel categories, then platform fallback classification.
func ErrorCode(err error) apperror.Code {
	if err == nil {
		return apperror.CodeInternalError
	}
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	switch identitydomain.ErrorCategoryOf(err) {
	case identitydomain.ErrorCategoryInvalidRequest:
		return apperror.CodeInvalidRequest
	case identitydomain.ErrorCategoryUnauthorized:
		return apperror.CodeUnauthorized
	case identitydomain.ErrorCategoryForbidden:
		return apperror.CodeForbidden
	case identitydomain.ErrorCategoryNotFound:
		return apperror.CodeNotFound
	case identitydomain.ErrorCategoryServiceUnavailable:
		return apperror.CodeServiceUnavailable
	default:
		return apperror.FromError(err).Code
	}
}
