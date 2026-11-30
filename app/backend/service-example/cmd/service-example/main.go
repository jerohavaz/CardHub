package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"cardhub/backend/foundation/grpcserver"
	"cardhub/backend/foundation/logging"
	foundationpostgres "cardhub/backend/foundation/postgres"
	examplev1 "cardhub/backend/protocol/gen/example/v1"
	exampleconfig "cardhub/backend/service-example/internal/config"
	repository "cardhub/backend/service-example/internal/postgres"
	"cardhub/backend/service-example/internal/service"
	transport "cardhub/backend/service-example/internal/transport/grpc"

	"go.uber.org/zap"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// Load application configuration.
	cfg, err := exampleconfig.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	// Initialize structured logging.
	logger, err := logging.New(cfg.AppEnv.IsDevelopment())
	if err != nil {
		return fmt.Errorf("initialize logger: %w", err)
	}
	defer func() { _ = logger.Sync() }()

	// Handle graceful shutdown.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// Connect to PostgreSQL.
	pool, err := foundationpostgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()

	// Initialize repository and business logic.
	repo := repository.New(pool)
	svc := service.New(repo)

	// Initialize gRPC server and register handlers.
	server := grpcserver.New(logger)

	examplev1.RegisterExampleServiceServer(
		server,
		transport.New(svc, logger),
	)

	logger.Info("example service initialized",
		zap.String("environment", string(cfg.AppEnv)),
	)

	// Start the gRPC server.
	if err := grpcserver.Run(
		ctx,
		cfg.GRPCAddr,
		server,
		logger,
	); err != nil {
		return fmt.Errorf("run example gRPC server: %w", err)
	}

	return nil
}
