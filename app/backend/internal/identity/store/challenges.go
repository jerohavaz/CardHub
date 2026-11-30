package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"cardhub/backend/internal/database"
	db "cardhub/backend/internal/database/generated"
	"cardhub/backend/internal/identity/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ChallengeRepository struct{ adapter }

func challenge(c db.AuthChallenge, err error) (service.AuthChallenge, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return service.AuthChallenge{}, service.ErrInvalidChallenge
	}
	if err != nil {
		return service.AuthChallenge{}, err
	}
	return service.AuthChallenge{ID: c.ID.String(), Email: c.Email, Purpose: service.ChallengePurpose(c.Purpose), EmailChangeRequestID: database.UUIDPtr(c.EmailChangeRequestID), CodeMAC: c.CodeMAC, FailedAttempts: int(c.FailedAttempts), ExpiresAt: c.ExpiresAt.Time, ConsumedAt: database.TimePtr(c.ConsumedAt), InvalidatedAt: database.TimePtr(c.InvalidatedAt), CreatedAt: c.CreatedAt.Time}, nil
}

// Acquire in sorted order before row locks, including emails without accounts.
func (r *ChallengeRepository) LockEmails(ctx context.Context, emails ...string) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	keys := make([]string, 0, len(emails))
	for _, e := range emails {
		keys = append(keys, strings.ToLower(strings.TrimSpace(e)))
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
func (r *ChallengeRepository) Create(ctx context.Context, c service.AuthChallenge) (service.AuthChallenge, error) {
	if err := r.requireTx(); err != nil {
		return service.AuthChallenge{}, err
	}
	id, err := database.UUID(c.ID)
	if err != nil {
		return service.AuthChallenge{}, service.ErrInvalidID
	}
	var request pgtype.UUID
	if c.EmailChangeRequestID != nil {
		request, err = database.UUID(*c.EmailChangeRequestID)
		if err != nil {
			return service.AuthChallenge{}, service.ErrInvalidID
		}
	}
	v, err := r.q.CreateAuthChallenge(ctx, db.CreateAuthChallengeParams{ID: id, Email: c.Email, Purpose: string(c.Purpose), EmailChangeRequestID: request, CodeMAC: c.CodeMAC, ExpiresAt: database.Timestamp(c.ExpiresAt)})
	if uniqueViolation(err) != "" {
		return service.AuthChallenge{}, service.ErrConflict
	}
	return challenge(v, err)
}
func (r *ChallengeRepository) GetByID(ctx context.Context, id string) (service.AuthChallenge, error) {
	v, err := database.UUID(id)
	if err != nil {
		return service.AuthChallenge{}, service.ErrInvalidID
	}
	return challenge(r.q.GetAuthChallenge(ctx, v))
}
func (r *ChallengeRepository) GetByIDForUpdate(ctx context.Context, id string) (service.AuthChallenge, error) {
	if err := r.requireTx(); err != nil {
		return service.AuthChallenge{}, err
	}
	v, err := database.UUID(id)
	if err != nil {
		return service.AuthChallenge{}, service.ErrInvalidID
	}
	return challenge(r.q.LockAuthChallenge(ctx, v))
}
func (r *ChallengeRepository) CountRecent(ctx context.Context, email string, since time.Time) (int64, error) {
	return r.q.CountRecentChallenges(ctx, db.CountRecentChallengesParams{Email: email, Since: database.Timestamp(since)})
}
func (r *ChallengeRepository) CountRecentFailedAttempts(ctx context.Context, email string, since time.Time) (int64, error) {
	return r.q.CountRecentFailedAttempts(ctx, db.CountRecentFailedAttemptsParams{Email: email, Since: database.Timestamp(since)})
}
func (r *ChallengeRepository) LastRequestedAt(ctx context.Context, email string, purpose service.ChallengePurpose) (*time.Time, error) {
	t, err := r.q.LastChallengeCreatedAt(ctx, db.LastChallengeCreatedAtParams{Email: email, Purpose: string(purpose)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return database.TimePtr(t), nil
}
func (r *ChallengeRepository) InvalidatePendingSignIn(ctx context.Context, email string) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	return r.q.InvalidatePendingSignIn(ctx, email)
}
func (r *ChallengeRepository) InvalidatePendingEmailChange(ctx context.Context, requestID string, purpose service.ChallengePurpose) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	v, err := database.UUID(requestID)
	if err != nil {
		return service.ErrInvalidID
	}
	return r.q.InvalidatePendingEmailChange(ctx, db.InvalidatePendingEmailChangeParams{RequestID: v, Purpose: string(purpose)})
}
func (r *ChallengeRepository) Invalidate(ctx context.Context, id string) error {
	v, err := database.UUID(id)
	if err != nil {
		return service.ErrInvalidID
	}
	return r.q.InvalidateChallenge(ctx, v)
}
func (r *ChallengeRepository) RecordFailure(ctx context.Context, id string, maxAttempts int) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	v, err := database.UUID(id)
	if err != nil {
		return service.ErrInvalidID
	}
	n, err := r.q.RecordChallengeFailure(ctx, db.RecordChallengeFailureParams{ID: v, MaxAttempts: int32(maxAttempts)})
	return guarded(n, err, service.ErrInvalidChallenge)
}
func (r *ChallengeRepository) Consume(ctx context.Context, id string, maxAttempts int) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	v, err := database.UUID(id)
	if err != nil {
		return service.ErrInvalidID
	}
	n, err := r.q.ConsumeChallenge(ctx, db.ConsumeChallengeParams{ID: v, MaxAttempts: int32(maxAttempts)})
	return guarded(n, err, service.ErrInvalidChallenge)
}

var _ service.ChallengeRepository = (*ChallengeRepository)(nil)

// CountRecentGlobalLocked reserves the global admission lock until the caller's
// transaction commits. All challenge issuers acquire email locks first; this
// two-int advisory lock has a distinct namespace from the per-email bigint keys.
// Failed SMTP sends still count, since the provider may have accepted the email.
func (r *ChallengeRepository) CountRecentGlobalLocked(ctx context.Context, window time.Duration) (int64, error) {
	if err := r.requireTx(); err != nil {
		return 0, err
	}
	if _, err := r.conn.Exec(ctx, "SELECT pg_advisory_xact_lock(1128354372, 1)"); err != nil {
		return 0, err
	}
	// Use a separate statement after acquiring the lock: READ COMMITTED then
	// sees challenges committed by the preceding lock holder.
	var count int64
	err := r.conn.QueryRow(ctx, "SELECT count(*) FROM auth_challenges WHERE created_at >= clock_timestamp() - ($1::bigint * interval '1 second')", int64(window/time.Second)).Scan(&count)
	return count, err
}
