package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	accessv1 "github.com/accessflow/access-management/backend/notification-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/domain"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/kafka"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/store"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/telegram"
	"github.com/accessflow/access-management/backend/notification-service/pkg/config"
	"google.golang.org/grpc/metadata"
)

type Service struct {
	cfg         *config.Config
	store       *store.Store
	client      *telegram.Client
	integration accessv1.IntegrationServiceClient
	topics      kafka.Topics
	log         *slog.Logger
}

func New(cfg *config.Config, st *store.Store, client *telegram.Client, integration accessv1.IntegrationServiceClient, topics kafka.Topics, log *slog.Logger) *Service {
	return &Service{cfg: cfg, store: st, client: client, integration: integration, topics: topics, log: log}
}

func (s *Service) HandleStatusChanged(ctx context.Context, event kafka.Event) error {
	var request domain.AccessRequest
	if err := json.Unmarshal(event.Payload, &request); err != nil {
		return err
	}
	if request.ID == "" {
		request.ID = request.RequestID
	}
	if request.ID == "" {
		return errors.New("status event has no request")
	}
	if request.Status != domain.StatusApproved && request.Status != domain.StatusRejected {
		return nil
	}
	if !s.client.Enabled() {
		s.log.WarnContext(ctx, "telegram is not configured; status receipt skipped", "request_id", request.ID)
		return nil
	}
	requesterTelegramID, err := s.requesterTelegramID(ctx, request.Requester)
	if err != nil {
		return err
	}
	if requesterTelegramID == "" {
		s.log.InfoContext(ctx, "requester has no telegram id; status receipt skipped", "request_id", request.ID, "requester", request.Requester)
		return nil
	}
	text := statusMessage(&request)
	payloadJSON, _ := json.Marshal(map[string]string{"text": text})
	created, err := s.store.CreateNotificationAttempt(ctx, store.NotificationAttempt{
		RequestID: request.ID,
		Kind:      "status_receipt",
		Recipient: requesterTelegramID,
		Payload:   payloadJSON,
	})
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	return s.ProcessPending(ctx)
}

func (s *Service) HandleIntegrationFailure(ctx context.Context, event kafka.Event) error {
	if !s.client.Enabled() || strings.TrimSpace(s.cfg.TelegramAdminChat) == "" {
		s.log.WarnContext(ctx, "admin alert skipped: telegram token or admin chat is not configured")
		return nil
	}
	var payload struct {
		RequestID string `json:"request_id"`
		Kind      string `json:"kind"`
		Error     string `json:"error"`
		Topic     string `json:"topic"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return err
	}
	requestID := payload.RequestID
	if requestID == "" {
		requestID = event.ID
	}
	text := fmt.Sprintf("AccessFlow integration alert\nKind: %s\nRequest: %s\nError: %s",
		firstNonEmpty(payload.Kind, payload.Topic, "unknown"), requestID, truncate(payload.Error, 500))
	payloadJSON, _ := json.Marshal(map[string]string{"text": text})
	created, err := s.store.CreateNotificationAttempt(ctx, store.NotificationAttempt{
		RequestID: "alert:" + requestID,
		Kind:      "admin_alert",
		Recipient: s.cfg.TelegramAdminChat,
		Payload:   payloadJSON,
	})
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	return s.ProcessPending(ctx)
}

func (s *Service) ProcessPending(ctx context.Context) error {
	attempts, err := s.store.PendingNotifications(ctx, 20)
	if err != nil {
		return err
	}
	for _, attempt := range attempts {
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(attempt.Payload, &payload); err != nil || payload.Text == "" {
			_ = s.store.MarkNotificationFailed(ctx, attempt.ID, "invalid notification payload")
			continue
		}
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		_, err := s.client.SendMessage(sendCtx, attempt.Recipient, payload.Text)
		cancel()
		if err != nil {
			_ = s.store.MarkNotificationRetry(ctx, attempt.ID, err.Error(), 5)
			s.log.WarnContext(ctx, "telegram notification failed", "attempt_id", attempt.ID, "error", err)
			continue
		}
		if err := s.store.MarkNotificationSent(ctx, attempt.ID); err != nil {
			s.log.ErrorContext(ctx, "could not mark notification sent", "attempt_id", attempt.ID, "error", err)
		}
	}
	return nil
}

func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.ProcessPending(ctx); err != nil {
				s.log.WarnContext(ctx, "notification retry iteration failed", "error", err)
			}
		}
	}
}

func (s *Service) Ready(ctx context.Context) error {
	if err := s.store.Ping(ctx); err != nil {
		return err
	}
	if !s.client.Enabled() {
		return errors.New("TELEGRAM_BOT_TOKEN is not configured")
	}
	return nil
}

// requesterTelegramID resolves the recipient through the Integration Service.
// Notification owns only notification_attempts and must not read another
// service's users table (each service has its own PostgreSQL database).
func (s *Service) requesterTelegramID(ctx context.Context, requester string) (string, error) {
	if s.integration == nil || strings.TrimSpace(requester) == "" {
		return "", nil
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "x-internal-token", s.cfg.InternalToken)
	resp, err := s.integration.ListErpUsers(ctx, &accessv1.ListErpUsersRequest{Search: requester})
	if err != nil {
		return "", fmt.Errorf("lookup requester in integration service: %w", err)
	}
	for _, user := range resp.GetUsers() {
		if user.GetName() == requester || strings.EqualFold(user.GetEmail(), requester) {
			return user.GetTelegramUserId(), nil
		}
	}
	return "", nil
}

func statusMessage(request *domain.AccessRequest) string {
	label := "согласована"
	if request.Status == domain.StatusRejected {
		label = "отклонена"
	}
	lines := []string{
		"AccessFlow · решение по заявке",
		"",
		"Заявка: " + request.ID,
		"Сотрудник: " + firstNonEmpty(request.EmployeeName, request.Employee),
		"Статус: " + label,
	}
	if request.DecisionBy != "" {
		lines = append(lines, "Решение: "+firstNonEmpty(request.ApproverName, request.DecisionBy))
	}
	if request.DecisionComment != "" {
		lines = append(lines, "Комментарий: "+request.DecisionComment)
	}
	lines = append(lines, "", "Это итоговое уведомление. Карточка согласования обрабатывается в Activepieces.")
	return strings.Join(lines, "\n")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}
