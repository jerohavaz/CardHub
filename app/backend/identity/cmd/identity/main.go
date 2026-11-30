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
	"cardhub/backend/identity/internal/config"
	"cardhub/backend/identity/internal/mailer"
	repository "cardhub/backend/identity/internal/postgres"
	"cardhub/backend/identity/internal/service"
	"cardhub/backend/identity/internal/token"
	transport "cardhub/backend/identity/internal/transport/grpc"
	identityv1 "cardhub/backend/protocol/gen/identity/v1"

	"go.uber.org/zap"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// Load application configuration.
	cfg, err := config.Load()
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

	// Initialize JWT signer.
	signer, err := token.NewSigner(
		cfg.JWTKeyPath,
		token.Config{
			Issuer:    cfg.JWTIssuer,
			Audience:  cfg.JWTAudience,
			AccessTTL: cfg.JWTAccessTTL,
		},
	)
	if err != nil {
		return fmt.Errorf("initialize JWT signer: %w", err)
	}

	// Initialize environment-specific mailer.
	sender, err := mailer.NewSender(
		cfg.AppEnv,
		cfg.SMTP,
		logger,
	)
	if err != nil {
		return fmt.Errorf("initialize mailer: %w", err)
	}

	// Initialize repositories and transaction manager.
	store := repository.NewStore(pool)

	// Initialize identity business logic.
	svc, err := service.New(
		store.Repositories(),
		store,
		sender,
		signer,
		service.DefaultConfig(
			cfg.OTPSecret,
			cfg.JWTRefreshTTL,
		),
		logger,
	)
	if err != nil {
		return fmt.Errorf("initialize identity service: %w", err)
	}

	// Initialize gRPC server and register handlers.
	server := grpcserver.New(logger)

	identityv1.RegisterIdentityServiceServer(
		server,
		transport.New(svc, logger),
	)

	logger.Info("identity service initialized",
		zap.String("environment", string(cfg.AppEnv)),
	)

	// Start serving requests.
	if err := grpcserver.Run(
		ctx,
		cfg.GRPCAddr,
		server,
		logger,
	); err != nil {
		return fmt.Errorf("run identity gRPC server: %w", err)
	}

	return nil
}
