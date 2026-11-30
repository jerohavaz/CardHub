package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cardhub/backend/foundation/logging"
	"cardhub/backend/gateway/internal/api"
	"cardhub/backend/gateway/internal/auth"
	"cardhub/backend/gateway/internal/client"
	"cardhub/backend/gateway/internal/config"

	"go.uber.org/zap"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger, err := logging.New(cfg.AppEnv.IsDevelopment())
	if err != nil {
		return fmt.Errorf("initialize logger: %w", err)
	}
	defer func() { _ = logger.Sync() }()

	// gRPC clients.
	rpc, conn, err := client.DialExample(cfg.ExampleGRPCAddr)
	if err != nil {
		return fmt.Errorf("dial example gRPC: %w", err)
	}
	defer conn.Close()

	identityRPC, identityConn, err := client.DialIdentity(cfg.IdentityGRPCAddr)
	if err != nil {
		return fmt.Errorf("dial identity gRPC: %w", err)
	}
	defer identityConn.Close()

	// JWT verification.
	verifier, err := auth.NewVerifier(
		cfg.JWTPublicKeyPath,
		cfg.JWTIssuer,
		cfg.JWTAudience,
	)
	if err != nil {
		return fmt.Errorf("load JWT public key: %w", err)
	}

	// HTTP server.
	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: api.Router(
			rpc,
			identityRPC,
			verifier,
			logger,
			cfg.TrustedProxies...,
		),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      35 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}

	// Graceful shutdown.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	done := make(chan error, 1)
	go func() {
		done <- server.ListenAndServe()
	}()

	logger.Info("http listening", zap.String("address", server.Addr))

	select {
	case err := <-done:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}

	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(
			context.Background(),
			25*time.Second,
		)
		defer cancel()

		if err := server.Shutdown(shutCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("shutdown HTTP: %w", err)
		}
	}
	return nil
}
