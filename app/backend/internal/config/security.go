package config

import (
	"encoding/hex"
	"errors"
)

func loadOTPSecret() ([]byte, error) {
	raw, err := Required("AUTH_OTP_SECRET")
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

func LoadInit() (AppEnv, string, error) {
	env, err := LoadAppEnv()
	if err != nil {
		return "", "", err
	}
	path, err := Required("JWT_KEY_PATH")
	return env, path, err
}
