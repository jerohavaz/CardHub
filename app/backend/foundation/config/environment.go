package config

import (
	"fmt"
	"strings"
)

type AppEnv string

const (
	PROD        AppEnv = "production"
	DEVELOPMENT AppEnv = "development"
)

func ParseAppEnv(value string) (AppEnv, error) {
	switch env := AppEnv(strings.ToLower(strings.TrimSpace(value))); env {
	case PROD, DEVELOPMENT:
		return env, nil
	default:
		return "", fmt.Errorf("invalid APP_ENV: %q", value)
	}
}

func LoadAppEnv() (AppEnv, error) {
	return ParseAppEnv(Env("APP_ENV", string(DEVELOPMENT)))
}

func (e AppEnv) IsProduction() bool {
	return e == PROD
}

func (e AppEnv) IsDevelopment() bool {
	return e == DEVELOPMENT
}
