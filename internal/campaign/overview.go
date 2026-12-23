package campaign

import (
	"context"
	"slices"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/rights"
)

// RunningVariant is a Variant in production: its latest Storyboard Version is locked and has no Video Version yet.
type RunningVariant struct {
	ID                        int64
	Position                  int32
	AdID, CampaignID          int64
	CampaignName, CoreMessage string
	StoryboardVersionID       int64
	Locked                    bool
}

// OverviewSKU is a SKU on the overview panel; ReferenceVersion is its newest image Reference Version, 0 when it has none.
type OverviewSKU struct {
	ID                int64
	Name, ProductName string
	ReferenceVersion  int32
}

// Overview is the Brand's home: what its setup still lacks, what is running, and what the actor may start.
type Overview struct {
	Brand                                   db.GetBrandAccessRow
	CanManageCatalog, CanManageCampaigns    bool
	Campaigns, SKUs                         int32
	HasLockedCharacter                      bool // one a Campaign may pin: the Brand's own, or an Agency one under a valid Usage Grant
	HasVoice, HasTestScenes, HasSKUPhoto    bool
	HasClaim, HasAccount                    bool
	ApprovalReady                           bool // the mandate in force waives Approval, or names someone who can give it
	VariantsInProduction, TakesWaitingForQC int32
	Variants                                []RunningVariant // in production, newest first, at most 20
	SKUList                                 []OverviewSKU    // by name, at most 6
}

// Overview reads the Brand's home for anyone assigned to it. Counts carry no cost.
func (s *Service) Overview(ctx context.Context, actor access.Actor, brandID int64) (Overview, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadCampaigns)
	if err != nil {
		return Overview{}, err
	}
	counts, err := q.GetBrandOverviewCounts(ctx, brandID)
	if err != nil {
		return Overview{}, err
	}
	versions, err := q.ListUsableCharacterVersions(ctx, s.usable(brandID, 0))
	if err != nil {
		return Overview{}, err
	}
	claims, err := (&rights.Service{Pool: s.Pool, Now: s.Now}).ListClaims(ctx, actor, brandID)
	if err != nil {
		return Overview{}, err
	}
	mandate, err := q.GetMandateInForce(ctx, brandID)
	if err != nil {
		return Overview{}, err
	}
	approvers, err := q.ListDecidingApprovers(ctx, brandID)
	if err != nil {
		return Overview{}, err
	}
	running, err := q.ListBrandRunningVariants(ctx, brandID)
	if err != nil {
		return Overview{}, err
	}
	skus, err := q.ListBrandOverviewSKUs(ctx, brandID)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{
		Brand:              brand,
		CanManageCatalog:   access.AuthorizeBrand(brand.HeldRoles, access.ManageCatalog) == nil,
		CanManageCampaigns: access.AuthorizeBrand(brand.HeldRoles, access.ManageCampaigns) == nil,
		Campaigns:          counts.Campaigns, SKUs: counts.Skus, TakesWaitingForQC: counts.TakesWaitingForQc,
		HasLockedCharacter: slices.ContainsFunc(versions, func(v db.ListUsableCharacterVersionsRow) bool { return v.Locked }),
		HasVoice:           counts.HasVoice, HasTestScenes: counts.HasTestScenes, HasSKUPhoto: counts.HasSkuPhoto,
		HasClaim: slices.ContainsFunc(claims.Claims, func(c rights.Claim) bool { return c.Status == "active" }), HasAccount: counts.HasAccount,
		ApprovalReady: !mandate.ApprovalAndQcRequired || len(approvers) > 0,
		Variants:      make([]RunningVariant, len(running)),
		SKUList:       make([]OverviewSKU, len(skus)),
	}
	for i, r := range running {
		o.VariantsInProduction = r.VariantsInProduction
		o.Variants[i] = RunningVariant{ID: r.ID, AdID: r.AdID, CampaignID: r.CampaignID, StoryboardVersionID: r.StoryboardVersionID, Position: r.Position, CampaignName: r.CampaignName, CoreMessage: r.CoreMessage, Locked: r.Locked}
	}
	for i, k := range skus {
		o.SKUList[i] = OverviewSKU{ID: k.ID, Name: k.Name, ProductName: k.ProductName, ReferenceVersion: k.ReferenceVersion}
	}
	return o, nil
}
