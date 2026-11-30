package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"
)

var (
	ErrNotFound               = errors.New("user not found")
	ErrInvalidEmail           = errors.New("invalid email")
	ErrInvalidUsername        = errors.New("invalid username")
	ErrInvalidID              = errors.New("invalid ID")
	ErrAccountDisabled        = errors.New("account disabled")
	ErrInvalidSession         = errors.New("invalid or expired session")
	ErrRateLimited            = errors.New("authentication rate limit exceeded")
	ErrMailUnavailable        = errors.New("email delivery unavailable")
	ErrUsernameAlreadyClaimed = errors.New("username already claimed")
)

// Mailer is a consumer-owned interface. Both SMTP and development mailers satisfy it.
type Mailer interface {
	SendSignInCode(context.Context, string, string, int) error
	SendEmailChangeAuthorizationCode(context.Context, string, string, int) error
	SendNewEmailVerificationCode(context.Context, string, string, int) error
	SendEmailChanged(context.Context, string) error
}

// TokenSigner is implemented by the existing token.Signer.
type TokenSigner interface {
	Issue(userID string) (string, error)
}

type AuthTokens struct {
	AccessToken  string
	RefreshToken string
}

type AuthResult struct {
	AuthTokens
	OnboardingRequired bool
}

type Challenge struct {
	ChallengeID string
	ExpiresIn   int32 // seconds
	ResendAfter int32 // seconds
}

type EmailChangeChallenge struct {
	EmailChangeRequestID string
	Challenge
}

type Config struct {
	OTPSecret           []byte
	OTPTTL              time.Duration
	ResendCooldown      time.Duration
	MaxAttempts         int
	RateWindow          time.Duration
	MaxRequestsPerEmail int64
	MaxFailuresPerEmail int64
	EmailChangeTTL      time.Duration
	RefreshTTL          time.Duration
}

func DefaultConfig(secret []byte, refreshTTL time.Duration) Config {
	return Config{
		OTPSecret:           secret,
		OTPTTL:              10 * time.Minute,
		ResendCooldown:      time.Minute,
		MaxAttempts:         5,
		RateWindow:          time.Hour,
		MaxRequestsPerEmail: 5,
		MaxFailuresPerEmail: 15,
		EmailChangeTTL:      30 * time.Minute,
		RefreshTTL:          refreshTTL,
	}
}

func (c Config) Validate() error {
	switch {
	case len(c.OTPSecret) < 32:
		return errors.New("OTP secret must contain at least 32 random bytes")
	case c.OTPTTL < time.Minute || c.OTPTTL > 15*time.Minute || c.OTPTTL%time.Minute != 0:
		return errors.New("OTP TTL must be whole minutes between 1 and 15")
	case c.ResendCooldown < time.Second || c.ResendCooldown >= c.OTPTTL || c.ResendCooldown%time.Second != 0:
		return errors.New("resend cooldown must be positive whole seconds below OTP TTL")
	case c.MaxAttempts < 1 || c.MaxAttempts > 10:
		return errors.New("max OTP attempts must be between 1 and 10")
	case c.RateWindow < c.OTPTTL || c.RateWindow > 24*time.Hour || c.MaxRequestsPerEmail < 1 || c.MaxFailuresPerEmail < int64(c.MaxAttempts):
		return errors.New("invalid authentication rate limits")
	case c.EmailChangeTTL < 2*c.OTPTTL || c.EmailChangeTTL > time.Hour:
		return errors.New("email change TTL must allow both OTP steps and be at most one hour")
	case c.RefreshTTL <= 0:
		return errors.New("refresh TTL must be positive")
	}
	return nil
}

type Service struct {
	repos  Repositories
	tx     TransactionManager
	mailer Mailer
	signer TokenSigner
	cfg    Config
	log    *zap.Logger
	now    func() time.Time
}

func New(
	repos Repositories,
	tx TransactionManager,
	sender Mailer,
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
