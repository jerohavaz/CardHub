package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	db "cardwise/backend/internal/database/generated"
	"cardwise/backend/internal/identity/service"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ChallengeRepository struct {
	adapter
}

func challenge(
	c db.AuthChallenge,
	err error,
) (service.AuthChallenge, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return service.AuthChallenge{}, service.ErrInvalidChallenge
	}
	if err != nil {
		return service.AuthChallenge{}, err
	}

	return service.AuthChallenge{
		ID:                   c.ID,
		Email:                c.Email,
		Purpose:              service.ChallengePurpose(c.Purpose),
		EmailChangeRequestID: c.EmailChangeRequestID,
		CodeMAC:              c.CodeMAC,
		FailedAttempts:       int(c.FailedAttempts),
		ExpiresAt:            c.ExpiresAt,
		ConsumedAt:           c.ConsumedAt,
		InvalidatedAt:        c.InvalidatedAt,
		CreatedAt:            c.CreatedAt,
	}, nil
}

// LockEmails acquires email locks in sorted order before row locks,
// including email addresses that do not yet have an account.
func (r *ChallengeRepository) LockEmails(
	ctx context.Context,
	emails ...string,
) error {
	if err := r.requireTx(); err != nil {
		return err
	}

	keys := make([]string, 0, len(emails))

	for _, email := range emails {
		keys = append(keys, strings.ToLower(strings.TrimSpace(email)))
	}

	sort.Strings(keys)

	for i, key := range keys {
		if i > 0 && key == keys[i-1] {
			continue
		}

		if err := r.q.LockAuthEmail(ctx, key); err != nil {
			return fmt.Errorf("lock authentication email: %w", err)
		}
	}

	return nil
}

func (r *ChallengeRepository) Create(
	ctx context.Context,
	c service.AuthChallenge,
) (service.AuthChallenge, error) {
	if err := r.requireTx(); err != nil {
		return service.AuthChallenge{}, err
	}

	v, err := r.q.CreateAuthChallenge(
		ctx,
		db.CreateAuthChallengeParams{
			ID:                   c.ID,
			Email:                c.Email,
			Purpose:              string(c.Purpose),
			EmailChangeRequestID: c.EmailChangeRequestID,
			CodeMAC:              c.CodeMAC,
			ExpiresAt:            c.ExpiresAt,
		},
	)

	if uniqueViolation(err) != "" {
		return service.AuthChallenge{}, service.ErrConflict
	}

	return challenge(v, err)
}

func (r *ChallengeRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (service.AuthChallenge, error) {
	return challenge(r.q.GetAuthChallenge(ctx, id))
}

func (r *ChallengeRepository) GetByIDForUpdate(
	ctx context.Context,
	id uuid.UUID,
) (service.AuthChallenge, error) {
	if err := r.requireTx(); err != nil {
		return service.AuthChallenge{}, err
	}

	return challenge(r.q.LockAuthChallenge(ctx, id))
}

func (r *ChallengeRepository) CountRecent(
	ctx context.Context,
	email string,
	since time.Time,
) (int64, error) {
	return r.q.CountRecentChallenges(
		ctx,
		db.CountRecentChallengesParams{
			Email: email,
			Since: since,
		},
	)
}

// CountRecentGlobalLocked serializes global OTP budget checks
// until the surrounding transaction commits or rolls back.
//
// The lock and count must execute as separate statements so
// READ COMMITTED observes challenges created by the previous
// lock holder.
func (r *ChallengeRepository) CountRecentGlobalLocked(
	ctx context.Context,
	window time.Duration,
) (int64, error) {
	if err := r.requireTx(); err != nil {
		return 0, err
	}

	if err := r.q.LockGlobalOTPIssuance(ctx); err != nil {
		return 0, fmt.Errorf("lock global OTP issuance: %w", err)
	}

	return r.q.CountRecentGlobalChallenges(
		ctx,
		int64(window/time.Second),
	)
}

func (r *ChallengeRepository) CountRecentFailedAttempts(
	ctx context.Context,
	email string,
	since time.Time,
) (int64, error) {
	return r.q.CountRecentFailedAttempts(
		ctx,
		db.CountRecentFailedAttemptsParams{
			Email: email,
			Since: since,
		},
	)
}

func (r *ChallengeRepository) LastRequestedAt(
	ctx context.Context,
	email string,
	purpose service.ChallengePurpose,
) (*time.Time, error) {
	t, err := r.q.LastChallengeCreatedAt(
		ctx,
		db.LastChallengeCreatedAtParams{
			Email:   email,
			Purpose: string(purpose),
		},
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &t, nil
}

func (r *ChallengeRepository) InvalidatePendingSignIn(
	ctx context.Context,
	email string,
) error {
	if err := r.requireTx(); err != nil {
		return err
	}

	return r.q.InvalidatePendingSignIn(ctx, email)
}

func (r *ChallengeRepository) InvalidatePendingEmailChange(
	ctx context.Context,
	requestID uuid.UUID,
	purpose service.ChallengePurpose,
) error {
	if err := r.requireTx(); err != nil {
		return err
	}

	return r.q.InvalidatePendingEmailChange(
		ctx,
		db.InvalidatePendingEmailChangeParams{
			RequestID: requestID,
			Purpose:   string(purpose),
		},
	)
}

func (r *ChallengeRepository) Invalidate(
	ctx context.Context,
	id uuid.UUID,
) error {
	return r.q.InvalidateChallenge(ctx, id)
}

func (r *ChallengeRepository) RecordFailure(
	ctx context.Context,
	id uuid.UUID,
	maxAttempts int,
) error {
	if err := r.requireTx(); err != nil {
		return err
	}

	n, err := r.q.RecordChallengeFailure(
		ctx,
		db.RecordChallengeFailureParams{
			ID:          id,
			MaxAttempts: int32(maxAttempts),
		},
	)

	return guarded(n, err, service.ErrInvalidChallenge)
}

func (r *ChallengeRepository) Consume(
	ctx context.Context,
	id uuid.UUID,
	maxAttempts int,
) error {
	if err := r.requireTx(); err != nil {
		return err
	}

	n, err := r.q.ConsumeChallenge(
		ctx,
		db.ConsumeChallengeParams{
			ID:          id,
			MaxAttempts: int32(maxAttempts),
		},
	)

	return guarded(n, err, service.ErrInvalidChallenge)
}

var _ service.ChallengeRepository = (*ChallengeRepository)(nil)
