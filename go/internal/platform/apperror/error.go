// Package apperror defines the unified error contract and HTTP envelope.
package apperror

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Code is a stable contract error code.
type Code string

const (
	CodeInvalidRequest      Code = "INVALID_REQUEST"
	CodeUnauthorized        Code = "UNAUTHORIZED"
	CodeForbidden           Code = "FORBIDDEN"
	CodeNotFound            Code = "NOT_FOUND"
	CodeMethodNotAllowed    Code = "METHOD_NOT_ALLOWED"
	CodeConflict            Code = "CONFLICT"
	CodePayloadTooLarge     Code = "PAYLOAD_TOO_LARGE"
	CodeBudgetExceeded      Code = "BUDGET_EXCEEDED"
	CodeToolFailed          Code = "TOOL_FAILED"
	CodeRateLimited         Code = "RATE_LIMITED"
	CodeCancelled           Code = "CANCELLED"
	CodeInternalError       Code = "INTERNAL_ERROR"
	CodeUpstreamUnavailable Code = "UPSTREAM_UNAVAILABLE"
	CodeServiceUnavailable  Code = "SERVICE_UNAVAILABLE"
	CodeUpstreamTimeout     Code = "UPSTREAM_TIMEOUT"
)

// Definition describes the externally visible contract of an error code.
type Definition struct {
	Code       Code
	HTTPStatus int
	Retryable  bool
	Message    string
}

var specs = map[Code]Definition{
	CodeInvalidRequest:      {Code: CodeInvalidRequest, HTTPStatus: http.StatusBadRequest, Retryable: false, Message: "请求参数不合法"},
	CodeUnauthorized:        {Code: CodeUnauthorized, HTTPStatus: http.StatusUnauthorized, Retryable: false, Message: "未通过身份验证"},
	CodeForbidden:           {Code: CodeForbidden, HTTPStatus: http.StatusForbidden, Retryable: false, Message: "无权执行该操作"},
	CodeNotFound:            {Code: CodeNotFound, HTTPStatus: http.StatusNotFound, Retryable: false, Message: "资源不存在"},
	CodeMethodNotAllowed:    {Code: CodeMethodNotAllowed, HTTPStatus: http.StatusMethodNotAllowed, Retryable: false, Message: "请求方法不支持"},
	CodeConflict:            {Code: CodeConflict, HTTPStatus: http.StatusConflict, Retryable: false, Message: "资源状态冲突"},
	CodePayloadTooLarge:     {Code: CodePayloadTooLarge, HTTPStatus: http.StatusRequestEntityTooLarge, Retryable: false, Message: "请求体过大"},
	CodeBudgetExceeded:      {Code: CodeBudgetExceeded, HTTPStatus: http.StatusUnprocessableEntity, Retryable: false, Message: "超出预算或步数限制"},
	CodeToolFailed:          {Code: CodeToolFailed, HTTPStatus: http.StatusUnprocessableEntity, Retryable: false, Message: "工具执行失败"},
	CodeRateLimited:         {Code: CodeRateLimited, HTTPStatus: http.StatusTooManyRequests, Retryable: true, Message: "请求过于频繁，请稍后重试"},
	CodeCancelled:           {Code: CodeCancelled, HTTPStatus: 499, Retryable: false, Message: "请求已取消"},
	CodeInternalError:       {Code: CodeInternalError, HTTPStatus: http.StatusInternalServerError, Retryable: false, Message: "服务内部错误"},
	CodeUpstreamUnavailable: {Code: CodeUpstreamUnavailable, HTTPStatus: http.StatusBadGateway, Retryable: true, Message: "上游服务暂时不可用"},
	CodeServiceUnavailable:  {Code: CodeServiceUnavailable, HTTPStatus: http.StatusServiceUnavailable, Retryable: true, Message: "服务暂不可用"},
	CodeUpstreamTimeout:     {Code: CodeUpstreamTimeout, HTTPStatus: http.StatusGatewayTimeout, Retryable: true, Message: "上游服务响应超时"},
}

// Spec returns the contract definition for code.
func Spec(code Code) (Definition, bool) {
	spec, ok := specs[code]
	return spec, ok
}

// Codes returns every registered error code in stable order.
func Codes() []Code {
	return []Code{
		CodeInvalidRequest,
		CodeUnauthorized,
		CodeForbidden,
		CodeNotFound,
		CodeMethodNotAllowed,
		CodeConflict,
		CodePayloadTooLarge,
		CodeBudgetExceeded,
		CodeToolFailed,
		CodeRateLimited,
		CodeCancelled,
		CodeInternalError,
		CodeUpstreamUnavailable,
		CodeServiceUnavailable,
		CodeUpstreamTimeout,
	}
}

// Error carries a contract error code and an optional internal cause. The cause
// is never written to the HTTP response.
type Error struct {
	Code    Code
	spec    Definition
	details map[string]any
	cause   error
}

// New creates an Error for code. Unknown codes fall back to INTERNAL_ERROR.
func New(code Code) *Error {
	spec, ok := specs[code]
	if !ok {
		code = CodeInternalError
		spec = specs[code]
	}
	return &Error{Code: code, spec: spec}
}

// Wrap creates an Error for code with an internal cause.
func Wrap(code Code, cause error) *Error {
	e := New(code)
	e.cause = cause
	return e
}

// WithDetails attaches safe public details and returns the same Error.
func (e *Error) WithDetails(details map[string]any) *Error {
	e.details = details
	return e
}

// WithCause attaches an internal cause and returns the same Error.
func (e *Error) WithCause(cause error) *Error {
	e.cause = cause
	return e
}

// HTTPStatus returns the HTTP status defined by the contract.
func (e *Error) HTTPStatus() int { return e.spec.HTTPStatus }

// Error implements error. It is for internal logs only; HTTP uses WriteHTTP.
func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %v", e.Code, e.cause)
	}
	return string(e.Code)
}

// Unwrap exposes the internal cause to errors.Is/errors.As.
func (e *Error) Unwrap() error { return e.cause }

// FromError converts any error into a contract Error.
func FromError(err error) *Error {
	if err == nil {
		return New(CodeInternalError)
	}
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr
	}
	if errors.Is(err, context.Canceled) {
		return Wrap(CodeCancelled, err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return Wrap(CodeUpstreamTimeout, err)
	}
	return Wrap(CodeInternalError, err)
}

type envelope struct {
	Code      Code           `json:"code"`
	Message   string         `json:"message"`
	RequestID string         `json:"request_id"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}

type writtenChecker interface {
	Written() bool
}

// WriteHTTP writes the unified JSON error envelope once per response.
func WriteHTTP(w http.ResponseWriter, requestID string, err error) {
	if w == nil || responseWritten(w) {
		return
	}
	appErr := FromError(err)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(appErr.spec.HTTPStatus)
	_ = json.NewEncoder(w).Encode(envelope{
		Code:      appErr.Code,
		Message:   appErr.spec.Message,
		RequestID: requestID,
		Retryable: appErr.spec.Retryable,
		Details:   appErr.details,
	})
}

// SafeErrorType classifies an error for structured logs without exposing its
// raw cause text.
func SafeErrorType(err error) string {
	if err == nil {
		return "none"
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	}
	var appErr *Error
	if errors.As(err, &appErr) {
		return "app_error"
	}
	return "internal"
}

func responseWritten(w http.ResponseWriter) bool {
	checker, ok := w.(writtenChecker)
	return ok && checker.Written()
}
