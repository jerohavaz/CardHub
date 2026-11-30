package mailer

import "time"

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
