package mailer

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestDevelopmentMailerCodes(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	var sender Sender = NewDevelopmentMailer(zap.New(core))
	cases := []struct {
		purpose CodePurpose
		send    func(context.Context, string, string, int) error
	}{
		{SignIn, sender.SendSignInCode},
		{AuthorizeEmailChange, sender.SendEmailChangeAuthorizationCode},
		{VerifyNewEmail, sender.SendNewEmailVerificationCode},
	}
	for _, tc := range cases {
		t.Run(string(tc.purpose), func(t *testing.T) {
			logs.TakeAll()
			if err := tc.send(context.Background(), "user@example.com", "004281", 10); err != nil {
				t.Fatal(err)
			}
			entries := logs.TakeAll()
			if len(entries) != 1 {
				t.Fatalf("expected one log, got %d", len(entries))
			}
			fields := entries[0].ContextMap()
			if fields["code"] != "004281" || fields["purpose"] != string(tc.purpose) || fields["recipient"] != "user@example.com" || fields["expires_in_minutes"] != int64(10) {
				t.Fatalf("unexpected log fields: %v", fields)
			}
		})
	}
	if err := sender.SendEmailChanged(context.Background(), "old@example.com"); err != nil {
		t.Fatal(err)
	}
	entries := logs.TakeAll()
	if len(entries) != 1 {
		t.Fatal("expected change notification")
	}
	fields := entries[0].ContextMap()
	if fields["purpose"] != "email_changed" {
		t.Fatal("wrong purpose")
	}
	if _, ok := fields["code"]; ok {
		t.Fatal("notification must not contain a code")
	}
}

func TestDevelopmentMailerRejectsInvalidInput(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	m := NewDevelopmentMailer(zap.New(core))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.SendSignInCode(ctx, "user@example.com", "004281", 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	for _, input := range []struct {
		recipient, code string
		expiry          int
	}{
		{"invalid", "004281", 10}, {"user@example.com", "123", 10}, {"user@example.com", "004281", 0},
	} {
		if err := m.SendSignInCode(context.Background(), input.recipient, input.code, input.expiry); err == nil {
			t.Fatal("expected validation error")
		}
	}
	if logs.Len() != 0 {
		t.Fatal("invalid or canceled requests must not log codes")
	}
}
