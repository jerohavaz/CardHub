// Package service owns Example application rules and database queries.
package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"cardhub/backend/internal/database"
	db "cardhub/backend/internal/database/generated"

	"github.com/jackc/pgx/v5"
)

var ErrNotFound = errors.New("example not found")
var ErrInvalidName = errors.New("name must be 1-120 characters")
var ErrInvalidID = errors.New("invalid example UUID")

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Example struct {
	ID   string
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
	return Example{ID: row.ID.String(), Name: row.Name}, nil
}
func (s *Service) Get(ctx context.Context, id string) (Example, error) {
	if !uuidPattern.MatchString(id) {
		return Example{}, ErrInvalidID
	}
	v, err := database.UUID(id)
	if err != nil {
		return Example{}, ErrInvalidID
	}
	row, err := s.q.GetExample(ctx, v)
	if errors.Is(err, pgx.ErrNoRows) {
		return Example{}, ErrNotFound
	}
	if err != nil {
		return Example{}, err
	}
	return Example{ID: row.ID.String(), Name: row.Name}, nil
}
