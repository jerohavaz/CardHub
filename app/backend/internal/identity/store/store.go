package store

import (
	"context"
	"errors"

	"cardhub/backend/internal/database"
	db "cardhub/backend/internal/database/generated"
	"cardhub/backend/internal/identity/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store            { return &Store{pool: pool} }
func (s *Store) Repositories() service.Repositories { return repositories(s.pool, false) }
func (s *Store) WithinTx(ctx context.Context, fn func(service.Repositories) error) error {
	return database.WithinTx(ctx, s.pool, func(tx pgx.Tx) error { return fn(repositories(tx, true)) })
}

type adapter struct {
	q    *db.Queries
	conn db.DBTX
	inTx bool
}

func repositories(conn db.DBTX, inTx bool) service.Repositories {
	a := adapter{q: db.New(conn), conn: conn, inTx: inTx}
	return service.Repositories{
		Users:        &UserRepository{a},
		Sessions:     &SessionRepository{a},
		Challenges:   &ChallengeRepository{a},
		EmailChanges: &EmailChangeRepository{a},
	}
}

func (a adapter) requireTx() error {
	if !a.inTx {
		return errors.New("operation requires an identity transaction")
	}
	return nil
}

func uniqueViolation(err error) string {
	var e *pgconn.PgError
	if errors.As(err, &e) && e.Code == "23505" {
		return e.ConstraintName
	}
	return ""
}

func guarded(rows int64, err, errorIfMissing error) error {
	if err != nil {
		return err
	}
	if rows == 0 {
		return errorIfMissing
	}
	return nil
}

var _ service.TransactionManager = (*Store)(nil)
