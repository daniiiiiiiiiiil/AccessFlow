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

	"github.com/accessflow/access-management/backend/notification-service/config"
	accessv1 "github.com/accessflow/access-management/backend/notification-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/db"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/kafka"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/store"
	"github.com/accessflow/access-management/backend/notification-service/internal/core/telegram"
	"github.com/accessflow/access-management/backend/notification-service/internal/features/notification"
	"github.com/accessflow/access-management/backend/notification-service/migrations"
	"github.com/accessflow/access-management/backend/notification-service/pkg/logger"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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
	client := telegram.New(cfg.TelegramBotToken)
	if !client.Enabled() {
		log.Warn("TELEGRAM_BOT_TOKEN is empty; notification service runs in disabled mode")
	}

	integrationConn, err := grpc.NewClient(cfg.IntegrationServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("could not configure integration service client", "error", err)
		os.Exit(1)
	}
	defer integrationConn.Close()

	topics := kafka.NewTopics(cfg.KafkaTopicPrefix)
	svc := notification.New(cfg, st, client, accessv1.NewIntegrationServiceClient(integrationConn), topics, log)

	if cfg.KafkaEnabled {
		statusConsumer := kafka.NewConsumer(cfg.KafkaBrokers, topics.StatusChanged, "notification-service", cfg.KafkaClientID, log, nil, "")
		failureConsumer := kafka.NewConsumer(cfg.KafkaBrokers, topics.IntegrationFailed, "notification-service-alerts", cfg.KafkaClientID, log, nil, "")
		defer statusConsumer.Close()
		defer failureConsumer.Close()
		go func() {
			if err := statusConsumer.Run(ctx, svc.HandleStatusChanged); err != nil {
				log.Error("status consumer stopped", "error", err)
			}
		}()
		go func() {
			if err := failureConsumer.Run(ctx, svc.HandleIntegrationFailure); err != nil {
				log.Error("failure consumer stopped", "error", err)
			}
		}()
	} else {
		log.Warn("KAFKA_ENABLED=false; notification consumers are not started")
	}
	go svc.Run(ctx)

	httpServer := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           notification.NewHTTPHandler(svc, log),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Info("notification service http listening", "addr", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	log.Info("notification service stopped")
}
