package integration

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	accessv1 "github.com/accessflow/access-management/backend/integration-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/erpnext"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/kafka"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/store"
	"github.com/accessflow/access-management/backend/integration-service/pkg/config"
)

type Service struct {
	cfg      *config.Config
	store    *store.Store
	erp      *erpnext.Client
	producer *kafka.Producer
	topics   kafka.Topics
	log      *slog.Logger
}

func New(cfg *config.Config, st *store.Store, erp *erpnext.Client, producer *kafka.Producer, topics kafka.Topics, log *slog.Logger) *Service {
	return &Service{cfg: cfg, store: st, erp: erp, producer: producer, topics: topics, log: log}
}

// Authenticate delegates identity to ERPNext. The issued JWT is the gateway's
// responsibility; this service only proves the credentials and returns roles.
func (s *Service) Authenticate(ctx context.Context, username, password string) (domain.User, error) {
	if strings.TrimSpace(username) == "" || password == "" {
		return domain.User{}, &domain.ValidationError{Field: "credentials", Code: "REQUIRED", Message: "username and password are required"}
	}
	user, err := s.erp.Login(ctx, username, password)
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (s *Service) CreateAccessRequest(ctx context.Context, in domain.CreateInput) (domain.AccessRequest, bool, error) {
	req, linked, err := s.erp.CreateAccessRequest(ctx, in)
	if err != nil {
		return domain.AccessRequest{}, false, err
	}
	return req, linked, nil
}

func (s *Service) GetAccessRequest(ctx context.Context, requestID string) (domain.AccessRequest, error) {
	return s.erp.GetAccessRequest(ctx, requestID)
}

func (s *Service) ListAccessRequests(ctx context.Context, req *accessv1.ListErpAccessRequestsRequest) ([]domain.AccessRequest, int64, error) {
	page := int(req.GetPage())
	if page < 1 {
		page = 1
	}
	pageSize := int(req.GetPageSize())
	if pageSize < 1 || pageSize > 200 {
		pageSize = 100
	}
	return s.erp.ListAccessRequests(ctx, &erpnext.ListOptions{
		Page: page, PageSize: pageSize, Status: req.GetStatus(), Search: req.GetSearch(),
		Employee: req.GetEmployee(), Approver: req.GetApprover(), WithTotal: true,
	})
}

func (s *Service) ListUsers(ctx context.Context, search string) ([]domain.User, error) {
	users, err := s.erp.ListUsers(ctx, search)
	if err != nil {
		return nil, err
	}
	if err := s.store.UpsertUsers(ctx, users); err != nil {
		s.log.WarnContext(ctx, "could not persist user projection", "error", err)
	}
	return users, nil
}

func (s *Service) UpsertUser(ctx context.Context, req *accessv1.UpsertUserRequest) (domain.User, error) {
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))
	fullName := strings.TrimSpace(req.GetFullName())
	password := req.GetPassword()
	if _, err := mail.ParseAddress(email); err != nil {
		return domain.User{}, &domain.ValidationError{Field: "email", Code: "VALIDATION", Message: "A valid email is required."}
	}
	if len([]rune(fullName)) < 2 {
		return domain.User{}, &domain.ValidationError{Field: "full_name", Code: "VALIDATION", Message: "Full name must contain at least 2 characters."}
	}
	if password != "" && len(password) < 8 {
		return domain.User{}, &domain.ValidationError{Field: "password", Code: "VALIDATION", Message: "Password must contain at least 8 characters."}
	}
	roles := make([]string, 0, len(req.GetRoles()))
	allowed := map[string]bool{
		domain.RoleRequester: true,
		domain.RoleApprover:  true,
		domain.RoleAdmin:     true,
	}
	for _, role := range req.GetRoles() {
		role = strings.TrimSpace(role)
		if !allowed[role] {
			return domain.User{}, &domain.ValidationError{Field: "roles", Code: "VALIDATION", Message: "Unsupported role: " + role}
		}
		roles = append(roles, role)
	}
	if len(roles) == 0 {
		return domain.User{}, &domain.ValidationError{Field: "roles", Code: "VALIDATION", Message: "At least one AccessFlow role is required."}
	}
	telegramUserID := strings.TrimSpace(req.GetTelegramUserId())
	telegramChatID := strings.TrimSpace(req.GetTelegramChatId())
	if telegramChatID == "" {
		telegramChatID = telegramUserID
	}
	user, err := s.erp.UpsertUser(ctx, domain.User{
		Name: email, Email: email, FullName: fullName, Roles: roles,
		TelegramUserID: telegramUserID, TelegramChatID: telegramChatID,
		TelegramLinked: telegramUserID != "", Enabled: req.GetEnabled(),
	}, password)
	if err != nil {
		return domain.User{}, err
	}
	if err := s.store.UpsertUsers(ctx, []domain.User{user}); err != nil {
		s.log.WarnContext(ctx, "could not persist upserted user projection", "email", email, "error", err)
	}
	return user, nil
}

func (s *Service) ListServices(ctx context.Context) ([]domain.Service, error) {
	services, err := s.erp.ListServices(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.store.UpsertServices(ctx, services); err != nil {
		s.log.WarnContext(ctx, "could not persist service projection", "error", err)
	}
	return services, nil
}

// ---------------------------------------------------------------------------
// ERPNext webhook
// ---------------------------------------------------------------------------
func (s *Service) HandleERPWebhook(ctx context.Context, rawBody []byte, token, signature string) (int, error) {
	if !secureEqual(token, s.cfg.ERPNextWebhookSecret) {
		return http.StatusUnauthorized, errors.New("invalid webhook token")
	}
	if !s.erp.VerifyWebhook(rawBody, signature) {
		return http.StatusUnauthorized, errors.New("invalid webhook signature")
	}
	event, err := erpnext.ParseWebhook(rawBody)
	if err != nil {
		return http.StatusBadRequest, err
	}
	hash := erpnext.WebhookHash(rawBody)
	eventID, fresh, err := s.store.RecordIntegrationEvent(ctx, "erpnext", "access_request.changed", event.RequestID, hash, rawBody)
	if err != nil {
		return http.StatusInternalServerError, fmt.Errorf("record webhook: %w", err)
	}
	if !fresh {
		s.log.InfoContext(ctx, "duplicate ERPNext webhook ignored", "request_id", event.RequestID, "hash", hash)
		return http.StatusOK, nil
	}

	erpCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	request, err := s.erp.GetAccessRequest(erpCtx, event.RequestID)
	if err != nil {
		_ = s.store.FinishIntegrationEvent(ctx, eventID, "failed", err.Error())
		return http.StatusServiceUnavailable, fmt.Errorf("ERPNext read during webhook: %w", err)
	}
	payload := map[string]any{
		"request_id": request.ID,
		"status":     request.Status,
		"source":     "erpnext-webhook",
	}
	if s.producer != nil {
		if _, err := s.producer.Publish(ctx, s.topics.ERPChanged, request.ID, "erp.access-request.changed", "integration-service", payload); err != nil {
			_ = s.store.FinishIntegrationEvent(ctx, eventID, "failed", err.Error())
			return http.StatusServiceUnavailable, fmt.Errorf("publish ERP changed event: %w", err)
		}
	}
	if err := s.store.FinishIntegrationEvent(ctx, eventID, "processed", ""); err != nil {
		s.log.WarnContext(ctx, "could not finish integration event", "event_id", eventID, "error", err)
	}
	return http.StatusOK, nil
}

// ---------------------------------------------------------------------------
// Durable fallback for a Telegram decision when ERPNext is unavailable
// ---------------------------------------------------------------------------
type FallbackDecision struct {
	RequestID         string `json:"request_id"`
	Decision          string `json:"decision"`
	Approver          string `json:"approver"`
	TelegramUserID    string `json:"telegram_user_id"`
	TelegramMessageID string `json:"telegram_message_id"`
	TelegramChatID    string `json:"telegram_chat_id"`
	CallbackID        string `json:"callback_id"`
	Comment           string `json:"comment"`
}

func (s *Service) EnqueueFallbackDecision(ctx context.Context, token string, input FallbackDecision) (store.DecisionIntent, bool, error) {
	if !secureEqual(token, s.cfg.ERPNextIntegrationToken) {
		return store.DecisionIntent{}, false, &domain.ValidationError{Field: "token", Code: "FORBIDDEN", Message: "invalid integration token"}
	}
	decision, err := domain.NormalizeDecision(input.Decision)
	if err != nil {
		return store.DecisionIntent{}, false, err
	}
	if strings.TrimSpace(input.RequestID) == "" || strings.TrimSpace(input.Approver) == "" ||
		strings.TrimSpace(input.TelegramUserID) == "" || strings.TrimSpace(input.CallbackID) == "" {
		return store.DecisionIntent{}, false, &domain.ValidationError{Field: "payload", Code: "REQUIRED", Message: "request_id, approver, telegram_user_id and callback_id are required"}
	}
	intent := store.DecisionIntent{
		RequestID: input.RequestID, Decision: decision, Approver: input.Approver,
		TelegramUserID: input.TelegramUserID, TelegramMessageID: input.TelegramMessageID,
		TelegramChatID: input.TelegramChatID, CallbackID: input.CallbackID, Comment: input.Comment,
	}
	stored, created, err := s.store.EnqueueDecisionIntent(ctx, intent)
	if err != nil {
		return store.DecisionIntent{}, false, err
	}
	return stored, created, nil
}

func (s *Service) ProcessDecisionIntents(ctx context.Context) error {
	intents, err := s.store.ClaimDecisionIntents(ctx, 20)
	if err != nil {
		return err
	}
	for _, intent := range intents {
		erpCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		result, err := s.erp.DecideAccessRequest(erpCtx, erpnext.DecisionInput{
			RequestID: intent.RequestID, Decision: intent.Decision, Approver: intent.Approver,
			TelegramUserID: intent.TelegramUserID, TelegramMessageID: intent.TelegramMessageID,
			TelegramChatID: intent.TelegramChatID, CallbackID: intent.CallbackID, Comment: intent.Comment,
		})
		cancel()
		if err == nil && result.Success {
			_ = s.store.MarkDecisionApplied(ctx, intent.ID)
			if s.producer != nil {
				_, _ = s.producer.Publish(ctx, s.topics.ERPChanged, intent.RequestID, "erp.access-request.changed", "integration-service", map[string]any{
					"request_id": intent.RequestID, "status": result.Status, "source": "fallback",
				})
			}
			continue
		}
		attempts := intent.Attempts + 1
		message := "unknown decision error"
		permanent := false
		var apiErr *erpnext.APIError
		if errors.As(err, &apiErr) {
			message = apiErr.Message
			permanent = apiErr.Status == http.StatusConflict || apiErr.Status == http.StatusForbidden ||
				apiErr.Status == http.StatusGone || apiErr.Status == http.StatusUnprocessableEntity ||
				apiErr.Status == http.StatusNotFound
			if apiErr.Code == "ALREADY_DECIDED" || apiErr.Code == "EXPIRED" || apiErr.Code == "FORBIDDEN" {
				permanent = true
			}
		} else if err != nil {
			message = err.Error()
		}
		if permanent || attempts >= 12 {
			_ = s.store.MarkDecisionFailed(ctx, intent.ID, attempts, message)
			s.publishFailure(ctx, intent.RequestID, "decision_failed", message)
			continue
		}
		next := time.Now().UTC().Add(backoff(attempts))
		_ = s.store.MarkDecisionRetry(ctx, intent.ID, attempts, next, message)
	}
	return nil
}

func (s *Service) publishFailure(ctx context.Context, requestID, kind, message string) {
	if s.producer == nil {
		return
	}
	_, _ = s.producer.Publish(ctx, s.topics.IntegrationFailed, requestID, "integration.failed", "integration-service", map[string]any{
		"request_id": requestID, "kind": kind, "error": message,
	})
}

func backoff(attempt int) time.Duration {
	d := time.Duration(1<<min(attempt, 8)) * 5 * time.Second
	if d > 15*time.Minute {
		d = 15 * time.Minute
	}
	return d
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func secureEqual(a, b string) bool {
	if a == "" || b == "" || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *Service) DirectorySync(ctx context.Context) error {
	users, err := s.ListUsers(ctx, "")
	if err != nil {
		return err
	}
	services, err := s.ListServices(ctx)
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "directory synchronized", "users", len(users), "services", len(services))
	return nil
}

// Run decides intents and refreshes the ERP directory on a cadence.
func (s *Service) Run(ctx context.Context) {
	decisionTicker := time.NewTicker(5 * time.Second)
	directoryTicker := time.NewTicker(5 * time.Minute)
	defer decisionTicker.Stop()
	defer directoryTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-decisionTicker.C:
			if err := s.ProcessDecisionIntents(ctx); err != nil {
				s.log.WarnContext(ctx, "decision worker iteration failed", "error", err)
			}
		case <-directoryTicker.C:
			if err := s.DirectorySync(ctx); err != nil {
				s.log.WarnContext(ctx, "directory sync failed", "error", err)
			}
		}
	}
}
