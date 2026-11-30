package config

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"cardhub/backend/foundation/config"
)

type Config struct {
	AppEnv         config.AppEnv
	TrustedProxies []netip.Prefix

	HTTPAddr         string
	ExampleGRPCAddr  string
	IdentityGRPCAddr string

	JWTPublicKeyPath string
	JWTIssuer        string
	JWTAudience      string
}

func Load() (Config, error) {
	appEnv, err := config.LoadAppEnv()
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		AppEnv: appEnv,

		HTTPAddr:         config.Env("HTTP_ADDR", ":8080"),
		ExampleGRPCAddr:  config.Env("EXAMPLE_GRPC_ADDR", "localhost:9000"),
		IdentityGRPCAddr: config.Env("IDENTITY_GRPC_ADDR", "localhost:9001"),

		JWTPublicKeyPath: config.Env("JWT_PUBLIC_KEY_PATH", "/run/keys/jwt-public.pem"),
		JWTIssuer:        config.Env("JWT_ISSUER", "cardhub-identity"),
		JWTAudience:      config.Env("JWT_AUDIENCE", "cardhub-api"),
	}

	if strings.TrimSpace(cfg.JWTIssuer) == "" ||
		strings.TrimSpace(cfg.JWTAudience) == "" {
		return Config{}, errors.New("JWT issuer and audience must not be empty")
	}

	if raw := strings.TrimSpace(config.Env("TRUSTED_PROXY_CIDRS", "")); raw != "" {
		for _, value := range strings.Split(raw, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
			if err != nil || prefix.Bits() == 0 {
				return Config{}, fmt.Errorf("invalid TRUSTED_PROXY_CIDRS entry %q", value)
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, prefix.Masked())
		}
	}
	return cfg, nil
}
