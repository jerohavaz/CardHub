package config

import (
	shared "cardhub/backend/foundation/config"
	"testing"
)

func TestLoadEnvironmentAndTrustedProxies(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("TRUSTED_PROXY_CIDRS", "192.0.2.10/32,2001:db8::1/128")
	t.Setenv("JWT_ISSUER", "cardhub-identity")
	t.Setenv("JWT_AUDIENCE", "cardhub-api")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppEnv != shared.PROD || len(cfg.TrustedProxies) != 2 {
		t.Fatal("wrong environment or proxy configuration")
	}
	for _, value := range []string{"0.0.0.0/0", "::/0", "invalid"} {
		t.Setenv("TRUSTED_PROXY_CIDRS", value)
		if _, err := Load(); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	t.Setenv("APP_ENV", "staging")
	if _, err := Load(); err == nil {
		t.Fatal("accepted unknown environment")
	}
}
