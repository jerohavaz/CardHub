package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cardwise/backend/internal/identity/otp"

	"github.com/google/uuid"
)

// Call under the email advisory lock, before creating a challenge.
func (s *Service) checkRequestLimit(
	ctx context.Context,
	r ChallengeRepository,
	email string,
	purpose ChallengePurpose,
	now time.Time,
) error {
	count, err := r.CountRecent(ctx, email, now.Add(-s.cfg.RateWindow))
	if err != nil {
		return err
	}
	if count >= s.cfg.MaxRequestsPerEmail {
		return ErrRateLimited
	}
	last, err := r.LastRequestedAt(ctx, email, purpose)
	if err != nil {
		return err
	}
	if last != nil && now.Before(last.Add(s.cfg.ResendCooldown)) {
		return ErrRateLimited
	}
	count, err = r.CountRecentGlobalLocked(ctx, s.cfg.RateWindow)
	if err != nil {
		return err
	}
	if count >= s.cfg.MaxRequestsGlobal {
		return ErrRateLimited
	}
	return nil
}

func (s *Service) createChallenge(
	ctx context.Context,
	r ChallengeRepository,
	email string,
	purpose ChallengePurpose,
	requestID *uuid.UUID,
	now time.Time,
) (AuthChallenge, string, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return AuthChallenge{}, "", err
	}
	code, err := otp.Generate()
	if err != nil {
		return AuthChallenge{}, "", err
	}
	challenge, err := r.Create(ctx, AuthChallenge{
		ID:                   id,
		Email:                email,
		Purpose:              purpose,
		EmailChangeRequestID: requestID,
		CodeMAC:              otp.MAC(s.cfg.OTPSecret, id.String(), string(purpose), code),
		ExpiresAt:            now.Add(s.cfg.OTPTTL),
	})
	if err != nil {
		return AuthChallenge{}, "", err
	}
	return challenge, code, nil
}

// verifyCode is called while holding both the email advisory lock and the
// challenge row lock. rejected is a domain error to return AFTER committing;
// err indicates a persistence failure and must roll back the transaction.
func (s *Service) verifyCode(
	ctx context.Context,
	r ChallengeRepository,
	c AuthChallenge,
	code string,
	now time.Time,
) (rejected, err error) {
	if c.ConsumedAt != nil ||
		c.InvalidatedAt != nil ||
		!c.ExpiresAt.After(now) ||
		c.FailedAttempts >= s.cfg.MaxAttempts {
		return ErrInvalidChallenge, nil
	}
	// Counts attempts on challenges created in the window, so include the OTP
	// lifetime to avoid losing recent attempts on an older challenge.
	failed, err := r.CountRecentFailedAttempts(
		ctx,
		c.Email,
		now.Add(-s.cfg.RateWindow-s.cfg.OTPTTL),
	)
	if err != nil {
		return nil, err
	}
	if failed >= s.cfg.MaxFailuresPerEmail {
		return ErrRateLimited, nil
	}
	if !otp.Verify(s.cfg.OTPSecret, c.ID.String(), string(c.Purpose), code, c.CodeMAC) {
		if err := r.RecordFailure(ctx, c.ID, s.cfg.MaxAttempts); err != nil {
			if errors.Is(err, ErrInvalidChallenge) {
				return ErrInvalidChallenge, nil
			}
			return nil, err
		}
		return ErrInvalidChallenge, nil
	}
	return nil, nil
}

func (s *Service) challengeResponse(c AuthChallenge) Challenge {
	remaining := c.ExpiresAt.Sub(s.now())
	seconds := int32(remaining / time.Second)
	if seconds < 0 {
		seconds = 0
	}
	return Challenge{
		ChallengeID: c.ID,
		ExpiresIn:   seconds,
		ResendAfter: int32(s.cfg.ResendCooldown / time.Second),
	}
}

// Delivery occurs after commit: never hold PostgreSQL locks across SMTP I/O.
func (s *Service) deliver(ctx context.Context, c AuthChallenge, code string) error {
	minutes := int(s.cfg.OTPTTL / time.Minute)
	var err error
	switch c.Purpose {
	case PurposeSignIn:
		err = s.mailer.SendSignInCode(ctx, c.Email, code, minutes)
	case PurposeAuthorizeEmailChange:
		err = s.mailer.SendEmailChangeAuthorizationCode(ctx, c.Email, code, minutes)
	case PurposeVerifyNewEmail:
		err = s.mailer.SendNewEmailVerificationCode(ctx, c.Email, code, minutes)
	default:
		return fmt.Errorf("unsupported challenge purpose")
	}
	if err == nil {
		return nil
	}
	// SMTP errors may include addresses or message contents. Do not log them.
	s.log.Warn("authentication email delivery failed")
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if invalidateErr := s.repos.Challenges.Invalidate(cleanup, c.ID); invalidateErr != nil {
		s.log.Error("failed to invalidate undelivered authentication challenge")
	}
	// A send failure can be ambiguous: a server may have accepted the message.
	// Do not automatically retry with the same code.
	return ErrMailUnavailable
}
