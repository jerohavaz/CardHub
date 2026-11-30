package store

import (
	"context"
	"errors"
	"time"

	"cardhub/backend/internal/database"
	db "cardhub/backend/internal/database/generated"
	"cardhub/backend/internal/identity/service"

	"github.com/jackc/pgx/v5"
)

type SessionRepository struct{ adapter }

func (r *SessionRepository) CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	v, err := database.UUID(userID)
	if err != nil {
		return service.ErrInvalidID
	}
	n, err := r.q.CreateRefreshSession(ctx, db.CreateRefreshSessionParams{UserID: v, TokenHash: tokenHash, ExpiresAt: database.Timestamp(expiresAt)})
	return guarded(n, err, service.ErrInvalidSession)
}
func (r *SessionRepository) RotateSession(ctx context.Context, oldTokenHash, newTokenHash string, expiresAt time.Time) (string, error) {
	id, err := r.q.RotateRefreshSession(ctx, db.RotateRefreshSessionParams{OldTokenHash: oldTokenHash, NewTokenHash: newTokenHash, ExpiresAt: database.Timestamp(expiresAt)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", service.ErrInvalidSession
	}
	if err != nil {
		return "", err
	}
	return id.String(), nil
}
func (r *SessionRepository) RevokeSession(ctx context.Context, tokenHash string) error {
	return r.q.RevokeRefreshSession(ctx, tokenHash)
}
func (r *SessionRepository) RevokeAllSessions(ctx context.Context, userID string) error {
	v, err := database.UUID(userID)
	if err != nil {
		return service.ErrInvalidID
	}
	return r.q.RevokeAllRefreshSessions(ctx, v)
}

var _ service.SessionRepository = (*SessionRepository)(nil)
