package storyboard

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/rights"
)

// GateGap is one Step 06 condition a draft does not meet yet, with a line for the Editor. ShotID is zero for a
// condition about the whole timeline.
type GateGap struct {
	Check   string // timeline, shot_purpose, shot_assets, sku_image, motion_reference, voice, claim, hook or cta
	Message string // Indonesian, shown as is
	ShotID  int64
}

// GateError is the refusal to lock a Storyboard Version while conditions are unmet (HTTP 409).
type GateError struct{ Missing []GateGap }

func (*GateError) Error() string { return "storyboard version gate not passed" }

// PlanShot is what locking asks production to do for one Shot. RenderJobs is 0 and NotChargedAgain true when another
// locked version already produces the Shot. RenderJobs is also 0 for a Real Footage Shot, which takes an imported clip.
// EstimatedMicros is nil for roles that may not lock.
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

// Plan is the Render Jobs a Storyboard Version's lock implies: the keyframe candidates of each Shot and its action job
// by Production Route (production.PlanFor), and none for a Shot another locked version already produces. The preview
// is computed, never stored; the lock then creates exactly these jobs. Estimate is nil for roles that may not lock.
type Plan struct {
	RenderJobs int32
	Estimate   *PlanEstimate
	Shots      []PlanShot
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
	out := Plan{Shots: make([]PlanShot, len(v.Shots))}
	var total int64
	for i, sh := range v.Shots {
		p := PlanShot{ShotID: sh.ID, Position: sh.Position}
		var micros int64
		steps := production.PlanFor(sh.ProductionRoute, sh.AudioMode)
		p.NotChargedAgain = slices.Contains(charged, sh.ID)
		if p.NotChargedAgain && steps.Voice && steps.Keyframes == 0 {
			// A Real Footage Shot locked before its speech was made (#297) has no voice job yet: this lock buys it.
			c, err := q.CountShotAttempts(ctx, db.CountShotAttemptsParams{ShotID: pgtype.Int8{Int64: sh.ID, Valid: true}, Steps: []string{production.StepVoice}})
			if err != nil {
				return Plan{}, err
			}
			p.NotChargedAgain = c.Attempts > 0
		}
		if !p.NotChargedAgain {
			p.RenderJobs = steps.Jobs()
			micros = steps.Micros(s.estimator(), int(sh.DurationSeconds))
		}
		if v.CanManage {
			p.EstimatedMicros = &micros
		}
		out.RenderJobs += p.RenderJobs
		total += micros
		out.Shots[i] = p
	}
	if v.CanManage {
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
// can be: that the Shot says something, that its reference files fit its Production Route, and that its speech has a vendor voice.
func (s *Service) gaps(ctx context.Context, q *db.Queries, actor access.Actor, v VersionView, variantID int64) ([]GateGap, error) {
	gaps := []GateGap{} // empty, never nil: a nil list means "not computed" to VersionView.LockGaps
	if v.TotalSeconds != v.TargetSeconds {
		gaps = append(gaps, GateGap{Check: "timeline", Message: fmt.Sprintf("Total durasi %d detik belum sama dengan target %d detik.", v.TotalSeconds, v.TargetSeconds)})
	}
	claims := rights.Service{Pool: s.Pool, Now: s.Now}
	voiceID, err := q.GetAdVoiceVersionVoiceID(ctx, db.GetAdVoiceVersionVoiceIDParams{AdID: v.AdID, BrandID: v.Brand.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// Only a Voice Version saved before voice IDs were asked for is refused; no Voice Version at all is not this check's.
	noVoiceID := err == nil && !voiceID.Valid
	var fileIDs []int64
	for _, sh := range v.Shots {
		if sh.SKUAsset != nil {
			fileIDs = append(fileIDs, sh.SKUAsset.ID)
		}
		for _, a := range sh.SourceAssets {
			fileIDs = append(fileIDs, a.ID)
		}
	}
	available, err := q.ListAvailableReferenceIDs(ctx, db.ListAvailableReferenceIDsParams{BrandID: v.Brand.ID, Ids: fileIDs})
	if err != nil {
		return nil, err
	}
	isMotion := func(a Asset) bool { return a.Kind == "video" && slices.Contains(available, a.ID) }
	for _, sh := range v.Shots {
		name := fmt.Sprintf("Shot %d, %s", sh.Position, roleNames[sh.Role])
		if sh.Action == "" && sh.Dialogue == "" {
			gaps = append(gaps, GateGap{Check: "shot_purpose", ShotID: sh.ID, Message: name + ": tujuan belum ditulis. Isi aksi atau dialog."})
		} else if sh.Dialogue == "" && production.PlanFor(sh.ProductionRoute, sh.AudioMode).Voice { // its voice job would have nothing to say
			gaps = append(gaps, GateGap{Check: "shot_purpose", ShotID: sh.ID, Message: name + ": dialog belum ditulis. Isi dialog, atau ubah audionya menjadi tanpa suara."})
		}
		if sh.SKUAsset == nil {
			gaps = append(gaps, GateGap{Check: "shot_assets", ShotID: sh.ID, Message: name + ": aset SKU belum dipilih."})
		} else if !slices.Contains(available, sh.SKUAsset.ID) {
			gaps = append(gaps, GateGap{Check: "shot_assets", ShotID: sh.ID, Message: name + ": aset SKU sudah dihapus. Pilih file referensi lain."})
		} else if sh.ProductionRoute != RouteRealFootage && sh.SKUAsset.Kind != "image" { // stills are generated from it
			gaps = append(gaps, GateGap{Check: "sku_image", ShotID: sh.ID, Message: name + ": aset SKU bukan gambar. Pilih file referensi berupa gambar."})
		}
		if sh.ProductionRoute == RouteMotionTransfer && !slices.ContainsFunc(sh.SourceAssets, isMotion) {
			gaps = append(gaps, GateGap{Check: "motion_reference", ShotID: sh.ID, Message: name + ": belum ada video referensi gerakan untuk Motion Transfer. Pilih video di Aset sumber."})
		}
		if noVoiceID && production.PlanFor(sh.ProductionRoute, sh.AudioMode).Voice {
			gaps = append(gaps, GateGap{Check: "voice", ShotID: sh.ID, Message: name + ": Voice Version Character ini belum punya ElevenLabs voice ID. Impor Voice Version baru dengan voice ID-nya."})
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
				gaps = append(gaps, GateGap{Check: "claim", ShotID: sh.ID, Message: fmt.Sprintf("%s mengutip klaim #%d yang %s.", name, c.ID, claimReasons[val.Reason])})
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
// who locked and when, and queues the version's production in the same transaction: no further user action starts it.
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
		if s.Production != nil {
			if err := s.Production.StartVersion(ctx, tx, brandID, versionID); err != nil {
				return err
			}
		}
		out, err = s.loadVersion(ctx, q, brand, versionID)
		return err
	})
	return out, err
}
