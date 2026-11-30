package store

import (
	"context"
	"errors"

	"cardhub/backend/internal/database"
	db "cardhub/backend/internal/database/generated"
	"cardhub/backend/internal/identity/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type UserRepository struct{ adapter }

func user(u db.User, err error) (service.User, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return service.User{}, service.ErrNotFound
	}
	if err != nil {
		return service.User{}, err
	}
	return service.User{ID: u.ID.String(), Email: u.Email, Username: database.TextPtr(u.Username), IsActive: u.IsActive, EmailVerifiedAt: u.EmailVerifiedAt.Time, CreatedAt: u.CreatedAt.Time, UpdatedAt: u.UpdatedAt.Time}, nil
}
func (r *UserRepository) GetByID(ctx context.Context, id string) (service.User, error) {
	v, err := database.UUID(id)
	if err != nil {
		return service.User{}, service.ErrInvalidID
	}
	return user(r.q.GetUserByID(ctx, v))
}
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (service.User, error) {
	return user(r.q.GetUserByEmail(ctx, email))
}
func (r *UserRepository) GetByIDForUpdate(ctx context.Context, id string) (service.User, error) {
	if err := r.requireTx(); err != nil {
		return service.User{}, err
	}
	v, err := database.UUID(id)
	if err != nil {
		return service.User{}, service.ErrInvalidID
	}
	return user(r.q.LockUserByID(ctx, v))
}

// Caller must hold the normalized email's advisory lock and have verified the OTP.
func (r *UserRepository) GetOrCreateVerified(ctx context.Context, email string) (service.User, error) {
	if err := r.requireTx(); err != nil {
		return service.User{}, err
	}
	if err := r.q.InsertVerifiedUser(ctx, email); err != nil {
		return service.User{}, err
	}
	return user(r.q.LockUserByEmail(ctx, email))
}
func (r *UserRepository) ClaimUsername(ctx context.Context, userID, username string) (service.User, error) {
	v, err := database.UUID(userID)
	if err != nil {
		return service.User{}, service.ErrInvalidID
	}
	u, err := r.q.ClaimUsername(ctx, db.ClaimUsernameParams{ID: v, Username: pgtype.Text{String: username, Valid: true}})
	if uniqueViolation(err) == "users_username_unique_idx" {
		return service.User{}, service.ErrUsernameTaken
	}
	return user(u, err)
}
func (r *UserRepository) UpdateEmail(ctx context.Context, userID, currentEmail, newEmail string) (service.User, error) {
	if err := r.requireTx(); err != nil {
		return service.User{}, err
	}
	v, err := database.UUID(userID)
	if err != nil {
		return service.User{}, service.ErrInvalidID
	}
	u, err := r.q.UpdateUserEmail(ctx, db.UpdateUserEmailParams{ID: v, CurrentEmail: currentEmail, NewEmail: newEmail})
	if uniqueViolation(err) == "users_email_unique_idx" {
		return service.User{}, service.ErrEmailTaken
	}
	return user(u, err)
}

var _ service.UserRepository = (*UserRepository)(nil)
