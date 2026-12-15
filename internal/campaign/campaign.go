// Package campaign owns a Brand's Campaigns: the Workflow V2 brief (Step 06), the default Character Version and the
// SKUs a Campaign pins, and the promised Deliverables. The Access module decides who may read or change them
// (ADR 0008). Cost totals are part of a Campaign only for the roles that may read cost (ADR 0013).
package campaign

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/cost"
	"github.com/radityaaa43/platform-video/internal/db"
)

var (
	ErrNameTaken = errors.New("campaign name already used")
	// ErrVersionNotLocked means the chosen Character Version is still a draft: only a locked one may be pinned.
	ErrVersionNotLocked = errors.New("character version not locked")
)

// InvalidError lists the brief fields that failed validation, by their JSON names.
type InvalidError struct{ Fields []string }

func (e *InvalidError) Error() string { return "invalid campaign: " + strings.Join(e.Fields, ", ") }

type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time // injectable clock for Usage Grant validity; nil means time.Now
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Channels a Campaign may target.
var Channels = []string{"instagram", "tiktok"}

// Input is the brief as written. Deadline is "YYYY-MM-DD".
type Input struct {
	Name, Goal, Audience      string
	Channels                  []string
	TargetDurationSeconds     int
	Language, Tone, CTA       string
	Deadline                  string
	DeliverableTarget         int
	DefaultCharacterVersionID int64
	SKUIDs                    []int64
}

type Character struct {
	VersionID, CharacterID int64
	Name                   string
	Version                int32
	AgencyOwned            bool
}

type SKU struct {
	ID                int64
	Name, ProductName string
}

type Campaign struct {
	ID                    int64
	Name, Goal, Audience  string
	Channels              []string
	TargetDurationSeconds int32
	Language, Tone, CTA   string
	Deadline              time.Time
	DeliverableTarget     int32
	DeliverablesDelivered int32 // Variants with a package that passed QC and its mandate, counted once
	DefaultCharacter      Character
	SKUs                  []SKU
	CreatedAt, UpdatedAt  time.Time
	Cost                  *cost.Shared // nil for roles that may not see cost
}

// View is Campaigns with the Brand and whether the actor may change them.
type View struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
	Campaigns []Campaign
}

// Options is what the form of someone who may change Campaigns offers: the locked Character Versions the Brand may
// pin and the Brand's SKUs.
type Options struct {
	Characters []Character
	SKUs       []SKU
}

func authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, action access.BrandAction) (db.GetBrandAccessRow, error) {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return brand, access.ErrNotVisible
	}
	if err != nil {
		return brand, err
	}
	return brand, access.AuthorizeBrand(brand.HeldRoles, action)
}

func (s *Service) List(ctx context.Context, actor access.Actor, brandID int64) (View, error) {
	return s.view(ctx, actor, brandID, pgtype.Int8{})
}

// Get returns a View of the one Campaign; another Brand's Campaign is as missing as an unknown one.
func (s *Service) Get(ctx context.Context, actor access.Actor, brandID, campaignID int64) (View, error) {
	v, err := s.view(ctx, actor, brandID, pgtype.Int8{Int64: campaignID, Valid: true})
	if err == nil && len(v.Campaigns) == 0 {
		return View{}, access.ErrNotVisible
	}
	return v, err
}

func (s *Service) view(ctx context.Context, actor access.Actor, brandID int64, campaignID pgtype.Int8) (View, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadCampaigns)
	if err != nil {
		return View{}, err
	}
	cs, err := load(ctx, q, brandID, campaignID)
	if err == nil && access.AuthorizeBrand(brand.HeldRoles, access.ReadCost) == nil {
		var totals map[int64]cost.Shared
		if totals, err = cost.Campaigns(ctx, q, brandID); err == nil {
			for i := range cs {
				t := totals[cs[i].ID]
				cs[i].Cost = &t
			}
		}
	}
	return View{Brand: brand, CanManage: access.AuthorizeBrand(brand.HeldRoles, access.ManageCampaigns) == nil, Campaigns: cs}, err
}

func load(ctx context.Context, q *db.Queries, brandID int64, campaignID pgtype.Int8) ([]Campaign, error) {
	rows, err := q.ListCampaigns(ctx, db.ListCampaignsParams{BrandID: brandID, CampaignID: campaignID})
	if err != nil {
		return nil, err
	}
	skus, err := q.ListCampaignSKUs(ctx, brandID)
	if err != nil {
		return nil, err
	}
	out := make([]Campaign, len(rows))
	for i, r := range rows {
		out[i] = Campaign{
			ID: r.ID, Name: r.Name, Goal: r.Goal, Audience: r.Audience, Channels: r.Channels,
			TargetDurationSeconds: r.TargetDurationSeconds, Language: r.Language, Tone: r.Tone, CTA: r.Cta,
			Deadline: r.Deadline.Time, DeliverableTarget: r.DeliverableTarget, DeliverablesDelivered: r.DeliverablesDelivered,
			DefaultCharacter: Character{VersionID: r.DefaultCharacterVersionID, CharacterID: r.CharacterID, Name: r.CharacterName, Version: r.CharacterVersion, AgencyOwned: r.CharacterAgencyOwned},
			SKUs:             []SKU{}, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
		}
		for _, k := range skus {
			if k.CampaignID == r.ID {
				out[i].SKUs = append(out[i].SKUs, SKU{ID: k.ID, Name: k.Name, ProductName: k.ProductName})
			}
		}
	}
	return out, nil
}

// Options lists what a Campaign form offers. Only someone who may change Campaigns asks for it.
func (s *Service) Options(ctx context.Context, actor access.Actor, brandID int64) (Options, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ManageCampaigns); err != nil {
		return Options{}, err
	}
	versions, err := q.ListUsableCharacterVersions(ctx, s.usable(brandID, 0))
	if err != nil {
		return Options{}, err
	}
	skus, err := q.ListBrandSKUs(ctx, brandID)
	if err != nil {
		return Options{}, err
	}
	products, err := q.ListBrandProducts(ctx, brandID)
	if err != nil {
		return Options{}, err
	}
	out := Options{Characters: []Character{}, SKUs: []SKU{}}
	for _, v := range versions {
		if v.Locked {
			out.Characters = append(out.Characters, Character{VersionID: v.ID, CharacterID: v.CharacterID, Name: v.Name, Version: v.Version, AgencyOwned: v.AgencyOwned})
		}
	}
	for _, k := range skus {
		i := slices.IndexFunc(products, func(p db.ListBrandProductsRow) bool { return p.ID == k.ProductID })
		out.SKUs = append(out.SKUs, SKU{ID: k.ID, Name: k.Name, ProductName: products[i].Name})
	}
	return out, nil
}

func (s *Service) usable(brandID, versionID int64) db.ListUsableCharacterVersionsParams {
	return db.ListUsableCharacterVersionsParams{
		VersionID: pgtype.Int8{Int64: versionID, Valid: versionID != 0}, BrandID: brandID,
		Now: pgtype.Timestamptz{Time: s.now(), Valid: true},
	}
}

func (s *Service) Create(ctx context.Context, actor access.Actor, brandID int64, in Input) (Campaign, error) {
	return s.write(ctx, actor, brandID, 0, in)
}

// Update replaces the brief, the pinned Character Version and the SKU set of one Campaign.
func (s *Service) Update(ctx context.Context, actor access.Actor, brandID, campaignID int64, in Input) (Campaign, error) {
	return s.write(ctx, actor, brandID, campaignID, in)
}

// write creates a Campaign, or updates one when campaignID is not zero.
func (s *Service) write(ctx context.Context, actor access.Actor, brandID, campaignID int64, in Input) (Campaign, error) {
	var out Campaign
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageCampaigns); err != nil {
			return err
		}
		in, deadline, fields := clean(in)
		// The Brand may pin only a Character Version it owns or holds a valid Usage Grant for. One that does not
		// resolve is reported as an unknown id, whether it is missing, another Brand's or an ungranted Agency one.
		pinLocked := false
		switch {
		case in.DefaultCharacterVersionID <= 0: // 0 would make the query list every version
			fields = append(fields, "defaultCharacterVersionId")
		case keepsPin(ctx, q, brandID, campaignID, in.DefaultCharacterVersionID):
			pinLocked = true // a locked version stays locked; only a new pin needs the Usage Grant
		default:
			versions, err := q.ListUsableCharacterVersions(ctx, s.usable(brandID, in.DefaultCharacterVersionID))
			if err != nil {
				return err
			}
			if len(versions) == 0 {
				fields = append(fields, "defaultCharacterVersionId")
			} else {
				pinLocked = versions[0].Locked
			}
		}
		if !slices.Contains(fields, "skuIds") {
			n, err := q.CountBrandSKUIDs(ctx, db.CountBrandSKUIDsParams{BrandID: brandID, Ids: in.SKUIDs})
			if err != nil {
				return err
			}
			if int(n) != len(in.SKUIDs) {
				fields = append(fields, "skuIds")
			}
		}
		if len(fields) > 0 {
			return &InvalidError{Fields: fields}
		}
		if !pinLocked {
			return ErrVersionNotLocked
		}

		action := "campaign.created"
		if campaignID == 0 {
			id, err := q.InsertCampaign(ctx, db.InsertCampaignParams{
				BrandID: brandID, Name: in.Name, Goal: in.Goal, Audience: in.Audience, Channels: in.Channels,
				TargetDurationSeconds: int32(in.TargetDurationSeconds), Language: in.Language, Tone: in.Tone, Cta: in.CTA,
				Deadline: deadline, DeliverableTarget: int32(in.DeliverableTarget), DefaultCharacterVersionID: in.DefaultCharacterVersionID,
				CreatedBy: actor.UserID,
			})
			if err != nil {
				return mapWriteError(err)
			}
			campaignID = id
		} else {
			action = "campaign.updated"
			_, err := q.UpdateCampaign(ctx, db.UpdateCampaignParams{
				ID: campaignID, BrandID: brandID, Name: in.Name, Goal: in.Goal, Audience: in.Audience, Channels: in.Channels,
				TargetDurationSeconds: int32(in.TargetDurationSeconds), Language: in.Language, Tone: in.Tone, Cta: in.CTA,
				Deadline: deadline, DeliverableTarget: int32(in.DeliverableTarget), DefaultCharacterVersionID: in.DefaultCharacterVersionID,
				UpdatedAt: pgtype.Timestamptz{Time: s.now(), Valid: true},
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return access.ErrNotVisible // another Brand's Campaign is as missing as an unknown one
			}
			if err != nil {
				return mapWriteError(err)
			}
			if err := q.DeleteCampaignSKUs(ctx, db.DeleteCampaignSKUsParams{CampaignID: campaignID, BrandID: brandID}); err != nil {
				return err
			}
		}
		if err := q.InsertCampaignSKUs(ctx, db.InsertCampaignSKUsParams{CampaignID: campaignID, BrandID: brandID, SkuIds: in.SKUIDs}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: action, Brand: brandID, SubjectType: "campaign", SubjectID: campaignID, Metadata: map[string]string{"name": in.Name}}); err != nil {
			return err
		}
		cs, err := load(ctx, q, brandID, pgtype.Int8{Int64: campaignID, Valid: true})
		if err != nil {
			return err
		}
		out = cs[0]
		return nil
	})
	return out, err
}

// keepsPin reports whether the Campaign already pins versionID. A Usage Grant that has since ended must not stop an
// Account Manager editing the rest of the brief, so only a new pin is checked against it.
func keepsPin(ctx context.Context, q *db.Queries, brandID, campaignID, versionID int64) bool {
	if campaignID == 0 {
		return false
	}
	cs, err := load(ctx, q, brandID, pgtype.Int8{Int64: campaignID, Valid: true})
	return err == nil && len(cs) == 1 && cs[0].DefaultCharacter.VersionID == versionID
}

func mapWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrNameTaken
	}
	return err
}

// clean trims the brief, drops repeated SKU ids and channels, and names the fields that are missing or out of range.
func clean(in Input) (Input, pgtype.Date, []string) {
	var bad []string
	text := func(field string, v *string, max int) {
		*v = strings.TrimSpace(*v)
		if *v == "" || utf8.RuneCountInString(*v) > max {
			bad = append(bad, field)
		}
	}
	text("name", &in.Name, 100)
	text("goal", &in.Goal, 1000)
	text("audience", &in.Audience, 1000)
	text("tone", &in.Tone, 300)
	text("cta", &in.CTA, 300)
	slices.Sort(in.Channels)
	in.Channels = slices.Compact(in.Channels)
	if len(in.Channels) == 0 || slices.ContainsFunc(in.Channels, func(c string) bool { return !slices.Contains(Channels, c) }) {
		bad = append(bad, "channels")
	}
	if in.TargetDurationSeconds < 5 || in.TargetDurationSeconds > 180 {
		bad = append(bad, "targetDurationSeconds")
	}
	if in.Language != "id" && in.Language != "en" {
		bad = append(bad, "language")
	}
	day, err := time.Parse(time.DateOnly, in.Deadline)
	if err != nil {
		bad = append(bad, "deadline")
	}
	if in.DeliverableTarget < 1 || in.DeliverableTarget > 1000 {
		bad = append(bad, "deliverableTarget")
	}
	slices.Sort(in.SKUIDs)
	in.SKUIDs = slices.Compact(in.SKUIDs)
	if len(in.SKUIDs) == 0 || len(in.SKUIDs) > 50 {
		bad = append(bad, "skuIds")
	}
	return in, pgtype.Date{Time: day, Valid: err == nil}, bad
}
