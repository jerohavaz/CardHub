package mailer

import (
	"context"
	"fmt"

	"go.uber.org/zap"
)

// DevelopmentMailer prints authentication codes instead of sending email.
// Never use it with real accounts or production logs: OTPs are credentials.
type DevelopmentMailer struct {
	logger *zap.Logger
}

var _ Sender = (*DevelopmentMailer)(nil)

// NewDevelopmentMailer is intended for local development and tests only.
func NewDevelopmentMailer(logger *zap.Logger) *DevelopmentMailer {
	return &DevelopmentMailer{
		logger: logger.Named("mailer").With(
			zap.String("transport", "development"),
		),
	}
}

func (m *DevelopmentMailer) SendSignInCode(
	ctx context.Context,
	recipient, code string,
	expiresInMinutes int,
) error {
	return m.logCode(ctx, recipient, SignIn, code, expiresInMinutes)
}

func (m *DevelopmentMailer) SendEmailChangeAuthorizationCode(
	ctx context.Context,
	recipient, code string,
	expiresInMinutes int,
) error {
	return m.logCode(ctx, recipient, AuthorizeEmailChange, code, expiresInMinutes)
}

func (m *DevelopmentMailer) SendNewEmailVerificationCode(
	ctx context.Context,
	recipient, code string,
	expiresInMinutes int,
) error {
	return m.logCode(ctx, recipient, VerifyNewEmail, code, expiresInMinutes)
}

func (m *DevelopmentMailer) SendEmailChanged(
	ctx context.Context,
	previousEmail string,
) error {
	if err := validateDevelopmentRecipient(ctx, previousEmail); err != nil {
		return err
	}

	body, err := RenderEmailChanged()
	if err != nil {
		return fmt.Errorf("render email change notification: %w", err)
	}
	m.logger.Info("email simulated",
		zap.String("purpose", "email_changed"),
		zap.String("recipient", previousEmail),
		zap.String("subject", body.Subject),
	)

	return nil
}

func (m *DevelopmentMailer) logCode(
	ctx context.Context,
	recipient string,
	purpose CodePurpose,
	code string,
	expiresInMinutes int,
) error {
	if err := validateDevelopmentRecipient(ctx, recipient); err != nil {
		return err
	}

	body, err := RenderCode(purpose, code, expiresInMinutes)
	if err != nil {
		return fmt.Errorf("render authentication email: %w", err)
	}

	m.logger.Info("email simulated",
		zap.String("purpose", string(purpose)),
		zap.String("recipient", recipient),
		zap.String("subject", body.Subject),
		zap.String("code", code),
		zap.Int("expires_in_minutes", expiresInMinutes),
	)

	return nil
}

func validateDevelopmentRecipient(ctx context.Context, recipient string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validMailbox(recipient) {
		return fmt.Errorf("invalid recipient email address")
	}
	return nil
}
