// Package audit appends audit events (ADR 0008).
package audit

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// Event is one thing that happened. Brand is 0 for events outside any Brand.
type Event struct {
	Actor       int64
	Action      string
	Brand       int64
	SubjectType string
	SubjectID   int64
	Metadata    map[string]string // never tokens, passwords or session identifiers
}

// Record appends e through q, so it commits or rolls back with the caller's transaction.
func Record(ctx context.Context, q *db.Queries, e Event) error {
	if e.Metadata == nil {
		e.Metadata = map[string]string{}
	}
	meta, err := json.Marshal(e.Metadata)
	if err != nil {
		return err
	}
	return q.InsertAuditEvent(ctx, db.InsertAuditEventParams{
		ActorUserID: pgtype.Int8{Int64: e.Actor, Valid: e.Actor != 0},
		Action:      e.Action,
		SubjectType: e.SubjectType,
		SubjectID:   pgtype.Int8{Int64: e.SubjectID, Valid: true},
		Metadata:    meta,
		BrandID:     pgtype.Int8{Int64: e.Brand, Valid: e.Brand != 0},
	})
}

// Service reads the audit trail and records denied access.
type Service struct {
	Pool *pgxpool.Pool
}

// Filter narrows a page of the trail; a zero field means no filter. Limit is the page size.
type Filter struct {
	BrandID, ActorID, BeforeID int64
	Action                     string
	Limit                      int32
}

// Page is a page of events, newest first, with the choices a filter form offers.
// NextBefore is the Filter.BeforeID of the following page, or 0 when this is the last.
type Page struct {
	Events     []db.ListAuditEventsRow
	NextBefore int64
	Actions    []string
	Brands     []db.ListAuditBrandsRow
	People     []db.ListAuditPeopleRow
}

// List returns one page of the trail. Only an Agency Admin may read it.
// shortcut: the filter choices list every Brand, person and action on each call; page them when the trail outgrows a pilot.
func (s *Service) List(ctx context.Context, actor access.Actor, f Filter) (Page, error) {
	if err := access.Authorize(actor, access.ViewAudit); err != nil {
		return Page{}, err
	}
	q := db.New(s.Pool)
	rows, err := q.ListAuditEvents(ctx, db.ListAuditEventsParams{
		BrandID:  pgtype.Int8{Int64: f.BrandID, Valid: f.BrandID != 0},
		ActorID:  pgtype.Int8{Int64: f.ActorID, Valid: f.ActorID != 0},
		Action:   pgtype.Text{String: f.Action, Valid: f.Action != ""},
		BeforeID: pgtype.Int8{Int64: f.BeforeID, Valid: f.BeforeID != 0},
		PageSize: f.Limit + 1, // one more than shown tells whether a next page exists
	})
	if err != nil {
		return Page{}, err
	}
	p := Page{Events: rows}
	if len(rows) > int(f.Limit) {
		p.Events = rows[:f.Limit]
		p.NextBefore = p.Events[f.Limit-1].ID
	}
	if p.Actions, err = q.ListAuditActions(ctx); err != nil {
		return Page{}, err
	}
	if p.Brands, err = q.ListAuditBrands(ctx); err != nil {
		return Page{}, err
	}
	if p.People, err = q.ListAuditPeople(ctx); err != nil {
		return Page{}, err
	}
	return p, nil
}

// Denied records that actor was refused (403) or told a Brand resource is missing (404) on brandID, which may
// not exist. A 404 (notFound) is skipped when the actor holds a role on the Brand: it is then a missing
// resource inside their own Brand. It is not part of the refused request's transaction: that one has ended.
func (s *Service) Denied(ctx context.Context, actor, brandID int64, notFound bool, metadata map[string]string) error {
	meta, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	return db.New(s.Pool).InsertDeniedAccessEvent(ctx, db.InsertDeniedAccessEventParams{
		ActorID:        pgtype.Int8{Int64: actor, Valid: true},
		Action:         "access.denied",
		SubjectID:      pgtype.Int8{Int64: brandID, Valid: true},
		Metadata:       meta,
		UnassignedOnly: notFound,
	})
}
