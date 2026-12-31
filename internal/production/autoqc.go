package production

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/qc"
)

// AutoQCArgs is one Automated QC job (ADR 0011): the Take, or the Video Version, to judge. It is queued for every video Take,
// keyframe still and Video Version; the worker does nothing unless the Brand Mandate in force waives human QC.
type AutoQCArgs struct {
	BrandID        int64 `json:"brand_id"`
	TakeID         int64 `json:"take_id,omitempty"`
	VideoVersionID int64 `json:"video_version_id,omitempty"`
}

func (AutoQCArgs) Kind() string { return "auto_qc" }

// autoQCOpts: a QC call is paid, so a failed job is not retried on its own. The Take or Video Version stays unreviewed, where
// a QC Reviewer assigned to the Brand can still decide it.
var autoQCOpts = &river.InsertOpts{MaxAttempts: 1}

// QueueTakeQC inserts the Automated QC job of a Take in tx.
func (r *Runner) QueueTakeQC(ctx context.Context, tx pgx.Tx, brandID, takeID int64) error {
	_, err := r.Client.InsertTx(ctx, tx, AutoQCArgs{BrandID: brandID, TakeID: takeID}, autoQCOpts)
	return err
}

// QueueFinalQC inserts the Automated QC job of a Video Version in tx.
func (r *Runner) QueueFinalQC(ctx context.Context, tx pgx.Tx, brandID, videoVersionID int64) error {
	_, err := r.Client.InsertTx(ctx, tx, AutoQCArgs{BrandID: brandID, VideoVersionID: videoVersionID}, autoQCOpts)
	return err
}

type autoQCWorker struct {
	river.WorkerDefaults[AutoQCArgs]
	r *Runner
}

// Timeout outlasts sampling a Take and its two references (up to a minute each) and the live adapter's two-minute HTTP client:
// the call is paid and never retried, and River's default of one minute would cancel it while the Provider still answers.
func (*autoQCWorker) Timeout(*river.Job[AutoQCArgs]) time.Duration { return 10 * time.Minute }

func (w *autoQCWorker) Work(ctx context.Context, job *river.Job[AutoQCArgs]) error {
	err := w.r.autoQC(ctx, job.Args)
	if err != nil {
		slog.Error("automated QC failed; the subject stays unreviewed", "brand_id", job.Args.BrandID, "take_id", job.Args.TakeID,
			"video_version_id", job.Args.VideoVersionID, "error", err)
	}
	return err
}

func (r *Runner) autoQC(ctx context.Context, a AutoQCArgs) error {
	if r.QC == nil || r.Reviewer == nil {
		return errors.New("automated QC is not configured on this worker")
	}
	var err error
	if a.TakeID != 0 {
		err = r.autoQCTake(ctx, a)
	} else {
		err = r.autoQCFinal(ctx, a)
	}
	if errors.Is(err, qc.ErrNotAutomated) { // reviewed meanwhile, superseded, or the mandate changed
		return nil
	}
	return err
}

func (r *Runner) autoQCTake(ctx context.Context, a AutoQCArgs) error {
	aspects, err := r.QC.AutomatedTakeAspects(ctx, a.BrandID, a.TakeID)
	if err != nil || aspects == nil {
		return err
	}
	return r.review(ctx, provider.QCRequest{Subject: provider.QCTake, ID: a.TakeID, Aspects: aspects, Media: r.takeMedia(a.BrandID, a.TakeID, aspects)},
		db.InsertAutomatedQCCallParams{BrandID: a.BrandID, TakeID: pgInt(a.TakeID)}, func(ctx context.Context, tx pgx.Tx, v provider.QCVerdict) error {
			res, err := r.QC.RecordAutomatedTake(ctx, tx, a.BrandID, a.TakeID, v.Results, v.Reasons, v.Held)
			if err != nil || !res.Retry {
				return err
			}
			return r.nextAttemptAfterFail(ctx, tx, a.BrandID, a.TakeID)
		})
}

// review asks the Automated QC Provider, then records its decision with record in one transaction with the call's actual
// cost (ADR-0013). A paid call's estimate is committed before the send, so an ambiguous call stays charged at it.
func (r *Runner) review(ctx context.Context, req provider.QCRequest, call db.InsertAutomatedQCCallParams, record func(context.Context, pgx.Tx, provider.QCVerdict) error) error {
	var id int64
	req.Sending = func(ctx context.Context, estimatedMicros int64) (err error) {
		call.EstimatedCostMicros = estimatedMicros
		id, err = db.New(r.Pool).InsertAutomatedQCCall(ctx, call)
		return err
	}
	verdict, err := r.Reviewer.Review(ctx, req)
	ctx = context.WithoutCancel(ctx) // the Provider has answered and charged: the decision is kept even if the worker is stopping
	settle := func(q *db.Queries) error {
		if id == 0 { // not paid: the Fake, or refused before the send
			return nil
		}
		return q.CompleteAutomatedQCCall(ctx, db.CompleteAutomatedQCCallParams{ID: id, BrandID: call.BrandID, ActualCostMicros: pgInt(verdict.CostMicros)})
	}
	if err != nil {
		if errors.Is(err, provider.ErrRejected) { // the Provider answered: what it charged, if anything, is known
			err = errors.Join(err, settle(db.New(r.Pool)))
		}
		return err
	}
	err = pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		if err := settle(db.New(tx)); err != nil {
			return err
		}
		return record(ctx, tx, verdict)
	})
	if err != nil { // no decision was kept, but the answer was paid
		err = errors.Join(err, settle(db.New(r.Pool)))
	}
	return err
}

// nextAttemptAfterFail asks for the attempt that follows an automated FAIL, in the transaction that recorded it: it starts
// unless the Generation Limit is reached, in which case the Shot waits for an Editor's extension. The failed Take already
// counts as an attempt.
func (r *Runner) nextAttemptAfterFail(ctx context.Context, tx pgx.Tx, brandID, takeID int64) error {
	q := db.New(tx)
	at, err := q.GetTakeAttempt(ctx, db.GetTakeAttemptParams{ID: takeID, BrandID: pgInt(brandID)})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && at.VersionID == 0 {
		return nil // an imported clip, or one no locked version lists: nothing to regenerate
	} else if err != nil {
		return err
	}
	sh, err := q.GetShotForProduction(ctx, db.GetShotForProductionParams{ID: at.ShotID.Int64, BrandID: brandID})
	if err != nil {
		return err
	}
	step, err := r.nextStep(ctx, q, brandID, sh)
	if errors.Is(err, ErrNotRegenerable) {
		return nil
	} else if err != nil {
		return err
	}
	_, err = r.tryAttempt(ctx, tx, jobOwner{brandID, at.CampaignID.Int64, at.VariantID.Int64, at.RequestedBy.Int64}, sh, at.VersionID, step, ExpressivenessHigh)
	if errors.Is(err, ErrAttemptInFlight) { // that attempt's own QC decides what comes next
		return nil
	}
	return err
}

func (r *Runner) autoQCFinal(ctx context.Context, a AutoQCArgs) error {
	pending, err := r.QC.AutomatedFinalPending(ctx, a.BrandID, a.VideoVersionID)
	if err != nil || !pending {
		return err
	}
	var out qc.AutoFinal
	err = r.review(ctx, provider.QCRequest{Subject: provider.QCVideoVersion, ID: a.VideoVersionID, Aspects: qc.FinalAspects, Media: r.videoMedia(a.BrandID, a.VideoVersionID)},
		db.InsertAutomatedQCCallParams{BrandID: a.BrandID, VideoVersionID: pgInt(a.VideoVersionID)}, func(ctx context.Context, tx pgx.Tx, v provider.QCVerdict) (err error) {
			out, err = r.QC.RecordAutomatedFinal(ctx, tx, a.BrandID, a.VideoVersionID, v.Results, v.Reasons, v.Held)
			return err
		})
	if err == nil {
		r.QC.DraftCaptions(context.WithoutCancel(ctx), a.BrandID, out) // as in review: the decision is kept
	}
	return err
}
