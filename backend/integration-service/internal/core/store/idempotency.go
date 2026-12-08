package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	ErrIdempotencyMismatch = errors.New("idempotency key was used with a different request")
	ErrIdempotencyPending  = errors.New("idempotent request is still in progress")
)

type IdempotencyRecord struct {
	Status      string
	RequestHash string
	Response    json.RawMessage
}

func (s *Store) BeginIdempotency(ctx context.Context, scope, key, requestHash string) (IdempotencyRecord, bool, error) {
	var rec IdempotencyRecord
	result, err := s.pool.Exec(ctx, `
		INSERT INTO idempotency_keys (scope, key, request_hash, status)
		VALUES ($1,$2,$3,'in_progress')
		ON CONFLICT (scope, key) DO NOTHING`, scope, key, requestHash)
	if err != nil {
		return rec, false, err
	}
	if result.RowsAffected() == 1 {
		return IdempotencyRecord{Status: "in_progress", RequestHash: requestHash}, true, nil
	}
	err = s.pool.QueryRow(ctx, `
		SELECT status, request_hash, coalesce(response, 'null'::jsonb)
		FROM idempotency_keys WHERE scope=$1 AND key=$2`, scope, key).
		Scan(&rec.Status, &rec.RequestHash, &rec.Response)
	if err != nil {
		if err == pgx.ErrNoRows {
			// The row expired between the insert and the select: try once more.
			return s.BeginIdempotency(ctx, scope, key, requestHash)
		}
		return rec, false, err
	}
	if rec.RequestHash != requestHash {
		return rec, false, ErrIdempotencyMismatch
	}
	if rec.Status == "completed" {
		return rec, false, nil
	}
	if rec.Status == "failed" {
		// A failed attempt may be retried with the same key.
		if _, err := s.pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE scope=$1 AND key=$2`, scope, key); err != nil {
			return rec, false, err
		}
		return s.BeginIdempotency(ctx, scope, key, requestHash)
	}
	return rec, false, ErrIdempotencyPending
}

func (s *Store) CompleteIdempotency(ctx context.Context, scope, key string, response any) error {
	raw, err := json.Marshal(response)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE idempotency_keys SET status='completed', response=$3 WHERE scope=$1 AND key=$2`, scope, key, raw)
	return err
}

func (s *Store) FailIdempotency(ctx context.Context, scope, key string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE idempotency_keys SET status='failed', expires_at=now() + interval '1 minute'
		WHERE scope=$1 AND key=$2`, scope, key)
	return err
}

func (s *Store) CleanupIdempotency(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE expires_at < now() AND status != 'in_progress'`)
	return err
}
