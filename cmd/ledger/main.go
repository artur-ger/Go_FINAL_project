package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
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

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		slog.Error("redis", "err", err)
		os.Exit(1)
	}

	pg := ledger.NewPostgres(pool)
	svc := ledger.NewService(pg, pg, ledger.NewRedisCache(rdb), cfg.ReportCacheTTL, cfg.BulkWorkers, slog.Default())

	lis, err := net.Listen("tcp", cfg.LedgerGRPCListen)
	if err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}
	grpcSrv := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(grpcSrv, ledger.NewGRPCServer(svc))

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
}
