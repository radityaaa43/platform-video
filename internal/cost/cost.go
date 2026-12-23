// Package cost reads cost totals from the Cost Entry ledger (ADR 0013). Totals are summed in SQL. They are information
// for the Agency Admin only (access.SeesCostTotals): for anyone else the field is left out, never zeroed.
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

// Clients returns each Client's total, keyed by Client; nil for an actor who may not see totals. A Client without cost is absent.
func Clients(ctx context.Context, q *db.Queries, actor access.Actor) (map[int64]Totals, error) {
	if !access.SeesCostTotals(actor) {
		return nil, nil
	}
	rows, err := q.ClientCosts(ctx)
	out := map[int64]Totals{}
	for _, r := range rows {
		out[r.ClientID] = Totals{r.EstimatedMicros, r.ActualMicros}
	}
	return out, err
}

// Total returns the cost of every Brand, Agency Overhead excluded; nil for an actor who may not see totals.
func Total(ctx context.Context, q *db.Queries, actor access.Actor) (*Totals, error) {
	if !access.SeesCostTotals(actor) {
		return nil, nil
	}
	r, err := q.CostTotal(ctx)
	return &Totals{r.EstimatedMicros, r.ActualMicros}, err
}

// Brands returns the total of each Brand, keyed by Brand; a Brand with no cost has zeros. It is nil for an actor who may not
// see totals. clientID and brandID narrow it when not zero.
func Brands(ctx context.Context, q *db.Queries, actor access.Actor, clientID, brandID int64) (map[int64]Totals, error) {
	if !access.SeesCostTotals(actor) {
		return nil, nil
	}
	rows, err := q.BrandCosts(ctx, db.BrandCostsParams{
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
	if !access.SeesCostTotals(actor) {
		return nil, nil
	}
	r, err := q.AgencyOverheadCost(ctx)
	if err != nil {
		return nil, err
	}
	return &Totals{r.EstimatedMicros, r.ActualMicros}, nil
}

// Campaigns returns the totals of a Brand's Campaigns keyed by Campaign. The caller has checked access.SeesCostTotals.
func Campaigns(ctx context.Context, q *db.Queries, brandID int64) (map[int64]Shared, error) {
	rows, err := q.CampaignCosts(ctx, brandID)
	out := map[int64]Shared{}
	for _, r := range rows {
		out[r.CampaignID.Int64] = Shared{Totals{r.EstimatedMicros, r.ActualMicros}, Totals{r.SharedEstimatedMicros, r.SharedActualMicros}, Totals{r.QcEstimatedMicros, r.QcActualMicros}}
	}
	return out, err
}

// Ads returns the totals of a Campaign's Ads keyed by Ad. The caller has checked access.SeesCostTotals.
func Ads(ctx context.Context, q *db.Queries, brandID, campaignID int64) (map[int64]Shared, error) {
	rows, err := q.AdCosts(ctx, db.AdCostsParams{BrandID: brandID, CampaignID: campaignID})
	out := map[int64]Shared{}
	for _, r := range rows {
		out[r.AdID.Int64] = Shared{Totals{r.EstimatedMicros, r.ActualMicros}, Totals{r.SharedEstimatedMicros, r.SharedActualMicros}, Totals{r.QcEstimatedMicros, r.QcActualMicros}}
	}
	return out, err
}

// Variants returns the totals of the Shots each Variant of a Campaign owns, keyed by Variant. The caller has checked access.SeesCostTotals.
func Variants(ctx context.Context, q *db.Queries, brandID, campaignID int64) (map[int64]Totals, error) {
	rows, err := q.VariantCosts(ctx, db.VariantCostsParams{BrandID: brandID, CampaignID: campaignID})
	out := map[int64]Totals{}
	for _, r := range rows {
		out[r.VariantID.Int64] = Totals{r.EstimatedMicros, r.ActualMicros}
	}
	return out, err
}
