package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	DatabaseURL      string
	RedisAddr        string
	RedisPassword    string
	ReportCacheTTL   time.Duration
	JWTSecret        string
	JWTTTL           time.Duration
	AuthGRPCAddr     string
	LedgerGRPCAddr   string
	GatewayHTTPAddr  string
	AuthGRPCListen   string
	LedgerGRPCListen string
	BulkWorkers      int
	LogLevel         string
}

func Load() (Config, error) {
	ttl, err := parseDuration("REPORT_CACHE_TTL", 60*time.Second)
	if err != nil {
		return Config{}, err
	}
	jwtTTL, err := parseDuration("JWT_TTL", 24*time.Hour)
	if err != nil {
		return Config{}, err
	}
	workers := envInt("BULK_WORKERS", 8)
	if workers < 1 {
		workers = 1
	}
	cfg := Config{
		DatabaseURL:      env("DATABASE_URL", "postgres://spendwise:spendwise@localhost:5432/spendwise?sslmode=disable"),
		RedisAddr:        env("REDIS_ADDR", "localhost:6379"),
		RedisPassword:    os.Getenv("REDIS_PASSWORD"),
		ReportCacheTTL:   ttl,
		JWTSecret:        env("JWT_SECRET", "change-me-to-a-long-random-secret"),
		JWTTTL:           jwtTTL,
		AuthGRPCAddr:     env("AUTH_GRPC_ADDR", "localhost:9091"),
		LedgerGRPCAddr:   env("LEDGER_GRPC_ADDR", "localhost:9090"),
		GatewayHTTPAddr:  env("GATEWAY_HTTP_ADDR", ":8080"),
		AuthGRPCListen:   env("AUTH_GRPC_LISTEN", ":9091"),
		LedgerGRPCListen: env("LEDGER_GRPC_LISTEN", ":9090"),
		BulkWorkers:      workers,
		LogLevel:         env("LOG_LEVEL", "info"),
	}
	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func parseDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return d, nil
}
