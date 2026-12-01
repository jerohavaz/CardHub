// Package service owns Example application rules and database queries.
package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	db "cardwise/backend/internal/database/generated"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrNotFound    = errors.New("example not found")
	ErrInvalidName = errors.New("name must be 1-120 characters")
	ErrInvalidID   = errors.New("invalid example UUID")
)

type Example struct {
	ID   uuid.UUID
	Name string
}

type Service struct{ q *db.Queries }

func New(q *db.Queries) *Service { return &Service{q: q} }
func (s *Service) Create(ctx context.Context, name string) (Example, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) == 0 || utf8.RuneCountInString(name) > 120 {
		return Example{}, ErrInvalidName
	}
	row, err := s.q.CreateExample(ctx, name)
	if err != nil {
		return Example{}, err
	}
	return Example{ID: row.ID, Name: row.Name}, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Example, error) {
	if id == uuid.Nil {
		return Example{}, ErrInvalidID
	}
	row, err := s.q.GetExample(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Example{}, ErrNotFound
	}
	if err != nil {
		return Example{}, err
	}
	return Example{ID: row.ID, Name: row.Name}, nil
}
