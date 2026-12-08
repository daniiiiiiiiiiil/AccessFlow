package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
	"github.com/accessflow/access-management/backend/integration-service/pkg/config"
	"github.com/accessflow/access-management/backend/integration-service/pkg/httpx"
	"github.com/go-chi/chi/v5"
)

func NewHTTPHandler(svc *Service, cfg *config.Config, log *slog.Logger) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.AccessLog(log))
	r.Use(httpx.Recoverer(log))
	r.Use(httpx.SecurityHeaders)
	r.Use(httpx.LimitBody(2 << 20))

	r.Get("/healthz", httpx.Health("integration-service", "1.0.0"))
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		if err := svc.store.Ping(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "database": err.Error()})
			return
		}
		if err := svc.erp.Ping(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "erpnext": err.Error()})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})

	r.Post("/webhooks/erpnext", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "could not read body"})
			return
		}
		statusCode, err := svc.HandleERPWebhook(r.Context(), body,
			r.Header.Get("X-Access-Webhook-Token"),
			r.Header.Get("X-Frappe-Webhook-Signature"))
		if err != nil {
			httpx.WriteJSON(w, statusCode, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	r.Post("/api/v1/fallback/decisions", func(w http.ResponseWriter, r *http.Request) {
		var input FallbackDecision
		if err := httpx.DecodeJSON(r, &input); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		intent, created, err := svc.EnqueueFallbackDecision(r.Context(), r.Header.Get("X-Access-Integration-Token"), input)
		if err != nil {
			var validation *domain.ValidationError
			if errors.As(err, &validation) {
				statusCode := http.StatusUnprocessableEntity
				if validation.Code == "FORBIDDEN" {
					statusCode = http.StatusUnauthorized
				}
				httpx.WriteJSON(w, statusCode, map[string]any{"ok": false, "code": validation.Code, "message": validation.Message})
				return
			}
			httpx.WriteJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not enqueue decision"})
			return
		}
		statusCode := http.StatusAccepted
		if !created {
			statusCode = http.StatusOK
		}
		httpx.WriteJSON(w, statusCode, map[string]any{
			"ok": true, "accepted": true, "duplicate": !created,
			"id": intent.ID, "callback_id": intent.CallbackID, "status": intent.Status,
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
	})
	return r
}
