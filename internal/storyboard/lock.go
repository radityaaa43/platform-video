package storyboard

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/rights"
)

// GateGap is one Step 06 condition a draft does not meet yet, with a line for the Editor. ShotID is zero for a
// condition about the whole timeline.
type GateGap struct {
	Check   string // timeline, shot_purpose, shot_assets, claim, hook or cta
	Message string // Indonesian, shown as is
	ShotID  int64
}

// GateError is the refusal to lock a Storyboard Version while conditions are unmet (HTTP 409).
type GateError struct{ Missing []GateGap }

func (*GateError) Error() string { return "storyboard version gate not passed" }

// PlanShot is what locking asks production to do for one Shot. RenderJobs is 0 and NotChargedAgain true when another
// locked version already produces the Shot. EstimatedMicros is nil for roles that may not see cost.
type PlanShot struct {
	ShotID          int64
	Position        int32
	NotChargedAgain bool
	RenderJobs      int32
	EstimatedMicros *int64
}

// PlanEstimate is the information-only total of the new Render Jobs, in US$ micros (ADR 0013).
type PlanEstimate struct {
	Currency string
	Micros   int64
}

// Plan is the Render Jobs a Storyboard Version's lock implies: a voice and a video job per Shot unless the Shot is
// silent, and none for a Shot another locked version already produces. It is computed, never stored: locking
// creates no Render Job and calls no Provider (production starts from the locked version). Estimate is nil for
// roles that may not see cost.
type Plan struct {
	RenderJobs int32
	Estimate   *PlanEstimate
	Shots      []PlanShot
}

// shotMicros prices the jobs of one Shot, like estimate does for the default template.
func (s *Service) shotMicros(sh Shot) int64 {
	e := s.estimator()
	m := e.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: int64(sh.DurationSeconds) * 1000})
	if sh.AudioMode != "silent" {
		m += e.EstimateVoiceMicros(provider.Speech{Text: strings.Repeat("x", int(sh.DurationSeconds)*speechCharsPerSecond)})
	}
	return m
}

func (s *Service) plan(ctx context.Context, q *db.Queries, v VersionView) (Plan, error) {
	var lockedAt pgtype.Timestamptz
	if v.LockedAt != nil {
		lockedAt = pgtype.Timestamptz{Time: *v.LockedAt, Valid: true}
	}
	charged, err := q.ListChargedShotIDs(ctx, db.ListChargedShotIDsParams{VersionID: v.ID, BrandID: v.Brand.ID, LockedAt: lockedAt})
	if err != nil {
		return Plan{}, err
	}
	cost := canDo(v.Brand, access.ReadCost)
	out := Plan{Shots: make([]PlanShot, len(v.Shots))}
	var total int64
	for i, sh := range v.Shots {
		p := PlanShot{ShotID: sh.ID, Position: sh.Position}
		var micros int64
		if p.NotChargedAgain = slices.Contains(charged, sh.ID); !p.NotChargedAgain {
			p.RenderJobs = 1 // the video
			if sh.AudioMode != "silent" {
				p.RenderJobs++ // and its voice
			}
			micros = s.shotMicros(sh)
		}
		if cost {
			p.EstimatedMicros = &micros
		}
		out.RenderJobs += p.RenderJobs
		total += micros
		out.Shots[i] = p
	}
	if cost {
		out.Estimate = &PlanEstimate{Currency: "USD", Micros: total}
	}
	return out, nil
}

// claimReasons says in Indonesian why an Approved Claim is not valid; the keys are rights.Validity reasons.
var claimReasons = map[string]string{
	"revoked":      "sudah dicabut",
	"out_of_scope": "tidak berlaku untuk SKU Shot ini",
	"not_started":  "belum berlaku",
	"expired":      "sudah kedaluwarsa",
}

// gaps lists every Step 06 condition the draft does not meet, in the order an Editor reads the storyboard. A Shot's
// duration, audio mode and Production Route cannot be missing (the database requires them), so the gate checks what
// can be: that the Shot says something, and that it names a SKU reference file.
func (s *Service) gaps(ctx context.Context, q *db.Queries, actor access.Actor, v VersionView, variantID int64) ([]GateGap, error) {
	var gaps []GateGap
	if v.TotalSeconds != v.TargetSeconds {
		gaps = append(gaps, GateGap{Check: "timeline", Message: fmt.Sprintf("Total durasi %d detik belum sama dengan target %d detik.", v.TotalSeconds, v.TargetSeconds)})
	}
	claims := rights.Service{Pool: s.Pool, Now: s.Now}
	for _, sh := range v.Shots {
		name := fmt.Sprintf("Shot %d, %s", sh.Position, roleNames[sh.Role])
		if sh.Action == "" && sh.Dialogue == "" {
			gaps = append(gaps, GateGap{Check: "shot_purpose", ShotID: sh.ID, Message: name + ": tujuan belum ditulis. Isi aksi atau dialog."})
		}
		if sh.SKUAsset == nil {
			gaps = append(gaps, GateGap{Check: "shot_assets", ShotID: sh.ID, Message: name + ": aset SKU belum dipilih."})
		}
		if sh.SKU == nil {
			continue // without a SKU there is nothing to judge a Claim's scope against; the missing asset is already reported
		}
		for _, c := range sh.Claims {
			val, err := claims.ClaimValidityIn(ctx, q, actor, v.Brand.ID, c.ID, sh.SKU.ID, time.Time{})
			if err != nil {
				return nil, err
			}
			if !val.Valid {
				gaps = append(gaps, GateGap{Check: "claim", ShotID: sh.ID, Message: fmt.Sprintf("%s mengutip Approved Claim #%d yang %s.", name, c.ID, claimReasons[val.Reason])})
			}
		}
	}
	siblings, err := q.ListSiblingHooksAndCTAs(ctx, db.ListSiblingHooksAndCTAsParams{AdID: v.AdID, BrandID: v.Brand.ID, VariantID: variantID})
	if err != nil {
		return nil, err
	}
	for _, sh := range v.Shots {
		if sh.Role != "hook" && sh.Role != "cta" || sh.Action == "" && sh.Dialogue == "" {
			continue
		}
		for _, o := range siblings {
			if o.Role == sh.Role && same(o.Action, sh.Action) && same(o.Dialogue, sh.Dialogue) {
				gaps = append(gaps, GateGap{Check: sh.Role, ShotID: sh.ID, Message: fmt.Sprintf("%s sama dengan %s Variant %d. Tulis %s yang berbeda.", roleNames[sh.Role], roleNames[sh.Role], o.VariantPosition, roleNames[sh.Role])})
				break
			}
		}
	}
	return gaps, nil
}

var roleNames = map[string]string{"hook": "Hook", "product_reveal": "Product reveal", "demonstration": "Demonstration", "result_detail": "Result detail", "cta": "CTA"}

func same(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }

// Lock locks a draft once the Workflow V2 Step 06 gate holds; otherwise it returns a *GateError listing every unmet
// condition. The gate and the lock are one transaction on the version's row, so no edit lands between them. It records
// who locked and when, and creates no Render Job: production starts from the locked version.
func (s *Service) Lock(ctx context.Context, actor access.Actor, brandID, versionID int64) (VersionView, error) {
	var out VersionView
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		brand, err := authorize(ctx, q, actor, brandID, access.ManageStoryboards)
		if err != nil {
			return err
		}
		row, err := draftVersion(ctx, q, brandID, versionID)
		if err != nil {
			return err
		}
		// Shots can be shared: hold them so an edit through another Variant's draft cannot change one under the gate.
		if err := q.LockStoryboardShots(ctx, db.LockStoryboardShotsParams{VersionID: versionID, BrandID: brandID}); err != nil {
			return err
		}
		draft, err := versionView(ctx, q, brand, versionID)
		if err != nil {
			return err
		}
		missing, err := s.gaps(ctx, q, actor, draft, row.VariantID)
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			return &GateError{Missing: missing}
		}
		if err := q.SetStoryboardVersionLocked(ctx, db.SetStoryboardVersionLockedParams{ID: versionID, BrandID: brandID, LockedAt: pgtype.Timestamptz{Time: s.now(), Valid: true}, LockedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "storyboard.locked", Brand: brandID, SubjectType: "storyboard_version", SubjectID: versionID}); err != nil {
			return err
		}
		out, err = s.loadVersion(ctx, q, brand, versionID)
		return err
	})
	return out, err
}
