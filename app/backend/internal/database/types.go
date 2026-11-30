package database

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func UUID(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	err := id.Scan(value)
	return id, err
}
func Timestamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
func TimePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
func TextPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}
func UUIDPtr(t pgtype.UUID) *string {
	if !t.Valid {
		return nil
	}
	s := t.String()
	return &s
}
