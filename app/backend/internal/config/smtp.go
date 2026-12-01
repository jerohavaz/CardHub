package config

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

// TLSMode determines how the SMTP connection is secured.
// The zero value requires STARTTLS. Plaintext is only for local testing.
type TLSMode string

const (
	TLSStartTLS TLSMode = "starttls"
	TLSImplicit TLSMode = "implicit"
	TLSDisabled TLSMode = "disabled"
)

// SMTPConfig is supplied by the application's configuration layer.
// Do not log SMTPConfig: it contains the SMTP password.
type SMTPConfig struct {
	Host        string
	Port        int
	Username    string
	Password    string
	FromAddress string
	FromName    string
	TLS         TLSMode
	Timeout     time.Duration
}

func loadSMTP() (SMTPConfig, error) {
	host, err := Required("SMTP_HOST")
	if err != nil {
		return SMTPConfig{}, err
	}

	fromAddress, err := Required("SMTP_FROM")
	if err != nil {
		return SMTPConfig{}, err
	}

	tlsMode := TLSMode(
		Env("SMTP_TLS", string(TLSImplicit)),
	)

	var defaultPort string

	switch tlsMode {
	case TLSImplicit:
		defaultPort = "465"

	case TLSStartTLS:
		defaultPort = "587"

	default:
		return SMTPConfig{}, fmt.Errorf(
			"unsupported production SMTP_TLS: %q", tlsMode,
		)
	}

	port, err := strconv.Atoi(
		Env("SMTP_PORT", defaultPort),
	)
	if err != nil || port < 1 || port > 65535 {
		return SMTPConfig{}, errors.New(
			"SMTP_PORT must be an integer between 1 and 65535",
		)
	}

	timeout, err := DurationEnv(
		"SMTP_TIMEOUT",
		10*time.Second,
	)
	if err != nil {
		return SMTPConfig{}, err
	}

	if timeout <= 0 || timeout > 15*time.Second {
		return SMTPConfig{}, errors.New(
			"SMTP_TIMEOUT must be between 0 and 15 seconds (exclusive of zero)",
		)
	}

	username, err := Required("SMTP_USERNAME")
	if err != nil {
		return SMTPConfig{}, err
	}

	password, err := Required("SMTP_PASSWORD")
	if err != nil {
		return SMTPConfig{}, err
	}

	return SMTPConfig{
		Host:        host,
		Port:        port,
		Username:    username,
		Password:    password,
		FromAddress: fromAddress,
		FromName:    Env("SMTP_FROM_NAME", "Cardwise"),
		TLS:         tlsMode,
		Timeout:     timeout,
	}, nil
}
