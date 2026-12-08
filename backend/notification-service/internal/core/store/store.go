package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/accessflow/access-management/backend/notification-service/internal/core/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func (s *Store) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return s.pool.Ping(ctx)
}

func jsonBytes(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal json: %w", err)
	}
	return raw, nil
}

func scanHistory(raw []byte) ([]domain.HistoryEntry, error) {
	if len(raw) == 0 {
		return []domain.HistoryEntry{}, nil
	}
	var history []domain.HistoryEntry
	if err := json.Unmarshal(raw, &history); err != nil {
		return nil, err
	}
	if history == nil {
		history = []domain.HistoryEntry{}
	}
	return history, nil
}
