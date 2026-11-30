package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"cardhub/backend/foundation/config"
	"cardhub/backend/identity/internal/mailer"
)

type Config struct {
	// Application
	AppEnv   config.AppEnv
	GRPCAddr string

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
	SMTP mailer.SMTPConfig
}

func Load() (Config, error) {
	appEnv, err := config.LoadAppEnv()
	if err != nil {
		return Config{}, err
	}

	databaseURL, err := config.Required("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}

	keyPath, err := config.Required("JWT_KEY_PATH")
	if err != nil {
		return Config{}, err
	}

	accessTTL, err := config.DurationEnv(
		"JWT_ACCESS_TTL",
		15*time.Minute,
	)
	if err != nil {
		return Config{}, err
	}

	refreshTTL, err := config.DurationEnv(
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
		GRPCAddr: config.Env("GRPC_ADDR", ":9001"),

		DatabaseURL: databaseURL,

		JWTKeyPath:   keyPath,
		JWTIssuer:    config.Env("JWT_ISSUER", "cardhub-identity"),
		JWTAudience:  config.Env("JWT_AUDIENCE", "cardhub-api"),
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

func loadSMTP() (mailer.SMTPConfig, error) {
	host, err := config.Required("SMTP_HOST")
	if err != nil {
		return mailer.SMTPConfig{}, err
	}

	fromAddress, err := config.Required("SMTP_FROM")
	if err != nil {
		return mailer.SMTPConfig{}, err
	}

	tlsMode := mailer.TLSMode(
		config.Env("SMTP_TLS", string(mailer.TLSImplicit)),
	)

	var defaultPort string

	switch tlsMode {
	case mailer.TLSImplicit:
		defaultPort = "465"

	case mailer.TLSStartTLS:
		defaultPort = "587"

	default:
		return mailer.SMTPConfig{}, fmt.Errorf(
			"unsupported production SMTP_TLS: %q", tlsMode,
		)
	}

	port, err := strconv.Atoi(
		config.Env("SMTP_PORT", defaultPort),
	)
	if err != nil || port < 1 || port > 65535 {
		return mailer.SMTPConfig{}, errors.New(
			"SMTP_PORT must be an integer between 1 and 65535",
		)
	}

	timeout, err := config.DurationEnv(
		"SMTP_TIMEOUT",
		10*time.Second,
	)
	if err != nil {
		return mailer.SMTPConfig{}, err
	}

	if timeout <= 0 {
		return mailer.SMTPConfig{}, errors.New(
			"SMTP_TIMEOUT must be positive",
		)
	}

	username, err := config.Required("SMTP_USERNAME")
	if err != nil {
		return mailer.SMTPConfig{}, err
	}

	password, err := config.Required("SMTP_PASSWORD")
	if err != nil {
		return mailer.SMTPConfig{}, err
	}

	return mailer.SMTPConfig{
		Host:        host,
		Port:        port,
		Username:    username,
		Password:    password,
		FromAddress: fromAddress,
		FromName:    config.Env("SMTP_FROM_NAME", "Cardwise"),
		TLS:         tlsMode,
		Timeout:     timeout,
	}, nil
}

func loadOTPSecret() ([]byte, error) {
	raw, err := config.Required("AUTH_OTP_SECRET")
	if err != nil {
		return nil, err
	}

	secret, err := hex.DecodeString(raw)
	if err != nil {
		return nil, errors.New(
			"AUTH_OTP_SECRET must be hex-encoded",
		)
	}

	if len(secret) < 32 {
		return nil, errors.New(
			"AUTH_OTP_SECRET must contain at least 32 bytes",
		)
	}

	return secret, nil
}
