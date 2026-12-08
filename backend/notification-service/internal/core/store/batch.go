package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type batchItem struct {
	sql  string
	args []any
}

type pgxBatch struct {
	items []batchItem
}

func (b *pgxBatch) queue(sql string, args ...any) {
	b.items = append(b.items, batchItem{sql: sql, args: args})
}

func (s *Store) execBatch(ctx context.Context, b *pgxBatch) error {
	if len(b.items) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, item := range b.items {
		batch.Queue(item.sql, item.args...)
	}
	results := s.pool.SendBatch(ctx, batch)
	defer results.Close()
	for i := range b.items {
		if _, err := results.Exec(); err != nil {
			return fmt.Errorf("batch statement %d: %w", i+1, err)
		}
	}
	return nil
}
