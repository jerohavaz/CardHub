package store

import (
	"context"
	"errors"
	"time"

	db "cardwise/backend/internal/database/generated"
	"cardwise/backend/internal/identity/service"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type SessionRepository struct{ adapter }

func (r *SessionRepository) CreateSession(
	ctx context.Context,
	userID uuid.UUID,
	tokenHash string,
	expiresAt time.Time,
) error {
	n, err := r.q.CreateRefreshSession(ctx, db.CreateRefreshSessionParams{
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
	})
	return guarded(n, err, service.ErrInvalidSession)
}

func (r *SessionRepository) RotateSession(
	ctx context.Context,
	oldTokenHash, newTokenHash string,
	expiresAt time.Time,
) (uuid.UUID, error) {
	id, err := r.q.RotateRefreshSession(ctx, db.RotateRefreshSessionParams{
		OldTokenHash: oldTokenHash,
		NewTokenHash: newTokenHash,
		ExpiresAt:    expiresAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, service.ErrInvalidSession
	}
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func (r *SessionRepository) RevokeSession(ctx context.Context, tokenHash string) error {
	return r.q.RevokeRefreshSession(ctx, tokenHash)
}

func (r *SessionRepository) RevokeAllSessions(ctx context.Context, userID uuid.UUID) error {
	return r.q.RevokeAllRefreshSessions(ctx, userID)
}

var _ service.SessionRepository = (*SessionRepository)(nil)
