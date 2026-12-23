package rights

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

const maxGrantScope = 300

// GrantInput is a Usage Grant to record. AssetKind is "character" (the face) or "voice"; a Brand that may use
// both holds two grants, which are revoked separately.
type GrantInput struct {
	AssetKind  string
	AssetID    int64
	Scope      string // what the Brand may do with the asset, in words
	ValidFrom  time.Time
	ValidUntil time.Time
}

// Grant is a recorded Usage Grant. Status is "active", "scheduled", "expired" or "revoked" at the time of the request.
type Grant struct {
	ID         int64
	AssetKind  string
	AssetID    int64
	AssetName  string // empty when the asset is missing or not visible to the Brand
	Scope      string
	ValidFrom  time.Time
	ValidUntil time.Time
	CreatedAt  time.Time
	RevokedAt  *time.Time
	Status     string
}

// Grants is a Brand's Usage Grants, newest first, and whether the actor may change them. Grantable is what a new
// grant may cover, empty for an actor who may not record one.
type Grants struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
	Grants    []Grant
	Grantable []db.ListGrantableAssetsRow
}

func (s *Service) ListGrants(ctx context.Context, actor access.Actor, brandID int64) (Grants, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadUsageGrants)
	if err != nil {
		return Grants{}, err
	}
	rows, err := q.ListUsageGrants(ctx, db.ListUsageGrantsParams{BrandID: brandID})
	if err != nil {
		return Grants{}, err
	}
	out := Grants{Brand: brand, CanManage: access.AuthorizeRights(actor, brand.HeldRoles, access.ManageUsageGrants) == nil, Grants: make([]Grant, len(rows))}
	for i, r := range rows {
		out.Grants[i] = s.toGrant(r)
	}
	if out.CanManage {
		if out.Grantable, err = q.ListGrantableAssets(ctx, db.ListGrantableAssetsParams{}); err != nil {
			return Grants{}, err
		}
	}
	return out, nil
}

func (s *Service) GetGrant(ctx context.Context, actor access.Actor, brandID, grantID int64) (Grant, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ReadUsageGrants); err != nil {
		return Grant{}, err
	}
	return s.loadGrant(ctx, q, brandID, grantID)
}

func (s *Service) CreateGrant(ctx context.Context, actor access.Actor, brandID int64, in GrantInput) (Grant, error) {
	var out Grant
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageUsageGrants); err != nil {
			return err
		}
		scope, err := text(in.Scope, maxGrantScope)
		if err != nil {
			return err
		}
		if err := period(in.ValidFrom, in.ValidUntil); err != nil {
			return err
		}
		// An unknown kind, a missing asset and a Brand's asset (this one's or another's) are refused alike.
		assets, err := q.ListGrantableAssets(ctx, db.ListGrantableAssetsParams{
			AssetKind: pgtype.Text{String: in.AssetKind, Valid: true}, AssetID: pgtype.Int8{Int64: in.AssetID, Valid: true}})
		if err != nil {
			return err
		}
		if len(assets) == 0 {
			return ErrInvalidInput
		}
		id, err := q.InsertUsageGrant(ctx, db.InsertUsageGrantParams{
			BrandID: brandID, AssetKind: in.AssetKind, AssetID: in.AssetID, Scope: scope,
			ValidFrom: ts(in.ValidFrom), ValidUntil: ts(in.ValidUntil), CreatedBy: actor.UserID,
		})
		if err != nil {
			return err
		}
		if out, err = s.loadGrant(ctx, q, brandID, id); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "usage_grant.created", Brand: brandID, SubjectType: "usage_grant", SubjectID: id,
			Metadata: map[string]string{"assetKind": out.AssetKind, "assetId": strconv.FormatInt(out.AssetID, 10)}})
	})
	return out, err
}

// RevokeGrant ends one Usage Grant from now on, leaving the Brand's other grants for the same Character or Voice alone.
func (s *Service) RevokeGrant(ctx context.Context, actor access.Actor, brandID, grantID int64) (Grant, error) {
	var out Grant
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageUsageGrants); err != nil {
			return err
		}
		g, err := q.LockUsageGrant(ctx, db.LockUsageGrantParams{ID: grantID, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		}
		if err != nil {
			return err
		}
		if g.RevokedAt.Valid {
			return ErrAlreadyRevoked
		}
		if err := q.RevokeUsageGrant(ctx, db.RevokeUsageGrantParams{ID: grantID, BrandID: brandID, RevokedAt: ts(s.now()), RevokedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}}); err != nil {
			return err
		}
		if out, err = s.loadGrant(ctx, q, brandID, grantID); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "usage_grant.revoked", Brand: brandID, SubjectType: "usage_grant", SubjectID: grantID,
			Metadata: map[string]string{"assetKind": out.AssetKind, "assetId": strconv.FormatInt(out.AssetID, 10)}})
	})
	return out, err
}

func (s *Service) loadGrant(ctx context.Context, q *db.Queries, brandID, grantID int64) (Grant, error) {
	rows, err := q.ListUsageGrants(ctx, db.ListUsageGrantsParams{BrandID: brandID, GrantID: pgtype.Int8{Int64: grantID, Valid: true}})
	if err != nil {
		return Grant{}, err
	}
	if len(rows) == 0 {
		return Grant{}, access.ErrNotVisible
	}
	return s.toGrant(rows[0]), nil
}

func (s *Service) toGrant(r db.ListUsageGrantsRow) Grant {
	from, until := r.ValidFrom.Time.UTC(), r.ValidUntil.Time.UTC()
	return Grant{
		ID: r.ID, AssetKind: r.AssetKind, AssetID: r.AssetID, AssetName: r.AssetName, Scope: r.Scope, ValidFrom: from, ValidUntil: until,
		CreatedAt: r.CreatedAt.Time.UTC(), RevokedAt: optional(r.RevokedAt), Status: status(r.RevokedAt.Valid, from, until, s.now()),
	}
}
