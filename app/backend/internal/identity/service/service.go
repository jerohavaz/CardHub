package service

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"cardhub/backend/internal/identity/mailer"

	"go.uber.org/zap"
)

// TokenSigner is implemented by the existing token.Signer.
type TokenSigner interface {
	Issue(userID string) (string, error)
}

type Service struct {
	repos  Repositories
	tx     TransactionManager
	mailer mailer.Sender
	signer TokenSigner
	cfg    Config
	log    *zap.Logger
	now    func() time.Time
}

func New(
	repos Repositories,
	tx TransactionManager,
	sender mailer.Sender,
	signer TokenSigner,
	cfg Config,
	logger *zap.Logger,
) (*Service, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid identity configuration: %w", err)
	}
	if repos.Users == nil || repos.Sessions == nil || repos.Challenges == nil || repos.EmailChanges == nil || tx == nil || sender == nil || signer == nil || logger == nil {
		return nil, errors.New("identity service dependencies are required")
	}
	// Copy secret to avoid accidental mutation by the caller.
	cfg.OTPSecret = append([]byte(nil), cfg.OTPSecret...)
	return &Service{
		repos:  repos,
		tx:     tx,
		mailer: sender,
		signer: signer,
		cfg:    cfg,
		log:    logger.Named("identity.service"),
		now:    func() time.Time { return time.Now().UTC() },
	}, nil
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func validID(id string) bool { return uuidPattern.MatchString(id) }
