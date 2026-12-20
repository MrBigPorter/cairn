// Package handler contains HTTP handlers for the gateway process.
package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/middleware"
)

// HealthHandler serves liveness and readiness probes.
type HealthHandler struct {
	serviceName      string
	version          string
	probe            middleware.ReadinessChecker
	readinessTimeout time.Duration
}

// NewHealthHandler constructs probe handlers for the gateway.
func NewHealthHandler(serviceName, version string, probe middleware.ReadinessChecker, readinessTimeout time.Duration) *HealthHandler {
	return &HealthHandler{
		serviceName:      serviceName,
		version:          version,
		probe:            probe,
		readinessTimeout: readinessTimeout,
	}
}

// Register registers /health, /ready, and the unified JSON 404 catch-all.
func (h *HealthHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/health", h.handleHealth)
	mux.HandleFunc("/ready", h.handleReady)
	mux.HandleFunc("/", h.handleNotFound)
}

func (h *HealthHandler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.methodNotAllowed(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": h.serviceName,
		"version": h.version,
	})
}

func (h *HealthHandler) handleReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.methodNotAllowed(w, r)
		return
	}
	requestID := middleware.RequestIDFromContext(r.Context())
	logger := logging.FromContext(r.Context())

	var checkErr error
	if h.probe == nil {
		checkErr = context.Canceled
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), h.readinessTimeout)
		checkErr = h.probe.Check(ctx)
		if checkErr == nil && ctx.Err() != nil {
			checkErr = ctx.Err()
		}
		cancel()
	}
	if checkErr != nil {
		logger.Warn("readiness_check_failed",
			"reason", checkErr.Error(),
		)
		apperror.WriteHTTP(w, requestID, apperror.New(apperror.CodeServiceUnavailable).WithDetails(map[string]any{"status": "not_ready"}))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ready",
		"service": h.serviceName,
		"version": h.version,
	})
}

func (h *HealthHandler) handleNotFound(w http.ResponseWriter, r *http.Request) {
	apperror.WriteHTTP(w, middleware.RequestIDFromContext(r.Context()), apperror.New(apperror.CodeNotFound))
}

func (h *HealthHandler) methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", "GET")
	apperror.WriteHTTP(w, middleware.RequestIDFromContext(r.Context()), apperror.New(apperror.CodeMethodNotAllowed))
}
