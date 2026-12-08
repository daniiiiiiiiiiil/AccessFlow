package gateway

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/accessflow/access-management/backend/api-gateway/internal/core/auth"
	"github.com/accessflow/access-management/backend/api-gateway/pkg/httpx"
)

func (h *Handler) denylist(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := auth.ClaimsFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, r, httpx.NewAPIError(http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required"))
			return
		}
		if h.redis != nil && claims.ID != "" {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			exists, err := h.redis.Exists(ctx, "jwt:denied:"+claims.ID).Result()
			if err != nil {
				h.log.WarnContext(r.Context(), "jwt denylist unavailable; allowing token", "error", err)
			} else if exists > 0 {
				httpx.WriteError(w, r, httpx.NewAPIError(http.StatusUnauthorized, "UNAUTHENTICATED", "token has been revoked"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, _ := auth.ClaimsFromContext(r.Context())
		identity := claims.UserID
		if identity == "" {
			identity = httpx.ClientIP(r)
		}
		limit := h.cfg.RateLimitPerMinute
		if limit <= 0 {
			limit = 120
		}
		if !h.allowRateLimit(r, "api", identity, limit) {
			w.Header().Set("Retry-After", "60")
			httpx.WriteJSON(w, http.StatusTooManyRequests, map[string]any{"error": map[string]string{"code": "RATE_LIMITED", "message": "too many requests"}})
			return
		}
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) allowRateLimit(r *http.Request, scope, identity string, limit int) bool {
	if limit <= 0 {
		return true
	}
	if h.redis == nil {
		return true
	}
	window := time.Now().UTC().Unix() / 60
	key := fmt.Sprintf("rl:%s:%s:%d", scope, identity, window)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	count, err := h.redis.Incr(ctx, key).Result()
	if err != nil {
		h.log.WarnContext(r.Context(), "rate limit unavailable; allowing request", "error", err)
		return true
	}
	if count == 1 {
		_ = h.redis.Expire(ctx, key, 90*time.Second).Err()
	}
	return count <= int64(limit)
}
