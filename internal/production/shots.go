package production

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// KeyframeCandidates is how many stills each Shot gets (Workflow V2 Step 08 asks for 2 to 4). TalkingCandidates is how
// many talking videos a Talking Shot gets from its locked audio (Step 10).
const (
	KeyframeCandidates = 2
	TalkingCandidates  = 2
)

// SpeechCharsPerSecond is the planning assumption behind a voice estimate: about 150 words a minute.
const SpeechCharsPerSecond = 15

// Step names of the Render Jobs of automatic production.
const (
	StepKeyframe       = "keyframe"
	StepImageToVideo   = "image_to_video"
	StepMotionTransfer = "motion_transfer"
	StepVoice          = "voice"
	StepTalkingVideo   = "talking_video"
)

// KeyframeProvider generates the stills of a Shot. Like every paid Provider it honors the idempotency key, so Find can
// tell whether a submit that timed out reached the vendor.
type KeyframeProvider interface {
	Name() string
	EstimateKeyframeMicros(provider.Keyframe) int64
	SubmitKeyframe(context.Context, provider.Keyframe) (string, error)
	Find(ctx context.Context, idempotencyKey string) (externalID string, found bool, err error)
	Status(context.Context, string) (provider.VideoStatus, error)
	Download(context.Context, string) ([]byte, error)
}

// ActionProvider animates a keyframe: image-to-video, or Motion Transfer from source assets.
type ActionProvider interface {
	Name() string
	EstimateActionMicros(provider.ActionVideo) int64
	SubmitAction(context.Context, provider.ActionVideo) (string, error)
	Find(ctx context.Context, idempotencyKey string) (externalID string, found bool, err error)
	Status(context.Context, string) (provider.VideoStatus, error)
	Download(context.Context, string) ([]byte, error)
}

// TalkingShotProvider is a TalkingVideoProvider that also says whether it holds the work of an idempotency key, so a
// submit that timed out is reconciled and never repeated.
type TalkingShotProvider interface {
	TalkingVideoProvider
	Find(ctx context.Context, idempotencyKey string) (externalID string, found bool, err error)
}

// Estimator prices the Render Jobs of a Shot. It makes no call: every method is arithmetic on a unit rate.
type Estimator interface {
	EstimateKeyframeMicros(provider.Keyframe) int64
	EstimateActionMicros(provider.ActionVideo) int64
	EstimateVoiceMicros(provider.Speech) int64
	EstimateVideoMicros(provider.TalkingVideo) int64
}

// ShotPlan is what a Shot needs from Providers: Keyframes stills, then one Action job (a step name, or "" for none). A
// Talking Shot has a Voice job instead, and Talking candidates once its audio and a still exist. A voice-over Shot has
// both a Voice job and its Action job.
type ShotPlan struct {
	Keyframes int
	Action    string
	Voice     bool
	Talking   int
}

// PlanFor decides the Render Jobs of a Shot by its Production Route (Workflow V2 Steps 08 to 10). Real Footage needs
// none: an Editor imports a licensed clip as a Take. A Talking Shot's clips are made from its locked audio (ADR 0009).
func PlanFor(route, audioMode string) ShotPlan {
	if route == "real_footage" {
		return ShotPlan{}
	}
	p := ShotPlan{Keyframes: KeyframeCandidates, Voice: audioMode == "talking" || audioMode == "voice_over"} // audio first (SOP Step 10)
	switch {
	case audioMode == "talking":
		p.Talking = TalkingCandidates
	case route == "motion_transfer":
		p.Action = StepMotionTransfer
	default:
		p.Action = StepImageToVideo
	}
	return p
}

// Jobs is how many Render Jobs the plan creates.
func (p ShotPlan) Jobs() int32 {
	n := int32(p.Keyframes + p.Talking)
	if p.Action != "" {
		n++
	}
	if p.Voice {
		n++
	}
	return n
}

// Micros is the information-only estimate of the plan for a Shot lasting seconds, in US$ micros.
func (p ShotPlan) Micros(e Estimator, seconds int) int64 {
	m := int64(p.Keyframes) * e.EstimateKeyframeMicros(provider.Keyframe{})
	if p.Action != "" {
		m += e.EstimateActionMicros(provider.ActionVideo{Route: p.Action, DurationSeconds: seconds})
	}
	if p.Voice {
		m += e.EstimateVoiceMicros(provider.Speech{Text: strings.Repeat("x", seconds*SpeechCharsPerSecond)})
	}
	m += int64(p.Talking) * e.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: int64(seconds) * 1000})
	return m
}

// KeyframeInput is what a keyframe Render Job is idempotent over: the pinned references it composes a still from.
type KeyframeInput struct {
	ShotID             int64  `json:"shot_id"`
	Candidate          int    `json:"candidate"`
	Prompt             string `json:"prompt"`
	CharacterVersionID int64  `json:"character_version_id"`
	SceneVersionID     int64  `json:"scene_version_id,omitempty"`
	SKUAssetID         int64  `json:"sku_asset_id,omitempty"`
}

// ActionInput is what an action Render Job is idempotent over.
type ActionInput struct {
	ShotID          int64   `json:"shot_id"`
	KeyframeTakeID  int64   `json:"keyframe_take_id"`
	Prompt          string  `json:"prompt"`
	DurationSeconds int     `json:"duration_seconds"`
	SourceAssetIDs  []int64 `json:"source_asset_ids,omitempty"`
}

// VoiceInput is what a voice Render Job is idempotent over: the pinned Voice Version and the words to say.
type VoiceInput struct {
	provider.Speech
	ShotID         int64 `json:"shot_id"`
	VoiceVersionID int64 `json:"voice_version_id"`
}

// TalkingShotInput is what a talking Render Job is idempotent over: the Shot's locked audio Take and the still the
// candidate animates.
type TalkingShotInput struct {
	ShotID         int64 `json:"shot_id"`
	Candidate      int   `json:"candidate"`
	AudioTakeID    int64 `json:"audio_take_id"`
	KeyframeTakeID int64 `json:"keyframe_take_id"`
}

// RenderArgs is the River job of one Render Job. The job is idempotent: running it again finds the Render Job where the
// last run left it, so a retry never submits twice.
type RenderArgs struct {
	RenderJobID int64 `json:"render_job_id"`
}

func (RenderArgs) Kind() string { return "render_job" }

type shotRow = db.GetShotForProductionRow

// jobOwner is the Brand, Campaign and Variant a Render Job is attributed to, and the user whose lock asked for it.
type jobOwner struct{ brandID, campaignID, variantID, requestedBy int64 }

func prompt(framing, action string) string { return strings.TrimSpace(framing + " " + action) }

// StartVersion creates the keyframe Render Jobs of a locked Storyboard Version in the lock's own transaction, so a lock
// that commits always has its production queued and one that rolls back leaves nothing. A Shot already produced for
// another Variant has its jobs already: its operation IDs exist, so nothing is created or charged again.
func (r *Runner) StartVersion(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error {
	q := db.New(tx)
	at, err := q.GetVersionAttribution(ctx, db.GetVersionAttributionParams{ID: versionID, BrandID: brandID})
	if err != nil {
		return err
	}
	owner := jobOwner{brandID, at.CampaignID, at.VariantID, at.LockedBy.Int64}
	shots, err := q.ListVersionProductionShots(ctx, db.ListVersionProductionShotsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return err
	}
	for _, sh := range shots {
		plan := PlanFor(sh.ProductionRoute, sh.AudioMode)
		if plan.Voice {
			if err := r.startVoice(ctx, tx, owner, sh.ID); err != nil {
				return err
			}
		}
		for c := 1; c <= plan.Keyframes; c++ {
			in := KeyframeInput{ShotID: sh.ID, Candidate: c, Prompt: prompt(sh.Framing, sh.Action), CharacterVersionID: sh.CharacterVersionID,
				SceneVersionID: sh.SceneVersionID.Int64, SKUAssetID: sh.SkuAssetID.Int64}
			est := r.Keyframes.EstimateKeyframeMicros(provider.Keyframe{})
			if err := r.createJob(ctx, tx, owner, sh.ID, StepKeyframe, fmt.Sprintf("shot-%d-keyframe-%d", sh.ID, c), r.Keyframes.Name(), est, in); err != nil {
				return err
			}
		}
	}
	return nil
}

// startVoice queues the voice Render Job of a talking or voice-over Shot: its dialogue, in the Campaign's language,
// spoken with the Voice Version the Character Version's gate pinned. Talking jobs wait for the audio it makes.
func (r *Runner) startVoice(ctx context.Context, tx pgx.Tx, o jobOwner, shotID int64) error {
	v, err := db.New(tx).GetShotVoice(ctx, db.GetShotVoiceParams{ID: shotID, BrandID: o.brandID})
	if err != nil {
		return fmt.Errorf("the Character Version of Shot %d has no locked Voice Version: %w", shotID, err)
	}
	// shortcut: the vendor voice ID is the Voice Version ID until a live adapter maps Voice Versions to vendor voices.
	in := VoiceInput{Speech: provider.Speech{VoiceID: fmt.Sprint(v.VoiceVersionID.Int64), Language: v.Language, Text: strings.TrimSpace(v.Dialogue)},
		ShotID: shotID, VoiceVersionID: v.VoiceVersionID.Int64}
	return r.createJob(ctx, tx, o, shotID, StepVoice, fmt.Sprintf("shot-%d-voice", shotID), r.Voice.Name(), r.Voice.EstimateVoiceMicros(in.Speech), in)
}

// createJob records one Render Job with its Cost Entry (the estimate, before any submit) and queues its River job. An
// operation ID that exists means the work is already planned or done, so it creates nothing.
func (r *Runner) createJob(ctx context.Context, tx pgx.Tx, o jobOwner, shotID int64, step, op, prov string, estimate int64, input any) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	q := db.New(tx)
	job, err := q.CreateShotRenderJob(ctx, db.CreateShotRenderJobParams{OperationID: op, Step: step, Provider: prov, Input: raw,
		InputChecksum: checksum(raw), EstimatedMicros: estimate, BrandID: pgtype.Int8{Int64: o.brandID, Valid: true},
		CampaignID: pgtype.Int8{Int64: o.campaignID, Valid: true}, VariantID: pgtype.Int8{Int64: o.variantID, Valid: true},
		ShotID: pgtype.Int8{Int64: shotID, Valid: true}, RequestedBy: pgtype.Int8{Int64: o.requestedBy, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if err := q.InsertCostEntry(ctx, db.InsertCostEntryParams{RenderJobID: job.ID, BrandID: o.brandID, CampaignID: o.campaignID,
		VariantID: o.variantID, ShotID: shotID, EstimatedMicros: estimate}); err != nil {
		return err
	}
	_, err = r.Client.InsertTx(ctx, tx, RenderArgs{RenderJobID: job.ID}, nil)
	return err
}

// afterKeyframe starts the action job of a Shot once none of its stills is still being made and at least one succeeded.
// The first succeeded still is the start frame: choosing among candidates belongs to Take QC.
func (r *Runner) afterKeyframe(ctx context.Context, job db.RenderJob) error {
	q := db.New(r.Pool)
	stills, err := q.ListShotKeyframes(ctx, job.ShotID)
	if err != nil {
		return err
	}
	var first int64
	for _, k := range stills {
		switch k.Status {
		case "succeeded":
			if first == 0 {
				first = k.TakeID
			}
		case "failed", "cancelled":
		default:
			return nil // another candidate is still running; its worker decides
		}
	}
	sh, err := q.GetShotForProduction(ctx, db.GetShotForProductionParams{ID: job.ShotID.Int64, BrandID: job.BrandID.Int64})
	if err != nil {
		return err
	}
	if PlanFor(sh.ProductionRoute, sh.AudioMode).Talking > 0 {
		return r.startTalking(ctx, job, sh, first)
	}
	step := PlanFor(sh.ProductionRoute, sh.AudioMode).Action
	if first == 0 || step == "" {
		return nil
	}
	in := ActionInput{ShotID: sh.ID, KeyframeTakeID: first, Prompt: prompt(sh.Framing, sh.Action), DurationSeconds: int(sh.DurationSeconds), SourceAssetIDs: sh.SourceAssetIds}
	est := r.Actions.EstimateActionMicros(provider.ActionVideo{Route: step, DurationSeconds: in.DurationSeconds})
	owner := jobOwner{job.BrandID.Int64, job.CampaignID.Int64, job.VariantID.Int64, job.RequestedBy.Int64}
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		return r.createJob(ctx, tx, owner, sh.ID, step, fmt.Sprintf("shot-%d-%s", sh.ID, step), r.Actions.Name(), est, in)
	})
}

// startTalking queues the talking candidates of a Shot from its locked audio and its first succeeded still. It runs when
// a still or the voice job ends; whichever ends last finds both and creates the jobs, the other finds one missing and does
// nothing.
func (r *Runner) startTalking(ctx context.Context, job db.RenderJob, sh shotRow, still int64) error {
	if still == 0 {
		return nil
	}
	audio, err := db.New(r.Pool).GetShotAudioTake(ctx, db.GetShotAudioTakeParams{ShotID: job.ShotID, BrandID: job.BrandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	est := r.Talking.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: audio.DurationMs})
	owner := jobOwner{job.BrandID.Int64, job.CampaignID.Int64, job.VariantID.Int64, job.RequestedBy.Int64}
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		for c := 1; c <= TalkingCandidates; c++ {
			in := TalkingShotInput{ShotID: sh.ID, Candidate: c, AudioTakeID: audio.ID, KeyframeTakeID: still}
			if err := r.createJob(ctx, tx, owner, sh.ID, StepTalkingVideo, fmt.Sprintf("shot-%d-talking-%d", sh.ID, c), r.Talking.Name(), est, in); err != nil {
				return err
			}
		}
		return nil
	})
}

// ImportFootage stores a licensed clip as a Take of a Real Footage Shot, in place of a Render Job. The clip is checked
// like every upload, the license note is required, and each import is a new immutable Take.
func (s *Service) ImportFootage(ctx context.Context, actor access.Actor, brandID, shotID int64, filename, license string, file io.Reader) (db.Take, error) {
	q := db.New(s.Pool)
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Take{}, access.ErrNotVisible
	} else if err != nil {
		return db.Take{}, err
	}
	if err := access.AuthorizeBrand(brand.HeldRoles, access.ManageStoryboards); err != nil {
		return db.Take{}, err
	}
	license = strings.TrimSpace(license)
	if license == "" || len(license) > 500 {
		return db.Take{}, catalog.ErrInvalidInput
	}
	if err := s.footageShot(ctx, q, brandID, shotID); err != nil {
		return db.Take{}, err
	}
	clip, err := s.Catalog.StageClip(ctx, brandID, "takes", file)
	if err != nil {
		return db.Take{}, err
	}
	var out db.Take
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		qt := db.New(tx)
		out, err = qt.InsertImportedTake(ctx, db.InsertImportedTakeParams{Uri: clip.Key, Checksum: clip.SHA256, DurationMs: clip.DurationMs, SizeBytes: clip.SizeBytes,
			BrandID: pgtype.Int8{Int64: brandID, Valid: true}, ShotID: pgtype.Int8{Int64: shotID, Valid: true}, LicenseNote: license,
			ImportedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}, PosterUri: clip.Poster})
		if err != nil {
			return err
		}
		if err := s.queueTakeQC(ctx, tx, out); err != nil {
			return err
		}
		return audit.Record(ctx, qt, audit.Event{Actor: actor.UserID, Action: "take.imported", Brand: brandID, SubjectType: "take", SubjectID: out.ID,
			Metadata: map[string]string{"shot_id": fmt.Sprint(shotID), "filename": filename}})
	})
	return out, err
}

// footageShot checks the Shot exists in the Brand, is a Real Footage Shot and is used by a locked Storyboard Version.
func (s *Service) footageShot(ctx context.Context, q *db.Queries, brandID, shotID int64) error {
	sh, err := q.GetShotForProduction(ctx, db.GetShotForProductionParams{ID: shotID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	locked, err := q.ShotIsInLockedVersion(ctx, db.ShotIsInLockedVersionParams{ShotID: shotID, BrandID: brandID})
	if err != nil {
		return err
	}
	if sh.ProductionRoute != "real_footage" || !locked {
		return ErrNotFootageShot
	}
	return nil
}

// ErrNotFootageShot means the Shot is not a Real Footage Shot of a locked Storyboard Version, so it takes no import.
var ErrNotFootageShot = errors.New("shot does not take an imported clip")
