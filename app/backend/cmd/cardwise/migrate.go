package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"cardwise/backend/internal/config"
	"cardwise/backend/internal/logging"
	"cardwise/backend/migrations"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func runMigrate(ctx context.Context) (retErr error) {
	env, err := config.LoadAppEnv()
	if err != nil {
		return err
	}

	url, err := config.LoadDatabaseURL()
	if err != nil {
		return err
	}

	logger, err := logging.New(env.IsDevelopment())
	if err != nil {
		return err
	}
	defer func() { _ = logger.Sync() }()

	db, err := sql.Open("pgx", url)
	if err != nil {
		return fmt.Errorf("open migration database: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close migration database: %w", err))
		}
	}()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect migration database: %w", err)
	}
	if err := migrations.Up(ctx, db); err != nil {
		return err
	}

	logger.Info("database migrations complete")
	return nil
}
