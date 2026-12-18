package campaign

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// DashboardFilter narrows the Dashboard's Campaigns; a zero field filters nothing. Filters combine with AND.
type DashboardFilter struct {
	ClientID, BrandID int64
	OwnerID           int64     // the person who created the Campaign
	Deadline          time.Time // Campaigns due on or before this date
	Held              bool      // only Campaigns with a Publication Intent under a Publication Hold or an open Takedown Task
}

// Dashboard is the Campaign section of the Agency Dashboard: the filtered Campaigns and the two totals over exactly those
// rows. It holds no cost: that stays in the Agency Admin's cost box (ADR 0013).
type Dashboard struct {
	Campaigns            []db.ListDashboardCampaignsRow
	ApprovedDeliverables int32 // a Variant with an approved Publication Package, once however many packages or channels
	PublishedPosts       int32
	Owners               []db.ListDashboardOwnersRow // for Agency staff only: who created the Campaigns in reach
}

func optID(v int64) pgtype.Int8 { return pgtype.Int8{Int64: v, Valid: v != 0} }

// dashboardScope is the Campaigns the filter keeps among those of the actor's Brand Assignments, whatever their role: an
// Agency Admin without an assignment gets none (ADR 0008), exactly like anyone else.
func dashboardScope(ctx context.Context, q *db.Queries, actor access.Actor, f DashboardFilter) ([]db.ListDashboardCampaignsRow, []int64, error) {
	arg := db.ListDashboardCampaignsParams{
		UserID: actor.UserID, PublicationRoles: access.RolesFor(access.ReadPublication),
		ClientID: optID(f.ClientID), BrandID: optID(f.BrandID), OwnerID: optID(f.OwnerID),
		Deadline: pgtype.Date{Time: f.Deadline, Valid: !f.Deadline.IsZero()},
	}
	// shortcut: held is filtered here, after the query, with no paging; move it into the SQL when one person is assigned to thousands of Campaigns.
	all, err := q.ListDashboardCampaigns(ctx, arg)
	if err != nil {
		return nil, nil, err
	}
	rows, ids := []db.ListDashboardCampaignsRow{}, []int64{}
	for _, r := range all {
		if f.Held && !r.Held {
			continue
		}
		rows = append(rows, r)
		ids = append(ids, r.ID)
	}
	return rows, ids, nil
}

// Dashboard reads the Campaign section for the actor.
func (s *Service) Dashboard(ctx context.Context, actor access.Actor, f DashboardFilter) (Dashboard, error) {
	q := db.New(s.Pool)
	rows, ids, err := dashboardScope(ctx, q, actor, f)
	if err != nil {
		return Dashboard{}, err
	}
	counts, err := q.CountDashboardRecords(ctx, ids)
	if err != nil {
		return Dashboard{}, err
	}
	d := Dashboard{Campaigns: rows, ApprovedDeliverables: counts.Deliverables, PublishedPosts: counts.Posts, Owners: []db.ListDashboardOwnersRow{}}
	if actor.AgencyRole != "" { // a Campaign's creator is Agency staff, named by email: the Agency's people, not the Client's
		if d.Owners, err = q.ListDashboardOwners(ctx, actor.UserID); err != nil {
			return Dashboard{}, err
		}
	}
	return d, nil
}

// DashboardDeliverables lists the approved Deliverables the total counts, under the same filter.
func (s *Service) DashboardDeliverables(ctx context.Context, actor access.Actor, f DashboardFilter) ([]db.ListDashboardDeliverablesRow, error) {
	q := db.New(s.Pool)
	_, ids, err := dashboardScope(ctx, q, actor, f)
	if err != nil {
		return nil, err
	}
	return q.ListDashboardDeliverables(ctx, ids)
}

// DashboardPosts lists the published Posts the total counts, under the same filter.
func (s *Service) DashboardPosts(ctx context.Context, actor access.Actor, f DashboardFilter) ([]db.ListDashboardPostsRow, error) {
	q := db.New(s.Pool)
	_, ids, err := dashboardScope(ctx, q, actor, f)
	if err != nil {
		return nil, err
	}
	return q.ListDashboardPosts(ctx, ids)
}
