package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	ledgerv1 "spendwise/gen/ledger/v1"
	"spendwise/internal/config"
	"spendwise/internal/ledger"
	"spendwise/internal/migrate"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	if os.Getenv("RUN_MIGRATIONS") == "true" {
		if err := migrate.Up(cfg.DatabaseURL); err != nil {
			slog.Error("migrate", "err", err)
			os.Exit(1)
		}
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	var cache ledger.Cache = &ledger.NopCache{}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	rc, err := ledger.ConnectRedis(pingCtx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, slog.Default())
	cancel()
	if err != nil {
		slog.Warn("redis unavailable, starting without cache", "err", err)
	} else {
		cache = rc
		defer func() { _ = rc.Close() }()
	}

	pg := ledger.NewPostgres(pool)
	svc := ledger.NewService(pg, pg, cache, cfg.ReportCacheTTL, cfg.BudgetsCacheTTL, cfg.BulkWorkers, slog.Default())

	lis, err := net.Listen("tcp", cfg.LedgerGRPCListen)
	if err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}
	grpcSrv := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(grpcSrv, ledger.NewGRPCServer(svc))

	metricsMux := http.NewServeMux()
	metricsMux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(svc.CacheStats())
	})
	metricsSrv := &http.Server{Addr: cfg.MetricsHTTPAddr, Handler: metricsMux, ReadHeaderTimeout: 3 * time.Second}
	go func() {
		slog.Info("ledger metrics listening", "addr", cfg.MetricsHTTPAddr)
		if err := metricsSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("metrics http", "err", err)
		}
	}()

	go func() {
		slog.Info("ledger gRPC listening", "addr", cfg.LedgerGRPCListen)
		if err := grpcSrv.Serve(lis); err != nil {
			slog.Error("grpc", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	grpcSrv.GracefulStop()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelShutdown()
	_ = metricsSrv.Shutdown(shutdownCtx)
}
