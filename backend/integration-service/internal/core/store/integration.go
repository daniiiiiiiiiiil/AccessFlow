package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

func (s *Store) RecordIntegrationEvent(ctx context.Context, source, eventType, externalID, payloadHash string, payload []byte) (string, bool, error) {
	id := uuid.NewString()
	result, err := s.pool.Exec(ctx, `
		INSERT INTO integration_events (id, source, event_type, external_id, payload_hash, payload, status)
		VALUES ($1,$2,$3,$4,$5,$6,'received')
		ON CONFLICT (payload_hash) DO NOTHING`, id, source, eventType, externalID, payloadHash, payload)
	if err != nil {
		return "", false, err
	}
	if result.RowsAffected() == 0 {
		return "", false, nil
	}
	return id, true, nil
}

func (s *Store) FinishIntegrationEvent(ctx context.Context, id, status, lastError string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE integration_events
		SET status=$2, last_error=$3, attempts=attempts+1, processed_at=now()
		WHERE id=$1`, id, status, lastError)
	return err
}

type DecisionIntent struct {
	ID                string
	RequestID         string
	Decision          string
	Approver          string
	TelegramUserID    string
	TelegramMessageID string
	TelegramChatID    string
	CallbackID        string
	Comment           string
	Status            string
	Attempts          int
	NextAttemptAt     time.Time
	LastError         string
	CreatedAt         time.Time
}

func (s *Store) EnqueueDecisionIntent(ctx context.Context, intent DecisionIntent) (DecisionIntent, bool, error) {
	id := intent.ID
	if id == "" {
		id = uuid.NewString()
	}
	payload, err := json.Marshal(intent)
	if err != nil {
		return DecisionIntent{}, false, err
	}
	result, err := s.pool.Exec(ctx, `
		INSERT INTO decision_intents (
			id, request_id, decision, approver, telegram_user_id, telegram_message_id,
			telegram_chat_id, callback_id, comment, status, next_attempt_at, payload
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'pending',now(),$10)
		ON CONFLICT (callback_id) DO NOTHING`,
		id, intent.RequestID, intent.Decision, intent.Approver, intent.TelegramUserID, intent.TelegramMessageID,
		intent.TelegramChatID, intent.CallbackID, intent.Comment, payload)
	if err != nil {
		return DecisionIntent{}, false, err
	}
	created := result.RowsAffected() == 1
	stored, err := s.GetDecisionIntentByCallback(ctx, intent.CallbackID)
	if err != nil {
		return DecisionIntent{}, false, err
	}
	return stored, created, nil
}

func (s *Store) GetDecisionIntentByCallback(ctx context.Context, callbackID string) (DecisionIntent, error) {
	var d DecisionIntent
	err := s.pool.QueryRow(ctx, `
		SELECT id, request_id, decision, approver, telegram_user_id, telegram_message_id,
		       telegram_chat_id, callback_id, comment, status, attempts, next_attempt_at, last_error, created_at
		FROM decision_intents WHERE callback_id=$1`, callbackID).
		Scan(&d.ID, &d.RequestID, &d.Decision, &d.Approver, &d.TelegramUserID, &d.TelegramMessageID,
			&d.TelegramChatID, &d.CallbackID, &d.Comment, &d.Status, &d.Attempts, &d.NextAttemptAt, &d.LastError, &d.CreatedAt)
	return d, err
}

func (s *Store) ClaimDecisionIntents(ctx context.Context, limit int) ([]DecisionIntent, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		WITH claimed AS (
			SELECT id FROM decision_intents
			WHERE status IN ('pending','failed') AND next_attempt_at <= now()
			ORDER BY next_attempt_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE decision_intents d
		SET status='processing', updated_at=now()
		FROM claimed
		WHERE d.id=claimed.id
		RETURNING d.id, d.request_id, d.decision, d.approver, d.telegram_user_id,
		          d.telegram_message_id, d.telegram_chat_id, d.callback_id, d.comment,
		          d.status, d.attempts, d.next_attempt_at, d.last_error, d.created_at`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DecisionIntent, 0)
	for rows.Next() {
		var d DecisionIntent
		if err := rows.Scan(&d.ID, &d.RequestID, &d.Decision, &d.Approver, &d.TelegramUserID,
			&d.TelegramMessageID, &d.TelegramChatID, &d.CallbackID, &d.Comment,
			&d.Status, &d.Attempts, &d.NextAttemptAt, &d.LastError, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) MarkDecisionApplied(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE decision_intents SET status='applied', updated_at=now(), last_error='' WHERE id=$1`, id)
	return err
}

func (s *Store) MarkDecisionRetry(ctx context.Context, id string, attempts int, next time.Time, message string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE decision_intents
		SET status='pending', attempts=$2, next_attempt_at=$3, last_error=$4, updated_at=now()
		WHERE id=$1`, id, attempts, next, message)
	return err
}

func (s *Store) MarkDecisionFailed(ctx context.Context, id string, attempts int, message string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE decision_intents
		SET status='failed', attempts=$2, last_error=$3, updated_at=now()
		WHERE id=$1`, id, attempts, message)
	return err
}

func (s *Store) CountDecisionIntents(ctx context.Context) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM decision_intents WHERE status IN ('pending','processing')`).Scan(&count)
	return count, err
}

// ---------------------------------------------------------------------------
// Notification attempts
// ---------------------------------------------------------------------------
type NotificationAttempt struct {
	ID        string
	RequestID string
	Kind      string
	Recipient string
	Status    string
	Attempts  int
	Payload   json.RawMessage
	CreatedAt time.Time
}

func (s *Store) CreateNotificationAttempt(ctx context.Context, attempt NotificationAttempt) (bool, error) {
	id := attempt.ID
	if id == "" {
		id = uuid.NewString()
	}
	payload := attempt.Payload
	if len(payload) == 0 {
		payload = []byte(`{}`)
	}
	result, err := s.pool.Exec(ctx, `
		INSERT INTO notification_attempts (id, request_id, kind, recipient, status, payload)
		VALUES ($1,$2,$3,$4,'pending',$5)
		ON CONFLICT (request_id, kind, recipient) DO NOTHING`,
		id, attempt.RequestID, attempt.Kind, attempt.Recipient, payload)
	if err != nil {
		return false, fmt.Errorf("create notification attempt: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (s *Store) MarkNotificationSent(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notification_attempts SET status='sent', attempts=attempts+1, sent_at=now(), last_error=''
		WHERE id=$1`, id)
	return err
}

func (s *Store) MarkNotificationFailed(ctx context.Context, id, message string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notification_attempts SET status='failed', attempts=attempts+1, last_error=$2
		WHERE id=$1`, id, message)
	return err
}

func (s *Store) MarkNotificationRetry(ctx context.Context, id, message string, maxAttempts int) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notification_attempts
		SET attempts=attempts+1,
		    status=CASE WHEN attempts+1 >= $3 THEN 'failed' ELSE 'pending' END,
		    last_error=$2
		WHERE id=$1`, id, message, maxAttempts)
	return err
}

func (s *Store) MarkNotificationSkipped(ctx context.Context, id, reason string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notification_attempts SET status='skipped', last_error=$2 WHERE id=$1`, id, reason)
	return err
}

func (s *Store) PendingNotifications(ctx context.Context, limit int) ([]NotificationAttempt, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, request_id, kind, recipient, status, attempts, payload, created_at
		FROM notification_attempts
		WHERE status='pending'
		ORDER BY created_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]NotificationAttempt, 0)
	for rows.Next() {
		var n NotificationAttempt
		if err := rows.Scan(&n.ID, &n.RequestID, &n.Kind, &n.Recipient, &n.Status, &n.Attempts, &n.Payload, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
