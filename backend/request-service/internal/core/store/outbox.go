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

// ClaimOutboxBatch atomically leases unpublished events to one publisher.
// FOR UPDATE SKIP LOCKED prevents two service instances from publishing the
// same row; the lease expires so a crashed publisher does not lose the event.
func (s *Store) ClaimOutboxBatch(ctx context.Context, limit int, workerID string) ([]PendingOutbox, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		WITH candidates AS (
			SELECT id FROM outbox_events
			WHERE published_at IS NULL
			  AND (locked_until IS NULL OR locked_until < now())
			ORDER BY created_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE outbox_events o
		SET locked_until = now() + interval '30 seconds',
		    locked_by = $2
		FROM candidates c
		WHERE o.id = c.id
		RETURNING o.id, o.aggregate_type, o.aggregate_id, o.event_type, o.dedupe_key, o.payload, o.attempts`,
		limit, workerID)
	if err != nil {
		return nil, err
	}
	out := make([]PendingOutbox, 0)
	for rows.Next() {
		var e PendingOutbox
		if err := rows.Scan(&e.ID, &e.AggregateType, &e.AggregateID, &e.EventType, &e.DedupeKey, &e.Payload, &e.Attempts); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) MarkOutboxPublished(ctx context.Context, id, workerID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE outbox_events
		SET published_at=now(), attempts=attempts+1, last_error='', locked_until=NULL, locked_by=''
		WHERE id=$1 AND locked_by=$2`, id, workerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("outbox lease for %s is no longer owned", id)
	}
	return nil
}

func (s *Store) MarkOutboxError(ctx context.Context, id, workerID, message string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE outbox_events
		SET attempts=attempts+1, last_error=$3, locked_until=NULL, locked_by=''
		WHERE id=$1 AND locked_by=$2`, id, workerID, message)
	return err
}
