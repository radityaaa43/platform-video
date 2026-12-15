package rights

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

const (
	maxClaimText   = 500
	maxClaimSource = 300
	maxSources     = 10
)

// Scope is what a Claim covers: the whole Brand, some of its Products, or some of its SKUs. Kind is "brand",
// "products" or "skus"; the ID list that does not match the kind is empty.
type Scope struct {
	Kind       string
	ProductIDs []int64
	SKUIDs     []int64
}

// ClaimInput is what a new Claim, or a new version of one, says.
type ClaimInput struct {
	Text       string
	Sources    []string
	Scope      Scope
	ValidFrom  time.Time
	ValidUntil time.Time
}

// ClaimVersion is one immutable version of a Claim.
type ClaimVersion struct {
	Version    int32
	Text       string
	Sources    []string
	Scope      Scope
	ValidFrom  time.Time
	ValidUntil time.Time
	CreatedAt  time.Time
}

// Claim is an Approved Claim with its versions, newest first. Status is "active", "scheduled", "expired" or
// "revoked", judged on the newest version at the time of the request.
type Claim struct {
	ID        int64
	Status    string
	RevokedAt *time.Time
	Versions  []ClaimVersion
}

// Claims is a Brand's Approved Claims, newest first, and whether the actor may change them.
type Claims struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
	Claims    []Claim
}

// Validity answers whether a Claim may be used for a SKU at a time. Reason is empty when Valid, else
// "revoked", "out_of_scope", "not_started" or "expired".
type Validity struct {
	Valid  bool
	Reason string
}

func (s *Service) ListClaims(ctx context.Context, actor access.Actor, brandID int64) (Claims, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadClaims)
	if err != nil {
		return Claims{}, err
	}
	rows, err := q.ListClaimVersions(ctx, db.ListClaimVersionsParams{BrandID: brandID})
	if err != nil {
		return Claims{}, err
	}
	return Claims{
		Brand:     brand,
		CanManage: access.AuthorizeRights(actor, brand.HeldRoles, access.ManageClaims) == nil,
		Claims:    s.groupClaims(rows),
	}, nil
}

func (s *Service) GetClaim(ctx context.Context, actor access.Actor, brandID, claimID int64) (Claim, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ReadClaims); err != nil {
		return Claim{}, err
	}
	return s.loadClaim(ctx, q, brandID, claimID)
}

func (s *Service) CreateClaim(ctx context.Context, actor access.Actor, brandID int64, in ClaimInput) (Claim, error) {
	var out Claim
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageClaims); err != nil {
			return err
		}
		in, err := in.clean()
		if err != nil {
			return err
		}
		id, err := q.InsertClaim(ctx, db.InsertClaimParams{BrandID: brandID, CreatedBy: actor.UserID})
		if err != nil {
			return err
		}
		if err := insertVersion(ctx, q, brandID, id, 1, actor.UserID, s.now(), in); err != nil {
			return err
		}
		if out, err = s.loadClaim(ctx, q, brandID, id); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "claim.created", Brand: brandID, SubjectType: "approved_claim", SubjectID: id, Metadata: map[string]string{"version": "1", "scope": in.Scope.Kind}})
	})
	return out, err
}

// AddClaimVersion adds a version that replaces what the Claim says from now on; earlier versions stay as they were.
func (s *Service) AddClaimVersion(ctx context.Context, actor access.Actor, brandID, claimID int64, in ClaimInput) (Claim, error) {
	var out Claim
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageClaims); err != nil {
			return err
		}
		if err := lockClaim(ctx, q, brandID, claimID); err != nil {
			return err
		}
		in, err := in.clean()
		if err != nil {
			return err
		}
		next, err := q.NextClaimVersion(ctx, db.NextClaimVersionParams{ClaimID: claimID, BrandID: brandID})
		if err != nil {
			return err
		}
		if err := insertVersion(ctx, q, brandID, claimID, next, actor.UserID, s.now(), in); err != nil {
			return err
		}
		if out, err = s.loadClaim(ctx, q, brandID, claimID); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "claim.versioned", Brand: brandID, SubjectType: "approved_claim", SubjectID: claimID, Metadata: map[string]string{"version": strconv.Itoa(int(next)), "scope": in.Scope.Kind}})
	})
	return out, err
}

// RevokeClaim ends the Claim for every SKU and time from now on. A revoked Claim stays readable.
func (s *Service) RevokeClaim(ctx context.Context, actor access.Actor, brandID, claimID int64) (Claim, error) {
	var out Claim
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageClaims); err != nil {
			return err
		}
		if err := lockClaim(ctx, q, brandID, claimID); err != nil {
			return err
		}
		if err := q.RevokeClaim(ctx, db.RevokeClaimParams{ID: claimID, BrandID: brandID, RevokedAt: ts(s.now()), RevokedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}}); err != nil {
			return err
		}
		var err error
		if out, err = s.loadClaim(ctx, q, brandID, claimID); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "claim.revoked", Brand: brandID, SubjectType: "approved_claim", SubjectID: claimID})
	})
	return out, err
}

// ClaimValidity says whether the Claim may be used for the SKU at the given time (now when zero). It judges the
// version in force at that time: the newest one whose effective start, the later of its creation and its validFrom,
// is not after the time; a time before every version is judged on the first. A Claim revoked before the time is
// revoked.
func (s *Service) ClaimValidity(ctx context.Context, actor access.Actor, brandID, claimID, skuID int64, at time.Time) (Validity, error) {
	return s.ClaimValidityIn(ctx, db.New(s.Pool), actor, brandID, claimID, skuID, at)
}

// ClaimValidityIn is ClaimValidity on the caller's queries, so a transaction judges the Claim it writes under.
func (s *Service) ClaimValidityIn(ctx context.Context, q *db.Queries, actor access.Actor, brandID, claimID, skuID int64, at time.Time) (Validity, error) {
	if _, err := authorize(ctx, q, actor, brandID, access.ReadClaims); err != nil {
		return Validity{}, err
	}
	return s.ClaimValidityAt(ctx, q, brandID, claimID, skuID, at)
}

// ClaimValidityAt is ClaimValidityIn without a person to authorize: the publish worker judges a Claim with it, as the system.
func (s *Service) ClaimValidityAt(ctx context.Context, q *db.Queries, brandID, claimID, skuID int64, at time.Time) (Validity, error) {
	if at.IsZero() {
		at = s.now()
	}
	sku, err := q.GetSKU(ctx, db.GetSKUParams{ID: skuID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Validity{}, access.ErrNotVisible
	}
	if err != nil {
		return Validity{}, err
	}
	c, err := s.loadClaim(ctx, q, brandID, claimID)
	if err != nil {
		return Validity{}, err
	}
	inForce := c.InForce(at)
	switch {
	case c.RevokedAt != nil && !at.Before(*c.RevokedAt):
		return Validity{Reason: "revoked"}, nil
	case !inForce.Scope.covers(sku.ID, sku.ProductID):
		return Validity{Reason: "out_of_scope"}, nil
	case at.Before(inForce.ValidFrom):
		return Validity{Reason: "not_started"}, nil
	case !at.Before(inForce.ValidUntil):
		return Validity{Reason: "expired"}, nil
	}
	return Validity{Valid: true}, nil
}

// InForce is the version in force at a time: the newest whose effective start is not after it, else the first.
func (c Claim) InForce(at time.Time) ClaimVersion {
	for _, v := range c.Versions { // newest first
		if !at.Before(v.effectiveFrom()) {
			return v
		}
	}
	return c.Versions[len(c.Versions)-1]
}

// effectiveFrom is when the version replaces the one before it: not before it was written, nor before it is valid.
func (v ClaimVersion) effectiveFrom() time.Time {
	if v.ValidFrom.After(v.CreatedAt) {
		return v.ValidFrom
	}
	return v.CreatedAt
}

func (sc Scope) covers(skuID, productID int64) bool {
	switch sc.Kind {
	case "brand":
		return true
	case "products":
		return slices.Contains(sc.ProductIDs, productID)
	}
	return slices.Contains(sc.SKUIDs, skuID)
}

// clean trims and checks the input; the returned scope lists are sorted and without repeats.
func (in ClaimInput) clean() (ClaimInput, error) {
	var err error
	if in.Text, err = text(in.Text, maxClaimText); err != nil {
		return in, err
	}
	if len(in.Sources) == 0 || len(in.Sources) > maxSources {
		return in, ErrInvalidInput
	}
	sources := make([]string, len(in.Sources))
	for i, src := range in.Sources {
		if sources[i], err = text(src, maxClaimSource); err != nil {
			return in, err
		}
	}
	in.Sources = sources
	if err := period(in.ValidFrom, in.ValidUntil); err != nil {
		return in, err
	}
	ids := func(l []int64) []int64 {
		l = slices.Clone(l)
		slices.Sort(l)
		return slices.Compact(l)
	}
	in.Scope.ProductIDs, in.Scope.SKUIDs = ids(in.Scope.ProductIDs), ids(in.Scope.SKUIDs)
	sc := in.Scope
	switch {
	case sc.Kind == "brand" && len(sc.ProductIDs)+len(sc.SKUIDs) == 0,
		sc.Kind == "products" && len(sc.ProductIDs) > 0 && len(sc.SKUIDs) == 0,
		sc.Kind == "skus" && len(sc.SKUIDs) > 0 && len(sc.ProductIDs) == 0:
	default:
		return in, ErrInvalidInput
	}
	if slices.ContainsFunc(append(slices.Clone(sc.ProductIDs), sc.SKUIDs...), func(id int64) bool { return id <= 0 }) {
		return in, ErrInvalidInput
	}
	return in, nil
}

// lockClaim locks the Claim for this transaction. A Claim of another Brand is as missing as an unknown one.
func lockClaim(ctx context.Context, q *db.Queries, brandID, claimID int64) error {
	c, err := q.LockClaim(ctx, db.LockClaimParams{ID: claimID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	}
	if err != nil {
		return err
	}
	if c.RevokedAt.Valid {
		return ErrAlreadyRevoked
	}
	return nil
}

// insertVersion stores, as written at now, a checked input as version number of the Claim. Its Products or SKUs must all be the
// Brand's: another Brand's are refused exactly like missing ones.
func insertVersion(ctx context.Context, q *db.Queries, brandID, claimID int64, number int32, by int64, now time.Time, in ClaimInput) error {
	switch in.Scope.Kind {
	case "products":
		if n, err := q.CountBrandProducts(ctx, db.CountBrandProductsParams{BrandID: brandID, Ids: in.Scope.ProductIDs}); err != nil {
			return err
		} else if int(n) != len(in.Scope.ProductIDs) {
			return ErrInvalidInput
		}
	case "skus":
		if n, err := q.CountBrandSKUs(ctx, db.CountBrandSKUsParams{BrandID: brandID, Ids: in.Scope.SKUIDs}); err != nil {
			return err
		} else if int(n) != len(in.Scope.SKUIDs) {
			return ErrInvalidInput
		}
	}
	versionID, err := q.InsertClaimVersion(ctx, db.InsertClaimVersionParams{
		BrandID: brandID, ClaimID: claimID, Version: number, Text: in.Text, Sources: in.Sources, ScopeKind: in.Scope.Kind,
		ValidFrom: ts(in.ValidFrom), ValidUntil: ts(in.ValidUntil), CreatedBy: by, CreatedAt: ts(now),
	})
	if err != nil {
		return err
	}
	switch in.Scope.Kind {
	case "products":
		return q.InsertClaimScopeProducts(ctx, db.InsertClaimScopeProductsParams{VersionID: versionID, BrandID: brandID, ProductIds: in.Scope.ProductIDs})
	case "skus":
		return q.InsertClaimScopeSKUs(ctx, db.InsertClaimScopeSKUsParams{VersionID: versionID, BrandID: brandID, SkuIds: in.Scope.SKUIDs})
	}
	return nil
}

func (s *Service) loadClaim(ctx context.Context, q *db.Queries, brandID, claimID int64) (Claim, error) {
	rows, err := q.ListClaimVersions(ctx, db.ListClaimVersionsParams{BrandID: brandID, ClaimID: pgtype.Int8{Int64: claimID, Valid: true}})
	if err != nil {
		return Claim{}, err
	}
	claims := s.groupClaims(rows)
	if len(claims) == 0 {
		return Claim{}, access.ErrNotVisible
	}
	return claims[0], nil
}

// groupClaims folds rows (newest Claim first, newest version first within a Claim) into Claims.
func (s *Service) groupClaims(rows []db.ListClaimVersionsRow) []Claim {
	now := s.now()
	claims := []Claim{}
	for _, r := range rows {
		v := ClaimVersion{
			Version: r.Version, Text: r.Text, Sources: r.Sources,
			Scope:     Scope{Kind: r.ScopeKind, ProductIDs: r.ProductIds, SKUIDs: r.SkuIds},
			ValidFrom: r.ValidFrom.Time.UTC(), ValidUntil: r.ValidUntil.Time.UTC(), CreatedAt: r.CreatedAt.Time.UTC(),
		}
		if n := len(claims); n > 0 && claims[n-1].ID == r.ClaimID {
			claims[n-1].Versions = append(claims[n-1].Versions, v)
			continue
		}
		claims = append(claims, Claim{ID: r.ClaimID, Status: status(r.RevokedAt.Valid, v.ValidFrom, v.ValidUntil, now), RevokedAt: optional(r.RevokedAt), Versions: []ClaimVersion{v}})
	}
	return claims
}

// status is shared by Claims and Usage Grants.
func status(revoked bool, from, until, now time.Time) string {
	switch {
	case revoked:
		return "revoked"
	case now.Before(from):
		return "scheduled"
	case !now.Before(until):
		return "expired"
	}
	return "active"
}
