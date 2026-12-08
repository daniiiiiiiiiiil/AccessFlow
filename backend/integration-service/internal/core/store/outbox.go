package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type OutboxEvent struct {
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	DedupeKey     string
	Payload       any
	CreatedAt     time.Time
}

func (s *Store) enqueueOutbox(ctx context.Context, tx pgx.Tx, events []OutboxEvent) error {
	for _, event := range events {
		payload, err := json.Marshal(event.Payload)
		if err != nil {
			return fmt.Errorf("marshal outbox payload: %w", err)
		}
		id := event.ID
		if id == "" {
			id = uuid.NewString()
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO outbox_events (id, aggregate_type, aggregate_id, event_type, dedupe_key, payload)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (dedupe_key) DO NOTHING`,
			id, event.AggregateType, event.AggregateID, event.EventType, event.DedupeKey, payload); err != nil {
			return fmt.Errorf("enqueue outbox: %w", err)
		}
	}
	return nil
}

type PendingOutbox struct {
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	DedupeKey     string
	Payload       json.RawMessage
	Attempts      int
}

func (s *Store) FetchOutboxBatch(ctx context.Context, limit int) ([]PendingOutbox, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, aggregate_type, aggregate_id, event_type, dedupe_key, payload, attempts
		FROM outbox_events
		WHERE published_at IS NULL
		ORDER BY created_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PendingOutbox, 0)
	for rows.Next() {
		var e PendingOutbox
		if err := rows.Scan(&e.ID, &e.AggregateType, &e.AggregateID, &e.EventType, &e.DedupeKey, &e.Payload, &e.Attempts); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) MarkOutboxPublished(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE outbox_events SET published_at=now(), attempts=attempts+1, last_error='' WHERE id=$1`, id)
	return err
}

func (s *Store) MarkOutboxError(ctx context.Context, id, message string) error {
	_, err := s.pool.Exec(ctx, `UPDATE outbox_events SET attempts=attempts+1, last_error=$2 WHERE id=$1`, id, message)
	return err
}
