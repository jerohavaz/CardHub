package main

import (
	"context"
	"fmt"

	"cardwise/backend/internal/config"
	"cardwise/backend/internal/logging"
	"cardwise/backend/internal/token"

	"go.uber.org/zap"
)

func runInit(ctx context.Context) error {
	env, path, err := config.LoadInit()
	if err != nil {
		return fmt.Errorf("load init configuration: %w", err)
	}

	logger, err := logging.New(env.IsDevelopment())
	if err != nil {
		return err
	}
	defer func() { _ = logger.Sync() }()

	if err := ctx.Err(); err != nil {
		return err
	}

	created, err := token.EnsurePrivateKey(path)
	if err != nil {
		return fmt.Errorf("initialize JWT signing key: %w", err)
	}

	logger.Info("JWT signing key ready", zap.Bool("created", created))
	return nil
}
