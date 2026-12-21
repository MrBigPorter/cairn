// Package response is the single success-response writer for HTTP handlers.
// It intentionally does not depend on Gin or apperror.
package response

import (
	"encoding/json"
	"net/http"
)

type writtenChecker interface {
	Written() bool
}

// OK writes a 200 JSON response once per request.
func OK(w http.ResponseWriter, payload any) {
	WriteJSON(w, http.StatusOK, payload)
}

// Created writes a 201 JSON response once per request.
func Created(w http.ResponseWriter, payload any) {
	WriteJSON(w, http.StatusCreated, payload)
}

// WriteJSON writes a JSON payload once per response. Subsequent calls are
// ignored when the response writer exposes its written state.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	if w == nil || responseWritten(w) {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// WriteNoContent writes a 204 response once per response.
func WriteNoContent(w http.ResponseWriter) {
	if w == nil || responseWritten(w) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func responseWritten(w http.ResponseWriter) bool {
	checker, ok := w.(writtenChecker)
	return ok && checker.Written()
}
