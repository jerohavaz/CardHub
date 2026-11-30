package mailer

import (
	"context"
	"net/mail"
	"strings"
)

// Sender is the delivery contract implemented by SMTP and development mailers.
// Authentication services can depend on this interface rather than a transport.
type Sender interface {
	SendSignInCode(ctx context.Context, recipient, code string, expiresInMinutes int) error
	SendEmailChangeAuthorizationCode(
		ctx context.Context,
		recipient, code string,
		expiresInMinutes int,
	) error
	SendNewEmailVerificationCode(
		ctx context.Context,
		recipient, code string,
		expiresInMinutes int,
	) error
	SendEmailChanged(ctx context.Context, previousEmail string) error
}

// validMailbox accepts a single bare email address, not a display name or list.
func validMailbox(value string) bool {
	if strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}
