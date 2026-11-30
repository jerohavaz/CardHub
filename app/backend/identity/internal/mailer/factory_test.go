package mailer

import (
	"testing"

	"cardhub/backend/foundation/config"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestNewSenderDevelopment(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	// Even invalid SMTP settings are ignored in development.
	sender, err := NewSender(config.DEVELOPMENT, SMTPConfig{Port: -1}, zap.New(core))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sender.(*DevelopmentMailer); !ok {
		t.Fatal("expected development mailer")
	}
	if logs.Len() != 1 {
		t.Fatal("expected development warning")
	}
	if _, err := NewSender(config.DEVELOPMENT, SMTPConfig{}, nil); err == nil {
		t.Fatal("expected error for missing logger")
	}
}

func TestNewSenderProduction(t *testing.T) {
	cfg := SMTPConfig{
		Host: "smtp.example.com", Port: 465,
		FromAddress: "cardwise@example.com", TLS: TLSImplicit,
		Username: "cardwise@example.com", Password: "test-password",
	}
	core, logs := observer.New(zap.InfoLevel)
	// The constructor validates configuration but does not dial SMTP.
	sender, err := NewSender(config.PROD, cfg, zap.New(core))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sender.(*Mailer); !ok {
		t.Fatal("expected SMTP mailer")
	}
	if logs.Len() != 0 {
		t.Fatal("unexpected production startup logs")
	}
	cfg.TLS = TLSDisabled
	if _, err := NewSender(config.PROD, cfg, nil); err == nil {
		t.Fatal("production must reject plaintext SMTP")
	}
	if _, err := NewSender(config.PROD, SMTPConfig{}, nil); err == nil {
		t.Fatal("production must validate SMTP settings")
	}
}

func TestNewSenderRejectsUnknownEnvironment(t *testing.T) {
	for _, env := range []config.AppEnv{"", "test", "staging", "typo"} {
		if _, err := NewSender(env, SMTPConfig{}, zap.NewNop()); err == nil {
			t.Fatalf("unexpected success for %q", env)
		}
	}
}
