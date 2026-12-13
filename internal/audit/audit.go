// Package audit appends audit events (ADR 0008).
package audit

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"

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
