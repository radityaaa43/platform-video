// Package production runs Render Jobs against Providers: idempotent by
// operation ID, capped before submit, audio-first, and never retried blindly.
package production

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	stdimage "image" // named so: the package tests declare image
	_ "image/jpeg"   // a Character Study's still may be a JPEG
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/prompt"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// VoiceProvider produces locked speech.
type VoiceProvider interface {
	Name() string
	EstimateVoiceMicros(provider.Speech) int64
	Synthesize(context.Context, provider.Speech) (provider.Audio, error)
}

// TalkingVideoProvider animates a still from external audio.
type TalkingVideoProvider interface {
	Name() string
	EstimateVideoMicros(provider.TalkingVideo) int64
	Submit(context.Context, provider.TalkingVideo) (string, error)
	Status(context.Context, string) (provider.VideoStatus, error)
	Download(context.Context, string) ([]byte, error)
}

var (
	ErrOperationConflict  = errors.New("operation ID already used with different input")
	ErrInvalidOperationID = errors.New("operation ID must be 1-255 characters of [A-Za-z0-9_:.-]")
	ErrAudioNotApproved   = errors.New("talking video needs an audio Take from a succeeded voice job with pronunciation QC PASS")
)

// Operation IDs double as vendor idempotency keys, so use the strictest vendor charset.
var operationID = regexp.MustCompile(`^[A-Za-z0-9_:.-]{1,255}$`)

type Service struct {
	Pool     *pgxpool.Pool
	MediaDir string           // where M1 jobs keep their Takes
	Storage  storage.Storage  // where a Brand's Takes live; nil keeps them in MediaDir
	Catalog  *catalog.Service // checks and stores an imported clip; needed only by ImportFootage
	// AutoQC queues Automated QC of each video Take and keyframe still in the transaction that stores it; nil queues none.
	AutoQC TakeQCQueue
	// Assembly queues assembly of the Storyboard Versions a Shot's arriving speech may complete; nil queues none.
	Assembly interface {
		QueueAssembly(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error
	}
}

// TakeQCQueue inserts the Automated QC job of a Take in tx; the Runner does. The job decides whether anything is due.
type TakeQCQueue interface {
	QueueTakeQC(ctx context.Context, tx pgx.Tx, brandID, takeID int64) error
}

// queueTakeQC queues Automated QC for a video Take or keyframe still that a Brand's Shot owns.
func (s *Service) queueTakeQC(ctx context.Context, tx pgx.Tx, t db.Take) error {
	if s.AutoQC == nil || t.Kind != "video" && t.Kind != "image" || !t.BrandID.Valid || !t.ShotID.Valid {
		return nil
	}
	return s.AutoQC.QueueTakeQC(ctx, tx, t.BrandID.Int64, t.ID)
}

// queueAssemblyForSpeech queues assembly of every locked Storyboard Version listing the Shot the audio Take belongs to. The
// job decides whether the inputs are complete, so this and a Selected Take set at the same moment cannot miss each other.
func (s *Service) queueAssemblyForSpeech(ctx context.Context, tx pgx.Tx, t db.Take) error {
	if s.Assembly == nil || !t.BrandID.Valid || !t.ShotID.Valid {
		return nil
	}
	versions, err := db.New(tx).ListLockedVersionIDsOfShot(ctx, db.ListLockedVersionIDsOfShotParams{ShotID: t.ShotID.Int64, BrandID: t.BrandID.Int64})
	if err != nil {
		return err
	}
	for _, v := range versions {
		if err := s.Assembly.QueueAssembly(ctx, tx, t.BrandID.Int64, v); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) q() *db.Queries { return db.New(s.Pool) }

// TalkingInput is what a talking_video Render Job is idempotent over.
type TalkingInput struct {
	AudioTakeID   int64  `json:"audio_take_id"`
	ImagePath     string `json:"image_path"`
	ImageChecksum string `json:"image_sha256"`
	// The settings production sends, so a paid provider-check run tests them.
	Expressiveness string `json:"expressiveness"`
	MotionPrompt   string `json:"motion_prompt"`
}

func (s *Service) EnqueueVoice(ctx context.Context, op string, p VoiceProvider, live bool, maxMicros int64, sp provider.Speech) (db.RenderJob, error) {
	return s.enqueue(ctx, op, "voice", p.Name(), sp.Model, live, p.EstimateVoiceMicros(sp), maxMicros, sp)
}

func (s *Service) EnqueueTalking(ctx context.Context, op string, p TalkingVideoProvider, live bool, maxMicros, audioTakeID int64, imagePath string) (db.RenderJob, error) {
	take, err := s.approvedAudio(ctx, audioTakeID)
	if err != nil {
		return db.RenderJob{}, err
	}
	img, err := os.ReadFile(imagePath)
	if err != nil {
		return db.RenderJob{}, err
	}
	motion, err := prompt.Render("step10.talking", prompt.Inputs{})
	if err != nil {
		return db.RenderJob{}, err
	}
	in := TalkingInput{AudioTakeID: take.ID, ImagePath: imagePath, ImageChecksum: checksum(img),
		Expressiveness: ExpressivenessHigh, MotionPrompt: motion.Text}
	est := p.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: take.DurationMs})
	return s.enqueue(ctx, op, "talking_video", p.Name(), provider.HeyGenEngine, live, est, maxMicros, in)
}

// approvedAudio enforces audio-first: only locked speech that passed pronunciation QC drives video.
func (s *Service) approvedAudio(ctx context.Context, takeID int64) (db.Take, error) {
	q := s.q()
	take, err := q.GetTake(ctx, takeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return take, ErrAudioNotApproved
	} else if err != nil {
		return take, err
	}
	job, err := q.GetRenderJob(ctx, take.RenderJobID.Int64)
	if err != nil {
		return take, err
	}
	pass, err := q.TakeHasQCPass(ctx, db.TakeHasQCPassParams{TakeID: take.ID, Aspect: "pronunciation"})
	if err != nil {
		return take, err
	}
	if take.Kind != "audio" || job.Step != "voice" || job.Status != "succeeded" || !pass {
		return take, ErrAudioNotApproved
	}
	return take, nil
}

func (s *Service) enqueue(ctx context.Context, op, step, prov, model string, live bool, est, maxMicros int64, input any) (db.RenderJob, error) {
	if !operationID.MatchString(op) {
		return db.RenderJob{}, ErrInvalidOperationID
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return db.RenderJob{}, err
	}
	sum := checksum(raw)
	status := "queued"
	if est > maxMicros {
		status = "awaiting_budget_override" // stop before submit
	}
	q := s.q()
	job, err := q.CreateRenderJob(ctx, db.CreateRenderJobParams{
		OperationID: op, Step: step, Provider: prov, Model: model, Status: status, Input: raw,
		InputChecksum: sum, Live: live, EstimatedCostMicros: est, MaxCostMicros: maxMicros,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		return job, err
	}
	job, err = q.GetRenderJobByOperation(ctx, op)
	if err == nil && (job.InputChecksum != sum || job.Step != step || job.Provider != prov) {
		return job, ErrOperationConflict
	}
	return job, err
}

// RunVoice submits a queued voice job once. Anything not queued is returned unchanged.
func (s *Service) RunVoice(ctx context.Context, jobID int64, p VoiceProvider) (db.RenderJob, error) {
	q := s.q()
	job, err := q.ClaimRenderJob(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return q.GetRenderJob(ctx, jobID)
	} else if err != nil {
		return job, err
	}
	var sp provider.Speech
	if err := json.Unmarshal(job.Input, &sp); err != nil {
		return job, err
	}
	start := time.Now()
	a, err := p.Synthesize(ctx, sp)
	if err != nil {
		return s.submitFailed(ctx, job, start, err)
	}
	if err := s.attempt(ctx, job.ID, "submit", "ok", "", start); err != nil {
		return job, err
	}
	return s.Complete(context.WithoutCancel(ctx), job.ID, "audio", ".wav", a.WAV, a.DurationMs, a.CostMicros, a.CostSource)
}

// SubmitTalking submits a queued talking_video job once and records the external ID.
func (s *Service) SubmitTalking(ctx context.Context, jobID int64, p TalkingVideoProvider) (db.RenderJob, error) {
	q := s.q()
	job, err := q.ClaimRenderJob(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return q.GetRenderJob(ctx, jobID)
	} else if err != nil {
		return job, err
	}
	var in TalkingInput
	if err := json.Unmarshal(job.Input, &in); err != nil {
		return job, err
	}
	take, err := q.GetTake(ctx, in.AudioTakeID)
	if err != nil {
		return job, err
	}
	start := time.Now()
	id, err := p.Submit(ctx, provider.TalkingVideo{ImagePath: in.ImagePath, AudioPath: take.Uri,
		AudioDurationMs: take.DurationMs, IdempotencyKey: job.OperationID,
		Expressiveness: in.Expressiveness, MotionPrompt: in.MotionPrompt})
	if err != nil {
		return s.submitFailed(ctx, job, start, err)
	}
	ctx = context.WithoutCancel(ctx)
	if err := s.attempt(ctx, job.ID, "submit", "ok", "", start); err != nil {
		return job, err
	}
	if _, err := q.MarkRenderJobSubmitted(ctx, db.MarkRenderJobSubmittedParams{ID: job.ID, ExternalJobID: text(id)}); err != nil {
		return job, err
	}
	return q.GetRenderJob(ctx, job.ID)
}

// PollTalking checks a submitted job once and stores the video when it is ready.
func (s *Service) PollTalking(ctx context.Context, jobID int64, p TalkingVideoProvider) (db.RenderJob, error) {
	q := s.q()
	job, err := q.GetRenderJob(ctx, jobID)
	if err != nil || !job.ExternalJobID.Valid || (job.Status != "pending_provider" && job.Status != "processing") {
		return job, err
	}
	start := time.Now()
	st, err := p.Status(ctx, job.ExternalJobID.String)
	if err != nil {
		return job, errors.Join(err, s.attempt(ctx, job.ID, "poll", "error", err.Error(), start))
	}
	if err := s.attempt(ctx, job.ID, "poll", "ok", "", start); err != nil {
		return job, err
	}
	switch st.State {
	case provider.VideoCompleted:
		data, err := p.Download(ctx, st.VideoURL)
		if err != nil {
			return job, err // status unchanged; the next poll gets a fresh signed URL
		}
		return s.Complete(context.WithoutCancel(ctx), job.ID, "video", ".mp4", data, st.DurationMs, st.CostMicros, st.CostSource)
	case provider.VideoFailed:
		_, err := q.FailRenderJob(ctx, db.FailRenderJobParams{ID: job.ID, FailureCode: text(st.FailureCode),
			FailureMessage: text(st.FailureMessage)})
		if err != nil {
			return job, err
		}
	case provider.VideoProcessing:
		if _, err := q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "processing",
			FromStatuses: []string{"pending_provider"}}); err != nil {
			return job, err
		}
	}
	return q.GetRenderJob(ctx, job.ID)
}

// Complete stores the result and its cost exactly once. A duplicate or late
// completion (e.g. a repeated callback) leaves the job and its cost untouched.
func (s *Service) Complete(ctx context.Context, jobID int64, kind, ext string, data []byte, durationMs, costMicros int64, costSource string) (db.RenderJob, error) {
	q := s.q()
	job, err := q.GetRenderJob(ctx, jobID)
	if err != nil {
		return job, err
	}
	if job.CharacterVersionID.Valid {
		return s.completeStudy(ctx, job, kind, data, costMicros, costSource)
	}
	sum := checksum(data)
	uri, err := s.save(ctx, job, sum, ext, data)
	if err != nil {
		return job, err
	}
	var poster string // a Take kept in Storage gets one; a failed extraction leaves it empty
	if kind == "video" && s.Storage != nil && job.BrandID.Valid {
		poster = catalog.StorePoster(ctx, s.Storage, job.BrandID.Int64, sum, bytes.NewReader(data))
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		qt := q.WithTx(tx)
		n, err := qt.CompleteRenderJob(ctx, db.CompleteRenderJobParams{ID: jobID,
			ActualCostMicros: pgtype.Int8{Int64: costMicros, Valid: true}, CostSource: text(costSource)})
		if err != nil || n == 0 {
			return err
		}
		if err := qt.SetCostEntryActual(ctx, db.SetCostEntryActualParams{RenderJobID: jobID, ActualMicros: pgtype.Int8{Int64: costMicros, Valid: true},
			CostSource: text(costSource)}); err != nil {
			return err
		}
		take, err := qt.InsertTake(ctx, db.InsertTakeParams{RenderJobID: pgtype.Int8{Int64: jobID, Valid: true}, Kind: kind, Uri: uri,
			Checksum: sum, DurationMs: durationMs, SizeBytes: int64(len(data)), BrandID: job.BrandID, ShotID: job.ShotID, PosterUri: poster})
		if err != nil {
			return err
		}
		if job.Step == StepVoice {
			return s.queueAssemblyForSpeech(ctx, tx, take)
		}
		return s.queueTakeQC(ctx, tx, take)
	})
	if err != nil {
		return job, err
	}
	return q.GetRenderJob(ctx, jobID)
}

// completeStudy is Complete for a Character Study: its still or lip-sync clip becomes the Study's media, kept
// content-addressed in the owner's characters area as an uploaded portrait or clip is, so choosing it as the master
// portrait or the lip-sync evidence reuses the same object. A lip-sync Study's audio is kept where its talking job reads it.
func (s *Service) completeStudy(ctx context.Context, job db.RenderJob, kind string, data []byte, costMicros int64, costSource string) (db.RenderJob, error) {
	switch kind {
	case "audio":
		key := studyAudioKey(job.BrandID, job.ID)
		if _, err := s.Storage.Put(ctx, key, bytes.NewReader(data)); err != nil {
			return job, err
		}
		// The voice job has no Study of its own.
		return s.finishStudy(ctx, job, costMicros, costSource, func(qt *db.Queries) error { return qt.ReopenLipSyncStudy(ctx, job.ID) })
	case "video":
		sum := checksum(data)
		key, err := s.saveStudyFile(ctx, job, "characters", sum, data)
		if err != nil {
			return job, err
		}
		return s.finishStudy(ctx, job, costMicros, costSource, func(qt *db.Queries) error {
			return qt.SetCharacterStudyImage(ctx, db.SetCharacterStudyImageParams{RenderJobID: job.ID, ObjectKey: text(key), ContentType: text("video/mp4"),
				SizeBytes: pgtype.Int8{Int64: int64(len(data)), Valid: true}, Sha256: text(sum)})
		})
	}
	cfg, format, err := stdimage.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return job, fmt.Errorf("the still of Character Study job %d is not a PNG or JPEG: %w", job.ID, err)
	}
	sum := checksum(data)
	key, err := s.saveStudyFile(ctx, job, "characters", sum, data)
	if err != nil {
		return job, err
	}
	return s.finishStudy(ctx, job, costMicros, costSource, func(qt *db.Queries) error {
		return qt.SetCharacterStudyImage(ctx, db.SetCharacterStudyImageParams{RenderJobID: job.ID, ObjectKey: pgtype.Text{String: key, Valid: true},
			ContentType: pgtype.Text{String: "image/" + format, Valid: true}, SizeBytes: pgtype.Int8{Int64: int64(len(data)), Valid: true},
			Sha256: pgtype.Text{String: sum, Valid: true}, Width: pgtype.Int4{Int32: int32(cfg.Width), Valid: true}, Height: pgtype.Int4{Int32: int32(cfg.Height), Valid: true}})
	})
}

// CompleteVoicePreview is Complete for a voice-design Study: its preview audio is kept content-addressed in the owner's
// voices area as an imported Voice Version sample is, so saving it as a Voice Version reuses the same object.
func (s *Service) CompleteVoicePreview(ctx context.Context, job db.RenderJob, p provider.VoicePreview) (db.RenderJob, error) {
	sum := checksum(p.Audio)
	key, err := s.saveStudyFile(ctx, job, "voices", sum, p.Audio)
	if err != nil {
		return job, err
	}
	return s.finishStudy(ctx, job, p.CostMicros, p.CostSource, func(qt *db.Queries) error {
		return qt.SetCharacterStudyImage(ctx, db.SetCharacterStudyImageParams{RenderJobID: job.ID, ObjectKey: pgtype.Text{String: key, Valid: true},
			ContentType: pgtype.Text{String: p.MediaType, Valid: true}, SizeBytes: pgtype.Int8{Int64: int64(len(p.Audio)), Valid: true},
			Sha256: pgtype.Text{String: sum, Valid: true}, GeneratedVoiceID: pgtype.Text{String: p.GeneratedVoiceID, Valid: true}})
	})
}

// CompleteVoiceDescription is Complete for a voice-description Study: the description is the Study's result.
func (s *Service) CompleteVoiceDescription(ctx context.Context, job db.RenderJob, d provider.VoiceDescription) (db.RenderJob, error) {
	return s.finishStudy(ctx, job, d.CostMicros, "provider", func(qt *db.Queries) error {
		return qt.SetCharacterStudyDescription(ctx, db.SetCharacterStudyDescriptionParams{RenderJobID: job.ID, Description: text(d.Text)})
	})
}

// saveStudyFile keeps a Study's file under its checksum in the owner's area of Storage and returns its key.
func (s *Service) saveStudyFile(ctx context.Context, job db.RenderJob, area, sum string, data []byte) (string, error) {
	key := fmt.Sprintf("agency/%s/%s", area, sum)
	if job.BrandID.Valid {
		key = fmt.Sprintf("brands/%d/%s/%s", job.BrandID.Int64, area, sum)
	}
	_, err := s.Storage.Put(ctx, key, bytes.NewReader(data))
	return key, err
}

// studyAudioKey is where the audio of a lip-sync Study's voice job is kept, named after the job since no row records it:
// the Study's talking job knows its voice job and so finds the audio.
func studyAudioKey(brand pgtype.Int8, voiceJobID int64) string {
	if brand.Valid {
		return fmt.Sprintf("brands/%d/characters/study-audio-%d.wav", brand.Int64, voiceJobID)
	}
	return fmt.Sprintf("agency/characters/study-audio-%d.wav", voiceJobID)
}

// finishStudy ends a Study's Render Job once, with its actual cost on the job and the Cost Entry, and sets its result.
func (s *Service) finishStudy(ctx context.Context, job db.RenderJob, costMicros int64, costSource string, set func(*db.Queries) error) (db.RenderJob, error) {
	q := s.q()
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		qt := q.WithTx(tx)
		n, err := qt.CompleteRenderJob(ctx, db.CompleteRenderJobParams{ID: job.ID,
			ActualCostMicros: pgtype.Int8{Int64: costMicros, Valid: true}, CostSource: text(costSource)})
		if err != nil || n == 0 {
			return err
		}
		if err := qt.SetCostEntryActual(ctx, db.SetCostEntryActualParams{RenderJobID: job.ID, ActualMicros: pgtype.Int8{Int64: costMicros, Valid: true},
			CostSource: text(costSource)}); err != nil {
			return err
		}
		return set(qt)
	})
	if err != nil {
		return job, err
	}
	return q.GetRenderJob(ctx, job.ID)
}

// save keeps a Take's bytes under a content-addressed name, so a duplicate never overwrites what a Take points to: in
// the Brand's Storage for a job that names its Brand, else in MediaDir.
func (s *Service) save(ctx context.Context, job db.RenderJob, sum, ext string, data []byte) (string, error) {
	if s.Storage != nil && job.BrandID.Valid {
		key := fmt.Sprintf("brands/%d/takes/%s%s", job.BrandID.Int64, sum, ext)
		_, err := s.Storage.Put(ctx, key, bytes.NewReader(data))
		return key, err
	}
	path := filepath.Join(s.MediaDir, job.OperationID+"-"+sum[:12]+ext)
	if err := os.MkdirAll(s.MediaDir, 0o750); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o640)
}

// AttachExternalID is manual reconciliation: an operator found the vendor job
// for an ambiguous submit, so polling can resume without a second submit.
func (s *Service) AttachExternalID(ctx context.Context, jobID int64, externalID string) (db.RenderJob, error) {
	q := s.q()
	n, err := q.MarkRenderJobSubmitted(ctx, db.MarkRenderJobSubmittedParams{ID: jobID, ExternalJobID: text(externalID)})
	if err == nil && n == 0 {
		err = fmt.Errorf("render job %d is not awaiting reconciliation", jobID)
	}
	if err == nil {
		err = s.attempt(ctx, jobID, "reconcile", "ok", "external id "+externalID, time.Now())
	}
	if err != nil {
		return db.RenderJob{}, err
	}
	return q.GetRenderJob(ctx, jobID)
}

// ResolveFailed is manual reconciliation when the vendor shows no usable result;
// costMicros records what the vendor charged anyway (nil when unknown).
func (s *Service) ResolveFailed(ctx context.Context, jobID int64, costMicros *int64, note string) (db.RenderJob, error) {
	q := s.q()
	params := db.FailRenderJobParams{ID: jobID, FailureCode: text("manual_reconciliation"), FailureMessage: text(note)}
	if costMicros != nil {
		params.ActualCostMicros, params.CostSource = pgtype.Int8{Int64: *costMicros, Valid: true}, text("provider")
	}
	job, err := q.GetRenderJob(ctx, jobID)
	if err != nil {
		return job, err
	}
	if job.Status != "needs_reconciliation" {
		return job, fmt.Errorf("render job %d is %s, not needs_reconciliation", jobID, job.Status)
	}
	if _, err := q.FailRenderJob(ctx, params); err != nil {
		return job, err
	}
	if err := s.attempt(ctx, jobID, "reconcile", "ok", note, time.Now()); err != nil {
		return job, err
	}
	return q.GetRenderJob(ctx, jobID)
}

// RecordQC stores one Take QC decision; a second decision on the same aspect is refused.
func (s *Service) RecordQC(ctx context.Context, takeID int64, aspect, result, reviewer, notes string) error {
	_, err := s.q().InsertTakeQCCheck(ctx, db.InsertTakeQCCheckParams{TakeID: takeID, Aspect: aspect,
		Result: result, Reviewer: reviewer, Notes: notes})
	return err
}

// submitFailed records a failed submit. Ambiguous outcomes wait for reconciliation;
// only definitive refusals fail the job.
func (s *Service) submitFailed(ctx context.Context, job db.RenderJob, start time.Time, cause error) (db.RenderJob, error) {
	ctx = context.WithoutCancel(ctx) // a timed-out call must still be recorded
	q := s.q()
	outcome, err := "rejected", error(nil)
	if errors.Is(cause, provider.ErrAmbiguous) || errors.Is(cause, context.DeadlineExceeded) {
		outcome = "ambiguous"
		_, err = q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "needs_reconciliation",
			FromStatuses: []string{"submitting"}})
	} else {
		_, err = q.FailRenderJob(ctx, db.FailRenderJobParams{ID: job.ID, FailureCode: text(provider.FailureCode(cause)),
			FailureMessage: text(cause.Error())})
	}
	err = errors.Join(err, s.attempt(ctx, job.ID, "submit", outcome, cause.Error(), start))
	if err != nil {
		return job, err
	}
	return q.GetRenderJob(ctx, job.ID)
}

func (s *Service) attempt(ctx context.Context, jobID int64, action, outcome, msg string, start time.Time) error {
	return s.q().InsertRenderJobAttempt(context.WithoutCancel(ctx), db.InsertRenderJobAttemptParams{
		RenderJobID: jobID, Action: action, Outcome: outcome, Error: msg,
		StartedAt: pgtype.Timestamptz{Time: start, Valid: true}, FinishedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true}})
}

func checksum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }
