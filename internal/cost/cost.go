// Package cost reads cost totals from the Cost Entry ledger (ADR 0013). Totals are summed in SQL. They are information
// for Agency staff only: the callers decide who may see them and leave the field out, never zero it, for anyone else.
package cost

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// Totals is a sum of Cost Entries in micro-USD (1 USD = 1,000,000). Actual counts only the entries whose actual cost is known.
type Totals struct {
	EstimatedMicros int64 `json:"estimatedMicros"`
	ActualMicros    int64 `json:"actualMicros"`
}

// Shared is a Campaign's or Ad's total with the part that is shared Shots, charged once and never summed into a Variant,
// and the part that is Automated QC calls.
type Shared struct {
	Totals
	SharedShots Totals `json:"sharedShots"`
	AutomatedQC Totals `json:"automatedQC"`
}

// Clients returns each Client's total over the Brands the actor may see cost for, keyed by Client. A Client without cost is absent.
func Clients(ctx context.Context, q *db.Queries, actor access.Actor) (map[int64]Totals, error) {
	rows, err := q.ClientCosts(ctx, db.ClientCostsParams{AllBrands: access.SeesEveryBrand(actor), UserID: actor.UserID, Roles: access.RolesFor(access.ReadCost)})
	out := map[int64]Totals{}
	for _, r := range rows {
		out[r.ClientID] = Totals{r.EstimatedMicros, r.ActualMicros}
	}
	return out, err
}

// Total returns the cost of every Brand the actor may see cost for, Agency Overhead excluded.
func Total(ctx context.Context, q *db.Queries, actor access.Actor) (Totals, error) {
	r, err := q.CostTotal(ctx, db.CostTotalParams{AllBrands: access.SeesEveryBrand(actor), UserID: actor.UserID, Roles: access.RolesFor(access.ReadCost)})
	return Totals{r.EstimatedMicros, r.ActualMicros}, err
}

// Brands returns the total of each Brand whose cost the actor may see, keyed by Brand; a Brand with no cost has zeros and
// one the actor may not see is absent. clientID and brandID narrow it when not zero.
func Brands(ctx context.Context, q *db.Queries, actor access.Actor, clientID, brandID int64) (map[int64]Totals, error) {
	rows, err := q.BrandCosts(ctx, db.BrandCostsParams{
		AllBrands: access.SeesEveryBrand(actor), UserID: actor.UserID, Roles: access.RolesFor(access.ReadCost),
		ClientID: pgtype.Int8{Int64: clientID, Valid: clientID != 0}, BrandID: pgtype.Int8{Int64: brandID, Valid: brandID != 0},
	})
	out := map[int64]Totals{}
	for _, r := range rows {
		out[r.BrandID] = Totals{r.EstimatedMicros, r.ActualMicros}
	}
	return out, err
}

// Overhead returns the Agency Overhead, which belongs to no Brand. Only an Agency Admin may see it: nil for anyone else.
func Overhead(ctx context.Context, q *db.Queries, actor access.Actor) (*Totals, error) {
	if actor.AgencyRole != "agency_admin" {
		return nil, nil
	}
	r, err := q.AgencyOverheadCost(ctx)
	if err != nil {
		return nil, err
	}
	return &Totals{r.EstimatedMicros, r.ActualMicros}, nil
}

// Campaigns returns the totals of a Brand's Campaigns keyed by Campaign. The caller has checked access.ReadCost on the Brand.
func Campaigns(ctx context.Context, q *db.Queries, brandID int64) (map[int64]Shared, error) {
	rows, err := q.CampaignCosts(ctx, brandID)
	out := map[int64]Shared{}
	for _, r := range rows {
		out[r.CampaignID.Int64] = Shared{Totals{r.EstimatedMicros, r.ActualMicros}, Totals{r.SharedEstimatedMicros, r.SharedActualMicros}, Totals{r.QcEstimatedMicros, r.QcActualMicros}}
	}
	return out, err
}

// Ads returns the totals of a Campaign's Ads keyed by Ad. The caller has checked access.ReadCost on the Brand.
func Ads(ctx context.Context, q *db.Queries, brandID, campaignID int64) (map[int64]Shared, error) {
	rows, err := q.AdCosts(ctx, db.AdCostsParams{BrandID: brandID, CampaignID: campaignID})
	out := map[int64]Shared{}
	for _, r := range rows {
		out[r.AdID.Int64] = Shared{Totals{r.EstimatedMicros, r.ActualMicros}, Totals{r.SharedEstimatedMicros, r.SharedActualMicros}, Totals{r.QcEstimatedMicros, r.QcActualMicros}}
	}
	return out, err
}

// Variants returns the totals of the Shots each Variant of a Campaign owns, keyed by Variant. The caller has checked access.ReadCost.
func Variants(ctx context.Context, q *db.Queries, brandID, campaignID int64) (map[int64]Totals, error) {
	rows, err := q.VariantCosts(ctx, db.VariantCostsParams{BrandID: brandID, CampaignID: campaignID})
	out := map[int64]Totals{}
	for _, r := range rows {
		out[r.VariantID.Int64] = Totals{r.EstimatedMicros, r.ActualMicros}
	}
	return out, err
}
