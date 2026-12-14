package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	authv1 "spendwise/gen/auth/v1"
	"spendwise/internal/auth"
	"spendwise/internal/config"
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
	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	svc := auth.NewService(auth.NewPostgres(pool), cfg.JWTSecret, cfg.JWTTTL)
	lis, err := net.Listen("tcp", cfg.AuthGRPCListen)
	if err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}
	grpcSrv := grpc.NewServer()
	authv1.RegisterAuthServiceServer(grpcSrv, auth.NewGRPCServer(svc))
	go func() {
		slog.Info("auth gRPC listening", "addr", cfg.AuthGRPCListen)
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
