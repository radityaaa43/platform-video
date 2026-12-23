package storyboard

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// ErrDurationUnreachable means the draft's Shots cannot total the Campaign target within the seconds one Shot may have.
var ErrDurationUnreachable = errors.New("the shots cannot reach the target duration")

// The target seconds one Shot may have; the shots table checks the same range.
const (
	minShotSeconds = 1
	maxShotSeconds = 60
)

// spread brings seconds to a total of target, one second per Shot in turn, and keeps each within the allowed range. It
// reports whether the target was reached; when these Shots cannot reach it, they are left at the end of the range.
func spread(target int, seconds ...*int) bool {
	gap := target
	for _, s := range seconds {
		*s = min(max(*s, minShotSeconds), maxShotSeconds)
		gap -= *s
	}
	for gap != 0 {
		before := gap
		for _, s := range seconds {
			if gap > 0 && *s < maxShotSeconds {
				*s++
				gap--
			} else if gap < 0 && *s > minShotSeconds {
				*s--
				gap++
			}
		}
		if gap == before {
			return false
		}
	}
	return true
}

// ShotBase is a Shot of a draft and the version of it the caller saw.
type ShotBase struct {
	ShotID      int64 `json:"shotId"`
	BaseVersion int32 `json:"baseVersion"`
}

// Spread spreads the difference between a draft's total and the Campaign target over its Shots, in one transaction. The
// Shots only this version lists take it first, so the other Variants keep their totals; the rest give only what is left.
// Each change is an UpdateShot, so a used Shot forks. A target out of reach is ErrDurationUnreachable and changes nothing.
// base is the whole draft as the caller saw it, in order: when a Shot was saved, replaced, added or moved since, it fails
// with ErrChanged and changes nothing.
func (s *Service) Spread(ctx context.Context, actor access.Actor, brandID, versionID int64, base []ShotBase) (VersionView, error) {
	var out VersionView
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
		if len(base) == 0 || slices.ContainsFunc(base, func(b ShotBase) bool { return b.BaseVersion < 1 }) {
			return &InvalidError{Fields: []string{"shots"}}
		}
		// Shots can be shared: hold them so an edit through another Variant's draft cannot change the total meanwhile.
		if err := q.LockStoryboardShots(ctx, db.LockStoryboardShotsParams{VersionID: versionID, BrandID: brandID}); err != nil {
			return err
		}
		shots, err := loadShots(ctx, q, brandID, versionID)
		if err != nil {
			return err
		}
		if !slices.EqualFunc(shots, base, func(sh Shot, b ShotBase) bool { return sh.ID == b.ShotID && sh.Version == b.BaseVersion }) {
			return ErrChanged
		}
		seconds := make([]int, len(shots))
		var own, others []*int
		ownTarget := int(v.TargetDurationSeconds)
		for i, sh := range shots {
			seconds[i] = int(sh.DurationSeconds)
			if sh.UsedBy == 1 {
				own = append(own, &seconds[i])
			} else {
				others = append(others, &seconds[i])
				ownTarget -= seconds[i]
			}
		}
		if !spread(ownTarget, own...) {
			rest := int(v.TargetDurationSeconds)
			for _, sec := range own {
				rest -= *sec
			}
			if !spread(rest, others...) {
				return ErrDurationUnreachable
			}
		}
		for i, sh := range shots {
			if seconds[i] == int(sh.DurationSeconds) {
				continue
			}
			in := sh.input()
			in.DurationSeconds = seconds[i]
			if _, err := s.updateShot(ctx, q, actor, brandID, v, sh.ID, in); err != nil {
				return err
			}
		}
		out, err = s.loadVersion(ctx, q, brand, versionID)
		return err
	})
	return out, err
}

// input is the Shot's specification as an Editor would send it back unchanged.
func (sh Shot) input() ShotInput {
	in := ShotInput{BaseVersion: sh.Version, DurationSeconds: int(sh.DurationSeconds), Framing: sh.Framing, Action: sh.Action, Dialogue: sh.Dialogue, AudioMode: sh.AudioMode, ProductState: sh.ProductState}
	if sh.RouteChosen {
		in.ProductionRoute = sh.ProductionRoute
	}
	if sh.SKU != nil {
		in.SKUID = &sh.SKU.ID
	}
	if sh.SKUAsset != nil {
		in.SKUAssetID = &sh.SKUAsset.ID
	}
	if sh.Scene != nil {
		in.SceneVersionID = &sh.Scene.VersionID
	}
	for _, a := range sh.SourceAssets {
		in.SourceAssetIDs = append(in.SourceAssetIDs, a.ID)
	}
	for _, c := range sh.Claims {
		in.ClaimIDs = append(in.ClaimIDs, c.ID)
	}
	return in
}
