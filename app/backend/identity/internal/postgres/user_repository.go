package postgres

import (
	"context"
	"errors"
	"fmt"

	"cardhub/backend/identity/internal/service"
	"github.com/jackc/pgx/v5"
)

type UserRepository struct{ db DBTX }

func NewUserRepository(db DBTX) *UserRepository { return &UserRepository{db: db} }

const userColumns = `id::text, email, username, is_active, email_verified_at, created_at, updated_at`

func scanUser(row pgx.Row) (service.User, error) {
	var u service.User
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.IsActive, &u.EmailVerifiedAt, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.User{}, service.ErrNotFound
	}
	if err != nil {
		return service.User{}, err
	}
	return u, nil
}

func (r *UserRepository) GetByID(ctx context.Context, id string) (service.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1::uuid`, id))
	if err != nil {
		return service.User{}, fmt.Errorf("get user by id: %w", err)
	}
	return u, nil
}

func (r *UserRepository) GetByEmail(ctx context.Context, email string) (service.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE lower(email) = lower($1)`, email))
	if err != nil {
		return service.User{}, fmt.Errorf("get user by email: %w", err)
	}
	return u, nil
}

func (r *UserRepository) GetByIDForUpdate(ctx context.Context, id string) (service.User, error) {
	if err := requireTx(r.db); err != nil {
		return service.User{}, err
	}
	u, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1::uuid FOR UPDATE`, id))
	if err != nil {
		return service.User{}, fmt.Errorf("lock user: %w", err)
	}
	return u, nil
}

// GetOrCreateVerified must only be called after successful OTP verification,
// inside a transaction holding the normalized email's advisory lock.
func (r *UserRepository) GetOrCreateVerified(ctx context.Context, email string) (service.User, error) {
	if err := requireTx(r.db); err != nil {
		return service.User{}, err
	}
	_, err := r.db.Exec(ctx, `INSERT INTO users (email, email_verified_at) VALUES (lower($1), NOW()) ON CONFLICT (lower(email)) DO NOTHING`, email)
	if err != nil {
		return service.User{}, fmt.Errorf("create verified user: %w", err)
	}
	u, err := scanUser(r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE lower(email) = lower($1) FOR UPDATE`, email))
	if err != nil {
		return service.User{}, fmt.Errorf("load verified user: %w", err)
	}
	return u, nil
}

// ClaimUsername is intentionally one-time. Implement renaming separately if needed.
func (r *UserRepository) ClaimUsername(ctx context.Context, userID, username string) (service.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `UPDATE users SET username = $2, updated_at = NOW()
 WHERE id = $1::uuid AND is_active AND username IS NULL RETURNING `+userColumns, userID, username))
	if uniqueViolation(err) == "users_username_unique_idx" {
		return service.User{}, service.ErrUsernameTaken
	}
	if err != nil {
		return service.User{}, fmt.Errorf("claim username: %w", err)
	}
	return u, nil
}

// UpdateEmail must run in the same transaction as email-change completion
// and session revocation, after verification of both addresses.
func (r *UserRepository) UpdateEmail(ctx context.Context, userID, currentEmail, newEmail string) (service.User, error) {
	if err := requireTx(r.db); err != nil {
		return service.User{}, err
	}
	u, err := scanUser(r.db.QueryRow(ctx, `UPDATE users SET email = lower($3), email_verified_at = NOW(), updated_at = NOW()
 WHERE id = $1::uuid AND is_active AND lower(email) = lower($2) RETURNING `+userColumns, userID, currentEmail, newEmail))
	if uniqueViolation(err) == "users_email_unique_idx" {
		return service.User{}, service.ErrEmailTaken
	}
	if err != nil {
		return service.User{}, fmt.Errorf("update email: %w", err)
	}
	return u, nil
}

var _ service.UserRepository = (*UserRepository)(nil)
