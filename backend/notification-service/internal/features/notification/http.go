package notification

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/accessflow/access-management/backend/notification-service/pkg/httpx"
	"github.com/go-chi/chi/v5"
)

func NewHTTPHandler(svc *Service, log *slog.Logger) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.AccessLog(log))
	r.Use(httpx.Recoverer(log))
	r.Use(httpx.SecurityHeaders)

	r.Get("/healthz", httpx.Health("notification-service", "1.0.0"))
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := svc.Ready(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "detail": err.Error()})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	r.Get("/api/v1/notifications/health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"status": "ok", "telegram_configured": svc.client.Enabled(),
		})
	})
	return r
}
