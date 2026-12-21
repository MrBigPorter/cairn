// Package httpx configures the Gin engine and shared request binding helpers.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestid"
)

var configureOnce sync.Once

// Configure applies process-wide Gin settings once: release mode (so route
// tables are never printed and GIN_MODE is not trusted) and strict JSON decoding
// that rejects unknown fields.
func Configure() {
	configureOnce.Do(func() {
		gin.SetMode(gin.ReleaseMode)
		gin.EnableJsonDecoderDisallowUnknownFields()
	})
}

// NewEngine creates a Gin engine with contract-preserving routing defaults:
// no trailing-slash or fixed-path redirects, method-not-allowed detection
// enabled, and unified JSON error envelopes for 404 and 405 responses.
func NewEngine() *gin.Engine {
	Configure()
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.RedirectFixedPath = false
	router.HandleMethodNotAllowed = true
	router.NoRoute(func(c *gin.Context) {
		requestID := requestid.FromContext(c.Request.Context())
		apperror.WriteHTTP(c.Writer, requestID, apperror.New(apperror.CodeNotFound))
	})
	router.NoMethod(func(c *gin.Context) {
		requestID := requestid.FromContext(c.Request.Context())
		apperror.WriteHTTP(c.Writer, requestID, apperror.New(apperror.CodeMethodNotAllowed))
	})
	return router
}

// BindJSON decodes a JSON request body with unknown-field rejection and
// struct-tag validation, translating any failure into INVALID_REQUEST without
// exposing raw decoder or validator internals.
func BindJSON[T any](c *gin.Context) (T, error) {
	Configure()
	var req T
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return req, bindError(err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return req, bindError(err)
	}
	if binding.Validator != nil {
		if err := binding.Validator.ValidateStruct(&req); err != nil {
			return req, bindError(err)
		}
	}
	return req, nil
}

func bindError(err error) error {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return apperror.New(apperror.CodePayloadTooLarge)
	}
	appErr := apperror.New(apperror.CodeInvalidRequest)
	var validationErrs validator.ValidationErrors
	if errors.As(err, &validationErrs) && len(validationErrs) > 0 {
		fields := make([]string, 0, len(validationErrs))
		for _, fieldErr := range validationErrs {
			fields = append(fields, fieldErr.Field())
		}
		sort.Strings(fields)
		appErr.WithDetails(map[string]any{"fields": fields})
	}
	return appErr
}

// WriteError writes a unified error envelope using the request ID stored in c
// and records a safe internal log entry for 5xx responses.
func WriteError(c *gin.Context, err error) {
	WriteMappedError(c, err, apperror.FromError(err))
}

// WriteMappedError writes an already mapped contract error while classifying
// the raw error for safe 5xx logging so internal causes are never logged.
func WriteMappedError(c *gin.Context, err error, appErr *apperror.Error) {
	ctx := c.Request.Context()
	if appErr == nil {
		appErr = apperror.FromError(err)
	}
	if appErr.HTTPStatus() >= http.StatusInternalServerError {
		logging.FromContext(ctx).Error("request_failed",
			"error_code", string(appErr.Code),
			"status", appErr.HTTPStatus(),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"error_type", apperror.SafeErrorType(err),
		)
	}
	apperror.WriteHTTP(c.Writer, requestid.FromContext(ctx), appErr)
}
