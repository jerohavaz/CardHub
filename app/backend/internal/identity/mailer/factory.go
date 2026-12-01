package mailer

import (
	"errors"
	"fmt"

	"cardwise/backend/internal/config"

	"go.uber.org/zap"
)

var _ Sender = (*Mailer)(nil)

// NewSender selects delivery using the application environment alone.
// Development never connects to SMTP; production never logs OTPs.
func NewSender(env config.AppEnv, cfg config.SMTPConfig, logger *zap.Logger) (Sender, error) {
	switch env {
	case config.DEVELOPMENT:
		if logger == nil {
			return nil, errors.New("development mailer requires a logger")
		}
		logger.Warn("development mailer enabled; authentication codes will be logged")
		return NewDevelopmentMailer(logger), nil
	case config.PROD:
		if cfg.TLS == config.TLSDisabled {
			return nil, errors.New("production SMTP requires TLS")
		}
		sender, err := New(cfg)
		if err != nil {
			return nil, fmt.Errorf("initialize production mailer: %w", err)
		}
		return sender, nil
	default:
		return nil, fmt.Errorf("unsupported application environment: %q", env)
	}
}
