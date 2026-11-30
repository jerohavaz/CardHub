package postgres

import (
	"context"
	"errors"
	"fmt"

	"cardhub/backend/identity/internal/service"
	"github.com/jackc/pgx/v5"
)

type EmailChangeRepository struct{ db DBTX }

func NewEmailChangeRepository(db DBTX) *EmailChangeRepository { return &EmailChangeRepository{db: db} }

const emailChangeColumns = `id::text, user_id::text, current_email, new_email, authorized_at, completed_at, cancelled_at, expires_at, created_at`

func scanEmailChange(row pgx.Row) (service.EmailChangeRequest, error) {
	var r service.EmailChangeRequest
	err := row.Scan(&r.ID, &r.UserID, &r.CurrentEmail, &r.NewEmail, &r.AuthorizedAt, &r.CompletedAt, &r.CancelledAt, &r.ExpiresAt, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.EmailChangeRequest{}, service.ErrInvalidEmailChange
	}
	if err != nil {
		return service.EmailChangeRequest{}, err
	}
	return r, nil
}

func (r *EmailChangeRepository) Create(ctx context.Context, request service.EmailChangeRequest) (service.EmailChangeRequest, error) {
	if err := requireTx(r.db); err != nil {
		return service.EmailChangeRequest{}, err
	}
	result, err := scanEmailChange(r.db.QueryRow(ctx, `INSERT INTO email_change_requests (user_id, current_email, new_email, expires_at)
 SELECT id, lower($2), lower($3), $4 FROM users WHERE id = $1::uuid AND is_active AND lower(email) = lower($2)
 RETURNING `+emailChangeColumns, request.UserID, request.CurrentEmail, request.NewEmail, request.ExpiresAt))
	if uniqueViolation(err) != "" {
		return service.EmailChangeRequest{}, service.ErrConflict
	}
	if err != nil {
		return service.EmailChangeRequest{}, fmt.Errorf("create email change: %w", err)
	}
	return result, nil
}

func (r *EmailChangeRepository) GetByID(ctx context.Context, id string) (service.EmailChangeRequest, error) {
	result, err := scanEmailChange(r.db.QueryRow(ctx, `SELECT `+emailChangeColumns+` FROM email_change_requests WHERE id = $1::uuid`, id))
	if err != nil {
		return service.EmailChangeRequest{}, fmt.Errorf("get email change: %w", err)
	}
	return result, nil
}

func (r *EmailChangeRepository) GetByIDForUpdate(ctx context.Context, id string) (service.EmailChangeRequest, error) {
	if err := requireTx(r.db); err != nil {
		return service.EmailChangeRequest{}, err
	}
	result, err := scanEmailChange(r.db.QueryRow(ctx, `SELECT `+emailChangeColumns+` FROM email_change_requests WHERE id = $1::uuid FOR UPDATE`, id))
	if err != nil {
		return service.EmailChangeRequest{}, fmt.Errorf("lock email change: %w", err)
	}
	return result, nil
}

// CancelPending includes expired requests because the partial unique index
// does not distinguish expired from live requests.
func (r *EmailChangeRepository) CancelPending(ctx context.Context, userID string) error {
	if err := requireTx(r.db); err != nil {
		return err
	}
	_, err := r.db.Exec(ctx, `UPDATE email_change_requests SET cancelled_at = NOW() WHERE user_id = $1::uuid AND completed_at IS NULL AND cancelled_at IS NULL`, userID)
	if err != nil {
		return fmt.Errorf("cancel pending email changes: %w", err)
	}
	return nil
}

// Authorize and Complete are guarded state transitions, not proof of identity.
// The corresponding OTP must be verified and consumed in the same transaction.
func (r *EmailChangeRepository) Authorize(ctx context.Context, id, userID string) error {
	if err := requireTx(r.db); err != nil {
		return err
	}
	tag, err := r.db.Exec(ctx, `UPDATE email_change_requests SET authorized_at = clock_timestamp()
 WHERE id = $1::uuid AND user_id = $2::uuid AND authorized_at IS NULL AND completed_at IS NULL AND cancelled_at IS NULL AND expires_at > clock_timestamp()`, id, userID)
	if err != nil {
		return fmt.Errorf("authorize email change: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return service.ErrInvalidEmailChange
	}
	return nil
}

func (r *EmailChangeRepository) Complete(ctx context.Context, id, userID string) error {
	if err := requireTx(r.db); err != nil {
		return err
	}
	tag, err := r.db.Exec(ctx, `UPDATE email_change_requests SET completed_at = clock_timestamp()
 WHERE id = $1::uuid AND user_id = $2::uuid AND authorized_at IS NOT NULL AND completed_at IS NULL AND cancelled_at IS NULL AND expires_at > clock_timestamp()`, id, userID)
	if err != nil {
		return fmt.Errorf("complete email change: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return service.ErrInvalidEmailChange
	}
	return nil
}

var _ service.EmailChangeRepository = (*EmailChangeRepository)(nil)
