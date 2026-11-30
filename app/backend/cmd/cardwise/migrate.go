package main

import (
	"context"
	"database/sql"
	"fmt"

	"cardhub/backend/internal/config"
	"cardhub/backend/internal/logging"
	"cardhub/backend/migrations"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func runMigrate(ctx context.Context) error {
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
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("connect migration database: %w", err)
	}
	if err := migrations.Up(ctx, db); err != nil {
		return err
	}

	logger.Info("database migrations complete")
	return nil
}
