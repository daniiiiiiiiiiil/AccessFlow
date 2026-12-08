package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/accessflow/access-management/backend/notification-service/internal/core/domain"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/kafka"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/store"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/telegram"
	"github.com/accessflow/access-management/backend/notification-service/pkg/config"
)

type Service struct {
	cfg    *config.Config
	store  *store.Store
	client *telegram.Client
	topics kafka.Topics
	log    *slog.Logger
}

func New(cfg *config.Config, st *store.Store, client *telegram.Client, topics kafka.Topics, log *slog.Logger) *Service {
	return &Service{cfg: cfg, store: st, client: client, topics: topics, log: log}
}

func (s *Service) HandleStatusChanged(ctx context.Context, event kafka.Event) error {
	var payload struct {
		RequestID string `json:"request_id"`
		ID        string `json:"id"`
		Status    string `json:"status"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return err
	}
	requestID := payload.RequestID
	if requestID == "" {
		requestID = payload.ID
	}
	if requestID == "" {
		return errors.New("status event has no request id")
	}
	request, err := s.store.GetRequest(ctx, requestID)
	if err != nil {
		return err
	}
	if request.Status != domain.StatusApproved && request.Status != domain.StatusRejected {
		return nil
	}
	if !s.client.Enabled() {
		s.log.WarnContext(ctx, "telegram is not configured; status receipt skipped", "request_id", request.ID)
		return nil
	}
	requester, err := s.store.GetUser(ctx, request.Requester)
	if err != nil || strings.TrimSpace(requester.TelegramUserID) == "" {
		s.log.InfoContext(ctx, "requester has no telegram id; status receipt skipped", "request_id", request.ID, "requester", request.Requester)
		return nil
	}
	text := statusMessage(request)
	payloadJSON, _ := json.Marshal(map[string]string{"text": text})
	created, err := s.store.CreateNotificationAttempt(ctx, store.NotificationAttempt{
		RequestID: request.ID,
		Kind:      "status_receipt",
		Recipient: requester.TelegramUserID,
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
