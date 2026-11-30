package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
)

const refreshTokenBytes = 32

func (s *Service) issueSession(
	ctx context.Context,
	sessions SessionRepository,
	userID uuid.UUID,
) (AuthTokens, error) {
	access, err := s.signer.Issue(userID)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("issue access token: %w", err)
	}
	refresh, err := generateRefreshToken()
	if err != nil {
		return AuthTokens{}, err
	}
	if err := sessions.CreateSession(
		ctx,
		userID,
		hashRefreshToken(refresh),
		s.now().Add(s.cfg.RefreshTTL),
	); err != nil {
		return AuthTokens{}, err
	}
	return AuthTokens{AccessToken: access, RefreshToken: refresh}, nil
}

func (s *Service) RefreshToken(ctx context.Context, oldRefreshToken string) (AuthTokens, error) {
	if !validRefreshToken(oldRefreshToken) {
		return AuthTokens{}, ErrInvalidSession
	}
	refresh, err := generateRefreshToken()
	if err != nil {
		return AuthTokens{}, err
	}
	var result AuthTokens
	err = s.tx.WithinTx(ctx, func(r Repositories) error {
		userID, err := r.Sessions.RotateSession(
			ctx,
			hashRefreshToken(oldRefreshToken),
			hashRefreshToken(refresh),
			s.now().Add(s.cfg.RefreshTTL),
		)
		if err != nil {
			return err
		}
		access, err := s.signer.Issue(userID)
		if err != nil {
			return fmt.Errorf("issue access token: %w", err)
		}
		result = AuthTokens{AccessToken: access, RefreshToken: refresh}
		return nil
	})
	if err != nil {
		return AuthTokens{}, err
	}
	return result, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if !validRefreshToken(refreshToken) {
		return ErrInvalidSession
	}
	return s.repos.Sessions.RevokeSession(ctx, hashRefreshToken(refreshToken))
}

// userID must come from verified HTTP authentication context.
func (s *Service) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	if userID == uuid.Nil {
		return ErrInvalidID
	}
	return s.tx.WithinTx(ctx, func(r Repositories) error {
		if _, err := r.Users.GetByIDForUpdate(ctx, userID); err != nil {
			return err
		}
		return r.Sessions.RevokeAllSessions(ctx, userID)
	})
}

func generateRefreshToken() (string, error) {
	var b [refreshTokenBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func validRefreshToken(token string) bool {
	if len(token) != base64.RawURLEncoding.EncodedLen(refreshTokenBytes) {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(b) == refreshTokenBytes &&
		base64.RawURLEncoding.EncodeToString(b) == token
}
