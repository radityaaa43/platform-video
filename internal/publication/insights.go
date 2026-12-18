package publication

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/instagram"
)

// insightsWindow is how long after publication a Post is synced. A Post published this long ago or longer is not.
const insightsWindow = 30 * 24 * time.Hour

// Insights is an Instagram Insights adapter: the lifetime totals of one media. instagram.FakeInsights implements it for tests and
// development, and no live adapter exists until Meta grants the insights permission, so the publisher refuses to start outside
// development and test with the fake. It returns only the metrics it supports; a sync never writes completion_rate whatever an
// adapter returns, so a manual completion rate stays the latest reading.
type Insights interface {
	// Name is stored on every api reading it makes.
	Name() string
	Insights(ctx context.Context, token, mediaID string) ([]instagram.Insight, error)
}

// InsightsArgs is the River job that syncs one Instagram Post for one calendar day (YYYY-MM-DD, a Jakarta day like the report's).
// It is unique per Post per day, whatever became of an earlier one, and has a single attempt: a failure is recorded and waits for
// the next day's job, never a retry.
type InsightsArgs struct {
	IntentID int64  `json:"intent_id"`
	Day      string `json:"day"`
}

func (InsightsArgs) Kind() string { return "insights_sync" }

func (InsightsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       QueueName,
		MaxAttempts: 1,
		// The default states leave out discarded, which is where a failed single-attempt job ends: the same day would then insert it again.
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: append(rivertype.UniqueOptsByStateDefault(), rivertype.JobStateDiscarded)},
	}
}

type insightsWorker struct {
	river.WorkerDefaults[InsightsArgs]
	p *Publisher
}

func (w *insightsWorker) Work(ctx context.Context, job *river.Job[InsightsArgs]) error {
	return w.p.SyncInsights(ctx, job.Args)
}

// EnqueueInsights queues one sync job for each Instagram Post that is live, was published less than 30 days ago and has no sync run
// today. It is called by the publisher's sweep loop, not by a River periodic job: only the elected leader runs those, and the
// render worker may be it. Without an adapter it queues nothing.
func (p *Publisher) EnqueueInsights(ctx context.Context) error {
	if p.Insights == nil {
		return nil
	}
	now := p.now()
	day := now.In(reportZone).Format(time.DateOnly)
	runDate, err := syncDate(day)
	if err != nil {
		return err
	}
	posts, err := db.New(p.Pool).ListInsightPosts(ctx, db.ListInsightPostsParams{Cutoff: timestamptz(now.Add(-insightsWindow)), RunDate: runDate})
	if err != nil {
		return err
	}
	for _, post := range posts {
		if _, err := p.Client.Insert(ctx, InsightsArgs{IntentID: post.ID, Day: day}, nil); err != nil {
			return err
		}
	}
	return nil
}

func syncDate(day string) (pgtype.Date, error) {
	t, err := time.Parse(time.DateOnly, day)
	return pgtype.Date{Time: t, Valid: err == nil}, err
}

// SyncInsights reads the Insights of a Post once for the day: the insert of the day's run is the claim, so a concurrent second
// worker, a repeated job or a later attempt finds the day taken and does nothing, and a failed day is never read again. It writes one
// api Metric Snapshot per metric the adapter returned, except completion_rate, in the same transaction that marks the run succeeded.
// A failure marks the run failed with an error that holds no token, and is returned so the job is recorded as failed.
func (p *Publisher) SyncInsights(ctx context.Context, a InsightsArgs) error {
	if p.Insights == nil {
		return nil
	}
	if a.Day != p.now().In(reportZone).Format(time.DateOnly) { // a job that waited past midnight is the next sweep's to queue
		return nil
	}
	runDate, err := syncDate(a.Day)
	if err != nil {
		return err
	}
	q := db.New(p.Pool)
	row, err := q.GetIntent(ctx, a.IntentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if row.Channel != "instagram" || row.Status != "published" || !row.ExternalPostID.Valid { // TikTok is manual only
		return nil
	}
	started := p.now()
	runID, err := q.ClaimMetricSyncRun(ctx, db.ClaimMetricSyncRunParams{BrandID: row.BrandID, IntentID: row.ID, RunDate: runDate, StartedAt: timestamptz(started)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // the day is taken
	} else if err != nil {
		return err
	}
	rec := context.WithoutCancel(ctx) // the outcome is recorded even if the worker is stopping
	var insights []instagram.Insight
	token, err := p.token(ctx, q, row.BrandID, row.AccountID)
	if err == nil {
		insights, err = p.Insights.Insights(ctx, token, row.ExternalPostID.String)
	}
	if err == nil {
		err = pgx.BeginFunc(rec, p.Pool, func(tx pgx.Tx) error {
			tq := db.New(tx)
			for _, in := range insights {
				if in.Name == "completion_rate" || !slices.Contains(Metrics, in.Name) {
					continue
				}
				if err := tq.InsertApiMetricSnapshot(rec, db.InsertApiMetricSnapshotParams{BrandID: row.BrandID, IntentID: row.ID, Metric: in.Name, Value: strconv.FormatInt(in.Value, 10), MeasuredAt: timestamptz(started), Adapter: text(p.Insights.Name())}); err != nil {
					return err
				}
			}
			return finishRun(rec, tq, runID, "succeeded", "", p.now())
		})
	}
	if err != nil {
		if ferr := finishRun(rec, q, runID, "failed", redact(err.Error(), token), p.now()); ferr != nil {
			return errors.Join(err, ferr)
		}
	}
	return err
}

// finishRun closes a claimed run.
func finishRun(ctx context.Context, q *db.Queries, runID int64, status, errText string, at time.Time) error {
	return q.FinishMetricSyncRun(ctx, db.FinishMetricSyncRunParams{ID: runID, Status: status, Error: text(errText), FinishedAt: timestamptz(at)})
}

// redact keeps a token out of what is stored, and bounds its length.
func redact(msg, token string) string {
	if msg == "" { // a failed run always has an error
		return "sync failed"
	}
	if token != "" {
		msg = strings.ReplaceAll(msg, token, "[redacted]")
	}
	return string([]rune(msg)[:min(len([]rune(msg)), 300)])
}
