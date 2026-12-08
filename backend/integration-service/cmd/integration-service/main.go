package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/accessflow/access-management/backend/integration-service/config"
	accessv1 "github.com/accessflow/access-management/backend/integration-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/db"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/erpnext"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/kafka"
	"github.com/accessflow/access-management/backend/integration-service/internal/core/store"
	"github.com/accessflow/access-management/backend/integration-service/internal/features/integration"
	"github.com/accessflow/access-management/backend/integration-service/migrations"
	"github.com/accessflow/access-management/backend/integration-service/pkg/grpcutil"
	"github.com/accessflow/access-management/backend/integration-service/pkg/logger"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("configuration error", "error", err)
		os.Exit(1)
	}
	log := logger.New(cfg.Service, cfg.Env, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("database open failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	if err := migrations.Run(ctx, pool); err != nil {
		log.Error("database migration failed", "error", err)
		os.Exit(1)
	}
	st := store.New(pool)

	erp := erpnext.New(cfg.ERPNEXTURL, cfg.ERPNextAPIKey, cfg.ERPNextAPISecret, cfg.ERPNextIntegrationToken, cfg.ERPNextWebhookSecret, log)

	topics := kafka.NewTopics(cfg.KafkaTopicPrefix)
	var producer *kafka.Producer
	if cfg.KafkaEnabled {
		producer = kafka.NewProducer(cfg.KafkaBrokers, cfg.KafkaClientID, log)
		defer producer.Close()
	}

	svc := integration.New(cfg, st, erp, producer, topics, log)

	grpcServer := grpcutil.NewServer(cfg.InternalToken)
	accessv1.RegisterIntegrationServiceServer(grpcServer, integration.NewGRPCServer(svc))
	lis, err := grpcutil.Listen(":" + cfg.GRPCPort)
	if err != nil {
		log.Error("grpc listen failed", "error", err)
		os.Exit(1)
	}
	go func() {
		log.Info("integration service grpc listening", "addr", lis.Addr().String())
		if err := grpcServer.Serve(lis); err != nil {
			log.Error("grpc server failed", "error", err)
			stop()
		}
	}()

	httpServer := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           integration.NewHTTPHandler(svc, cfg, log),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
	}
	go func() {
		log.Info("integration service http listening", "addr", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server failed", "error", err)
			stop()
		}
	}()

	go svc.Run(ctx)
	go initialDirectorySync(ctx, svc, log)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
		grpcServer.GracefulStop()
	}()

	<-ctx.Done()
	log.Info("integration service stopped")
}

func initialDirectorySync(ctx context.Context, svc *integration.Service, log *slog.Logger) {
	for attempt := 1; attempt <= 20; attempt++ {
		syncCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		err := svc.DirectorySync(syncCtx)
		cancel()
		if err == nil {
			log.Info("initial ERPNext directory synchronization finished")
			return
		}
		log.Warn("initial directory synchronization failed; will retry", "attempt", attempt, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}
