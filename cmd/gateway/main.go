package main

import (
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	authv1 "spendwise/gen/auth/v1"
	ledgerv1 "spendwise/gen/ledger/v1"
	"spendwise/internal/config"
	"spendwise/internal/gateway"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	authConn, err := grpc.NewClient(cfg.AuthGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		slog.Error("auth dial", "err", err)
		os.Exit(1)
	}
	defer authConn.Close()
	ledgerConn, err := grpc.NewClient(cfg.LedgerGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		slog.Error("ledger dial", "err", err)
		os.Exit(1)
	}
	defer ledgerConn.Close()

	srv := gateway.New(authv1.NewAuthServiceClient(authConn), ledgerv1.NewLedgerServiceClient(ledgerConn), cfg.JWTSecret)
	httpSrv := &http.Server{Addr: cfg.GatewayHTTPAddr, Handler: srv.Router}

	go func() {
		slog.Info("gateway listening", "addr", cfg.GatewayHTTPAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	_ = httpSrv.Close()
}
