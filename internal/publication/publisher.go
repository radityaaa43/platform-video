package publication

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/instagram"
	"github.com/radityaaa43/platform-video/internal/notification"
	"github.com/radityaaa43/platform-video/internal/tiktok"
)

// QueueName is the River queue of publishing. cmd/publisher works it; cmd/worker, the render worker, never does.
const QueueName = "publish"

// Args is the River job that sends one Publication Intent at its scheduled time. Retry marks a person's request to settle an
// uncertain or failed intent (Service.Retry); without it the worker only reconciles an uncertain intent and never sends again.
// Reschedules is how often the intent had been moved when the job was queued: a job of an earlier time does nothing.
type Args struct {
	IntentID    int64 `json:"intent_id"`
	Retry       bool  `json:"retry,omitempty"`
	Reschedules int32 `json:"reschedules,omitempty"`
}

func (Args) Kind() string { return "publication_intent" }

// MaxAttempts 5 covers a database that is briefly away before any send; once the channel has been called the worker never
// returns an error, so a failed attempt cannot repeat a send.
func (Args) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueName, MaxAttempts: 5}
}

// Channel is a channel adapter: send a post, and ask what became of an operation. instagram.FakeReels implements it for tests and
// development, and no live Instagram adapter exists yet, so the publish worker refuses to start outside them. tiktok.Manual is
// the TikTok adapter until the Direct Post audit passes. An adapter that also has `Manual() bool` returning true posts nothing
// itself: an accepted send leaves the intent upload_ready, and only a manual upload proof publishes it.
type Channel interface {
	Send(ctx context.Context, token string, in instagram.PublishRequest) (string, error)
	Status(ctx context.Context, token, operationID string) (instagram.PostStatus, error)
}

// Publisher is the publish worker: its own River client on its own queue, apart from the render worker.
type Publisher struct {
	*Service
	// Channels is the adapter of each channel, by the name of the channel; replacing one changes nothing else in the module.
	Channels map[string]Channel
	// Poll is how long a job waits before it asks the channel again.
	Poll   time.Duration
	Client *river.Client[pgx.Tx]
	// Insights reads the Instagram Insights of live Posts once a day; nil syncs nothing. Set it before Start.
	Insights Insights

	quit chan struct{}
	once sync.Once
}

// NewPublisher builds the publish worker; call Start.
func NewPublisher(svc *Service, ch Channel, poll time.Duration) (*Publisher, error) {
	p := &Publisher{Service: svc, Channels: map[string]Channel{"instagram": ch, "tiktok": tiktok.Manual{}}, Poll: poll, quit: make(chan struct{})}
	workers := river.NewWorkers()
	river.AddWorker(workers, &publishWorker{p: p})
	river.AddWorker(workers, &insightsWorker{p: p})
	river.AddWorker(workers, &purgeSweepWorker{p: p})
	c, err := river.NewClient(riverpgxv5.New(svc.Pool), &river.Config{
		Queues:            map[string]river.QueueConfig{QueueName: {MaxWorkers: 5}},
		Workers:           workers,
		FetchPollInterval: max(poll, 100*time.Millisecond),
	})
	p.Client = c
	return p, err
}

// Start works the queue and, every 20 polls (twenty seconds in the worker), sweeps the live posts for lost rights and claims and queues the day's Insights syncs and the hour's Purge Deadline sweep. The
// sweep is a loop of the worker, not a River periodic job: only the elected leader runs those, and the render worker may be it.
func (p *Publisher) Start(ctx context.Context) error {
	if err := p.Client.Start(ctx); err != nil {
		return err
	}
	go func() {
		t := time.NewTicker(20 * max(p.Poll, 50*time.Millisecond))
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if err := p.SweepLive(ctx, 0); err != nil && ctx.Err() == nil {
					slog.ErrorContext(ctx, "sweeping live posts", "error", err)
				}
				if err := p.EnqueueInsights(ctx); err != nil && ctx.Err() == nil {
					slog.ErrorContext(ctx, "queueing the insights sync", "error", err)
				}
				if err := p.EnqueuePurgeSweep(ctx); err != nil && ctx.Err() == nil {
					slog.ErrorContext(ctx, "queueing the purge deadline sweep", "error", err)
				}
			case <-p.quit:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (p *Publisher) Stop(ctx context.Context) error {
	p.once.Do(func() { close(p.quit) })
	return p.Client.Stop(ctx)
}

type publishWorker struct {
	river.WorkerDefaults[Args]
	p *Publisher
}

func (w *publishWorker) Work(ctx context.Context, job *river.Job[Args]) error {
	again, err := w.p.advance(ctx, job.Args)
	if err != nil {
		return err
	}
	if again {
		return river.JobSnooze(w.p.Poll)
	}
	return nil
}

// advance moves an intent one step and reports whether to look at it again later. It is safe to repeat: every step reads the
// intent's status under its row lock first, and a step that has called the channel records the answer, or the doubt, before it
// returns.
func (p *Publisher) advance(ctx context.Context, a Args) (bool, error) {
	row, err := db.New(p.Pool).GetIntent(ctx, a.IntentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	switch {
	case row.Reschedules != a.Reschedules:
		return false, nil // the job of a time the intent was moved away from
	case row.Status == "scheduled":
		return p.send(ctx, row)
	case row.Status == "sent":
		return p.confirm(ctx, row)
	case row.Status == "uncertain" || row.Status == "failed" && a.Retry:
		return p.reconcile(ctx, row, a.Retry)
	}
	return false, nil // held, cancelled, published, or failed without a person asking
}

// adapter is the adapter of a channel and whether it is manual (see Channel).
func (p *Publisher) adapter(channel string) (Channel, bool, error) {
	ch, ok := p.Channels[channel]
	if !ok {
		return nil, false, fmt.Errorf("no adapter for channel %q", channel)
	}
	m, ok := ch.(interface{ Manual() bool })
	return ch, ok && m.Manual(), nil
}

func event(brandID, intentID int64, action string, meta map[string]string) audit.Event {
	return audit.Event{Action: action, Brand: brandID, SubjectType: "publication_intent", SubjectID: intentID, Metadata: meta}
}

// send revalidates and, only if everything holds, writes the attempt, calls the channel once and records the answer.
func (p *Publisher) send(ctx context.Context, row db.GetIntentRow) (again bool, err error) {
	ch, manual, err := p.adapter(row.Channel)
	if err != nil {
		return false, err
	}
	var (
		token     string
		req       instagram.PublishRequest
		attemptID int64
		attempt   int32
		sending   bool
	)
	err = pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		in, err := q.LockIntent(ctx, db.LockIntentParams{ID: row.ID, BrandID: row.BrandID})
		if err != nil || in.Status != "scheduled" || in.Reschedules != row.Reschedules { // cancelled or moved while this waited for the lock
			return err
		}
		now := p.now()
		if now.Before(in.ScheduledAt.Time) { // woken before its time
			again = true
			return nil
		}
		last, err := q.GetLatestAttempt(ctx, db.GetLatestAttemptParams{IntentID: in.ID, BrandID: in.BrandID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && !last.Outcome.Valid {
			if manual {
				// A manual adapter calls no channel, so an attempt without an answer reached none: it is closed and the send goes on.
				if _, err := q.FinishAttempt(ctx, db.FinishAttemptParams{ID: last.ID, BrandID: in.BrandID, Outcome: pgtype.Text{String: "refused", Valid: true}, Now: timestamptz(now)}); err != nil {
					return err
				}
			} else {
				// A send was written and its answer never was: it may have reached the channel, so it is settled before anything else.
				if err := p.settle(ctx, q, in, last.ID, "unknown", "", "uncertain", now, last.Attempt); err != nil {
					return err
				}
				again = true
				return nil
			}
		}
		reasons, c, err := p.revalidate(ctx, q, in.BrandID, in.PackageVersionID, now, true)
		if err != nil {
			return err
		}
		if len(reasons) == 0 && c.Mode == "api" { // a manual account has no token
			if token, err = p.token(ctx, q, in.BrandID, in.AccountID); errors.Is(err, ErrReconnectRequired) || errors.Is(err, pgx.ErrNoRows) {
				reasons = append(reasons, ReasonAccount)
			} else if err != nil {
				return err
			}
		}
		if len(reasons) > 0 {
			return p.hold(ctx, q, in, reasons, now)
		}
		a, err := q.InsertAttempt(ctx, db.InsertAttemptParams{BrandID: in.BrandID, IntentID: in.ID, OperationID: operationID(in.ID), Now: timestamptz(now)})
		if err != nil {
			return err
		}
		attemptID, attempt, sending = a.ID, a.Attempt, true
		req = instagram.PublishRequest{OperationID: operationID(in.ID), VideoURI: c.VideoUri, Caption: c.Caption, CoverMs: int(c.CoverMs)}
		return audit.Record(ctx, q, event(in.BrandID, in.ID, "publication_intent.send_started", map[string]string{"attempt": itoa(int64(a.Attempt)), "operation_id": req.OperationID}))
	})
	if err != nil || !sending {
		return again, err
	}

	// The channel is called outside any transaction, once. Whatever happens next is recorded; nothing here is retried.
	ref, sendErr := ch.Send(ctx, token, req)
	rec := context.WithoutCancel(ctx)
	err = pgx.BeginFunc(rec, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		in, err := q.LockIntent(rec, db.LockIntentParams{ID: row.ID, BrandID: row.BrandID})
		if err != nil {
			return err
		}
		switch {
		case sendErr == nil && manual:
			return p.settle(rec, q, in, attemptID, "accepted", ref, "upload_ready", p.now(), attempt)
		case sendErr == nil:
			return p.settle(rec, q, in, attemptID, "accepted", ref, "sent", p.now(), attempt)
		case errors.Is(sendErr, instagram.ErrRefused):
			return p.settle(rec, q, in, attemptID, "refused", "", "failed", p.now(), attempt)
		}
		return p.settle(rec, q, in, attemptID, "unknown", "", "uncertain", p.now(), attempt)
	})
	if err != nil {
		slog.ErrorContext(rec, "recording a publish attempt", "intent_id", row.ID, "error", err)
		return true, nil // the attempt stays open: the job wakes again and settles it as uncertain instead of sending again
	}
	return !manual && (sendErr == nil || !errors.Is(sendErr, instagram.ErrRefused)), nil // an upload-ready package waits for a person, not for the channel
}

// settle closes an attempt with its outcome and moves the intent to the status that follows from it.
func (p *Publisher) settle(ctx context.Context, q *db.Queries, in db.LockIntentRow, attemptID int64, outcome, ref, to string, now time.Time, attempt int32) error {
	if _, err := q.FinishAttempt(ctx, db.FinishAttemptParams{ID: attemptID, BrandID: in.BrandID, Outcome: pgtype.Text{String: outcome, Valid: true}, ExternalRef: text(ref), Now: timestamptz(now)}); err != nil {
		return err
	}
	if err := Transition(ctx, q, db.TransitionIntentParams{ID: in.ID, BrandID: in.BrandID, ToStatus: to, FromStatuses: []string{"scheduled", "uncertain", "failed"}, ExternalRef: text(ref), Now: timestamptz(now)}); err != nil {
		return err
	}
	if to == "upload_ready" {
		if err := notification.Tell(ctx, q, notification.Handoff{Kind: notification.ManualUpload, BrandID: in.BrandID, IntentID: in.ID}); err != nil {
			return err
		}
	}
	return audit.Record(ctx, q, event(in.BrandID, in.ID, "publication_intent."+to, map[string]string{"attempt": itoa(int64(attempt)), "outcome": outcome, "operation_id": operationID(in.ID)}))
}

// ErrStaleTransition is a transition whose from-state no longer held: another worker or a person's retry moved the intent first.
var ErrStaleTransition = errors.New("publication intent is no longer in the expected status")

// Transition moves an intent only from the statuses given and fails loudly when it was not in one of them, so nothing carries on
// as if it had moved an intent that someone else already moved (that is how a double send happens).
func Transition(ctx context.Context, q *db.Queries, p db.TransitionIntentParams) error {
	n, err := q.TransitionIntent(ctx, p)
	if err == nil && n == 0 {
		return ErrStaleTransition
	}
	return err
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// hold stops an intent that is not sent yet (scheduled, or an upload-ready package nobody has uploaded) and records every reason.
func (s *Service) hold(ctx context.Context, q *db.Queries, in db.LockIntentRow, reasons []string, now time.Time) error {
	for _, r := range reasons {
		if err := q.InsertHold(ctx, db.InsertHoldParams{BrandID: in.BrandID, IntentID: in.ID, Reason: r}); err != nil {
			return err
		}
	}
	if err := Transition(ctx, q, db.TransitionIntentParams{ID: in.ID, BrandID: in.BrandID, ToStatus: "held", FromStatuses: []string{"scheduled", "upload_ready"}, Now: timestamptz(now)}); err != nil {
		return err
	}
	if err := notification.Tell(ctx, q, notification.Handoff{Kind: notification.PublicationHold, BrandID: in.BrandID, IntentID: in.ID}); err != nil {
		return err
	}
	return audit.Record(ctx, q, event(in.BrandID, in.ID, "publication_intent.held", map[string]string{"reasons": join(reasons)}))
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ","
		}
		out += v
	}
	return out
}

// token reads and decrypts the account's token. ErrReconnectRequired means it cannot be opened; pgx.ErrNoRows that the account
// is not connected (any more).
func (p *Publisher) token(ctx context.Context, q *db.Queries, brandID, accountID int64) (string, error) {
	conn, err := q.GetAccountConnection(ctx, db.GetAccountConnectionParams{AccountID: accountID, BrandID: brandID})
	if err != nil {
		return "", err
	}
	return open(p.TokenKey, accountID, conn.TokenCiphertext)
}

// confirm asks the channel whether an accepted send is live yet. The post ID is stored before the intent counts as published.
func (p *Publisher) confirm(ctx context.Context, row db.GetIntentRow) (bool, error) {
	token, err := p.token(ctx, db.New(p.Pool), row.BrandID, row.AccountID)
	if err != nil {
		slog.WarnContext(ctx, "no usable token to confirm a post", "intent_id", row.ID, "error", err) // the post stays "sent" until a person looks
		return false, nil
	}
	ch, _, err := p.adapter(row.Channel)
	if err != nil {
		return false, err
	}
	st, err := ch.Status(ctx, token, operationID(row.ID))
	if err != nil {
		return true, nil
	}
	rec := context.WithoutCancel(ctx)
	again := true // still processing: ask again later
	err = pgx.BeginFunc(rec, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		in, err := q.LockIntent(rec, db.LockIntentParams{ID: row.ID, BrandID: row.BrandID})
		if err != nil || in.Status != "sent" {
			again = false
			return err
		}
		to, post := "", pgtype.Text{}
		switch {
		case st.Published && st.PostID != "":
			to, post = "published", text(st.PostID)
		case st.Failed:
			to = "failed"
		case !st.Found: // sent, and the channel knows nothing of it: a person decides
			to = "uncertain"
		default:
			return nil
		}
		again = false
		if err := Transition(rec, q, db.TransitionIntentParams{ID: in.ID, BrandID: in.BrandID, ToStatus: to, FromStatuses: []string{"sent"}, ExternalPostID: post, Now: timestamptz(p.now())}); err != nil {
			return err
		}
		return audit.Record(rec, q, event(in.BrandID, in.ID, "publication_intent."+to, map[string]string{"operation_id": operationID(in.ID), "post_id": post.String}))
	})
	return again, err
}

// reconcile settles an uncertain (or, on a person's request, failed) intent with the channel, by operation ID, before anything
// is sent again: a post the channel holds is adopted; one it does not hold is sent again only when a person asked (retry).
func (p *Publisher) reconcile(ctx context.Context, row db.GetIntentRow, retry bool) (bool, error) {
	token, err := p.token(ctx, db.New(p.Pool), row.BrandID, row.AccountID)
	if err != nil {
		slog.WarnContext(ctx, "no usable token to reconcile a post", "intent_id", row.ID, "error", err)
		return false, nil
	}
	ch, _, err := p.adapter(row.Channel)
	if err != nil {
		return false, err
	}
	st, err := ch.Status(ctx, token, operationID(row.ID))
	if err != nil {
		return true, nil // the channel did not answer: ask again later, never send in the meantime
	}
	rec := context.WithoutCancel(ctx)
	var resend, polling bool
	err = pgx.BeginFunc(rec, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		in, err := q.LockIntent(rec, db.LockIntentParams{ID: row.ID, BrandID: row.BrandID})
		if err != nil || in.Status != "uncertain" && in.Status != "failed" {
			return err
		}
		now := p.now()
		meta := map[string]string{"found": boolString(st.Found), "operation_id": operationID(in.ID)}
		switch {
		case st.Found && !st.Failed: // a failed container holds no post, so it is not adopted: a retry by a person sends again
			if last, err := q.GetLatestAttempt(rec, db.GetLatestAttemptParams{IntentID: in.ID, BrandID: in.BrandID}); err == nil {
				if _, err := q.FinishAttempt(rec, db.FinishAttemptParams{ID: last.ID, BrandID: in.BrandID, Outcome: pgtype.Text{String: "accepted", Valid: true}, ExternalRef: text(st.Ref), Now: timestamptz(now)}); err != nil {
					return err
				}
			}
			to, post := "sent", pgtype.Text{}
			if st.Published && st.PostID != "" {
				to, post = "published", text(st.PostID)
			}
			if err := Transition(rec, q, db.TransitionIntentParams{ID: in.ID, BrandID: in.BrandID, ToStatus: to, FromStatuses: []string{"uncertain", "failed"}, ExternalRef: text(st.Ref), ExternalPostID: post, Now: timestamptz(now)}); err != nil {
				return err
			}
			resend, polling = false, to == "sent" // an adopted post that is still processing is confirmed later
			meta["status"] = to
		case retry:
			if err := Transition(rec, q, db.TransitionIntentParams{ID: in.ID, BrandID: in.BrandID, ToStatus: "scheduled", FromStatuses: []string{"uncertain", "failed"}, Now: timestamptz(now)}); err != nil {
				return err
			}
			resend = true
			meta["status"] = "scheduled"
		default:
			return nil // the channel holds nothing and nobody asked: it stays uncertain for a person to decide
		}
		return audit.Record(rec, q, event(in.BrandID, in.ID, "publication_intent.reconciled", meta))
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // a newer live intent took the version's place
		return false, nil
	} else if err != nil {
		return false, err
	}
	if resend {
		return p.send(ctx, row)
	}
	return polling, nil
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// SweepLive checks again the rights and claims of every post that is on its way or live (brandID 0: every Brand) and opens a
// Takedown Task for each one that lost them; an upload-ready package that lost them is held instead. The platform never takes a post down itself. The API calls it as soon as a Claim or
// Usage Grant is revoked; the publish worker calls it on a timer, which also catches what only expires.
func (s *Service) SweepLive(ctx context.Context, brandID int64) error {
	live, err := db.New(s.Pool).ListLiveIntents(ctx, brandID)
	if err != nil {
		return err
	}
	for _, l := range live {
		err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			q := db.New(tx)
			in, err := q.LockIntent(ctx, db.LockIntentParams{ID: l.ID, BrandID: l.BrandID})
			if err != nil || !slices.Contains([]string{"upload_ready", "sent", "published", "uncertain"}, in.Status) { // an uncertain send may be live too
				return err
			}
			reasons, _, err := s.revalidate(ctx, q, in.BrandID, in.PackageVersionID, s.now(), false)
			if in.Status != "upload_ready" { // the music only has to be licensed when the post goes out
				reasons = slices.DeleteFunc(reasons, func(r string) bool { return r == ReasonMusic })
			}
			if err != nil || len(reasons) == 0 {
				return err
			}
			if in.Status == "upload_ready" { // nothing is posted yet: the package is held, not taken down
				return s.hold(ctx, q, in, reasons, s.now())
			}
			_, err = openTakedownTask(ctx, q, in, reasons, 0)
			if errors.Is(err, ErrTakedownExists) { // the intent has its task already
				return nil
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}
