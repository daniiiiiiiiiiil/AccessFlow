package gateway

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	accessv1 "github.com/accessflow/access-management/backend/api-gateway/gen/access/v1"
	"github.com/accessflow/access-management/backend/api-gateway/internal/core/auth"
	"github.com/accessflow/access-management/backend/api-gateway/internal/core/convert"
	"github.com/accessflow/access-management/backend/api-gateway/internal/core/domain"
	"github.com/accessflow/access-management/backend/api-gateway/pkg/config"
	"github.com/accessflow/access-management/backend/api-gateway/pkg/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type Handler struct {
	cfg         *config.Config
	request     accessv1.RequestServiceClient
	integration accessv1.IntegrationServiceClient
	jwt         *auth.Manager
	redis       *redis.Client
	log         *slog.Logger
}

func New(cfg *config.Config, request accessv1.RequestServiceClient, integration accessv1.IntegrationServiceClient, jwtManager *auth.Manager, redisClient *redis.Client, log *slog.Logger) *Handler {
	return &Handler{cfg: cfg, request: request, integration: integration, jwt: jwtManager, redis: redisClient, log: log}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.AccessLog(h.log))
	r.Use(httpx.Recoverer(h.log))
	r.Use(httpx.SecurityHeaders)
	r.Use(httpx.CORS(h.cfg.CORSAllowedOrigins))
	r.Use(httpx.LimitBody(1 << 20))

	r.Get("/healthz", httpx.Health("api-gateway", "1.0.0"))
	r.Get("/readyz", h.ready)

	r.Route("/api/v1", func(api chi.Router) {
		api.Post("/auth/login", h.login)

		api.Group(func(protected chi.Router) {
			protected.Use(h.jwt.Middleware)
			protected.Use(h.denylist)
			protected.Use(h.rateLimit)

			protected.Get("/auth/me", h.me)
			protected.Post("/auth/logout", h.logout)

			protected.Get("/requests", h.listRequests)
			protected.Post("/requests", h.createRequest)
			protected.Get("/requests/{requestID}", h.getRequest)
			protected.Post("/requests/{requestID}/sync", h.syncRequest)
			protected.Post("/requests/sync", h.requireAdmin(h.syncAll))

			protected.Get("/dashboard", h.dashboard)
			protected.Get("/analytics", h.analytics)
			protected.Get("/users", h.requireAdmin(h.listUsers))
			protected.Post("/users", h.requireAdmin(h.upsertUser))
			protected.Get("/directory/users", h.directoryUsers)
			protected.Get("/services", h.listServices)
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "NOT_FOUND", "message": "endpoint not found"}})
	})
	return r
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if !h.allowRateLimit(r, "login", httpx.ClientIP(r), h.cfg.LoginRateLimit) {
		w.Header().Set("Retry-After", "60")
		httpx.WriteJSON(w, http.StatusTooManyRequests, map[string]any{"error": map[string]string{"code": "RATE_LIMITED", "message": "too many login attempts"}})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	if body.Username == "" || body.Password == "" {
		httpx.WriteError(w, r, httpx.NewAPIError(http.StatusBadRequest, "VALIDATION", "username and password are required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	resp, err := h.integration.Authenticate(ctx, &accessv1.AuthenticateRequest{Username: body.Username, Password: body.Password})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "authentication failed"))
		return
	}
	user := convert.FromUser(resp.GetUser())
	if !domain.IsRequester(user.Roles) && !domain.IsAdmin(user.Roles) {
		httpx.WriteError(w, r, httpx.NewAPIError(http.StatusForbidden, "FORBIDDEN", "the user has no AccessFlow role"))
		return
	}
	token, expires, err := h.jwt.Issue(user)
	if err != nil {
		httpx.WriteError(w, r, httpx.NewAPIError(http.StatusInternalServerError, "INTERNAL", "could not issue token"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expires_at": expires.UTC().Format(time.RFC3339),
		"user":       user,
	})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"name":      claims.UserID,
		"email":     claims.Email,
		"full_name": claims.Name,
		"roles":     claims.Roles,
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	if h.redis != nil && claims.ID != "" && claims.ExpiresAt != nil {
		ttl := time.Until(claims.ExpiresAt.Time)
		if ttl > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := h.redis.Set(ctx, "jwt:denied:"+claims.ID, "1", ttl).Err(); err != nil {
				h.log.WarnContext(r.Context(), "could not denylist jwt", "error", err)
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listRequests(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	page, pageSize := pageParams(r)
	req := &accessv1.ListAccessRequestsRequest{
		Viewer: claims.UserID, Roles: claims.Roles,
		Status:   r.URL.Query().Get("status"),
		Search:   r.URL.Query().Get("search"),
		Employee: r.URL.Query().Get("employee"),
		Approver: r.URL.Query().Get("approver"),
		Page:     page, PageSize: pageSize,
		SortBy: r.URL.Query().Get("sort_by"), SortDir: r.URL.Query().Get("sort_dir"),
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	resp, err := h.request.ListAccessRequests(ctx, req)
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not list requests"))
		return
	}
	writeProto(w, http.StatusOK, resp)
}

func (h *Handler) getRequest(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	force := r.URL.Query().Get("refresh") == "true"
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	resp, err := h.request.GetAccessRequest(ctx, &accessv1.GetAccessRequestRequest{
		RequestId: chi.URLParam(r, "requestID"), Viewer: claims.UserID, Roles: claims.Roles, ForceRefresh: force,
	})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not load request"))
		return
	}
	writeProto(w, http.StatusOK, resp)
}

func (h *Handler) createRequest(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	if !domain.CanCreate(claims.Roles) {
		httpx.WriteError(w, r, httpx.NewAPIError(http.StatusForbidden, "FORBIDDEN", "insufficient role to create a request"))
		return
	}
	var body struct {
		Employee  string   `json:"employee"`
		Approver  string   `json:"approver"`
		Services  []string `json:"services"`
		Reason    string   `json:"reason"`
		StartDate string   `json:"start_date"`
		EndDate   string   `json:"end_date"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if body.Employee == "" {
		body.Employee = claims.UserID
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = uuid.NewString()
	}
	w.Header().Set("Idempotency-Key", key)
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	resp, err := h.request.CreateAccessRequest(ctx, &accessv1.CreateAccessRequestRequest{
		Employee: body.Employee, Approver: body.Approver, Requester: claims.UserID,
		Services: body.Services, Reason: body.Reason, StartDate: body.StartDate,
		EndDate: body.EndDate, IdempotencyKey: key,
	})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not create request"))
		return
	}
	statusCode := http.StatusCreated
	if resp.GetIdempotentReplay() {
		statusCode = http.StatusOK
	}
	writeProto(w, statusCode, resp)
}

func (h *Handler) syncRequest(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	resp, err := h.request.SyncAccessRequest(ctx, &accessv1.SyncAccessRequestRequest{
		RequestId: chi.URLParam(r, "requestID"), Actor: claims.UserID,
		Viewer: claims.UserID, Roles: claims.Roles,
	})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not synchronize request"))
		return
	}
	writeProto(w, http.StatusOK, resp)
}

// directoryUsers is the minimal, authenticated directory used by the request
// form. Full user administration (emails, roles, Telegram ids) remains behind
// requireAdmin via /users.
func (h *Handler) directoryUsers(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	resp, err := h.request.ListUsers(ctx, &accessv1.ListUsersRequest{
		Viewer: claims.UserID, Roles: claims.Roles, Page: 1, PageSize: 200,
	})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not load directory"))
		return
	}
	users := make([]map[string]any, 0, len(resp.GetUsers()))
	for _, user := range resp.GetUsers() {
		users = append(users, map[string]any{
			"name": user.GetName(), "full_name": user.GetFullName(),
			"roles": user.GetRoles(), "telegram_linked": user.GetTelegramLinked(),
			"enabled": user.GetEnabled(),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"users": users, "total": len(users)})
}

func (h *Handler) syncAll(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	resp, err := h.request.SyncAll(ctx, &accessv1.SyncAllRequest{Actor: claims.UserID})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not synchronize data"))
		return
	}
	writeProto(w, http.StatusOK, resp)
}

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	resp, err := h.request.GetDashboardStats(ctx, &accessv1.DashboardStatsRequest{Viewer: claims.UserID, Roles: claims.Roles})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not load dashboard"))
		return
	}
	writeProto(w, http.StatusOK, resp)
}

func (h *Handler) analytics(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value >= 7 && value <= 90 {
			days = value
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	resp, err := h.request.GetAnalytics(ctx, &accessv1.AnalyticsRequest{Viewer: claims.UserID, Roles: claims.Roles, Days: int32(days)})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not load analytics"))
		return
	}
	writeProto(w, http.StatusOK, resp)
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pageParams(r)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	resp, err := h.request.ListUsers(ctx, &accessv1.ListUsersRequest{
		Search: r.URL.Query().Get("search"), Role: r.URL.Query().Get("role"),
		Page: page, PageSize: pageSize,
	})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not list users"))
		return
	}
	writeProto(w, http.StatusOK, resp)
}

func (h *Handler) upsertUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email          string   `json:"email"`
		FullName       string   `json:"full_name"`
		Password       string   `json:"password"`
		Roles          []string `json:"roles"`
		TelegramUserID string   `json:"telegram_user_id"`
		TelegramChatID string   `json:"telegram_chat_id"`
		Enabled        *bool    `json:"enabled"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	telegramChatID := strings.TrimSpace(body.TelegramChatID)
	if telegramChatID == "" {
		telegramChatID = strings.TrimSpace(body.TelegramUserID)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	resp, err := h.integration.UpsertUser(ctx, &accessv1.UpsertUserRequest{
		Email:          strings.TrimSpace(body.Email),
		FullName:       strings.TrimSpace(body.FullName),
		Password:       body.Password,
		Roles:          body.Roles,
		TelegramUserId: strings.TrimSpace(body.TelegramUserID),
		TelegramChatId: telegramChatID,
		Enabled:        enabled,
	})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not create or update user"))
		return
	}
	// ERPNext is the source of truth; immediately update the request-service
	// read model so the admin list/selectors see the change without a delay.
	if resp.GetUser() != nil {
		if _, syncErr := h.request.UpsertUser(ctx, &accessv1.UpsertUserRequest{
			Email: resp.GetUser().GetEmail(), FullName: resp.GetUser().GetFullName(),
			Roles: resp.GetUser().GetRoles(), TelegramUserId: resp.GetUser().GetTelegramUserId(),
			TelegramChatId: resp.GetUser().GetTelegramChatId(), Enabled: resp.GetUser().GetEnabled(),
		}); syncErr != nil {
			h.log.WarnContext(ctx, "user projection update failed", "email", body.Email, "error", syncErr)
		}
	}
	writeProto(w, http.StatusCreated, resp)
}

func (h *Handler) listServices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	resp, err := h.request.ListServices(ctx, &accessv1.ListServicesRequest{})
	if err != nil {
		httpx.WriteError(w, r, mapGRPCError(err, "could not list services"))
		return
	}
	writeProto(w, http.StatusOK, resp)
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	checks := map[string]string{}
	ok := true
	if h.redis != nil {
		if err := h.redis.Ping(ctx).Err(); err != nil {
			checks["redis"] = err.Error()
			ok = false
		}
	}
	if resp, err := h.request.Health(ctx, &accessv1.HealthRequest{}); err != nil || resp.GetStatus() != "ok" {
		checks["request_service"] = "unavailable"
		ok = false
	}
	if resp, err := h.integration.Health(ctx, &accessv1.HealthRequest{}); err != nil || resp.GetStatus() != "ok" {
		checks["integration_service"] = "unavailable"
		ok = false
	}
	if !ok {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "checks": checks})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (h *Handler) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := auth.ClaimsFromContext(r.Context())
		if !domain.IsAdmin(claims.Roles) {
			httpx.WriteError(w, r, httpx.NewAPIError(http.StatusForbidden, "FORBIDDEN", "administrator role is required"))
			return
		}
		next(w, r)
	}
}

func pageParams(r *http.Request) (int32, int32) {
	page, pageSize := 1, 25
	if raw := r.URL.Query().Get("page"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value > 0 && value <= 10000 {
			page = value
		}
	}
	if raw := r.URL.Query().Get("page_size"); raw != "" {
		if value, err := strconv.Atoi(raw); err == nil && value > 0 && value <= 100 {
			pageSize = value
		}
	}
	return int32(page), int32(pageSize)
}

func writeProto(w http.ResponseWriter, statusCode int, msg proto.Message) {
	raw, err := protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: false}.Marshal(msg)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]any{"error": map[string]string{"code": "INTERNAL", "message": "could not encode response"}})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(statusCode)
	_, _ = w.Write(raw)
}

func mapGRPCError(err error, fallback string) *httpx.APIError {
	st, ok := status.FromError(err)
	if !ok {
		return httpx.NewAPIError(http.StatusInternalServerError, "INTERNAL", fallback)
	}
	switch st.Code() {
	case codes.InvalidArgument:
		return httpx.NewAPIError(http.StatusUnprocessableEntity, "VALIDATION", st.Message())
	case codes.Unauthenticated:
		return httpx.NewAPIError(http.StatusUnauthorized, "UNAUTHENTICATED", st.Message())
	case codes.PermissionDenied:
		return httpx.NewAPIError(http.StatusForbidden, "FORBIDDEN", st.Message())
	case codes.NotFound:
		return httpx.NewAPIError(http.StatusNotFound, "NOT_FOUND", st.Message())
	case codes.AlreadyExists, codes.Aborted:
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", st.Message())
	case codes.ResourceExhausted:
		return httpx.NewAPIError(http.StatusTooManyRequests, "RATE_LIMITED", st.Message())
	case codes.DeadlineExceeded:
		return httpx.NewAPIError(http.StatusGatewayTimeout, "TIMEOUT", "upstream service timed out")
	case codes.Unavailable:
		return httpx.NewAPIError(http.StatusServiceUnavailable, "UNAVAILABLE", "upstream service is unavailable")
	default:
		return httpx.NewAPIError(http.StatusInternalServerError, "INTERNAL", fallback)
	}
}
