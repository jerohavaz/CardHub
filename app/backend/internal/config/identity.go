package config

import (
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	identityservice "cardwise/backend/internal/identity/service"
)

func loadIdentity() (identityservice.Config, error) {
	raw, err := Required("AUTH_OTP_SECRET")
	if err != nil {
		return identityservice.Config{}, err
	}

	secret, err := hex.DecodeString(raw)
	if err != nil {
		return identityservice.Config{}, errors.New("AUTH_OTP_SECRET must be hex-encoded")
	}

	cfg := identityservice.DefaultConfig(secret)
	// Keep the previous refresh TTL setting working for existing deployments.
	refreshTTLKey := "AUTH_REFRESH_TTL"
	if Env(refreshTTLKey, "") == "" && Env("REFRESH_TOKEN_TTL", "") != "" {
		refreshTTLKey = "REFRESH_TOKEN_TTL"
	}
	for _, setting := range []struct {
		key   string
		value *time.Duration
	}{
		{"AUTH_OTP_TTL", &cfg.OTPTTL},
		{"AUTH_RESEND_COOLDOWN", &cfg.ResendCooldown},
		{"AUTH_RATE_WINDOW", &cfg.RateWindow},
		{"AUTH_EMAIL_CHANGE_TTL", &cfg.EmailChangeTTL},
		{refreshTTLKey, &cfg.RefreshTTL},
	} {
		value, err := DurationEnv(setting.key, *setting.value)
		if err != nil {
			return identityservice.Config{}, err
		}
		*setting.value = value
	}

	attempts, err := intEnv("AUTH_MAX_ATTEMPTS", int64(cfg.MaxAttempts), strconv.IntSize)
	if err != nil {
		return identityservice.Config{}, err
	}
	cfg.MaxAttempts = int(attempts)

	for _, setting := range []struct {
		key   string
		value *int64
	}{
		{"AUTH_MAX_REQUESTS_PER_EMAIL", &cfg.MaxRequestsPerEmail},
		{"AUTH_MAX_REQUESTS_GLOBAL", &cfg.MaxRequestsGlobal},
		{"AUTH_MAX_FAILURES_PER_EMAIL", &cfg.MaxFailuresPerEmail},
	} {
		value, err := intEnv(setting.key, *setting.value, 64)
		if err != nil {
			return identityservice.Config{}, err
		}
		*setting.value = value
	}

	return cfg, nil
}
