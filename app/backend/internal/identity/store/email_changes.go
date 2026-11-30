package store

import (
	"context"
	"errors"

	"cardhub/backend/internal/database"
	db "cardhub/backend/internal/database/generated"
	"cardhub/backend/internal/identity/service"

	"github.com/jackc/pgx/v5"
)

type EmailChangeRepository struct{ adapter }

func emailChange(c db.EmailChangeRequest, err error) (service.EmailChangeRequest, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return service.EmailChangeRequest{}, service.ErrInvalidEmailChange
	}
	if err != nil {
		return service.EmailChangeRequest{}, err
	}
	return service.EmailChangeRequest{ID: c.ID.String(), UserID: c.UserID.String(), CurrentEmail: c.CurrentEmail, NewEmail: c.NewEmail, AuthorizedAt: database.TimePtr(c.AuthorizedAt), CompletedAt: database.TimePtr(c.CompletedAt), CancelledAt: database.TimePtr(c.CancelledAt), ExpiresAt: c.ExpiresAt.Time, CreatedAt: c.CreatedAt.Time}, nil
}
func (r *EmailChangeRepository) Create(ctx context.Context, c service.EmailChangeRequest) (service.EmailChangeRequest, error) {
	if err := r.requireTx(); err != nil {
		return service.EmailChangeRequest{}, err
	}
	v, err := database.UUID(c.UserID)
	if err != nil {
		return service.EmailChangeRequest{}, service.ErrInvalidID
	}
	out, err := r.q.CreateEmailChange(ctx, db.CreateEmailChangeParams{UserID: v, CurrentEmail: c.CurrentEmail, NewEmail: c.NewEmail, ExpiresAt: database.Timestamp(c.ExpiresAt)})
	if uniqueViolation(err) != "" {
		return service.EmailChangeRequest{}, service.ErrConflict
	}
	return emailChange(out, err)
}
func (r *EmailChangeRepository) GetByID(ctx context.Context, id string) (service.EmailChangeRequest, error) {
	v, err := database.UUID(id)
	if err != nil {
		return service.EmailChangeRequest{}, service.ErrInvalidID
	}
	return emailChange(r.q.GetEmailChange(ctx, v))
}
func (r *EmailChangeRepository) GetByIDForUpdate(ctx context.Context, id string) (service.EmailChangeRequest, error) {
	if err := r.requireTx(); err != nil {
		return service.EmailChangeRequest{}, err
	}
	v, err := database.UUID(id)
	if err != nil {
		return service.EmailChangeRequest{}, service.ErrInvalidID
	}
	return emailChange(r.q.LockEmailChange(ctx, v))
}
func (r *EmailChangeRepository) CancelPending(ctx context.Context, userID string) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	v, err := database.UUID(userID)
	if err != nil {
		return service.ErrInvalidID
	}
	return r.q.CancelPendingEmailChanges(ctx, v)
}
func (r *EmailChangeRepository) Authorize(ctx context.Context, id, userID string) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	v, err := database.UUID(id)
	if err != nil {
		return service.ErrInvalidID
	}
	u, err := database.UUID(userID)
	if err != nil {
		return service.ErrInvalidID
	}
	n, err := r.q.AuthorizeEmailChange(ctx, db.AuthorizeEmailChangeParams{ID: v, UserID: u})
	return guarded(n, err, service.ErrInvalidEmailChange)
}
func (r *EmailChangeRepository) Complete(ctx context.Context, id, userID string) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	v, err := database.UUID(id)
	if err != nil {
		return service.ErrInvalidID
	}
	u, err := database.UUID(userID)
	if err != nil {
		return service.ErrInvalidID
	}
	n, err := r.q.CompleteEmailChange(ctx, db.CompleteEmailChangeParams{ID: v, UserID: u})
	return guarded(n, err, service.ErrInvalidEmailChange)
}

var _ service.EmailChangeRepository = (*EmailChangeRepository)(nil)
