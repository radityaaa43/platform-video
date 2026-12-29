package production

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/assembly"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/qc"
)

// Runner drives the Render Jobs of automatic production through River: a lock creates them (StartVersion) and a worker
// takes each one from submit to a Take. Fakes are the default; cmd/worker wires a live adapter only with PROVIDERS_LIVE=true,
// under CallCeiling (ADR-0015). The API holds an insert-only Runner (NewInserter) and cmd/worker the
// working one (NewRunner); both share this code.
type Runner struct {
	*Service
	Keyframes KeyframeProvider
	Actions   ActionProvider
	Voice     VoiceProvider
	Talking   TalkingShotProvider
	Client    *river.Client[pgx.Tx]
	// Poll is how long a job waits before its Provider is asked again.
	Poll time.Duration
	// FetchPoll is how often River looks for new jobs (it is woken at once by an insert on the same database).
	FetchPoll time.Duration
	// QC and Reviewer record and judge Automated QC (ADR 0011). Only the worker's Runner needs them, and only for a Brand whose
	// mandate waives human QC; set them before Start.
	QC       *qc.Service
	Reviewer provider.QCProvider
	// Prompter writes the voice description of a voice Character Study (SOP Step 04). The API's Runner prices and names
	// the job with it, and the worker's makes it; set it before use. A voice design is made by Voice, a VoiceDesigner.
	Prompter VoicePrompter
}

// NewInserter builds the Runner the API holds: a River client with no workers, which only inserts the jobs a lock
// creates, in the lock's transaction, whatever the environment. kf and act supply the rate card and Provider name
// recorded on each job; they are never called to generate anything. The jobs wait in PostgreSQL until a worker runs.
func NewInserter(svc *Service, kf KeyframeProvider, act ActionProvider, voice VoiceProvider, talking TalkingShotProvider) (*Runner, error) {
	r := &Runner{Service: svc, Keyframes: kf, Actions: act, Voice: voice, Talking: talking}
	svc.AutoQC, svc.Assembly = r, r
	c, err := river.NewClient(riverpgxv5.New(svc.Pool), &river.Config{})
	r.Client = c
	return r, err
}

// NewRunner builds the working Runner of cmd/worker (and of tests): its River client takes the jobs. It does not start
// it: call Start.
func NewRunner(svc *Service, kf KeyframeProvider, act ActionProvider, voice VoiceProvider, talking TalkingShotProvider, poll time.Duration) (*Runner, error) {
	r := &Runner{Service: svc, Keyframes: kf, Actions: act, Voice: voice, Talking: talking, Poll: poll}
	svc.AutoQC, svc.Assembly = r, r
	workers := river.NewWorkers()
	river.AddWorker(workers, &renderWorker{r: r})
	river.AddWorker(workers, &autoQCWorker{r: r})
	river.AddWorker(workers, &assembleWorker{a: &assembly.Assembler{Pool: svc.Pool, Storage: svc.Storage, FinalQC: r}, poll: poll})
	c, err := river.NewClient(riverpgxv5.New(svc.Pool), &river.Config{
		// One heavy encode at a time (ENGINEERING.md): assembly has its own queue of one.
		Queues:            map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}, assemblyQueue: {MaxWorkers: 1}},
		Workers:           workers,
		FetchPollInterval: max(poll, 100*time.Millisecond),
	})
	r.Client = c
	return r, err
}

func (r *Runner) Start(ctx context.Context) error { return r.Client.Start(ctx) }
func (r *Runner) Stop(ctx context.Context) error  { return r.Client.Stop(ctx) }

const assemblyQueue = "assembly"

// QueueAssembly inserts the assembly job of a Storyboard Version in tx. cmd/worker's Runner works it; the API's only inserts.
func (r *Runner) QueueAssembly(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error {
	_, err := r.Client.InsertTx(ctx, tx, assembly.Args{BrandID: brandID, StoryboardVersionID: versionID}, &river.InsertOpts{Queue: assemblyQueue, MaxAttempts: 3})
	return err
}

type assembleWorker struct {
	river.WorkerDefaults[assembly.Args]
	a    *assembly.Assembler
	poll time.Duration
}

// Work assembles; on the last attempt it also records why it failed, so the page stops saying "assembling".
func (w *assembleWorker) Work(ctx context.Context, job *river.Job[assembly.Args]) error {
	err := w.a.Assemble(ctx, job.Args.BrandID, job.Args.StoryboardVersionID)
	if err != nil && job.Attempt >= job.MaxAttempts {
		if rerr := w.a.RecordFailure(context.WithoutCancel(ctx), job.Args.BrandID, job.Args.StoryboardVersionID, err); rerr != nil {
			slog.Error("recording a failed assembly", "storyboard_version_id", job.Args.StoryboardVersionID, "error", rerr)
		}
	}
	return err
}

// NextRetry waits five polls after the first failure and ten after the second: seconds in the worker, milliseconds in tests.
func (w *assembleWorker) NextRetry(job *river.Job[assembly.Args]) time.Time {
	return time.Now().Add(time.Duration(job.Attempt) * 5 * w.poll)
}

// Timeout leaves room for an encode: River's default of one minute is too short for it.
func (*assembleWorker) Timeout(*river.Job[assembly.Args]) time.Duration { return 10 * time.Minute }

type renderWorker struct {
	river.WorkerDefaults[RenderArgs]
	r *Runner
}

// Timeout outlasts the live adapters' two-minute HTTP client: a still is made within the job (StillMaker), and River's
// default of one minute would cancel it after it was sent, leaving it ambiguous.
func (*renderWorker) Timeout(*river.Job[RenderArgs]) time.Duration { return 3 * time.Minute }

func (w *renderWorker) Work(ctx context.Context, job *river.Job[RenderArgs]) error {
	again, err := w.r.advance(ctx, job.Args.RenderJobID)
	if err != nil {
		return err
	}
	if again {
		return river.JobSnooze(w.r.Poll)
	}
	return nil
}

// errPrepare marks a failure before the Provider was called (our own input or database), which leaves no doubt about
// the Provider and so is retried, not recorded against the job.
var errPrepare = errors.New("preparing the submit")

// remote is the Provider side of one Render Job step.
type remote struct {
	kind, ext string
	submit    func(context.Context, db.RenderJob) (string, error)
	find      func(context.Context, string) (string, bool, error)
	status    func(context.Context, string) (provider.VideoStatus, error)
	download  func(context.Context, string) ([]byte, error)
}

func (r *Runner) remoteFor(job db.RenderJob) remote {
	if job.Step == StepKeyframe || job.Step == StepMasterPortrait { // a Character Study is a still too
		k := r.Keyframes
		return remote{kind: "image", ext: ".png", find: k.Find, status: k.Status, download: k.Download,
			submit: func(ctx context.Context, j db.RenderJob) (string, error) {
				in, err := keyframeRequest(j)
				if err != nil {
					return "", err
				}
				return k.SubmitKeyframe(ctx, in)
			}}
	}
	if job.Step == StepTalkingVideo {
		t := r.Talking
		return remote{kind: "video", ext: ".mp4", find: t.Find, status: t.Status, download: t.Download,
			submit: func(ctx context.Context, j db.RenderJob) (string, error) {
				if j.CharacterVersionID.Valid {
					return r.submitLipSync(ctx, j)
				}
				var in TalkingShotInput
				if err := json.Unmarshal(j.Input, &in); err != nil {
					return "", fmt.Errorf("%w: %v", errPrepare, err)
				}
				// Audio first (ADR 0009): only the locked audio of this very Shot drives its talking video.
				audio, err := r.q().GetShotAudioTake(ctx, db.GetShotAudioTakeParams{ShotID: j.ShotID, BrandID: j.BrandID})
				if errors.Is(err, pgx.ErrNoRows) || err == nil && audio.ID != in.AudioTakeID {
					return "", fmt.Errorf("%w: a talking video needs the locked audio of its Shot", provider.ErrRejected)
				} else if err != nil {
					return "", fmt.Errorf("%w: %v", errPrepare, err)
				}
				still, err := r.q().GetTake(ctx, in.KeyframeTakeID)
				if err != nil {
					return "", fmt.Errorf("%w: %v", errPrepare, err)
				}
				return t.Submit(ctx, provider.TalkingVideo{ImagePath: still.Uri, AudioPath: audio.Uri, AudioDurationMs: audio.DurationMs, IdempotencyKey: j.OperationID,
					Expressiveness: in.Expressiveness, MotionPrompt: in.MotionPrompt})
			}}
	}
	a := r.Actions
	return remote{kind: "video", ext: ".mp4", find: a.Find, status: a.Status, download: a.Download,
		submit: func(ctx context.Context, j db.RenderJob) (string, error) {
			var in ActionInput
			if err := json.Unmarshal(j.Input, &in); err != nil {
				return "", fmt.Errorf("%w: %v", errPrepare, err)
			}
			take, err := r.q().GetTake(ctx, in.KeyframeTakeID)
			if err != nil {
				return "", fmt.Errorf("%w: %v", errPrepare, err)
			}
			var motion db.GetMotionReferenceRow // none: the Provider refuses a Motion Transfer that needs one
			if j.Step == StepMotionTransfer && len(in.SourceAssetIDs) > 0 {
				motion, err = r.q().GetMotionReference(ctx, db.GetMotionReferenceParams{Ids: in.SourceAssetIDs, BrandID: j.BrandID.Int64})
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return "", fmt.Errorf("%w: %v", errPrepare, err)
				}
			}
			return a.SubmitAction(ctx, provider.ActionVideo{Route: j.Step, Prompt: in.Prompt, KeyframeURI: take.Uri,
				SourceAssetIDs: in.SourceAssetIDs, MotionURI: motion.ObjectKey, MotionDurationMs: motion.DurationMs, DurationSeconds: in.DurationSeconds, IdempotencyKey: j.OperationID})
		}}
}

// advance moves a Render Job one step and reports whether to look at it again later. It is safe to repeat: every step
// checks the job's status first. A submit whose outcome is unknown is never repeated: the job waits in
// needs_reconciliation until the Provider says whether it holds the work (Find), and only a Provider that never
// received it lets the job be submitted again.
func (r *Runner) advance(ctx context.Context, jobID int64) (bool, error) {
	q := r.q()
	job, err := q.GetRenderJob(ctx, jobID)
	if err != nil {
		return false, err
	}
	rm := r.remoteFor(job)
	switch job.Status {
	case "queued":
		if wait, err := r.awaitStudyAudio(ctx, job); wait || err != nil {
			return wait, err
		}
		return r.submit(ctx, job, rm)
	case "submitting": // a worker stopped between the claim and the answer: the Provider may hold the work
		_, err := q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "needs_reconciliation", FromStatuses: []string{"submitting"}})
		return true, err
	case "needs_reconciliation":
		if job.Step == StepVoice || job.Step == StepVoiceDescription || job.Step == StepVoiceDesign { // speech, voice design and Claude have no idempotency lookup, so an operator settles it (ResolveFailed): never a second paid call
			return false, nil
		}
		return r.reconcile(ctx, job, rm)
	case "pending_provider", "processing":
		return r.poll(ctx, job, rm)
	case "succeeded", "failed": // a retry after the still ended but before the Shot's action job was queued
		if job.Step == StepKeyframe || job.Step == StepVoice && job.Status == "succeeded" {
			return false, r.afterKeyframe(ctx, job) // for a voice job it starts the Shot's talking jobs once its stills are done too
		}
	}
	return false, nil
}

// awaitStudyAudio holds the talking job of a lip-sync Study until its voice job has spoken the test line, and ends it at
// no cost when the voice job failed: there is no audio to animate. It reports whether to look at the job again later; a
// voice job waiting for reconciliation keeps it waiting.
func (r *Runner) awaitStudyAudio(ctx context.Context, job db.RenderJob) (bool, error) {
	if job.Step != StepTalkingVideo || !job.CharacterVersionID.Valid {
		return false, nil
	}
	var in LipSyncInput
	if err := json.Unmarshal(job.Input, &in); err != nil {
		return false, err
	}
	voice, err := r.q().GetRenderJob(ctx, in.VoiceJobID)
	if err != nil {
		return false, err
	}
	switch voice.Status {
	case "succeeded":
		return false, nil
	case "failed", "cancelled":
		return false, r.cancel(ctx, job, "audio_failed", "the voice job of this lip-sync Study made no audio")
	}
	return true, nil
}

// submitLipSync sends a lip-sync Study's still and its voice job's audio to the talking Provider, with the Step 10
// motion prompt, as a talking Shot is sent.
func (r *Runner) submitLipSync(ctx context.Context, j db.RenderJob) (string, error) {
	var in LipSyncInput
	if err := json.Unmarshal(j.Input, &in); err != nil || len(in.References) != 1 {
		return "", fmt.Errorf("%w: the lip-sync input of job %d: %v", errPrepare, j.ID, err)
	}
	audio := studyAudioKey(j.BrandID, in.VoiceJobID)
	src, err := r.Storage.Open(ctx, audio, 0, -1)
	if err != nil {
		return "", fmt.Errorf("%w: %v", errPrepare, err)
	}
	wav, err := io.ReadAll(src)
	src.Close()
	if err != nil {
		return "", fmt.Errorf("%w: %v", errPrepare, err)
	}
	ms, err := provider.WAVDurationMs(wav)
	if err != nil {
		return "", fmt.Errorf("%w: %v", errPrepare, err)
	}
	return r.Talking.Submit(ctx, provider.TalkingVideo{ImagePath: in.References[0].Key, AudioPath: audio, AudioDurationMs: ms, IdempotencyKey: j.OperationID,
		Expressiveness: in.Expressiveness, MotionPrompt: in.MotionPrompt})
}

// stillAssigned re-reads the assignment behind a job before anything is sent to a Provider (ENGINEERING.md §2): the
// Campaign must still be in the Brand, and whoever locked the version must still be enabled and hold a role that
// manages storyboards on it; whoever asked for a Character Study, one that edits Character Versions. A job without a
// Brand (an M1 job, or an Agency-owned Character's Study) has no assignment to check.
func (r *Runner) stillAssigned(ctx context.Context, job db.RenderJob) (bool, error) {
	if !job.BrandID.Valid {
		return true, nil
	}
	action := access.ManageStoryboards
	if job.CharacterVersionID.Valid {
		action = access.ManageCatalog
	}
	return r.q().RenderJobAssignmentValid(ctx, db.RenderJobAssignmentValidParams{RequestedBy: job.RequestedBy.Int64,
		CampaignID: job.CampaignID, BrandID: job.BrandID.Int64, Roles: access.RolesFor(action)})
}

// cancel ends a queued job that cannot run, such as one whose assignment is gone: it never reached a Provider, so it
// cost nothing.
func (r *Runner) cancel(ctx context.Context, job db.RenderJob, code, message string) error {
	err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		qt := r.q().WithTx(tx)
		n, err := qt.CancelRenderJob(ctx, db.CancelRenderJobParams{ID: job.ID, FailureCode: text(code), FailureMessage: text(message)})
		if err != nil || n == 0 {
			return err
		}
		return qt.SetCostEntryActual(ctx, db.SetCostEntryActualParams{RenderJobID: job.ID, ActualMicros: pgtype.Int8{Valid: true}, CostSource: text("provider")})
	})
	if err == nil && job.Step == StepKeyframe {
		err = r.afterKeyframe(ctx, job)
	}
	return err
}

func (r *Runner) submit(ctx context.Context, job db.RenderJob, rm remote) (bool, error) {
	q := r.q()
	if ok, err := r.stillAssigned(ctx, job); err != nil {
		return false, err
	} else if !ok {
		return false, r.cancel(ctx, job, "assignment_revoked", "the Brand Assignment that asked for this work no longer holds")
	}
	claimed, err := q.ClaimRenderJob(ctx, job.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil // another worker holds it
	} else if err != nil {
		return false, err
	}
	if claimed.Step == StepVoice {
		return false, r.synthesize(ctx, claimed)
	}
	if claimed.Step == StepVoiceDescription || claimed.Step == StepVoiceDesign {
		return false, r.voiceStudy(ctx, claimed)
	}
	if s, ok := r.Keyframes.(StillMaker); ok && (claimed.Step == StepKeyframe || claimed.Step == StepMasterPortrait) {
		return false, r.makeStill(ctx, claimed, s)
	}
	start := time.Now()
	id, err := rm.submit(ctx, claimed)
	switch {
	case errors.Is(err, errPrepare):
		_, terr := q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "queued", FromStatuses: []string{"submitting"}})
		return false, errors.Join(err, terr) // River retries the job
	case errors.Is(err, provider.ErrRejected):
		return false, r.reject(ctx, claimed, start, err)
	case err != nil:
		// Anything but a refusal (a timeout, a cancelled call on shutdown) may have reached the Provider: reconcile.
		_, err = r.submitFailed(ctx, claimed, start, fmt.Errorf("%w: %v", provider.ErrAmbiguous, err))
		return err == nil, err
	}
	ctx = context.WithoutCancel(ctx)
	if err := r.attempt(ctx, job.ID, "submit", "ok", "", start); err != nil {
		return false, err
	}
	_, err = q.MarkRenderJobSubmitted(ctx, db.MarkRenderJobSubmittedParams{ID: job.ID, ExternalJobID: text(id)})
	return true, err
}

// synthesize makes the audio of a voice job in one call, which is how speech is made, and stores it as the Shot's audio
// Take with its actual duration. A refusal ends the job at no cost; any other failure may have been charged, so the job
// waits for an operator instead of being sent again.
func (r *Runner) synthesize(ctx context.Context, job db.RenderJob) error {
	var in VoiceInput
	if err := json.Unmarshal(job.Input, &in); err != nil {
		_, terr := r.q().TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "queued", FromStatuses: []string{"submitting"}})
		return errors.Join(fmt.Errorf("%w: %v", errPrepare, err), terr) // River retries the job
	}
	start := time.Now()
	a, err := r.Voice.Synthesize(ctx, in.Speech)
	switch {
	case errors.Is(err, provider.ErrRejected):
		return r.reject(ctx, job, start, err)
	case err != nil:
		_, err = r.submitFailed(ctx, job, start, fmt.Errorf("%w: %v", provider.ErrAmbiguous, err))
		return err
	}
	ctx = context.WithoutCancel(ctx)
	if err := r.attempt(ctx, job.ID, "submit", "ok", "", start); err != nil {
		return err
	}
	done, err := r.Complete(ctx, job.ID, "audio", ".wav", a.WAV, a.DurationMs, a.CostMicros, a.CostSource)
	if err == nil && done.Status == "succeeded" {
		err = r.afterKeyframe(ctx, done) // starts the talking jobs if the Shot's stills are done too
	}
	return err
}

// voiceStudy makes a voice Character Study in one call, as speech is made: the Step 04 voice description from the master
// portrait, or one Voice Design preview of a description. A refusal ends the job at no cost, and a paid answer with no
// usable description at its cost; any other failure may have been charged, so the job waits for an operator instead of
// being sent again.
func (r *Runner) voiceStudy(ctx context.Context, job db.RenderJob) error {
	var in StudyInput
	var image []byte
	err := json.Unmarshal(job.Input, &in)
	if err == nil && job.Step == StepVoiceDescription {
		image, err = r.readReference(ctx, in.References)
	}
	var designer VoiceDesigner
	if err == nil && job.Step == StepVoiceDesign {
		designer, err = r.designer()
	}
	if err == nil && job.Step == StepVoiceDescription && r.Prompter == nil {
		err = errors.New("no VoicePrompter is set")
	}
	if err != nil {
		_, terr := r.q().TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "queued", FromStatuses: []string{"submitting"}})
		return errors.Join(fmt.Errorf("%w: %v", errPrepare, err), terr) // River retries the job
	}
	start := time.Now()
	var desc provider.VoiceDescription
	var preview provider.VoicePreview
	if job.Step == StepVoiceDescription {
		desc, err = r.Prompter.WriteVoicePrompt(ctx, provider.VoicePrompt{Prompt: in.Prompt, Image: image})
		if err == nil && (desc.Text == "" || utf8.RuneCountInString(desc.Text) > 4000) {
			return r.rejectAt(ctx, job, start, fmt.Errorf("%w: the answer holds no usable voice description", provider.ErrRejected), desc.CostMicros)
		}
	} else {
		preview, err = designer.DesignVoice(ctx, provider.VoiceDesign{Description: in.Prompt, Text: in.PreviewText})
	}
	switch {
	case errors.Is(err, provider.ErrRejected):
		return r.rejectAt(ctx, job, start, err, desc.CostMicros) // Claude charges for a refusal it answers
	case err != nil:
		_, err = r.submitFailed(ctx, job, start, fmt.Errorf("%w: %v", provider.ErrAmbiguous, err))
		return err
	}
	ctx = context.WithoutCancel(ctx)
	if err := r.attempt(ctx, job.ID, "submit", "ok", "", start); err != nil {
		return err
	}
	if job.Step == StepVoiceDescription {
		_, err = r.CompleteVoiceDescription(ctx, job, desc)
	} else {
		_, err = r.CompleteVoicePreview(ctx, job, preview)
	}
	return err
}

// readReference reads the first reference file of a job from Storage: the master portrait of a voice description.
func (r *Runner) readReference(ctx context.Context, refs []Reference) ([]byte, error) {
	if len(refs) == 0 {
		return nil, errors.New("the job has no reference file")
	}
	f, err := r.Storage.Open(ctx, refs[0].Key, 0, -1)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// keyframeRequest is the still request of a keyframe job: its input, with the Storage keys of the files its render log
// lists, in that order.
func keyframeRequest(j db.RenderJob) (provider.Keyframe, error) {
	var in KeyframeInput
	if err := json.Unmarshal(j.Input, &in); err != nil {
		return provider.Keyframe{}, fmt.Errorf("%w: %v", errPrepare, err)
	}
	k := in.request()
	k.IdempotencyKey = j.OperationID
	return k, nil
}

// request is the still the input asks for; only a master portrait made from a description may go without references.
func (in KeyframeInput) request() provider.Keyframe {
	refs := make([]string, len(in.References))
	for i, ref := range in.References {
		refs[i] = ref.Key
	}
	return provider.Keyframe{Prompt: in.Prompt, CharacterVersionID: in.CharacterVersionID, SceneVersionID: in.SceneVersionID,
		SKUAssetID: in.SKUAssetID, Candidate: in.Candidate, References: refs, Size: in.Size, TextToImage: in.StudySource == "description"}
}

// makeStill is synthesize for a still from a vendor that answers with the image itself (StillMaker): one call, stored
// as the Shot's keyframe Take at the cost of the usage the vendor reported. A refusal ends the job at no cost; any other
// failure may have been charged, so the job waits for an operator instead of being sent again.
func (r *Runner) makeStill(ctx context.Context, job db.RenderJob, s StillMaker) error {
	k, err := keyframeRequest(job)
	if err != nil {
		_, terr := r.q().TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "queued", FromStatuses: []string{"submitting"}})
		return errors.Join(err, terr) // River retries the job
	}
	start := time.Now()
	still, err := s.MakeKeyframe(ctx, k)
	switch {
	case errors.Is(err, provider.ErrRejected):
		return r.reject(ctx, job, start, err)
	case err != nil:
		_, err = r.submitFailed(ctx, job, start, fmt.Errorf("%w: %v", provider.ErrAmbiguous, err))
		return err
	}
	ctx = context.WithoutCancel(ctx)
	if err := r.attempt(ctx, job.ID, "submit", "ok", "", start); err != nil {
		return err
	}
	done, err := r.Complete(ctx, job.ID, "image", ".png", still.PNG, 0, still.CostMicros, "provider")
	if err == nil && done.Status == "succeeded" {
		err = r.afterKeyframe(ctx, done)
	}
	return err
}

// reject ends a job the Provider refused: nothing was charged, so its actual cost is 0, set in the same transaction.
func (r *Runner) reject(ctx context.Context, job db.RenderJob, start time.Time, cause error) error {
	return r.rejectAt(ctx, job, start, cause, 0)
}

// rejectAt is reject for an answer that was charged costMicros but holds nothing usable.
func (r *Runner) rejectAt(ctx context.Context, job db.RenderJob, start time.Time, cause error, costMicros int64) error {
	ctx = context.WithoutCancel(ctx)
	cost := pgtype.Int8{Int64: costMicros, Valid: true}
	err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		qt := r.q().WithTx(tx)
		if _, err := qt.FailRenderJob(ctx, db.FailRenderJobParams{ID: job.ID, FailureCode: text(provider.FailureCode(cause)), FailureMessage: text(cause.Error()),
			ActualCostMicros: cost, CostSource: text("provider")}); err != nil {
			return err
		}
		return qt.SetCostEntryActual(ctx, db.SetCostEntryActualParams{RenderJobID: job.ID, ActualMicros: cost, CostSource: text("provider")})
	})
	if err != nil {
		return err
	}
	if err := r.attempt(ctx, job.ID, "submit", "rejected", cause.Error(), start); err != nil {
		return err
	}
	if job.Step == StepKeyframe {
		return r.afterKeyframe(ctx, job)
	}
	return nil
}

// reconcile asks the Provider whether it holds the work of an operation ID. If it does, polling resumes with no second
// generation or charge; if it never received it, the job goes back to the queue.
func (r *Runner) reconcile(ctx context.Context, job db.RenderJob, rm remote) (bool, error) {
	q := r.q()
	start := time.Now()
	id, found, err := rm.find(ctx, job.OperationID)
	if errors.Is(err, provider.ErrNoLookup) {
		return true, nil // only an operator can find the work (provider-check resolve): look again until one has
	}
	if err != nil {
		return true, r.attempt(ctx, job.ID, "reconcile", "error", err.Error(), start) // ask again later
	}
	if found {
		if _, err := q.MarkRenderJobSubmitted(ctx, db.MarkRenderJobSubmittedParams{ID: job.ID, ExternalJobID: text(id)}); err != nil {
			return false, err
		}
		return true, r.attempt(ctx, job.ID, "reconcile", "ok", "provider holds the work: external id "+id, start)
	}
	if _, err := q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "queued", FromStatuses: []string{"needs_reconciliation"}}); err != nil {
		return false, err
	}
	return true, r.attempt(ctx, job.ID, "reconcile", "ok", "provider never received the work", start)
}

func (r *Runner) poll(ctx context.Context, job db.RenderJob, rm remote) (bool, error) {
	q := r.q()
	start := time.Now()
	st, err := rm.status(ctx, job.ExternalJobID.String)
	if err != nil {
		return true, r.attempt(ctx, job.ID, "poll", "error", err.Error(), start) // ask again later
	}
	if err := r.attempt(ctx, job.ID, "poll", "ok", "", start); err != nil {
		return false, err
	}
	if st.CostSource == "" { // the Provider reports no cost and its status cannot price the work (fal.ai): the estimate stands
		st.CostMicros, st.CostSource = job.EstimatedCostMicros, "estimate"
	}
	switch st.State {
	case provider.VideoCompleted:
		data, err := rm.download(ctx, st.VideoURL)
		if err != nil {
			return false, err // status unchanged; River retries with a fresh URL
		}
		done, err := r.Complete(context.WithoutCancel(ctx), job.ID, rm.kind, rm.ext, data, st.DurationMs, st.CostMicros, st.CostSource)
		if err == nil && done.Step == StepKeyframe && done.Status == "succeeded" {
			err = r.afterKeyframe(ctx, done)
		}
		return false, err
	case provider.VideoFailed:
		ctx = context.WithoutCancel(ctx)
		err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
			qt := q.WithTx(tx)
			cost := pgtype.Int8{Int64: st.CostMicros, Valid: true}
			n, err := qt.FailRenderJob(ctx, db.FailRenderJobParams{ID: job.ID, FailureCode: text(st.FailureCode), FailureMessage: text(st.FailureMessage),
				ActualCostMicros: cost, CostSource: text(st.CostSource)})
			if err != nil || n == 0 {
				return err
			}
			return qt.SetCostEntryActual(ctx, db.SetCostEntryActualParams{RenderJobID: job.ID, ActualMicros: cost, CostSource: text(st.CostSource)})
		})
		if err == nil {
			err = r.afterKeyframe(ctx, job) // a failed still may have been the last one a Shot was waiting for
		}
		return false, err
	}
	_, err = q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "processing", FromStatuses: []string{"pending_provider"}})
	return true, err
}
