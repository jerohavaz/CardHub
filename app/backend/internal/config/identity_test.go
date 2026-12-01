package config

import (
	"reflect"
	"strings"
	"testing"
	"time"

	identityservice "cardwise/backend/internal/identity/service"
)

func TestIdentityDefaults(t *testing.T) {
	baseEnv(t)

	cfg, err := LoadServe()
	if err != nil {
		t.Fatal(err)
	}
	want := identityservice.DefaultConfig(cfg.Identity.OTPSecret)
	if !reflect.DeepEqual(cfg.Identity, want) {
		t.Fatal("loaded identity configuration differs from service defaults")
	}
}

func TestIdentityOverrides(t *testing.T) {
	baseEnv(t)

	for key, value := range map[string]string{
		"AUTH_OTP_TTL":                "5m",
		"AUTH_RESEND_COOLDOWN":        "30s",
		"AUTH_MAX_ATTEMPTS":           "3",
		"AUTH_RATE_WINDOW":            "2h",
		"AUTH_MAX_REQUESTS_PER_EMAIL": "7",
		"AUTH_MAX_REQUESTS_GLOBAL":    "800",
		"AUTH_MAX_FAILURES_PER_EMAIL": "20",
		"AUTH_EMAIL_CHANGE_TTL":       "20m",
		"AUTH_REFRESH_TTL":            "24h",
		"REFRESH_TOKEN_TTL":           "48h",
	} {
		t.Setenv(key, value)
	}

	cfg, err := LoadServe()
	if err != nil {
		t.Fatal(err)
	}
	want := identityservice.Config{
		OTPSecret:           cfg.Identity.OTPSecret,
		OTPTTL:              5 * time.Minute,
		ResendCooldown:      30 * time.Second,
		MaxAttempts:         3,
		RateWindow:          2 * time.Hour,
		MaxRequestsPerEmail: 7,
		MaxRequestsGlobal:   800,
		MaxFailuresPerEmail: 20,
		EmailChangeTTL:      20 * time.Minute,
		RefreshTTL:          24 * time.Hour,
	}
	if !reflect.DeepEqual(cfg.Identity, want) {
		t.Fatal("loaded identity configuration does not match environment overrides")
	}

	t.Setenv("AUTH_REFRESH_TTL", "")
	cfg, err = LoadServe()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Identity.RefreshTTL != 48*time.Hour {
		t.Errorf("legacy refresh TTL = %v, want 48h", cfg.Identity.RefreshTTL)
	}
}

func TestInvalidIdentitySettingsFailServeLoad(t *testing.T) {
	for _, tt := range []struct {
		key, value, errorText string
	}{
		{"AUTH_OTP_TTL", "10 minutes", "AUTH_OTP_TTL"},
		{"AUTH_OTP_TTL", "90s", "OTP TTL"},
		{"AUTH_RESEND_COOLDOWN", "10m", "resend cooldown"},
		{"AUTH_MAX_ATTEMPTS", "11", "max OTP attempts"},
		{"AUTH_RATE_WINDOW", "5m", "authentication rate limits"},
		{"AUTH_MAX_REQUESTS_PER_EMAIL", "0", "authentication rate limits"},
		{"AUTH_MAX_REQUESTS_GLOBAL", "4", "authentication rate limits"},
		{"AUTH_MAX_REQUESTS_GLOBAL", "9223372036854775808", "AUTH_MAX_REQUESTS_GLOBAL"},
		{"AUTH_MAX_FAILURES_PER_EMAIL", "4", "authentication rate limits"},
		{"AUTH_EMAIL_CHANGE_TTL", "15m", "email change TTL"},
		{"AUTH_REFRESH_TTL", "0s", "AUTH_REFRESH_TTL"},
		{"REFRESH_TOKEN_TTL", "bad", "REFRESH_TOKEN_TTL"},
	} {
		t.Run(tt.key+"/"+tt.value, func(t *testing.T) {
			baseEnv(t)
			t.Setenv(tt.key, tt.value)

			if _, err := LoadServe(); err == nil || !strings.Contains(err.Error(), tt.errorText) {
				t.Errorf("LoadServe() error = %v, want %q", err, tt.errorText)
			}
		})
	}
}
