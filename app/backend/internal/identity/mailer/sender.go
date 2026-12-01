package mailer

import (
	"net/mail"
	"strings"

	"cardwise/backend/internal/identity/service"
)

// Sender is the delivery contract used by the identity service.
type Sender = service.Sender

// validMailbox accepts a single bare email address, not a display name or list.
func validMailbox(value string) bool {
	if strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}
