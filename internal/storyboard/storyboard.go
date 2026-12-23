// Package storyboard owns the Ad of a Campaign, its Variants and their draft Storyboard Versions: the Shots an Ad
// shares between its Variants, the hook and CTA Shots each Variant owns, and the order a Variant shows them in. The
// Access module decides who may read or change them (ADR 0008). Cost appears only as information: the
// estimate for whoever starts the work, the totals for an Agency Admin (ADR 0013); nothing here calls a Provider or stops work on cost.
package storyboard

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/cost"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/publication"
)

// MaxVariants is the most Variants one "Buat storyboard" creates; MaxShots the most Shots one Storyboard Version holds.
const (
	MaxVariants = 10
	MaxShots    = 20
)

// ErrTooManyShots means a Storyboard Version already holds MaxShots Shots.
var ErrTooManyShots = errors.New("storyboard version is full")

// ErrLastShot means the Shot is the only one its Storyboard Version lists, so it cannot be removed.
var ErrLastShot = errors.New("storyboard version would be empty")

// InvalidError lists the input fields that failed validation, by their JSON names.
type InvalidError struct{ Fields []string }

func (e *InvalidError) Error() string {
	return "invalid storyboard input: " + strings.Join(e.Fields, ", ")
}

var (
	framings      = []string{"", "wide", "medium", "close_up"}
	audioModes    = []string{"talking", "voice_over", "silent"}
	productStates = []string{"closed", "open", "in_use"}
)

// slot is one Shot of the Workflow V2 order a new storyboard starts from. Shared slots belong to the Ad and are
// referenced by every Variant; the others are written once per Variant.
type slot struct {
	role    string
	shared  bool
	seconds int
	audio   string
}

var template = []slot{
	{"hook", false, 3, "talking"},
	{"product_reveal", true, 4, "voice_over"},
	{"demonstration", true, 6, "voice_over"},
	{"result_detail", true, 4, "voice_over"},
	{"cta", false, 3, "talking"},
}

// Estimator prices work from the Provider rates. It makes no call: both methods are arithmetic on a unit rate.
type Estimator interface {
	production.Estimator
	EstimateVoiceMicros(provider.Speech) int64
	EstimateVideoMicros(provider.TalkingVideo) int64
}

// Starter hands a locked Storyboard Version to production inside the lock's transaction.
type Starter interface {
	StartVersion(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error
}

type Service struct {
	Pool       *pgxpool.Pool
	Estimator  Estimator     // nil means the Fake Provider's rates
	Planner    ScriptPlanner // nil means "Draf dengan AI" is unavailable
	Production Starter       // nil means a lock queues no Render Job; cmd/api always sets it
	Now        func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) estimator() Estimator {
	if s.Estimator != nil {
		return s.Estimator
	}
	return &provider.Fake{}
}

// Estimate is what the default template costs, in US$ micros: the shared Shots once, and each Variant's own Shots.
// It is information only (ADR 0013).
type Estimate struct {
	Currency         string
	SharedMicros     int64
	PerVariantMicros int64
}

func (s *Service) estimate() Estimate {
	e := s.estimator()
	out := Estimate{Currency: "USD"}
	for _, sl := range template {
		m := e.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: int64(sl.seconds) * 1000})
		if sl.audio != "silent" {
			m += e.EstimateVoiceMicros(provider.Speech{Text: strings.Repeat("x", sl.seconds*production.SpeechCharsPerSecond)})
		}
		if sl.shared {
			out.SharedMicros += m
		} else {
			out.PerVariantMicros += m
		}
	}
	return out
}

type SKU struct {
	ID                int64
	Name, ProductName string
}

type Character struct {
	VersionID, CharacterID int64
	Name                   string
	Version                int32
	AgencyOwned            bool
}

type VariantSummary struct {
	ID, StoryboardVersionID                int64
	Position, Version, TotalSeconds, Shots int32
	Cost                                   *cost.Totals  // its own Shots only; nil for anyone but an Agency Admin
	State                                  string        // StateDraft, StateLocked or StateVideoReady, of its latest Storyboard Version
	Video                                  *VideoSummary // its newest Video Version; nil without one, and for a role that may not see video
	PublicationStatus                      string        // the furthest of its packages (publication.VariantStatuses); "" until one is submitted
}

// VideoSummary is where a Variant's newest Video Version stands. QC is "PASS", "FAIL" or "" (not reviewed). Approval is the
// worst state across its submitted packages ("revision_requested", "pending", "approved", "not_required") or "" when none
// is submitted. Publication is "published", "scheduled" or "".
type VideoSummary struct {
	ID                        int64
	Version                   int32
	HasPoster                 bool
	QC, Approval, Publication string
}

// How far a Variant's latest Storyboard Version has come. A role that may not see Video Versions never gets StateVideoReady.
const (
	StateDraft      = "draft"
	StateLocked     = "locked"
	StateVideoReady = "video_ready"
)

type AdSummary struct {
	ID          int64
	CoreMessage string
	CreatedAt   time.Time
	Variants    []VariantSummary
	Cost        *cost.Shared // the whole Ad with its shared Shots counted once; nil for anyone but an Agency Admin
}

// AdList is a Campaign's Ads. Estimate is nil for roles that may not create a storyboard.
type AdList struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
	Ads       []AdSummary
	Estimate  *Estimate
}

// AdView is one Ad with the Campaign it belongs to and the Character Version and SKUs its Variants inherit.
type AdView struct {
	Brand         db.GetBrandAccessRow
	CanManage     bool
	CampaignID    int64
	CampaignName  string
	TargetSeconds int32
	Ad            AdSummary
	Character     Character
	SKUs          []SKU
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

func canDo(brand db.GetBrandAccessRow, action access.BrandAction) bool {
	return access.AuthorizeBrand(brand.HeldRoles, action) == nil
}

// notFound turns a missing row into the answer for a resource the actor may not know about.
func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	}
	return err
}

// List returns the Ads of one Campaign with their Variants.
func (s *Service) List(ctx context.Context, actor access.Actor, brandID, campaignID int64) (AdList, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadStoryboards)
	if err != nil {
		return AdList{}, err
	}
	if _, err := q.GetStoryboardCampaign(ctx, db.GetStoryboardCampaignParams{ID: campaignID, BrandID: brandID}); err != nil {
		return AdList{}, notFound(err)
	}
	ads, err := summaries(ctx, q, brand, campaignID, 0)
	if err == nil && access.SeesCostTotals(actor) {
		err = addCosts(ctx, q, brandID, campaignID, ads)
	}
	if err != nil {
		return AdList{}, err
	}
	out := AdList{Brand: brand, CanManage: canDo(brand, access.ManageStoryboards), Ads: ads}
	if out.CanManage {
		e := s.estimate()
		out.Estimate = &e
	}
	return out, nil
}

// summaries loads the Ads of a Campaign (or just adID when it is not zero) with their Variants.
func summaries(ctx context.Context, q *db.Queries, brand db.GetBrandAccessRow, campaignID, adID int64) ([]AdSummary, error) {
	brandID, video := brand.ID, canDo(brand, access.ReadVideo)
	rows, err := q.ListCampaignAds(ctx, db.ListCampaignAdsParams{CampaignID: campaignID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if adID == 0 || r.ID == adID {
			ids = append(ids, r.ID)
		}
	}
	variants, err := q.ListAdVariants(ctx, db.ListAdVariantsParams{BrandID: brandID, AdIds: ids})
	if err != nil {
		return nil, err
	}
	statuses, err := publication.VariantStatuses(ctx, q, brand, ids)
	if err != nil {
		return nil, err
	}
	videos := map[int64]*VideoSummary{}
	if video {
		vs, err := q.ListAdVariantVideos(ctx, db.ListAdVariantVideosParams{BrandID: brandID, AdIds: ids})
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			videos[v.VariantID] = &VideoSummary{ID: v.ID, Version: v.Version, HasPoster: v.HasPoster, QC: v.Qc, Approval: v.Approval, Publication: v.Publication}
		}
	}
	out := []AdSummary{}
	for _, r := range rows {
		if !slices.Contains(ids, r.ID) {
			continue
		}
		a := AdSummary{ID: r.ID, CoreMessage: r.CoreMessage, CreatedAt: r.CreatedAt.Time, Variants: []VariantSummary{}}
		for _, v := range variants {
			if v.AdID == r.ID {
				state := StateDraft
				if v.Locked {
					state = StateLocked
				}
				if v.HasVideo && video {
					state = StateVideoReady
				}
				a.Variants = append(a.Variants, VariantSummary{ID: v.ID, StoryboardVersionID: v.StoryboardVersionID, Position: v.Position, Version: v.Version, TotalSeconds: v.TotalSeconds, Shots: v.ShotCount, State: state, Video: videos[v.ID], PublicationStatus: statuses[v.ID]})
			}
		}
		out = append(out, a)
	}
	return out, nil
}

// addCosts sets the totals of the Ads and their Variants. A Variant's total is its own Shots only.
func addCosts(ctx context.Context, q *db.Queries, brandID, campaignID int64, ads []AdSummary) error {
	adCosts, err := cost.Ads(ctx, q, brandID, campaignID)
	if err != nil {
		return err
	}
	variantCosts, err := cost.Variants(ctx, q, brandID, campaignID)
	if err != nil {
		return err
	}
	for i := range ads {
		t := adCosts[ads[i].ID]
		ads[i].Cost = &t
		for j := range ads[i].Variants {
			v := variantCosts[ads[i].Variants[j].ID]
			ads[i].Variants[j].Cost = &v
		}
	}
	return nil
}

// Get returns one Ad of a Campaign; another Brand's Ad is as missing as an unknown one.
func (s *Service) Get(ctx context.Context, actor access.Actor, brandID, campaignID, adID int64) (AdView, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadStoryboards)
	if err != nil {
		return AdView{}, err
	}
	return adView(ctx, q, actor, brand, campaignID, adID)
}

func adView(ctx context.Context, q *db.Queries, actor access.Actor, brand db.GetBrandAccessRow, campaignID, adID int64) (AdView, error) {
	a, err := q.GetAd(ctx, db.GetAdParams{ID: adID, BrandID: brand.ID, CampaignID: campaignID})
	if err != nil {
		return AdView{}, notFound(err)
	}
	ads, err := summaries(ctx, q, brand, campaignID, adID)
	if err == nil && access.SeesCostTotals(actor) {
		err = addCosts(ctx, q, brand.ID, campaignID, ads)
	}
	if err != nil {
		return AdView{}, err
	}
	skus, err := q.ListAdSKUs(ctx, db.ListAdSKUsParams{BrandID: brand.ID, AdIds: []int64{adID}})
	if err != nil {
		return AdView{}, err
	}
	v := AdView{
		Brand: brand, CanManage: canDo(brand, access.ManageStoryboards), CampaignID: campaignID, CampaignName: a.CampaignName,
		TargetSeconds: a.TargetDurationSeconds, Ad: ads[0],
		Character: Character{VersionID: a.CharacterVersionID, CharacterID: a.CharacterID, Name: a.CharacterName, Version: a.CharacterVersion, AgencyOwned: a.CharacterAgencyOwned},
		SKUs:      []SKU{},
	}
	for _, k := range skus {
		v.SKUs = append(v.SKUs, SKU{ID: k.ID, Name: k.Name, ProductName: k.ProductName})
	}
	return v, nil
}

// CreateInput is "Buat storyboard": the core message, how to start and how many Variants X to make. In "manual" mode
// ("Tulis sendiri") the Shots start empty, in the Workflow V2 order; in "ai" mode ("Draf dengan AI") the script
// planner drafts them and the Storyboard Versions are marked as drafted by AI.
type CreateInput struct {
	CoreMessage string
	Mode        string // "manual" or "ai"
	Variants    int
}

// clean trims the input and lists the fields that failed validation.
func clean(in CreateInput) (CreateInput, error) {
	in.CoreMessage = strings.TrimSpace(in.CoreMessage)
	var bad []string
	if in.CoreMessage == "" || utf8.RuneCountInString(in.CoreMessage) > 500 {
		bad = append(bad, "coreMessage")
	}
	if in.Mode != "manual" && in.Mode != "ai" {
		bad = append(bad, "mode")
	}
	if in.Variants < 1 || in.Variants > MaxVariants {
		bad = append(bad, "variants")
	}
	if len(bad) > 0 {
		return in, &InvalidError{Fields: bad}
	}
	return in, nil
}

// shotSpec is what a new Shot starts with: blank in manual mode, drafted by the planner in AI mode.
type shotSpec struct {
	seconds                   int
	framing, action, dialogue string
	audio                     string
	sceneVersionID            int64
	claimIDs                  []int64
}

func specOf(s provider.ScriptShot) shotSpec {
	return shotSpec{s.Seconds, s.Framing, s.Action, s.Dialogue, s.AudioMode, s.SceneVersionID, s.ClaimIDs}
}

// Create makes one Ad and X Variants, each with a draft Storyboard Version, in one transaction. The Ad pins the
// Campaign's default Character Version and SKUs; it owns the shared Shots, each Variant its hook and CTA.
func (s *Service) Create(ctx context.Context, actor access.Actor, brandID, campaignID int64, in CreateInput) (AdView, error) {
	var d *drafted
	if in.Mode == "ai" {
		var err error
		if d, err = s.draft(ctx, actor, brandID, campaignID, in); err != nil {
			return AdView{}, err
		}
	}
	var out AdView
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		brand, err := authorize(ctx, q, actor, brandID, access.ManageStoryboards)
		if err != nil {
			return err
		}
		campaign, err := q.GetStoryboardCampaign(ctx, db.GetStoryboardCampaignParams{ID: campaignID, BrandID: brandID})
		if err != nil {
			return notFound(err)
		}
		if in, err = clean(in); err != nil {
			return err
		}
		if d != nil {
			fitScript(int(campaign.TargetDurationSeconds), &d.script)
		}

		adID, err := q.InsertAd(ctx, db.InsertAdParams{BrandID: brandID, CampaignID: campaignID, CoreMessage: in.CoreMessage, CharacterVersionID: campaign.DefaultCharacterVersionID, CreatedBy: actor.UserID})
		if err != nil {
			return err
		}
		if err := q.InsertAdSKUsFromCampaign(ctx, db.InsertAdSKUsFromCampaignParams{AdID: adID, CampaignID: campaignID, BrandID: brandID}); err != nil {
			return err
		}
		// New Shots start on the Ad's first SKU and its newest reference file.
		sku, err := q.GetAdDefaultSKU(ctx, db.GetAdDefaultSKUParams{AdID: adID, BrandID: brandID})
		if err != nil {
			return err
		}
		newShot := func(sl slot, variantID int64, sp shotSpec) (int64, error) {
			id, err := q.InsertShot(ctx, db.InsertShotParams{
				BrandID: brandID, AdID: adID, VariantID: pgtype.Int8{Int64: variantID, Valid: variantID != 0}, Role: sl.role,
				DurationSeconds: int32(sp.seconds), Framing: sp.framing, Action: sp.action, Dialogue: sp.dialogue, AudioMode: sp.audio,
				ProductionRoute: SuggestRoute(sp.action),
				SkuID:           pgtype.Int8{Int64: sku.SkuID, Valid: true}, SkuAssetID: pgtype.Int8{Int64: sku.AssetID, Valid: sku.AssetID != 0},
				SceneVersionID: pgtype.Int8{Int64: sp.sceneVersionID, Valid: sp.sceneVersionID != 0},
			})
			if err != nil || len(sp.claimIDs) == 0 {
				return id, err
			}
			return id, q.InsertShotClaims(ctx, db.InsertShotClaimsParams{ShotID: id, BrandID: brandID, ClaimIds: sp.claimIDs})
		}
		blank := func(sl slot) shotSpec { return shotSpec{seconds: sl.seconds, audio: sl.audio} }
		shared := map[string]int64{}
		for i, sl := range template {
			if sl.shared {
				sp := blank(sl)
				if d != nil {
					sp = specOf(d.script.Shared[i-1]) // the shared slots follow the hook in the template
				}
				if shared[sl.role], err = newShot(sl, 0, sp); err != nil {
					return err
				}
			}
		}
		for i := 1; i <= in.Variants; i++ {
			variantID, err := q.InsertVariant(ctx, db.InsertVariantParams{BrandID: brandID, AdID: adID, Position: int32(i)})
			if err != nil {
				return err
			}
			versionID, err := q.InsertStoryboardVersion(ctx, db.InsertStoryboardVersionParams{BrandID: brandID, VariantID: variantID, CreatedBy: actor.UserID, DraftedByAi: d != nil})
			if err != nil {
				return err
			}
			for pos, sl := range template {
				shotID := shared[sl.role]
				if !sl.shared {
					sp := blank(sl)
					if d != nil {
						sp = specOf(d.script.Variants[i-1].Hook)
						if sl.role == "cta" {
							sp = specOf(d.script.Variants[i-1].CTA)
						}
					}
					if shotID, err = newShot(sl, variantID, sp); err != nil {
						return err
					}
				}
				if err := q.InsertStoryboardShot(ctx, db.InsertStoryboardShotParams{StoryboardVersionID: versionID, BrandID: brandID, ShotID: shotID, Position: int32(pos + 1)}); err != nil {
					return err
				}
			}
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "storyboard.created", Brand: brandID, SubjectType: "ad", SubjectID: adID, Metadata: map[string]string{"variants": strconv.Itoa(in.Variants), "mode": in.Mode}}); err != nil {
			return err
		}
		if d != nil { // the operation row was committed before the paid call; this only links it to the Ad
			if err := q.LinkStoryboardDraft(ctx, db.LinkStoryboardDraftParams{ID: d.id, BrandID: brandID, AdID: pgtype.Int8{Int64: adID, Valid: true}}); err != nil {
				return err
			}
		}
		out, err = adView(ctx, q, actor, brand, campaignID, adID)
		return err
	})
	if err != nil && d != nil { // the paid call stays on record: its row keeps the actual cost and says the save failed
		_ = s.failDraft(ctx, actor, brandID, campaignID, d, &DraftError{Code: "save_failed", Err: err})
	}
	return out, err
}
