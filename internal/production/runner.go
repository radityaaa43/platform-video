package production

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// Runner drives the Render Jobs of automatic production through River: a lock creates them (StartVersion) and a worker
// takes each one from submit to a Take. Only fakes implement the Provider interfaces today; a live adapter must not be
// wired in without the CLI's --live --max-cost.
type Runner struct {
	*Service
	Keyframes KeyframeProvider
	Actions   ActionProvider
	Client    *river.Client[pgx.Tx]
	// Poll is how long a job waits before its Provider is asked again.
	Poll time.Duration
	// FetchPoll is how often River looks for new jobs (it is woken at once by an insert on the same database).
	FetchPoll time.Duration
}

// NewRunner builds the River client over pool. It does not start it: call Start to work jobs. A client that is never
// started can still insert, which is all the lock needs.
func NewRunner(svc *Service, kf KeyframeProvider, act ActionProvider, poll time.Duration) (*Runner, error) {
	r := &Runner{Service: svc, Keyframes: kf, Actions: act, Poll: poll}
	workers := river.NewWorkers()
	river.AddWorker(workers, &renderWorker{r: r})
	c, err := river.NewClient(riverpgxv5.New(svc.Pool), &river.Config{
		Queues:            map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}},
		Workers:           workers,
		FetchPollInterval: max(poll, 100*time.Millisecond),
	})
	r.Client = c
	return r, err
}

func (r *Runner) Start(ctx context.Context) error { return r.Client.Start(ctx) }
func (r *Runner) Stop(ctx context.Context) error  { return r.Client.Stop(ctx) }

type renderWorker struct {
	river.WorkerDefaults[RenderArgs]
	r *Runner
}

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

// remote is the Provider side of one Render Job step.
type remote struct {
	kind, ext string
	submit    func(context.Context, db.RenderJob) (string, error)
	find      func(context.Context, string) (string, bool, error)
	status    func(context.Context, string) (provider.VideoStatus, error)
	download  func(context.Context, string) ([]byte, error)
}

func (r *Runner) remoteFor(job db.RenderJob) remote {
	if job.Step == StepKeyframe {
		k := r.Keyframes
		return remote{kind: "image", ext: ".png", find: k.Find, status: k.Status, download: k.Download,
			submit: func(ctx context.Context, j db.RenderJob) (string, error) {
				var in KeyframeInput
				if err := json.Unmarshal(j.Input, &in); err != nil {
					return "", err
				}
				return k.SubmitKeyframe(ctx, provider.Keyframe{Prompt: in.Prompt, CharacterVersionID: in.CharacterVersionID,
					SceneVersionID: in.SceneVersionID, SKUAssetID: in.SKUAssetID, Candidate: in.Candidate, IdempotencyKey: j.OperationID})
			}}
	}
	a := r.Actions
	return remote{kind: "video", ext: ".mp4", find: a.Find, status: a.Status, download: a.Download,
		submit: func(ctx context.Context, j db.RenderJob) (string, error) {
			var in ActionInput
			if err := json.Unmarshal(j.Input, &in); err != nil {
				return "", err
			}
			take, err := r.q().GetTake(ctx, in.KeyframeTakeID)
			if err != nil {
				return "", err
			}
			return a.SubmitAction(ctx, provider.ActionVideo{Route: j.Step, Prompt: in.Prompt, KeyframeURI: take.Uri,
				SourceAssetIDs: in.SourceAssetIDs, DurationSeconds: in.DurationSeconds, IdempotencyKey: j.OperationID})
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
		return r.submit(ctx, job, rm)
	case "submitting": // a worker stopped between the claim and the answer: the Provider may hold the work
		_, err := q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "needs_reconciliation", FromStatuses: []string{"submitting"}})
		return true, err
	case "needs_reconciliation":
		return r.reconcile(ctx, job, rm)
	case "pending_provider", "processing":
		return r.poll(ctx, job, rm)
	case "succeeded": // a retry after the still was stored but before the Shot's action job was queued
		if job.Step == StepKeyframe {
			return false, r.afterKeyframe(ctx, job)
		}
	}
	return false, nil
}

func (r *Runner) submit(ctx context.Context, job db.RenderJob, rm remote) (bool, error) {
	q := r.q()
	claimed, err := q.ClaimRenderJob(ctx, job.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil // another worker holds it
	} else if err != nil {
		return false, err
	}
	start := time.Now()
	id, err := rm.submit(ctx, claimed)
	if err != nil {
		failed, err := r.submitFailed(ctx, claimed, start, err)
		if err != nil {
			return false, err
		}
		if failed.Status == "failed" { // refused: nothing was charged
			return false, q.SetCostEntryActual(ctx, db.SetCostEntryActualParams{RenderJobID: job.ID, ActualMicros: pgtype.Int8{Valid: true}, CostSource: text("provider")})
		}
		return true, nil
	}
	ctx = context.WithoutCancel(ctx)
	if err := r.attempt(ctx, job.ID, "submit", "ok", "", start); err != nil {
		return false, err
	}
	_, err = q.MarkRenderJobSubmitted(ctx, db.MarkRenderJobSubmittedParams{ID: job.ID, ExternalJobID: text(id)})
	return true, err
}

// reconcile asks the Provider whether it holds the work of an operation ID. If it does, polling resumes with no second
// generation or charge; if it never received it, the job goes back to the queue.
func (r *Runner) reconcile(ctx context.Context, job db.RenderJob, rm remote) (bool, error) {
	q := r.q()
	start := time.Now()
	id, found, err := rm.find(ctx, job.OperationID)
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
		return false, pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
			qt := q.WithTx(tx)
			cost := pgtype.Int8{Int64: st.CostMicros, Valid: true}
			n, err := qt.FailRenderJob(ctx, db.FailRenderJobParams{ID: job.ID, FailureCode: text(st.FailureCode), FailureMessage: text(st.FailureMessage),
				ActualCostMicros: cost, CostSource: text(st.CostSource)})
			if err != nil || n == 0 {
				return err
			}
			return qt.SetCostEntryActual(ctx, db.SetCostEntryActualParams{RenderJobID: job.ID, ActualMicros: cost, CostSource: text(st.CostSource)})
		})
	}
	_, err = q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: job.ID, ToStatus: "processing", FromStatuses: []string{"pending_provider"}})
	return true, err
}
