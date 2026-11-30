package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"cardhub/backend/identity/internal/service"
	"github.com/jackc/pgx/v5"
)

type ChallengeRepository struct{ db DBTX }

func NewChallengeRepository(db DBTX) *ChallengeRepository { return &ChallengeRepository{db: db} }

const challengeColumns = `id::text, email, purpose, email_change_request_id::text, code_mac, failed_attempts, expires_at, consumed_at, invalidated_at, created_at`

func scanChallenge(row pgx.Row) (service.AuthChallenge, error) {
	var c service.AuthChallenge
	var purpose string
	err := row.Scan(&c.ID, &c.Email, &purpose, &c.EmailChangeRequestID, &c.CodeMAC, &c.FailedAttempts, &c.ExpiresAt, &c.ConsumedAt, &c.InvalidatedAt, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.AuthChallenge{}, service.ErrInvalidChallenge
	}
	if err != nil {
		return service.AuthChallenge{}, err
	}
	c.Purpose = service.ChallengePurpose(purpose)
	return c, nil
}

// LockEmails serializes rate-limit checks and challenge replacement for an email,
// including addresses that have no user account yet. Acquire before row locks.
// A stable ordering permits locking both old and new addresses during email change.
func (r *ChallengeRepository) LockEmails(ctx context.Context, emails ...string) error {
	if err := requireTx(r.db); err != nil {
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
		if _, err := r.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('cardwise:auth:' || $1::text, 0))`, key); err != nil {
			return fmt.Errorf("lock authentication email: %w", err)
		}
	}
	return nil
}

func (r *ChallengeRepository) Create(ctx context.Context, c service.AuthChallenge) (service.AuthChallenge, error) {
	if err := requireTx(r.db); err != nil {
		return service.AuthChallenge{}, err
	}
	result, err := scanChallenge(r.db.QueryRow(ctx, `INSERT INTO auth_challenges (id, email, purpose, email_change_request_id, code_mac, expires_at)
 VALUES ($1::uuid, lower($2), $3, $4::uuid, $5, $6) RETURNING `+challengeColumns,
		c.ID, c.Email, string(c.Purpose), c.EmailChangeRequestID, c.CodeMAC, c.ExpiresAt))
	if uniqueViolation(err) != "" {
		return service.AuthChallenge{}, service.ErrConflict
	}
	if err != nil {
		return service.AuthChallenge{}, fmt.Errorf("create auth challenge: %w", err)
	}
	return result, nil
}

func (r *ChallengeRepository) GetByID(ctx context.Context, id string) (service.AuthChallenge, error) {
	c, err := scanChallenge(r.db.QueryRow(ctx, `SELECT `+challengeColumns+` FROM auth_challenges WHERE id = $1::uuid`, id))
	if err != nil {
		return service.AuthChallenge{}, fmt.Errorf("get challenge: %w", err)
	}
	return c, nil
}

func (r *ChallengeRepository) GetByIDForUpdate(ctx context.Context, id string) (service.AuthChallenge, error) {
	if err := requireTx(r.db); err != nil {
		return service.AuthChallenge{}, err
	}
	c, err := scanChallenge(r.db.QueryRow(ctx, `SELECT `+challengeColumns+` FROM auth_challenges WHERE id = $1::uuid FOR UPDATE`, id))
	if err != nil {
		return service.AuthChallenge{}, fmt.Errorf("lock challenge: %w", err)
	}
	return c, nil
}

func (r *ChallengeRepository) CountRecent(ctx context.Context, email string, since time.Time) (int64, error) {
	var count int64
	err := r.db.QueryRow(ctx, `SELECT count(*) FROM auth_challenges WHERE lower(email) = lower($1) AND created_at >= $2`, email, since).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count recent challenges: %w", err)
	}
	return count, nil
}

// Counts failed attempts on challenges CREATED during the window, not the exact
// time of each attempt. Include an extra OTP lifetime in the window if desired.
func (r *ChallengeRepository) CountRecentFailedAttempts(ctx context.Context, email string, since time.Time) (int64, error) {
	var count int64
	err := r.db.QueryRow(ctx, `SELECT COALESCE(sum(failed_attempts), 0) FROM auth_challenges WHERE lower(email) = lower($1) AND created_at >= $2`, email, since).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count recent failed attempts: %w", err)
	}
	return count, nil
}

func (r *ChallengeRepository) LastRequestedAt(ctx context.Context, email string, purpose service.ChallengePurpose) (*time.Time, error) {
	var last *time.Time
	err := r.db.QueryRow(ctx, `SELECT max(created_at) FROM auth_challenges WHERE lower(email) = lower($1) AND purpose = $2`, email, string(purpose)).Scan(&last)
	if err != nil {
		return nil, fmt.Errorf("get last challenge time: %w", err)
	}
	return last, nil
}

func (r *ChallengeRepository) InvalidatePendingSignIn(ctx context.Context, email string) error {
	if err := requireTx(r.db); err != nil {
		return err
	}
	_, err := r.db.Exec(ctx, `UPDATE auth_challenges SET invalidated_at = NOW() WHERE lower(email) = lower($1) AND purpose = 'sign_in' AND consumed_at IS NULL AND invalidated_at IS NULL`, email)
	if err != nil {
		return fmt.Errorf("invalidate previous sign-in challenges: %w", err)
	}
	return nil
}

func (r *ChallengeRepository) InvalidatePendingEmailChange(ctx context.Context, requestID string, purpose service.ChallengePurpose) error {
	if err := requireTx(r.db); err != nil {
		return err
	}
	_, err := r.db.Exec(ctx, `UPDATE auth_challenges SET invalidated_at = NOW() WHERE email_change_request_id = $1::uuid AND purpose = $2 AND consumed_at IS NULL AND invalidated_at IS NULL`, requestID, string(purpose))
	if err != nil {
		return fmt.Errorf("invalidate previous email change challenges: %w", err)
	}
	return nil
}

// Invalidate is idempotent and can be called outside a transaction after a send failure.
func (r *ChallengeRepository) Invalidate(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `UPDATE auth_challenges SET invalidated_at = NOW() WHERE id = $1::uuid AND consumed_at IS NULL AND invalidated_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("invalidate challenge: %w", err)
	}
	return nil
}

func (r *ChallengeRepository) RecordFailure(ctx context.Context, id string, maxAttempts int) error {
	if err := requireTx(r.db); err != nil {
		return err
	}
	tag, err := r.db.Exec(ctx, `UPDATE auth_challenges SET failed_attempts = failed_attempts + 1
 WHERE id = $1::uuid AND consumed_at IS NULL AND invalidated_at IS NULL AND expires_at > clock_timestamp() AND failed_attempts < $2`, id, maxAttempts)
	if err != nil {
		return fmt.Errorf("record failed OTP attempt: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return service.ErrInvalidChallenge
	}
	return nil
}

// Consume guards the state transition. The caller must already have validated
// the challenge purpose, bindings and HMAC while holding its row lock.
func (r *ChallengeRepository) Consume(ctx context.Context, id string, maxAttempts int) error {
	if err := requireTx(r.db); err != nil {
		return err
	}
	tag, err := r.db.Exec(ctx, `UPDATE auth_challenges SET consumed_at = clock_timestamp()
 WHERE id = $1::uuid AND consumed_at IS NULL AND invalidated_at IS NULL AND expires_at > clock_timestamp() AND failed_attempts < $2`, id, maxAttempts)
	if err != nil {
		return fmt.Errorf("consume challenge: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return service.ErrInvalidChallenge
	}
	return nil
}

var _ service.ChallengeRepository = (*ChallengeRepository)(nil)
