package config

import (
	foundationconfig "cardhub/backend/foundation/config"
)

type Config struct {
	// Application
	AppEnv   foundationconfig.AppEnv
	GRPCAddr string

	// Database
	DatabaseURL string
}

func Load() (Config, error) {
	appEnv, err := foundationconfig.LoadAppEnv()
	if err != nil {
		return Config{}, err
	}

	databaseURL, err := foundationconfig.Required("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}

	return Config{
		AppEnv:      appEnv,
		GRPCAddr:    foundationconfig.Env("GRPC_ADDR", ":9000"),
		DatabaseURL: databaseURL,
	}, nil
}
