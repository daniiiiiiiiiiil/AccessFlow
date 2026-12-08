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

	"github.com/accessflow/access-management/backend/request-service/config"
	accessv1 "github.com/accessflow/access-management/backend/request-service/gen/access/v1"
	"github.com/accessflow/access-management/backend/request-service/internal/core/db"
	"github.com/accessflow/access-management/backend/request-service/internal/core/kafka"
	"github.com/accessflow/access-management/backend/request-service/internal/core/store"
	"github.com/accessflow/access-management/backend/request-service/internal/features/request"
	"github.com/accessflow/access-management/backend/request-service/migrations"
	"github.com/accessflow/access-management/backend/request-service/pkg/grpcutil"
	"github.com/accessflow/access-management/backend/request-service/pkg/httpx"
	"github.com/accessflow/access-management/backend/request-service/pkg/logger"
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

	integrationConn, err := grpcutil.Dial(ctx, cfg.IntegrationServiceAddr, cfg.InternalToken)
	if err != nil {
		log.Error("could not connect to integration service", "error", err)
		os.Exit(1)
	}
	defer integrationConn.Close()

	topics := kafka.NewTopics(cfg.KafkaTopicPrefix)
	var producer *kafka.Producer
	var consumer *kafka.Consumer
	if cfg.KafkaEnabled {
		producer = kafka.NewProducer(cfg.KafkaBrokers, cfg.KafkaClientID, log)
		defer producer.Close()
		consumer = kafka.NewConsumer(cfg.KafkaBrokers, topics.ERPChanged, "request-service", cfg.KafkaClientID, log, producer, topics.IntegrationFailed)
		defer consumer.Close()
	}

	svc := request.New(cfg, st, accessv1.NewIntegrationServiceClient(integrationConn), producer, topics, log)
	grpcServer := grpcutil.NewServer(cfg.InternalToken)
	accessv1.RegisterRequestServiceServer(grpcServer, request.NewGRPCServer(svc))

	lis, err := grpcutil.Listen(":" + cfg.GRPCPort)
	if err != nil {
		log.Error("grpc listen failed", "error", err)
		os.Exit(1)
	}
	go func() {
		log.Info("request service grpc listening", "addr", lis.Addr().String())
		if err := grpcServer.Serve(lis); err != nil {
			log.Error("grpc server failed", "error", err)
			stop()
		}
	}()

	httpServer := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           healthMux(st),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Info("request service health endpoint listening", "addr", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("health server failed", "error", err)
			stop()
		}
	}()

	if producer != nil {
		go svc.RunOutbox(ctx)
	}
	go svc.RunReconciler(ctx)
	if consumer != nil {
		svc.RunERPChangedConsumer(ctx, consumer)
	}
	go initialSync(ctx, svc, log)

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	grpcServer.GracefulStop()
	log.Info("request service stopped")
}

func healthMux(st *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", httpx.Health("request-service", "1.0.0"))
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := st.Ping(ctx); err != nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "database": err.Error()})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

func initialSync(ctx context.Context, svc *request.Service, log *slog.Logger) {
	for attempt := 1; attempt <= 20; attempt++ {
		syncCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
		resp, err := svc.SyncAll(syncCtx, "startup")
		cancel()
		if err == nil {
			log.Info("initial ERPNext synchronization finished", "fetched", resp.GetFetched(), "created", resp.GetCreated(), "updated", resp.GetUpdated())
			return
		}
		log.Warn("initial ERPNext synchronization failed; will retry", "attempt", attempt, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}
