package service

import (
	"context"
	"net/mail"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// RequestAuthChallenge deliberately does not look up the user. Registration and
// sign-in have identical behavior before proof of email ownership.
func (s *Service) RequestAuthChallenge(ctx context.Context, email string) (Challenge, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return Challenge{}, err
	}
	var challenge AuthChallenge
	var code string
	err = s.tx.WithinTx(ctx, func(r Repositories) error {
		if err := r.Challenges.LockEmails(ctx, email); err != nil {
			return err
		}
		now := s.now()
		if err := s.checkRequestLimit(ctx, r.Challenges, email, PurposeSignIn, now); err != nil {
			return err
		}
		if err := r.Challenges.InvalidatePendingSignIn(ctx, email); err != nil {
			return err
		}
		var err error
		challenge, code, err = s.createChallenge(ctx, r.Challenges, email, PurposeSignIn, nil, now)
		return err
	})
	if err != nil {
		return Challenge{}, err
	}
	if err := s.deliver(ctx, challenge, code); err != nil {
		return Challenge{}, err
	}
	return s.challengeResponse(challenge), nil
}

func (s *Service) VerifyAuthChallenge(
	ctx context.Context,
	challengeID uuid.UUID,
	code string,
) (AuthResult, error) {
	if challengeID == uuid.Nil || !codePattern.MatchString(code) {
		return AuthResult{}, ErrInvalidChallenge
	}
	// Read only to identify the advisory lock. Re-read under row lock before use.
	initial, err := s.repos.Challenges.GetByID(ctx, challengeID)
	if err != nil {
		return AuthResult{}, err
	}
	if initial.Purpose != PurposeSignIn || initial.EmailChangeRequestID != nil {
		return AuthResult{}, ErrInvalidChallenge
	}
	var result AuthResult
	var rejected error
	err = s.tx.WithinTx(ctx, func(r Repositories) error {
		if err := r.Challenges.LockEmails(ctx, initial.Email); err != nil {
			return err
		}
		c, err := r.Challenges.GetByIDForUpdate(ctx, challengeID)
		if err != nil {
			return err
		}
		if c.Email != initial.Email || c.Purpose != PurposeSignIn || c.EmailChangeRequestID != nil {
			return ErrInvalidChallenge
		}
		rejected, err = s.verifyCode(ctx, r.Challenges, c, code, s.now())
		if err != nil || rejected != nil {
			return err
		} // commit incorrect-code counter
		if err := r.Challenges.Consume(ctx, c.ID, s.cfg.MaxAttempts); err != nil {
			return err
		}
		user, err := r.Users.GetOrCreateVerified(ctx, c.Email)
		if err != nil {
			return err
		}
		if !user.IsActive {
			rejected = ErrAccountDisabled
			return nil
		}
		tokens, err := s.issueSession(ctx, r.Sessions, user.ID)
		if err != nil {
			return err
		}
		result = AuthResult{AuthTokens: tokens, OnboardingRequired: user.RequiresOnboarding()}
		return nil
	})
	if err != nil {
		return AuthResult{}, err
	}
	if rejected != nil {
		return AuthResult{}, rejected
	}
	return result, nil
}

var codePattern = regexp.MustCompile(`^[0-9]{6}$`)

func normalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	if len(email) > 254 || strings.ContainsAny(email, "\r\n") {
		return "", ErrInvalidEmail
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}
