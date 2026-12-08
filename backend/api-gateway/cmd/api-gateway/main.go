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

	"github.com/accessflow/access-management/backend/api-gateway/config"
	accessv1 "github.com/accessflow/access-management/backend/api-gateway/gen/access/v1"
	"github.com/accessflow/access-management/backend/api-gateway/internal/core/auth"
	"github.com/accessflow/access-management/backend/api-gateway/internal/features/gateway"
	"github.com/accessflow/access-management/backend/api-gateway/pkg/grpcutil"
	"github.com/accessflow/access-management/backend/api-gateway/pkg/logger"
	"github.com/redis/go-redis/v9"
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

	requestConn, err := grpcutil.Dial(ctx, cfg.RequestServiceAddr, cfg.InternalToken)
	if err != nil {
		log.Error("could not connect to request service", "error", err)
		os.Exit(1)
	}
	defer requestConn.Close()
	integrationConn, err := grpcutil.Dial(ctx, cfg.IntegrationServiceAddr, cfg.InternalToken)
	if err != nil {
		log.Error("could not connect to integration service", "error", err)
		os.Exit(1)
	}
	defer integrationConn.Close()

	var redisClient *redis.Client
	if cfg.RedisURL != "" {
		options, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Error("invalid REDIS_URL", "error", err)
			os.Exit(1)
		}
		redisClient = redis.NewClient(options)
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err := redisClient.Ping(pingCtx).Err(); err != nil {
			log.Warn("redis is unavailable; rate limiting and logout denylist are degraded", "error", err)
		}
		cancel()
		defer redisClient.Close()
	} else {
		log.Warn("REDIS_URL is empty; rate limiting and logout denylist are disabled")
	}

	handler := gateway.New(
		cfg,
		accessv1.NewRequestServiceClient(requestConn),
		accessv1.NewIntegrationServiceClient(integrationConn),
		auth.NewManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTTTL),
		redisClient,
		log,
	)

	server := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      130 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	go func() {
		log.Info("api gateway listening", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("http shutdown failed", "error", err)
	}
	log.Info("api gateway stopped")
}
