package config

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Config struct {
	// Application
	AppEnv   AppEnv
	HTTPAddr string

	// Database
	DatabaseURL string

	// JWT signing
	JWTKeyPath   string
	JWTIssuer    string
	JWTAudience  string
	JWTAccessTTL time.Duration

	// Refresh sessions
	JWTRefreshTTL time.Duration

	// OTP authentication
	OTPSecret []byte

	// SMTP (production only)
	SMTP SMTPConfig
}

func LoadServe() (Config, error) {
	appEnv, err := LoadAppEnv()
	if err != nil {
		return Config{}, err
	}

	databaseURL, err := LoadDatabaseURL()
	if err != nil {
		return Config{}, err
	}

	keyPath, err := Required("JWT_KEY_PATH")
	if err != nil {
		return Config{}, err
	}

	accessTTL, err := DurationEnv(
		"JWT_ACCESS_TTL",
		15*time.Minute,
	)
	if err != nil {
		return Config{}, err
	}

	refreshTTL, err := DurationEnv(
		"REFRESH_TOKEN_TTL",
		30*24*time.Hour,
	)
	if err != nil {
		return Config{}, err
	}

	otpSecret, err := loadOTPSecret()
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		AppEnv:   appEnv,
		HTTPAddr: Env("HTTP_ADDR", ":8080"),

		DatabaseURL: databaseURL,

		JWTKeyPath:   keyPath,
		JWTIssuer:    Env("JWT_ISSUER", "cardwise-identity"),
		JWTAudience:  Env("JWT_AUDIENCE", "cardwise-api"),
		JWTAccessTTL: accessTTL,

		JWTRefreshTTL: refreshTTL,

		OTPSecret: otpSecret,
	}

	if appEnv.IsProduction() {
		smtp, err := loadSMTP()
		if err != nil {
			return Config{}, fmt.Errorf(
				"load SMTP configuration: %w", err,
			)
		}

		cfg.SMTP = smtp
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.JWTIssuer) == "" {
		return errors.New("JWT_ISSUER must not be empty")
	}

	if strings.TrimSpace(c.JWTAudience) == "" {
		return errors.New("JWT_AUDIENCE must not be empty")
	}

	if c.JWTAccessTTL <= 0 {
		return errors.New("JWT_ACCESS_TTL must be positive")
	}

	if c.JWTRefreshTTL <= 0 {
		return errors.New("REFRESH_TOKEN_TTL must be positive")
	}

	return nil
}

func LoadDatabaseURL() (string, error) { return Required("DATABASE_URL") }
