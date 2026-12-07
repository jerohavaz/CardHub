package main

import (
	"context"

	"cardwise/backend/internal/catalog/service"
	"cardwise/backend/internal/catalog/store"
	"cardwise/backend/internal/config"
	"cardwise/backend/internal/database"
	"cardwise/backend/internal/httpclient"
	"cardwise/backend/internal/logging"
	"cardwise/backend/internal/storage/seaweedfs"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

func newCatalog(pool *pgxpool.Pool, cfg config.CatalogConfig, logger *zap.Logger) *service.Service {
	client := httpclient.New()
	return service.New(store.New(pool), seaweedfs.New(client, cfg.FilerURL), logger, client)
}

func runCatalog(ctx context.Context, force bool) error {
	cfg, err := config.LoadCatalog()
	if err != nil {
		return err
	}
	env, err := config.LoadAppEnv()
	if err != nil {
		return err
	}
	logger, err := logging.New(env.IsDevelopment())
	if err != nil {
		return err
	}
	defer func() { _ = logger.Sync() }()

	url, err := config.LoadDatabaseURL()
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	return newCatalog(pool, cfg, logger).Sync(ctx, cfg.Locales, cfg.RequestsPerSecond, force)
}
