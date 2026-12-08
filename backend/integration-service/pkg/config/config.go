package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Service string
	Env     string

	HTTPPort string
	GRPCPort string

	DatabaseURL string
	RedisURL    string

	JWTSecret string
	JWTIssuer string
	JWTTTL    time.Duration

	InternalToken string

	ERPNEXTURL              string
	ERPNextAPIKey           string
	ERPNextAPISecret        string
	ERPNextIntegrationToken string
	ERPNextWebhookSecret    string
	ERPNextSiteName         string

	RequestServiceAddr     string
	IntegrationServiceAddr string

	KafkaBrokers     []string
	KafkaTopicPrefix string
	KafkaClientID    string
	KafkaEnabled     bool

	TelegramBotToken  string
	TelegramAdminChat string
	AccessRequestTTL  int

	CORSAllowedOrigins []string
	RateLimitPerMinute int
	LoginRateLimit     int

	LogLevel string
}

func Load(service string) (*Config, error) {
	cfg := &Config{
		Service:                 service,
		Env:                     get("APP_ENV", "development"),
		HTTPPort:                get("APP_PORT", "8080"),
		GRPCPort:                get("GRPC_PORT", "9091"),
		DatabaseURL:             get("DATABASE_URL", ""),
		RedisURL:                get("REDIS_URL", ""),
		JWTSecret:               get("JWT_SECRET", ""),
		JWTIssuer:               get("JWT_ISSUER", "accessflow"),
		JWTTTL:                  duration("JWT_TTL", 8*time.Hour),
		InternalToken:           get("INTERNAL_API_TOKEN", ""),
		ERPNEXTURL:              strings.TrimRight(get("ERPNEXT_URL", ""), "/"),
		ERPNextAPIKey:           get("ERPNEXT_API_KEY", ""),
		ERPNextAPISecret:        get("ERPNEXT_API_SECRET", ""),
		ERPNextIntegrationToken: get("ERPNEXT_INTEGRATION_TOKEN", ""),
		ERPNextWebhookSecret:    get("ERPNEXT_WEBHOOK_SECRET", ""),
		ERPNextSiteName:         get("ERPNEXT_SITE_NAME", "frontend"),
		RequestServiceAddr:      get("REQUEST_SERVICE_ADDR", "request-service:9091"),
		IntegrationServiceAddr:  get("INTEGRATION_SERVICE_ADDR", "integration-service:9092"),
		KafkaBrokers:            split(get("KAFKA_BROKERS", "kafka:9092")),
		KafkaTopicPrefix:        get("KAFKA_TOPIC_PREFIX", "accessflow"),
		KafkaClientID:           get("KAFKA_CLIENT_ID", "accessflow"),
		KafkaEnabled:            boolean("KAFKA_ENABLED", true),
		TelegramBotToken:        get("TELEGRAM_BOT_TOKEN", ""),
		TelegramAdminChat:       get("TELEGRAM_ADMIN_CHAT_ID", ""),
		AccessRequestTTL:        integer("ACCESS_REQUEST_TTL_HOURS", 72),
		CORSAllowedOrigins:      split(get("CORS_ALLOWED_ORIGINS", "http://localhost,http://localhost:5173")),
		RateLimitPerMinute:      integer("RATE_LIMIT_PER_MINUTE", 120),
		LoginRateLimit:          integer("LOGIN_RATE_LIMIT_PER_MINUTE", 10),
		LogLevel:                get("LOG_LEVEL", "info"),
	}

	var missing []string
	switch service {
	case "api-gateway":
		require(&missing, "JWT_SECRET", cfg.JWTSecret)
		require(&missing, "INTERNAL_API_TOKEN", cfg.InternalToken)
		require(&missing, "REQUEST_SERVICE_ADDR", cfg.RequestServiceAddr)
		require(&missing, "INTEGRATION_SERVICE_ADDR", cfg.IntegrationServiceAddr)
	case "request-service":
		require(&missing, "DATABASE_URL", cfg.DatabaseURL)
		require(&missing, "INTERNAL_API_TOKEN", cfg.InternalToken)
		require(&missing, "INTEGRATION_SERVICE_ADDR", cfg.IntegrationServiceAddr)
		if cfg.KafkaEnabled {
			require(&missing, "KAFKA_BROKERS", strings.Join(cfg.KafkaBrokers, ","))
		}
	case "integration-service":
		require(&missing, "DATABASE_URL", cfg.DatabaseURL)
		require(&missing, "INTERNAL_API_TOKEN", cfg.InternalToken)
		require(&missing, "ERPNEXT_URL", cfg.ERPNEXTURL)
		require(&missing, "ERPNEXT_API_KEY", cfg.ERPNextAPIKey)
		require(&missing, "ERPNEXT_API_SECRET", cfg.ERPNextAPISecret)
		require(&missing, "ERPNEXT_INTEGRATION_TOKEN", cfg.ERPNextIntegrationToken)
		require(&missing, "ERPNEXT_WEBHOOK_SECRET", cfg.ERPNextWebhookSecret)
		if cfg.KafkaEnabled {
			require(&missing, "KAFKA_BROKERS", strings.Join(cfg.KafkaBrokers, ","))
		}
	case "notification-service":
		require(&missing, "DATABASE_URL", cfg.DatabaseURL)
		if cfg.KafkaEnabled {
			require(&missing, "KAFKA_BROKERS", strings.Join(cfg.KafkaBrokers, ","))
		}
	case "migrate":
		require(&missing, "DATABASE_URL", cfg.DatabaseURL)
	default:
		return nil, fmt.Errorf("unknown service %q", service)
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("service %s: missing required configuration: %s", service, strings.Join(missing, ", "))
	}
	if len(cfg.JWTSecret) > 0 && len(cfg.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters")
	}
	return cfg, nil
}

func require(missing *[]string, name, value string) {
	if strings.TrimSpace(value) == "" {
		*missing = append(*missing, name)
	}
}

func get(name, fallback string) string {
	if v, ok := os.LookupEnv(name); ok {
		return strings.TrimSpace(v)
	}
	return fallback
}

func split(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func integer(name string, fallback int) int {
	raw := get(name, "")
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func boolean(name string, fallback bool) bool {
	raw := strings.ToLower(get(name, ""))
	if raw == "" {
		return fallback
	}
	return raw == "1" || raw == "true" || raw == "yes" || raw == "on"
}

func duration(name string, fallback time.Duration) time.Duration {
	raw := get(name, "")
	if raw == "" {
		return fallback
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return v
}
