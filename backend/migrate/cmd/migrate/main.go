package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/accessflow/access-management/backend/internal/core/db"
	"github.com/accessflow/access-management/backend/migrations"
	"github.com/accessflow/access-management/backend/pkg/config"
	"github.com/accessflow/access-management/backend/pkg/logger"
)

func main() {
	cfg, err := config.Load("migrate")
	if err != nil {
		slog.Error("configuration error", "error", err)
		os.Exit(1)
	}
	log := logger.New("migrate", cfg.Env, cfg.LogLevel)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("database open failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	if err := migrations.Run(ctx, pool); err != nil {
		log.Error("migration failed", "error", err)
		os.Exit(1)
	}
	log.Info("migrations applied")
}
