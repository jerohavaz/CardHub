package store

import (
	"context"
	"errors"

	db "cardwise/backend/internal/database/generated"
	"cardwise/backend/internal/identity/service"

	"github.com/google/uuid"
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
	return service.EmailChangeRequest{
		ID:           c.ID,
		UserID:       c.UserID,
		CurrentEmail: c.CurrentEmail,
		NewEmail:     c.NewEmail,
		AuthorizedAt: c.AuthorizedAt,
		CompletedAt:  c.CompletedAt,
		CancelledAt:  c.CancelledAt,
		ExpiresAt:    c.ExpiresAt,
		CreatedAt:    c.CreatedAt,
	}, nil
}

func (r *EmailChangeRepository) Create(
	ctx context.Context,
	c service.EmailChangeRequest,
) (service.EmailChangeRequest, error) {
	if err := r.requireTx(); err != nil {
		return service.EmailChangeRequest{}, err
	}
	out, err := r.q.CreateEmailChange(ctx, db.CreateEmailChangeParams{
		UserID:       c.UserID,
		CurrentEmail: c.CurrentEmail,
		NewEmail:     c.NewEmail,
		ExpiresAt:    c.ExpiresAt,
	})
	if uniqueViolation(err) != "" {
		return service.EmailChangeRequest{}, service.ErrConflict
	}
	return emailChange(out, err)
}

func (r *EmailChangeRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (service.EmailChangeRequest, error) {
	return emailChange(r.q.GetEmailChange(ctx, id))
}

func (r *EmailChangeRepository) GetByIDForUpdate(
	ctx context.Context,
	id uuid.UUID,
) (service.EmailChangeRequest, error) {
	if err := r.requireTx(); err != nil {
		return service.EmailChangeRequest{}, err
	}
	return emailChange(r.q.LockEmailChange(ctx, id))
}

func (r *EmailChangeRepository) CancelPending(ctx context.Context, userID uuid.UUID) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	return r.q.CancelPendingEmailChanges(ctx, userID)
}

func (r *EmailChangeRepository) Authorize(ctx context.Context, id, userID uuid.UUID) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	n, err := r.q.AuthorizeEmailChange(ctx, db.AuthorizeEmailChangeParams{ID: id, UserID: userID})
	return guarded(n, err, service.ErrInvalidEmailChange)
}

func (r *EmailChangeRepository) Complete(ctx context.Context, id, userID uuid.UUID) error {
	if err := r.requireTx(); err != nil {
		return err
	}
	n, err := r.q.CompleteEmailChange(ctx, db.CompleteEmailChangeParams{ID: id, UserID: userID})
	return guarded(n, err, service.ErrInvalidEmailChange)
}

var _ service.EmailChangeRepository = (*EmailChangeRepository)(nil)
