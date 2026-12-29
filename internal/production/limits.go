package production

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// The step types a Generation Limit counts: a Shot's stills, and its action clips (image-to-video and Motion Transfer
// together, so changing the Production Route does not reset the count).
const (
	LimitKeyframe = "keyframe"
	LimitAction   = "action"
	LimitTalking  = "talking"
)

// MaxExtension is how many attempts one extension may add, the same ceiling as a limit in the Brand Mandate.
const MaxExtension = 10

// Outcomes of asking for one more attempt.
const (
	OutcomeStarted           = "started"
	OutcomeAwaitingExtension = "awaiting_limit_extension"
)

var (
	// ErrNotRegenerable means the Shot makes no clip here: a Real Footage Shot takes an imported clip instead.
	ErrNotRegenerable = errors.New("shot has nothing to regenerate")
	// ErrAttemptInFlight means an attempt of the same step is still running, so another would race it.
	ErrAttemptInFlight = errors.New("an attempt of this Shot is still running")
	// ErrNotAwaitingExtension means the Shot is not stopped at the limit of that step.
	ErrNotAwaitingExtension = errors.New("shot is not waiting for a limit extension")
	ErrInvalidExtension     = errors.New("extension must add 1 to 10 attempts to the keyframe, action or talking step")
)

// Attempt is the answer to a request for one more attempt at a Shot: started (a Render Job, with its estimate shown as
// information) or stopped at the Generation Limit, waiting for an Editor.
type Attempt struct {
	Outcome         string
	Step            string
	RenderJobID     int64
	EstimatedMicros int64
}

func limitSteps(step string) []string {
	switch step {
	case LimitKeyframe:
		return []string{StepKeyframe}
	case LimitTalking: // the voice job is the locked audio, not a candidate
		return []string{StepTalkingVideo}
	}
	return []string{StepImageToVideo, StepMotionTransfer}
}

// NextStep is the step a regeneration of a Shot runs: its action clip once a still has passed Take QC to animate, else a
// still. "" means a regeneration makes no still or clip here (Real Footage; retryVoice handles its speech).
func NextStep(plan ShotPlan, stillPassed, audioReady bool) string {
	switch {
	case plan.Keyframes == 0:
		return ""
	case plan.Talking > 0 && stillPassed && audioReady:
		return LimitTalking
	case plan.Action != "" && stillPassed:
		return LimitAction
	}
	return LimitKeyframe
}

// Allowed is how many attempts the Brand Mandate gives a Shot for a step before anything is extended.
func Allowed(g mandate.GenerationLimit, step string) int {
	switch step {
	case LimitKeyframe:
		return g.StillsMax
	case LimitTalking:
		return g.TalkingTakes
	}
	return g.ActionCorrectionRounds
}

// Regenerate is Selective Regeneration: it asks for one more attempt at one Shot of a locked Storyboard Version, with
// the specification unchanged, which makes a new Take beside the old ones. Other Shots, Takes and Video Versions are not
// touched. Cost never stops it (ADR-0013); only the Generation Limit does. A talking attempt is sent with expressiveness
// ("" means high).
func (r *Runner) Regenerate(ctx context.Context, actor access.Actor, brandID, versionID, shotID int64, expressiveness string) (Attempt, error) {
	q := db.New(r.Pool)
	if err := r.authorize(ctx, q, actor, brandID, access.ManageStoryboards); err != nil {
		return Attempt{}, err
	}
	expressiveness, err := talkingSetting(expressiveness)
	if err != nil {
		return Attempt{}, err
	}
	at, err := q.GetVersionShotAttribution(ctx, db.GetVersionShotAttributionParams{VersionID: versionID, BrandID: brandID, ShotID: shotID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Attempt{}, access.ErrNotVisible
	} else if err != nil {
		return Attempt{}, err
	}
	sh, err := q.GetShotForProduction(ctx, db.GetShotForProductionParams{ID: shotID, BrandID: brandID})
	if err != nil {
		return Attempt{}, err
	}
	var out Attempt
	err = pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		qt := db.New(tx)
		if _, err := qt.LockShotForAttempt(ctx, db.LockShotForAttemptParams{ID: shotID, BrandID: brandID}); err != nil {
			return err
		}
		owner := jobOwner{brandID, at.CampaignID, at.VariantID, actor.UserID}
		retried := false
		if out, retried, err = r.retryVoice(ctx, tx, owner, sh); retried || err != nil {
			return err
		}
		step, err := r.nextStep(ctx, qt, brandID, sh)
		if err != nil {
			return err
		}
		out, err = r.tryAttempt(ctx, tx, owner, sh, versionID, step, expressiveness)
		return err
	})
	return out, err
}

// ExtendLimit is an Editor's Generation Limit Override: it adds attempts to a stopped Shot, records the audited action
// (there is no approval step) and resumes the Shot with the attempt that was waiting, a talking one sent with
// expressiveness ("" means high).
func (r *Runner) ExtendLimit(ctx context.Context, actor access.Actor, brandID, shotID int64, step string, attempts int, expressiveness string) (Attempt, error) {
	q := db.New(r.Pool)
	if err := r.authorize(ctx, q, actor, brandID, access.ExtendGenerationLimit); err != nil {
		return Attempt{}, err
	}
	expressiveness, err := talkingSetting(expressiveness)
	if err != nil {
		return Attempt{}, err
	}
	if (step != LimitKeyframe && step != LimitAction && step != LimitTalking) || attempts < 1 || attempts > MaxExtension {
		return Attempt{}, ErrInvalidExtension
	}
	sh, err := q.GetShotForProduction(ctx, db.GetShotForProductionParams{ID: shotID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Attempt{}, access.ErrNotVisible
	} else if err != nil {
		return Attempt{}, err
	}
	var out Attempt
	err = pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		qt := db.New(tx)
		if _, err := qt.LockShotForAttempt(ctx, db.LockShotForAttemptParams{ID: shotID, BrandID: brandID}); err != nil {
			return err
		}
		versionID, err := qt.ExtendShotLimit(ctx, db.ExtendShotLimitParams{ShotID: shotID, BrandID: brandID, Step: step, Attempts: int32(attempts)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotAwaitingExtension
		} else if err != nil {
			return err
		}
		if err := qt.ResolveLimitNotifications(ctx, db.ResolveLimitNotificationsParams{ShotID: shotID, Step: step}); err != nil {
			return err
		}
		if err := audit.Record(ctx, qt, audit.Event{Actor: actor.UserID, Action: "shot.limit_extended", Brand: brandID, SubjectType: "shot", SubjectID: shotID,
			Metadata: map[string]string{"step": step, "attempts": fmt.Sprint(attempts)}}); err != nil {
			return err
		}
		at, err := qt.GetVersionShotAttribution(ctx, db.GetVersionShotAttributionParams{VersionID: versionID.Int64, BrandID: brandID, ShotID: shotID})
		if err != nil {
			return err
		}
		c, err := qt.CountShotAttempts(ctx, db.CountShotAttemptsParams{ShotID: pgInt(shotID), Steps: limitSteps(step)})
		if err != nil {
			return err
		}
		job, err := r.startAttempt(ctx, tx, jobOwner{brandID, at.CampaignID, at.VariantID, actor.UserID}, sh, step, int(c.Attempts), expressiveness)
		out = Attempt{Outcome: OutcomeStarted, Step: step, RenderJobID: job.ID, EstimatedMicros: job.EstimatedCostMicros}
		return err
	})
	return out, err
}

// talkingSetting is the expressiveness a talking attempt asks for: high unless the calmer low is chosen.
func talkingSetting(expressiveness string) (string, error) {
	switch expressiveness {
	case "", ExpressivenessHigh:
		return ExpressivenessHigh, nil
	case ExpressivenessLow:
		return ExpressivenessLow, nil
	}
	return "", ErrInvalidExpressiveness
}

func (r *Runner) authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, action access.BrandAction) error {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	return access.AuthorizeBrand(brand.HeldRoles, action)
}

// retryVoice asks for a Shot's speech again, inside the caller's transaction with the Shot locked. The speech is the first
// need of a Shot whose every voice job failed or was cancelled, and no Generation Limit counts these jobs. It reports
// false when the speech is not what a regeneration should make. Only Selective Regeneration calls it: Automated QC must
// never buy speech again by itself.
func (r *Runner) retryVoice(ctx context.Context, tx pgx.Tx, o jobOwner, sh shotRow) (Attempt, bool, error) {
	plan := PlanFor(sh.ProductionRoute, sh.AudioMode)
	if !plan.Voice {
		return Attempt{}, false, nil
	}
	q := db.New(tx)
	c, err := q.CountShotAttempts(ctx, db.CountShotAttemptsParams{ShotID: pgInt(sh.ID), Steps: []string{StepVoice}})
	if err != nil || c.Attempts == 0 {
		return Attempt{}, false, err
	}
	if _, err := q.GetShotAudioTake(ctx, db.GetShotAudioTakeParams{ShotID: pgInt(sh.ID), BrandID: pgInt(o.brandID)}); !errors.Is(err, pgx.ErrNoRows) {
		return Attempt{}, false, err
	}
	if c.InFlight > 0 {
		// A retry in flight refuses every request, so a second press buys nothing else. While the first voice job runs,
		// only Real Footage and a Talking Shot with a passed still have nothing left to make.
		if c.Attempts > 1 || plan.Keyframes == 0 {
			return Attempt{}, false, ErrAttemptInFlight
		}
		_, err := q.GetShotFirstPassedKeyframe(ctx, pgInt(sh.ID))
		if errors.Is(err, pgx.ErrNoRows) || err == nil && plan.Talking == 0 {
			return Attempt{}, false, nil
		} else if err != nil {
			return Attempt{}, false, err
		}
		return Attempt{}, false, ErrAttemptInFlight
	}
	op := fmt.Sprintf("shot-%d-voice-%d", sh.ID, c.Attempts+1)
	if err := r.startVoice(ctx, tx, o, sh.ID, op); err != nil {
		return Attempt{}, false, err
	}
	job, err := q.GetRenderJobByOperation(ctx, op)
	return Attempt{Outcome: OutcomeStarted, Step: StepVoice, RenderJobID: job.ID, EstimatedMicros: job.EstimatedCostMicros}, true, err
}

// nextStep picks what a regeneration of the Shot makes, from the plan of its route and its stills.
func (r *Runner) nextStep(ctx context.Context, q *db.Queries, brandID int64, sh shotRow) (string, error) {
	_, err := q.GetShotFirstPassedKeyframe(ctx, pgInt(sh.ID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	passed := err == nil
	_, audioErr := q.GetShotAudioTake(ctx, db.GetShotAudioTakeParams{ShotID: pgInt(sh.ID), BrandID: pgInt(brandID)})
	if audioErr != nil && !errors.Is(audioErr, pgx.ErrNoRows) {
		return "", audioErr
	}
	step := NextStep(PlanFor(sh.ProductionRoute, sh.AudioMode), passed, audioErr == nil)
	if step == "" {
		return "", ErrNotRegenerable
	}
	return step, nil
}

// tryAttempt asks for one more attempt of step, inside the caller's transaction with the Shot locked: at the limit it stops
// the Shot and tells the Editors once, otherwise it queues the Render Job.
func (r *Runner) tryAttempt(ctx context.Context, tx pgx.Tx, o jobOwner, sh shotRow, versionID int64, step, expressiveness string) (Attempt, error) {
	q := db.New(tx)
	c, err := q.CountShotAttempts(ctx, db.CountShotAttemptsParams{ShotID: pgInt(sh.ID), Steps: limitSteps(step)})
	if err != nil {
		return Attempt{}, err
	}
	if c.InFlight > 0 {
		return Attempt{}, ErrAttemptInFlight
	}
	m, err := mandate.InForce(ctx, q, o.brandID)
	if err != nil {
		return Attempt{}, err
	}
	extra, err := q.GetShotLimitExtra(ctx, db.GetShotLimitExtraParams{ShotID: sh.ID, Step: step})
	if err != nil {
		return Attempt{}, err
	}
	if int(c.Attempts) >= Allowed(m.GenerationLimit, step)+int(extra) { // failed attempts count too
		n, err := q.StopShotAtLimit(ctx, db.StopShotAtLimitParams{ShotID: sh.ID, BrandID: o.brandID, Step: step, VersionID: pgInt(versionID)})
		if err == nil && n > 0 {
			err = q.NotifyEditorsOfLimit(ctx, db.NotifyEditorsOfLimitParams{BrandID: o.brandID, ShotID: sh.ID, VersionID: versionID, Step: step})
		}
		return Attempt{Outcome: OutcomeAwaitingExtension, Step: step}, err
	}
	job, err := r.startAttempt(ctx, tx, o, sh, step, int(c.Attempts), expressiveness)
	return Attempt{Outcome: OutcomeStarted, Step: step, RenderJobID: job.ID, EstimatedMicros: job.EstimatedCostMicros}, err
}

// startAttempt queues attempt number done+1 of step. Its operation ID follows the first attempts' naming, so it is
// unique and a repeat finds the job instead of making a second one. A talking attempt is sent with expressiveness.
func (r *Runner) startAttempt(ctx context.Context, tx pgx.Tx, o jobOwner, sh shotRow, step string, done int, expressiveness string) (db.RenderJob, error) {
	q := db.New(tx)
	n := done + 1
	var op, name string
	var est int64
	var in any
	if step == LimitKeyframe {
		op, name = fmt.Sprintf("shot-%d-keyframe-%d", sh.ID, n), StepKeyframe
		k, err := keyframeInput(ctx, q, o.brandID, sh)
		if err != nil {
			return db.RenderJob{}, err
		}
		k.Candidate, in = n, k
		est = r.Keyframes.EstimateKeyframeMicros(provider.Keyframe{})
	} else {
		first, err := q.GetShotFirstPassedKeyframe(ctx, pgInt(sh.ID)) // 0 while no still has passed Take QC
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return db.RenderJob{}, err
		}
		if step == LimitTalking {
			audio, err := q.GetShotAudioTake(ctx, db.GetShotAudioTakeParams{ShotID: pgInt(sh.ID), BrandID: pgInt(o.brandID)})
			if errors.Is(err, pgx.ErrNoRows) || first == 0 {
				return db.RenderJob{}, ErrNotRegenerable
			} else if err != nil {
				return db.RenderJob{}, err
			}
			in, err := talkingInput(ctx, q, sh.ID, n, audio, first, expressiveness)
			if err != nil {
				return db.RenderJob{}, err
			}
			est := r.Talking.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: audio.DurationMs})
			return r.queue(ctx, tx, o, sh.ID, StepTalkingVideo, fmt.Sprintf("shot-%d-talking-%d", sh.ID, n), r.Talking.Name(), est, in)
		}
		name = PlanFor(sh.ProductionRoute, sh.AudioMode).Action
		if first == 0 || name == "" {
			return db.RenderJob{}, ErrNotRegenerable
		}
		op = fmt.Sprintf("shot-%d-%s", sh.ID, name) // the first one is named as afterKeyframe names it
		if n > 1 {
			op = fmt.Sprintf("%s-%d", op, n)
		}
		if in, err = actionInput(ctx, q, o.brandID, sh, name, first); err != nil {
			return db.RenderJob{}, err
		}
		est = r.Actions.EstimateActionMicros(provider.ActionVideo{Route: name, DurationSeconds: int(sh.DurationSeconds)})
	}
	prov := r.Keyframes.Name()
	if step == LimitAction {
		prov = r.Actions.Name()
	}
	return r.queue(ctx, tx, o, sh.ID, name, op, prov, est, in)
}

// queue creates the Render Job and returns it.
func (r *Runner) queue(ctx context.Context, tx pgx.Tx, o jobOwner, shotID int64, name, op, prov string, est int64, in any) (db.RenderJob, error) {
	if err := r.createJob(ctx, tx, o, shotID, name, op, prov, est, in); err != nil {
		return db.RenderJob{}, err
	}
	return db.New(tx).GetRenderJobByOperation(ctx, op)
}

func pgInt(v int64) pgtype.Int8 { return pgtype.Int8{Int64: v, Valid: true} }
