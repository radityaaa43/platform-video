// Package rights owns what a Brand may say and use: its Approved Claims and the Usage Grants for Agency-owned
// Characters and Voices. Every query is scoped by brand_id, and the Access module decides who may read or change
// them (ADR 0008).
package rights

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

var (
	ErrInvalidInput   = errors.New("invalid input")
	ErrAlreadyRevoked = errors.New("already revoked")
)

type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time // injectable clock; nil means time.Now
}

// Clock is the time the service judges validity at.
func (s *Service) Clock() time.Time { return s.now() }

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// authorize loads the Brand with the actor's roles on it and asks the Access module. A Brand that does not
// exist is not visible to anyone.
func authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, action access.RightsAction) (db.GetBrandAccessRow, error) {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return brand, access.ErrNotVisible
	}
	if err != nil {
		return brand, err
	}
	return brand, access.AuthorizeRights(actor, brand.HeldRoles, action)
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func optional(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	u := t.Time.UTC()
	return &u
}

// period is the shared rule for Claims and Usage Grants: a period that starts before it ends.
func period(from, until time.Time) error {
	if !from.Before(until) {
		return ErrInvalidInput
	}
	return nil
}

// text trims s and rejects it when empty or longer than max characters.
func text(s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > max {
		return "", ErrInvalidInput
	}
	return s, nil
}
