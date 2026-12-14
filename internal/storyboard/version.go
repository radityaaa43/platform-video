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

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

type Asset struct {
	ID       int64
	Version  int32
	Kind     string
	Filename string // only in the choices a form offers
}

// ClaimRef is an Approved Claim a Shot's script cites, with the text of its newest version.
type ClaimRef struct {
	ID   int64
	Text string
}

// ErrVersionLocked means the Storyboard Version is locked, so nothing about it may change (HTTP 409).
var ErrVersionLocked = errors.New("storyboard version is locked")

type SceneRef struct {
	VersionID, SceneID int64
	Name               string
	Version            int32
}

// Shot is one Shot as one Storyboard Version lists it. VariantID is nil for a Shot the Ad owns and its Variants
// share; UsedBy counts the Storyboard Versions that list it. ParentShotID names the Shot this one was forked from.
type Shot struct {
	ID                                   int64
	VariantID, ParentShotID              *int64
	Role                                 string
	Position, DurationSeconds, UsedBy    int32
	Framing, Action, Dialogue, AudioMode string
	ProductionRoute, SuggestedRoute      string
	RouteChosen                          bool
	SKU                                  *SKU
	SKUAsset                             *Asset
	Scene                                *SceneRef
	SourceAssets                         []Asset
	Claims                               []ClaimRef
}

type OptionSKU struct {
	SKU
	Assets []Asset
}

type OptionScene struct {
	ID       int64
	Name     string
	Versions []SceneRef
}

// Options is what a Shot form offers: the Ad's SKUs with their reference files, the Brand's Scene versions and its
// Approved Claims that are not revoked.
type Options struct {
	SKUs   []OptionSKU
	Scenes []OptionScene
	Claims []ClaimRef
}

// VersionView is one Storyboard Version with its Shots in order. Options is nil for roles that may not edit and for a
// locked version. LockedAt and LockedBy (an email) are empty for a draft. Plan is what the lock implies for production.
type VersionView struct {
	LockedAt                        *time.Time
	LockedBy                        string
	Plan                            Plan
	Brand                           db.GetBrandAccessRow
	CanManage                       bool
	ID, VariantID, AdID, CampaignID int64
	Version, VariantPosition        int32
	CoreMessage, CampaignName       string
	TargetSeconds, TotalSeconds     int32
	Shots                           []Shot
	Options                         *Options
	// DraftedByAI marks a version the script planner drafted: an Editor must review and lock it before production.
	DraftedByAI bool
	Draft       *Draft // what the draft cost; nil for roles that may not see cost (ADR 0013)
}

// Version returns a Storyboard Version; another Brand's is as missing as an unknown one.
func (s *Service) Version(ctx context.Context, actor access.Actor, brandID, versionID int64) (VersionView, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadStoryboards)
	if err != nil {
		return VersionView{}, err
	}
	return s.loadVersion(ctx, q, brand, versionID)
}

// loadVersion is versionView with the Render Job plan.
func (s *Service) loadVersion(ctx context.Context, q *db.Queries, brand db.GetBrandAccessRow, versionID int64) (VersionView, error) {
	v, err := versionView(ctx, q, brand, versionID)
	if err != nil {
		return v, err
	}
	v.Plan, err = s.plan(ctx, q, v)
	return v, err
}

func versionView(ctx context.Context, q *db.Queries, brand db.GetBrandAccessRow, versionID int64) (VersionView, error) {
	v, err := q.GetStoryboardVersion(ctx, db.GetStoryboardVersionParams{ID: versionID, BrandID: brand.ID})
	if err != nil {
		return VersionView{}, notFound(err)
	}
	shots, err := loadShots(ctx, q, brand.ID, versionID)
	if err != nil {
		return VersionView{}, err
	}
	out := VersionView{
		Brand: brand, CanManage: canDo(brand, access.ManageStoryboards), ID: v.ID, VariantID: v.VariantID, AdID: v.AdID, CampaignID: v.CampaignID,
		Version: v.Version, VariantPosition: v.VariantPosition, CoreMessage: v.CoreMessage, CampaignName: v.CampaignName,
		TargetSeconds: v.TargetDurationSeconds, Shots: shots, DraftedByAI: v.DraftedByAi,
	}
	if v.DraftedByAi && canDo(brand, access.ReadCost) {
		d, err := q.GetAdDraft(ctx, db.GetAdDraftParams{AdID: pgtype.Int8{Int64: v.AdID, Valid: true}, BrandID: brand.ID})
		if err != nil {
			return VersionView{}, err
		}
		out.Draft = &Draft{Provider: d.Provider, Model: d.Model, EstimatedMicros: d.EstimatedCostMicros, ActualMicros: d.ActualCostMicros.Int64}
	}
	if v.LockedAt.Valid {
		out.LockedAt, out.LockedBy = &v.LockedAt.Time, v.LockedBy.String
	}
	for _, sh := range shots {
		out.TotalSeconds += sh.DurationSeconds
	}
	if out.CanManage && out.LockedAt == nil {
		if out.Options, err = options(ctx, q, brand.ID, v.AdID); err != nil {
			return VersionView{}, err
		}
	}
	return out, nil
}

func loadShots(ctx context.Context, q *db.Queries, brandID, versionID int64) ([]Shot, error) {
	rows, err := q.ListStoryboardShots(ctx, db.ListStoryboardShotsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	sources, err := q.ListStoryboardSourceAssets(ctx, db.ListStoryboardSourceAssetsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	claims, err := q.ListStoryboardShotClaims(ctx, db.ListStoryboardShotClaimsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	out := make([]Shot, len(rows))
	for i, r := range rows {
		sh := Shot{
			ID: r.ID, Role: r.Role, Position: r.Position, DurationSeconds: r.DurationSeconds, UsedBy: r.UsedBy,
			Framing: r.Framing, Action: r.Action, Dialogue: r.Dialogue, AudioMode: r.AudioMode,
			ProductionRoute: r.ProductionRoute, SuggestedRoute: SuggestRoute(r.Action), RouteChosen: r.RouteChosen,
			SourceAssets: []Asset{}, Claims: []ClaimRef{},
		}
		if r.VariantID.Valid {
			sh.VariantID = &r.VariantID.Int64
		}
		if r.ParentShotID.Valid {
			sh.ParentShotID = &r.ParentShotID.Int64
		}
		if r.SkuID.Valid {
			sh.SKU = &SKU{ID: r.SkuID.Int64, Name: r.SkuName.String, ProductName: r.ProductName.String}
		}
		if r.SkuAssetID.Valid {
			sh.SKUAsset = &Asset{ID: r.SkuAssetID.Int64, Version: r.SkuAssetVersion.Int32, Kind: r.SkuAssetKind.String}
		}
		if r.SceneVersionID.Valid {
			sh.Scene = &SceneRef{VersionID: r.SceneVersionID.Int64, SceneID: r.SceneID.Int64, Name: r.SceneName.String, Version: r.SceneVersion.Int32}
		}
		for _, a := range sources {
			if a.ShotID == r.ID {
				sh.SourceAssets = append(sh.SourceAssets, Asset{ID: a.ID, Version: a.Version, Kind: a.Kind})
			}
		}
		for _, c := range claims {
			if c.ShotID == r.ID {
				sh.Claims = append(sh.Claims, ClaimRef{ID: c.ClaimID, Text: c.Text})
			}
		}
		out[i] = sh
	}
	return out, nil
}

func options(ctx context.Context, q *db.Queries, brandID, adID int64) (*Options, error) {
	skus, err := q.ListAdSKUs(ctx, db.ListAdSKUsParams{BrandID: brandID, AdIds: []int64{adID}})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(skus))
	for i, k := range skus {
		ids[i] = k.ID
	}
	files, err := q.ListShotAssetChoices(ctx, db.ListShotAssetChoicesParams{BrandID: brandID, SkuIds: ids})
	if err != nil {
		return nil, err
	}
	scenes, err := q.ListShotSceneChoices(ctx, brandID)
	if err != nil {
		return nil, err
	}
	claims, err := q.ListShotClaimChoices(ctx, brandID)
	if err != nil {
		return nil, err
	}
	out := &Options{SKUs: []OptionSKU{}, Scenes: []OptionScene{}, Claims: []ClaimRef{}}
	for _, c := range claims {
		out.Claims = append(out.Claims, ClaimRef{ID: c.ID, Text: c.Text})
	}
	for _, k := range skus {
		o := OptionSKU{SKU: SKU{ID: k.ID, Name: k.Name, ProductName: k.ProductName}, Assets: []Asset{}}
		for _, f := range files {
			if f.SkuID == k.ID {
				o.Assets = append(o.Assets, Asset{ID: f.ID, Version: f.Version, Kind: f.Kind, Filename: f.OriginalFilename})
			}
		}
		out.SKUs = append(out.SKUs, o)
	}
	for _, sc := range scenes {
		ref := SceneRef{VersionID: sc.ID, SceneID: sc.SceneID, Name: sc.Name, Version: sc.Version}
		if n := len(out.Scenes); n > 0 && out.Scenes[n-1].ID == sc.SceneID {
			out.Scenes[n-1].Versions = append(out.Scenes[n-1].Versions, ref)
		} else {
			out.Scenes = append(out.Scenes, OptionScene{ID: sc.SceneID, Name: sc.Name, Versions: []SceneRef{ref}})
		}
	}
	return out, nil
}

// ShotInput is the specification of one Shot as the Editor writes it. A nil SKU, SKU asset or Scene version means
// none yet. An empty ProductionRoute follows the suggestion from the action's risk (SuggestRoute). ClaimIDs are the
// Approved Claims the script cites.
type ShotInput struct {
	DurationSeconds                      int
	Framing, Action, Dialogue, AudioMode string
	ProductionRoute                      string
	SKUID, SKUAssetID, SceneVersionID    *int64
	SourceAssetIDs                       []int64
	ClaimIDs                             []int64
}

func sameID(have, want *int64) bool {
	return (have == nil) == (want == nil) && (have == nil || *have == *want)
}

// sameSpec reports whether in, with the route it resolves to, leaves the Shot's creative specification as it is.
// Source assets and Claims are compared as sets; in lists them sorted and without repeats.
func (sh Shot) sameSpec(in ShotInput, route string) bool {
	var sku, asset, scene *int64
	if sh.SKU != nil {
		sku = &sh.SKU.ID
	}
	if sh.SKUAsset != nil {
		asset = &sh.SKUAsset.ID
	}
	if sh.Scene != nil {
		scene = &sh.Scene.VersionID
	}
	sources := make([]int64, len(sh.SourceAssets))
	for i, a := range sh.SourceAssets {
		sources[i] = a.ID
	}
	claims := make([]int64, len(sh.Claims))
	for i, c := range sh.Claims {
		claims[i] = c.ID
	}
	return sh.DurationSeconds == int32(in.DurationSeconds) && sh.Framing == in.Framing && sh.Action == in.Action && sh.Dialogue == in.Dialogue &&
		sh.AudioMode == in.AudioMode && sh.ProductionRoute == route && sameID(sku, in.SKUID) && sameID(asset, in.SKUAssetID) && sameID(scene, in.SceneVersionID) &&
		slices.Equal(slices.Sorted(slices.Values(sources)), in.SourceAssetIDs) && slices.Equal(claims, in.ClaimIDs)
}

func ptrInt8(v *int64) pgtype.Int8 {
	if v == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *v, Valid: true}
}

// UpdateShot rewrites the specification of a Shot in a draft Storyboard Version. A Shot the Ad owns is shared, so
// the change shows in every draft that lists it. A Shot is used once a locked Storyboard Version lists it: changing
// its creative specification then never edits it. The change forks it, a new Shot recording the original as its
// parent, which takes the original's place in this version alone; every other version keeps the original. An
// unchanged specification is no change.
func (s *Service) UpdateShot(ctx context.Context, actor access.Actor, brandID, versionID, shotID int64, in ShotInput) (Shot, error) {
	var out Shot
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		brand, err := authorize(ctx, q, actor, brandID, access.ManageStoryboards)
		if err != nil {
			return err
		}
		v, err := draftVersion(ctx, q, brandID, versionID)
		if err != nil {
			return err
		}
		if _, err := q.GetStoryboardShotPosition(ctx, db.GetStoryboardShotPositionParams{VersionID: versionID, ShotID: shotID, BrandID: brandID}); err != nil {
			return notFound(err)
		}
		in.Action, in.Dialogue = strings.TrimSpace(in.Action), strings.TrimSpace(in.Dialogue)
		in.SourceAssetIDs = slices.Compact(slices.Sorted(slices.Values(in.SourceAssetIDs)))
		in.ClaimIDs = slices.Compact(slices.Sorted(slices.Values(in.ClaimIDs)))
		bad, err := s.check(ctx, q, brandID, v.AdID, in)
		if err != nil {
			return err
		}
		if len(bad) > 0 {
			return &InvalidError{Fields: bad}
		}
		route, chosen := in.ProductionRoute, in.ProductionRoute != ""
		if !chosen {
			route = SuggestRoute(in.Action)
		}
		target, action := shotID, "shot.updated"
		// Serialises with a lock of any version listing the Shot, so "used" cannot turn true after this reads it.
		if err := q.LockShot(ctx, db.LockShotParams{ID: shotID, BrandID: brandID}); err != nil {
			return err
		}
		used, err := q.CountLockedStoryboardUses(ctx, db.CountLockedStoryboardUsesParams{ShotID: shotID, BrandID: brandID})
		if err != nil {
			return err
		}
		var meta map[string]string
		if used > 0 {
			current, err := pick(ctx, q, brandID, versionID, shotID)
			if err != nil {
				return err
			}
			if current.sameSpec(in, route) {
				out = current
				return nil
			}
			if target, err = q.ForkShot(ctx, db.ForkShotParams{VariantID: v.VariantID, ID: shotID, BrandID: brandID}); err != nil {
				return err
			}
			if err := q.ReplaceStoryboardShot(ctx, db.ReplaceStoryboardShotParams{NewShotID: target, VersionID: versionID, BrandID: brandID, ShotID: shotID}); err != nil {
				return err
			}
			action, meta = "shot.forked", map[string]string{"from": strconv.FormatInt(shotID, 10)}
		}
		if err := q.UpdateShot(ctx, db.UpdateShotParams{
			ID: target, BrandID: brandID, DurationSeconds: int32(in.DurationSeconds), Framing: in.Framing, Action: in.Action, Dialogue: in.Dialogue,
			AudioMode: in.AudioMode, ProductionRoute: route, RouteChosen: chosen, SkuID: ptrInt8(in.SKUID), SkuAssetID: ptrInt8(in.SKUAssetID),
			SceneVersionID: ptrInt8(in.SceneVersionID), UpdatedAt: pgtype.Timestamptz{Time: s.now(), Valid: true},
		}); err != nil {
			return err
		}
		if err := q.DeleteShotSourceAssets(ctx, db.DeleteShotSourceAssetsParams{ShotID: target, BrandID: brandID}); err != nil {
			return err
		}
		if err := q.InsertShotSourceAssets(ctx, db.InsertShotSourceAssetsParams{ShotID: target, BrandID: brandID, ReferenceFileIds: in.SourceAssetIDs}); err != nil {
			return err
		}
		if err := q.DeleteShotClaims(ctx, db.DeleteShotClaimsParams{ShotID: target, BrandID: brandID}); err != nil {
			return err
		}
		if err := q.InsertShotClaims(ctx, db.InsertShotClaimsParams{ShotID: target, BrandID: brandID, ClaimIds: in.ClaimIDs}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: action, Brand: brandID, SubjectType: "shot", SubjectID: target, Metadata: meta}); err != nil {
			return err
		}
		out, err = pick(ctx, q, brand.ID, versionID, target)
		return err
	})
	return out, err
}

// check names the fields of in that are out of range or point at something the Ad or Brand does not have.
func (s *Service) check(ctx context.Context, q *db.Queries, brandID, adID int64, in ShotInput) ([]string, error) {
	var bad []string
	if in.DurationSeconds < 1 || in.DurationSeconds > 60 {
		bad = append(bad, "durationSeconds")
	}
	if !slices.Contains(framings, in.Framing) {
		bad = append(bad, "framing")
	}
	if utf8.RuneCountInString(in.Action) > 1000 {
		bad = append(bad, "action")
	}
	if utf8.RuneCountInString(in.Dialogue) > 1000 {
		bad = append(bad, "dialogue")
	}
	if !slices.Contains(audioModes, in.AudioMode) {
		bad = append(bad, "audioMode")
	}
	if in.ProductionRoute != "" && !slices.Contains(routes, in.ProductionRoute) {
		bad = append(bad, "productionRoute")
	}
	skuOK := false
	if in.SKUID != nil {
		n, err := q.CountAdSKU(ctx, db.CountAdSKUParams{AdID: adID, BrandID: brandID, SkuID: *in.SKUID})
		if err != nil {
			return nil, err
		}
		if skuOK = n == 1; !skuOK {
			bad = append(bad, "skuId")
		}
	}
	// A reference file is a version of one SKU's reference pack, so it needs that SKU.
	files := func(field string, ids []int64) error {
		if len(ids) == 0 {
			return nil
		}
		if !skuOK {
			if in.SKUID == nil {
				bad = append(bad, field)
			}
			return nil
		}
		n, err := q.CountSKUReferenceFiles(ctx, db.CountSKUReferenceFilesParams{BrandID: brandID, SkuID: *in.SKUID, Ids: ids})
		if err == nil && int(n) != len(ids) {
			bad = append(bad, field)
		}
		return err
	}
	if in.SKUAssetID != nil {
		if err := files("skuAssetId", []int64{*in.SKUAssetID}); err != nil {
			return nil, err
		}
	}
	if len(in.SourceAssetIDs) > 10 {
		bad = append(bad, "sourceAssetIds")
	} else if err := files("sourceAssetIds", in.SourceAssetIDs); err != nil {
		return nil, err
	}
	if len(in.ClaimIDs) > 10 {
		bad = append(bad, "claimIds")
	} else if len(in.ClaimIDs) > 0 {
		n, err := q.CountBrandClaims(ctx, db.CountBrandClaimsParams{BrandID: brandID, Ids: in.ClaimIDs})
		if err != nil {
			return nil, err
		}
		if int(n) != len(in.ClaimIDs) {
			bad = append(bad, "claimIds")
		}
	}
	if in.SceneVersionID != nil {
		n, err := q.CountBrandSceneVersion(ctx, db.CountBrandSceneVersionParams{ID: *in.SceneVersionID, BrandID: brandID})
		if err != nil {
			return nil, err
		}
		if n != 1 {
			bad = append(bad, "sceneVersionId")
		}
	}
	return bad, nil
}

// draftVersion takes the row lock that serializes the edits of one draft, and returns the draft; a locked version
// is refused with ErrVersionLocked.
func draftVersion(ctx context.Context, q *db.Queries, brandID, versionID int64) (db.GetStoryboardVersionRow, error) {
	row, err := q.LockStoryboardVersion(ctx, db.LockStoryboardVersionParams{ID: versionID, BrandID: brandID})
	if err != nil {
		return db.GetStoryboardVersionRow{}, notFound(err)
	}
	if row.LockedAt.Valid {
		return db.GetStoryboardVersionRow{}, ErrVersionLocked
	}
	v, err := q.GetStoryboardVersion(ctx, db.GetStoryboardVersionParams{ID: versionID, BrandID: brandID})
	return v, notFound(err)
}

func pick(ctx context.Context, q *db.Queries, brandID, versionID, shotID int64) (Shot, error) {
	shots, err := loadShots(ctx, q, brandID, versionID)
	if err != nil {
		return Shot{}, err
	}
	i := slices.IndexFunc(shots, func(sh Shot) bool { return sh.ID == shotID })
	return shots[i], nil
}

// DuplicateShot copies a Shot into the Variant's Storyboard Version, right after the original. The copy belongs
// to that Variant alone, even when the original is shared, so no other Variant gains it.
func (s *Service) DuplicateShot(ctx context.Context, actor access.Actor, brandID, versionID, shotID int64) (Shot, error) {
	var out Shot
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageStoryboards); err != nil {
			return err
		}
		v, err := draftVersion(ctx, q, brandID, versionID)
		if err != nil {
			return err
		}
		pos, err := q.GetStoryboardShotPosition(ctx, db.GetStoryboardShotPositionParams{VersionID: versionID, ShotID: shotID, BrandID: brandID})
		if err != nil {
			return notFound(err)
		}
		ids, err := q.ListStoryboardShotIDs(ctx, db.ListStoryboardShotIDsParams{VersionID: versionID, BrandID: brandID})
		if err != nil {
			return err
		}
		if len(ids) >= MaxShots {
			return ErrTooManyShots
		}
		copyID, err := q.DuplicateShot(ctx, db.DuplicateShotParams{VariantID: v.VariantID, ID: shotID, BrandID: brandID})
		if err != nil {
			return err
		}
		if err := q.CopyShotSourceAssets(ctx, db.CopyShotSourceAssetsParams{NewShotID: copyID, ShotID: shotID, BrandID: brandID}); err != nil {
			return err
		}
		if err := q.CopyShotClaims(ctx, db.CopyShotClaimsParams{NewShotID: copyID, ShotID: shotID, BrandID: brandID}); err != nil {
			return err
		}
		if err := q.ShiftStoryboardShots(ctx, db.ShiftStoryboardShotsParams{VersionID: versionID, BrandID: brandID, Position: pos}); err != nil {
			return err
		}
		if err := q.InsertStoryboardShot(ctx, db.InsertStoryboardShotParams{StoryboardVersionID: versionID, BrandID: brandID, ShotID: copyID, Position: pos + 1}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "shot.duplicated", Brand: brandID, SubjectType: "shot", SubjectID: copyID, Metadata: map[string]string{"from": strconv.FormatInt(shotID, 10)}}); err != nil {
			return err
		}
		out, err = pick(ctx, q, brandID, versionID, copyID)
		return err
	})
	return out, err
}

// Reorder sets the order of the Shots of a draft Storyboard Version. shotIDs must list exactly the Shots it holds.
// The order belongs to this Variant's version alone; shared Shots keep their place in every other Variant.
func (s *Service) Reorder(ctx context.Context, actor access.Actor, brandID, versionID int64, shotIDs []int64) (VersionView, error) {
	var out VersionView
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		brand, err := authorize(ctx, q, actor, brandID, access.ManageStoryboards)
		if err != nil {
			return err
		}
		if _, err := draftVersion(ctx, q, brandID, versionID); err != nil {
			return err
		}
		have, err := q.ListStoryboardShotIDs(ctx, db.ListStoryboardShotIDsParams{VersionID: versionID, BrandID: brandID})
		if err != nil {
			return err
		}
		if !slices.Equal(slices.Sorted(slices.Values(have)), slices.Sorted(slices.Values(shotIDs))) {
			return &InvalidError{Fields: []string{"shotIds"}}
		}
		if err := q.ReorderStoryboardShots(ctx, db.ReorderStoryboardShotsParams{VersionID: versionID, BrandID: brandID, ShotIds: shotIDs}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "storyboard.reordered", Brand: brandID, SubjectType: "storyboard_version", SubjectID: versionID}); err != nil {
			return err
		}
		out, err = s.loadVersion(ctx, q, brand, versionID)
		return err
	})
	return out, err
}
