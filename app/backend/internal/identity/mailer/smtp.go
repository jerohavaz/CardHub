package mailer

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cardwise/backend/internal/config"

	smtp "github.com/wneessen/go-mail"
)

// Mailer renders and delivers transactional emails. It does not generate,
// persist, or validate authentication challenges.
type Mailer struct {
	client      *smtp.Client
	fromAddress string
	fromName    string
	timeout     time.Duration
}

// New validates configuration without opening a network connection.
func New(cfg config.SMTPConfig) (*Mailer, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, fmt.Errorf("smtp host is required")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return nil, fmt.Errorf("invalid smtp port")
	}
	if !validMailbox(cfg.FromAddress) {
		return nil, fmt.Errorf("invalid sender email address")
	}
	if (cfg.Username == "") != (cfg.Password == "") {
		return nil, fmt.Errorf("smtp username and password must be configured together")
	}
	if cfg.Timeout < 0 {
		return nil, fmt.Errorf("smtp timeout must not be negative")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.FromName == "" {
		cfg.FromName = "Cardwise"
	}
	if strings.ContainsAny(cfg.FromName, "\r\n") {
		return nil, fmt.Errorf("invalid sender name")
	}

	opts := []smtp.Option{
		smtp.WithPort(cfg.Port),
		smtp.WithTimeout(cfg.Timeout),
	}

	switch cfg.TLS {
	case "", config.TLSStartTLS:
		opts = append(opts, smtp.WithTLSPolicy(smtp.TLSMandatory))
	case config.TLSImplicit:
		opts = append(opts, smtp.WithSSL())
	case config.TLSDisabled:
		if cfg.Username != "" {
			return nil, fmt.Errorf("smtp authentication requires TLS")
		}
		opts = append(opts, smtp.WithTLSPolicy(smtp.NoTLS))
	default:
		return nil, fmt.Errorf("unsupported smtp TLS mode")
	}

	if cfg.Username != "" {
		opts = append(opts,
			smtp.WithSMTPAuth(smtp.SMTPAuthAutoDiscover),
			smtp.WithUsername(cfg.Username),
			smtp.WithPassword(cfg.Password),
		)
	}

	client, err := smtp.NewClient(cfg.Host, opts...)
	if err != nil {
		return nil, fmt.Errorf("initialize smtp client: %w", err)
	}
	return &Mailer{
		client:      client,
		fromAddress: cfg.FromAddress,
		fromName:    cfg.FromName,
		timeout:     cfg.Timeout,
	}, nil
}

// SendSignInCode sends the unified registration/login challenge.
func (m *Mailer) SendSignInCode(
	ctx context.Context,
	recipient, code string,
	expiresInMinutes int,
) error {
	return m.sendCode(ctx, recipient, SignIn, code, expiresInMinutes)
}

// SendEmailChangeAuthorizationCode sends a code to the current address.
func (m *Mailer) SendEmailChangeAuthorizationCode(
	ctx context.Context,
	recipient, code string,
	expiresInMinutes int,
) error {
	return m.sendCode(ctx, recipient, AuthorizeEmailChange, code, expiresInMinutes)
}

// SendNewEmailVerificationCode sends a code to the proposed new address.
func (m *Mailer) SendNewEmailVerificationCode(
	ctx context.Context,
	recipient, code string,
	expiresInMinutes int,
) error {
	return m.sendCode(ctx, recipient, VerifyNewEmail, code, expiresInMinutes)
}

// SendEmailChanged sends a security notification to the previous address.
// Call only after the email change has been committed.
func (m *Mailer) SendEmailChanged(ctx context.Context, previousEmail string) error {
	body, err := RenderEmailChanged()
	if err != nil {
		return fmt.Errorf("render email change notification: %w", err)
	}
	return m.send(ctx, previousEmail, body)
}

func (m *Mailer) sendCode(
	ctx context.Context,
	recipient string,
	purpose CodePurpose,
	code string,
	expiresInMinutes int,
) error {
	body, err := RenderCode(purpose, code, expiresInMinutes)
	if err != nil {
		return fmt.Errorf("render authentication email: %w", err)
	}
	return m.send(ctx, recipient, body)
}

func (m *Mailer) send(ctx context.Context, recipient string, body RenderedEmail) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validMailbox(recipient) {
		return fmt.Errorf("invalid recipient email address")
	}
	msg := smtp.NewMsg()
	if err := msg.FromFormat(m.fromName, m.fromAddress); err != nil {
		return fmt.Errorf("set sender: %w", err)
	}
	if err := msg.To(recipient); err != nil {
		return fmt.Errorf("set recipient: %w", err)
	}
	msg.Subject(body.Subject)
	msg.SetBodyString(smtp.TypeTextPlain, body.Text)
	msg.AddAlternativeString(smtp.TypeTextHTML, body.HTML)

	if body.HasLogo {
		if err := msg.EmbedFromEmbedFS(LogoPath, &files,
			smtp.WithFileContentID("<"+LogoContentID+">"),
		); err != nil {
			return fmt.Errorf("embed email logo: %w", err)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	if err := m.client.DialAndSendWithContext(ctx, msg); err != nil {
		return fmt.Errorf("smtp delivery failed: %w", err)
	}
	return nil
}
