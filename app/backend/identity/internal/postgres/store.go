package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cardhub/backend/identity/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBTX is implemented by both pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Repositories() service.Repositories { return repositories(s.pool) }

func repositories(db DBTX) service.Repositories {
	return service.Repositories{
		Users: NewUserRepository(db), Sessions: NewSessionRepository(db),
		Challenges: NewChallengeRepository(db), EmailChanges: NewEmailChangeRepository(db),
	}
}

func (s *Store) WithinTx(ctx context.Context, fn func(service.Repositories) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin identity transaction: %w", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if err := fn(repositories(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit identity transaction: %w", err)
	}
	return nil
}

func requireTx(db DBTX) error {
	if _, ok := db.(pgx.Tx); !ok {
		return errors.New("operation requires an identity transaction")
	}
	return nil
}

func uniqueViolation(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName
	}
	return ""
}

var _ service.TransactionManager = (*Store)(nil)
