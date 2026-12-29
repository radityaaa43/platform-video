package publication

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // zone names must resolve on a server without a zoneinfo database

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
	"github.com/radityaaa43/platform-video/internal/notification"
	"github.com/radityaaa43/platform-video/internal/purge"
)

// The reasons a Publication Hold or a Takedown Task gives. "Expired" and "revoked" are one reason each: a Usage Grant that was
// revoked or has ended is as unusable as one that lapsed, and so is a Claim that expired or no longer covers the SKU.
const (
	ReasonUsageGrant = "usage_grant_expired"
	ReasonClaim      = "claim_revoked"
	ReasonApproval   = "approval_withdrawn"
	ReasonQC         = "qc_failed"
	ReasonMusic      = "music_license_expired"
	ReasonAccount    = "account_unavailable" // a hold reason (a live post does not depend on the token), and why Auto Publication skipped an account
)

var (
	// ErrNotApproved: the package version still waits for Approval, or a Revision Request blocks it.
	ErrNotApproved = errors.New("publication package is not approved")
	// ErrVideoPurged: the media of the package's Video Version was Purged, so there is no file to publish.
	ErrVideoPurged = errors.New("video version has been purged")
	// ErrAfterPurgeDeadline: the time is after the Purge Deadline of the package's Video Version, so its Post would outlive the file.
	ErrAfterPurgeDeadline = errors.New("schedule is after the purge deadline")
	// ErrMusicLicense: the licence of the music in the package's video does not cover the publish time.
	ErrMusicLicense = errors.New("music licence does not cover the publish time")
	// ErrAlreadyScheduled: the package version has a live Publication Intent (scheduled, upload_ready, sent, published or uncertain).
	ErrAlreadyScheduled = errors.New("publication package is already scheduled")
	// ErrNotRetryable: only an uncertain or failed intent is retried, and only an open Takedown Task is closed.
	ErrNotRetryable = errors.New("nothing to retry or close")
	// ErrTakedownExists: the intent has a Takedown Task already, open or done. HTTP 409.
	ErrTakedownExists = errors.New("publication intent has a takedown task already")
	// ErrNotLive: only a published intent (a Post) has material to take down. HTTP 409.
	ErrNotLive = errors.New("publication intent is not live")
	// ErrSendStarted: the post is being sent, uncertain or live, or its package waits for a manual upload, so its schedule no longer changes. HTTP 409.
	ErrSendStarted = errors.New("publication intent has started to be sent")
	// ErrScheduleEnded: the intent was held, refused by the channel or cancelled; its package is scheduled anew instead. HTTP 409.
	ErrScheduleEnded = errors.New("publication intent has ended")
)

// queue holds the insert-only River client that scheduling uses; the publish worker has its own (Publisher).
type queue struct {
	once   sync.Once
	client *river.Client[pgx.Tx]
	err    error
}

func (s *Service) river() (*river.Client[pgx.Tx], error) {
	s.queue.once.Do(func() { s.queue.client, s.queue.err = river.NewClient(riverpgxv5.New(s.Pool), &river.Config{}) })
	return s.queue.client, s.queue.err
}

// operationID is the key every send of an intent carries: stable for the life of the intent, so the channel can be asked
// whether a send reached it.
func operationID(intentID int64) string { return fmt.Sprintf("publication-intent-%d", intentID) }

// Hold is why a Publication Intent was not sent.
type Hold struct {
	Reason    string
	CreatedAt time.Time
}

// Takedown is a Takedown Task: live material a person has to take down by hand.
type Takedown struct {
	ID             int64
	Reasons        []string
	ExternalPostID string
	Status         string // "open" or "done"
	CreatedAt      time.Time
	CompletedAt    *time.Time
}

// Attempt is one send of an intent and what became of it: "accepted", "refused", "unknown" (it may have reached the channel) or
// "" while the channel has not answered.
type Attempt struct {
	Number      int
	OperationID string
	Outcome     string
	StartedAt   time.Time
	FinishedAt  *time.Time
}

// Intent is a Publication Intent with its holds, Takedown Tasks and attempts.
type Intent struct {
	db.ListIntentsRow
	OperationID string
	Holds       []Hold
	Takedowns   []Takedown
	Attempts    []Attempt
	// ManualProof is the evidence of a post a person made by hand; nil for a post that went through an API.
	ManualProof *ManualProof
}

// Intents is a Brand's Publication Intents and whether the actor may schedule them.
type Intents struct {
	Brand       db.GetBrandAccessRow
	CanSchedule bool
	// AutoPublication is whether the mandate in force schedules the packages that pass QC and Approval without a Publisher.
	AutoPublication bool
	Intents         []Intent
}

// ErrNotUploadReady: the intent is not an upload-ready package (still scheduled, held, or already published), so there is nothing to
// download and no proof to record.
var ErrNotUploadReady = errors.New("publication intent is not upload-ready")

// ErrRevalidationFailed: rights, claims, Approval or QC no longer hold, so the package is not handed over.
var ErrRevalidationFailed = errors.New("publication package no longer passes revalidation")

// ScheduleInput is when a package goes out: a wall-clock time ("2006-01-02T15:04") in an IANA zone.
type ScheduleInput struct {
	LocalTime string
	TimeZone  string
}

// at reads the input as the UTC instant it means, which must be after now, and the local time to store, or ErrInvalidInput.
func (in ScheduleInput) at(now time.Time) (time.Time, time.Time, error) {
	loc, err := time.LoadLocation(strings.TrimSpace(in.TimeZone))
	if err != nil || strings.TrimSpace(in.TimeZone) == "" || strings.EqualFold(in.TimeZone, "local") {
		return time.Time{}, time.Time{}, ErrInvalidInput
	}
	var local time.Time
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if local, err = time.Parse(layout, in.LocalTime); err == nil {
			break
		}
	}
	if err != nil {
		return time.Time{}, time.Time{}, ErrInvalidInput
	}
	at := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0, loc).UTC()
	if !at.After(now) {
		return time.Time{}, time.Time{}, ErrInvalidInput
	}
	return at, local, nil
}

// authorizeScheduling checks that the actor may schedule, retry, hand over a manual upload and close Takedown Tasks on the Brand.
// It reads the roles and the mandate in force through q, so a caller that acts passes its own transaction.
func authorizeScheduling(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64) error {
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return err
	}
	in, err := mandate.InForce(ctx, q, brandID)
	if err != nil {
		return err
	}
	return access.AuthorizeScheduling(brand.HeldRoles, in.SelectsPublisher(actor.UserID))
}

func timestamptz(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// Schedule plans the newest version of a package for its account at the given local time. The version must be submitted and
// approved (or need no Approval), and its account connected through the API. The River job that sends it is queued in the same
// transaction, to run at the scheduled instant.
func (s *Service) Schedule(ctx context.Context, actor access.Actor, brandID, packageID int64, in ScheduleInput) (Intent, error) {
	at, local, err := in.at(s.now())
	if err != nil {
		return Intent{}, err
	}
	rc, err := s.river()
	if err != nil {
		return Intent{}, err
	}
	var id int64
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorizeScheduling(ctx, q, actor, brandID); err != nil {
			return err
		}
		if _, err := q.LockPackage(ctx, db.LockPackageParams{ID: packageID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		newest, err := q.GetNewestPackageVersion(ctx, db.GetNewestPackageVersionParams{PackageID: packageID, BrandID: brandID})
		if err != nil {
			return err
		}
		c, err := s.checkSchedule(ctx, q, brandID, newest.ID, at)
		if err != nil {
			return err
		}
		id, err = q.InsertIntent(ctx, db.InsertIntentParams{BrandID: brandID, PackageID: packageID, PackageVersionID: newest.ID, AccountID: c.AccountID,
			LocalTime: pgtype.Timestamp{Time: local, Valid: true}, TimeZone: strings.TrimSpace(in.TimeZone), ScheduledAt: timestamptz(at), CreatedBy: actor.UserID})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrAlreadyScheduled
		} else if err != nil {
			return err
		}
		if _, err := rc.InsertTx(ctx, tx, Args{IntentID: id}, &river.InsertOpts{ScheduledAt: at}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "publication_intent.scheduled", Brand: brandID, SubjectType: "publication_intent", SubjectID: id,
			Metadata: map[string]string{"package_id": itoa(packageID), "version": itoa(int64(c.Version)), "account_id": itoa(c.AccountID), "local_time": in.LocalTime, "time_zone": in.TimeZone, "scheduled_at": at.Format(time.RFC3339)}})
	})
	if err != nil {
		return Intent{}, err
	}
	return s.oneIntent(ctx, brandID, id)
}

// checkSchedule says why a package version cannot go out at the given time, for a new schedule and for a moved one.
func (s *Service) checkSchedule(ctx context.Context, q *db.Queries, brandID, versionID int64, at time.Time) (db.GetVersionPublishContextRow, error) {
	c, err := q.GetVersionPublishContext(ctx, db.GetVersionPublishContextParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return c, err
	}
	switch {
	case c.VideoPurgeState != "available":
		return c, ErrVideoPurged
	case c.VersionStatus != "submitted":
		return c, ErrNotSubmitted
	case c.ApprovalRequired && (c.Revised || !c.Approved):
		return c, ErrNotApproved
	case !s.deliverable(c):
		return c, ErrNotConnected
	}
	if ok, err := musicLicensed(ctx, q, brandID, c.VideoManifest, at); err != nil {
		return c, err
	} else if !ok {
		return c, ErrMusicLicense
	}
	firstLive, err := q.GetVideoVersionFirstLive(ctx, db.GetVideoVersionFirstLiveParams{VideoVersionID: c.VideoVersionID, BrandID: brandID})
	if err != nil {
		return c, err
	}
	if firstLive.Valid && at.After(purge.Deadline(firstLive.Time)) {
		return c, ErrAfterPurgeDeadline
	}
	return c, nil
}

// lockUnsent locks an intent whose schedule a person changes. The publish worker writes an attempt under the same lock before it
// calls the channel, so an intent that has none was never sent and cannot be until the lock is released.
// Only the statuses given are accepted.
func lockUnsent(ctx context.Context, q *db.Queries, brandID, intentID int64, statuses ...string) (db.LockIntentRow, error) {
	in, err := q.LockIntent(ctx, db.LockIntentParams{ID: intentID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return in, access.ErrNotVisible
	} else if err != nil {
		return in, err
	}
	switch {
	case slices.Contains([]string{"held", "failed", "cancelled"}, in.Status):
		return in, ErrScheduleEnded
	case !slices.Contains(statuses, in.Status):
		return in, ErrSendStarted
	case in.Status == "upload_ready": // its one attempt handed the package to a person, not to a channel
		return in, nil
	}
	if _, err := q.GetLatestAttempt(ctx, db.GetLatestAttemptParams{IntentID: intentID, BrandID: brandID}); err == nil {
		return in, ErrSendStarted
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return in, err
	}
	return in, nil
}

// Reschedule moves a scheduled intent to another time, under the checks of Schedule, and queues the job of the new time. The job of
// the old time stays queued and does nothing when it runs (Args.Reschedules).
func (s *Service) Reschedule(ctx context.Context, actor access.Actor, brandID, intentID int64, input ScheduleInput) (Intent, error) {
	at, local, err := input.at(s.now())
	if err != nil {
		return Intent{}, err
	}
	rc, err := s.river()
	if err != nil {
		return Intent{}, err
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorizeScheduling(ctx, q, actor, brandID); err != nil {
			return err
		}
		in, err := lockUnsent(ctx, q, brandID, intentID, "scheduled")
		if err != nil {
			return err
		}
		if _, err := s.checkSchedule(ctx, q, brandID, in.PackageVersionID, at); err != nil {
			return err
		}
		zone := strings.TrimSpace(input.TimeZone)
		moves, err := q.RescheduleIntent(ctx, db.RescheduleIntentParams{ID: intentID, BrandID: brandID, LocalTime: pgtype.Timestamp{Time: local, Valid: true}, TimeZone: zone, ScheduledAt: timestamptz(at), Now: timestamptz(s.now())})
		if err != nil {
			return err
		}
		if _, err := rc.InsertTx(ctx, tx, Args{IntentID: intentID, Reschedules: moves}, &river.InsertOpts{ScheduledAt: at}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "publication_intent.rescheduled", Brand: brandID, SubjectType: "publication_intent", SubjectID: intentID,
			Metadata: map[string]string{"from": in.ScheduledAt.Time.UTC().Format(time.RFC3339), "local_time": input.LocalTime, "time_zone": zone, "scheduled_at": at.Format(time.RFC3339)}})
	})
	if err != nil {
		return Intent{}, err
	}
	return s.oneIntent(ctx, brandID, intentID)
}

// Cancel ends an intent before anything is sent; its package version can then be scheduled again. An upload-ready package can be
// cancelled too, for the platform has posted nothing. The queued job finds the intent cancelled and does nothing.
func (s *Service) Cancel(ctx context.Context, actor access.Actor, brandID, intentID int64) (Intent, error) {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorizeScheduling(ctx, q, actor, brandID); err != nil {
			return err
		}
		in, err := lockUnsent(ctx, q, brandID, intentID, "scheduled", "upload_ready")
		if err != nil {
			return err
		}
		if err := Transition(ctx, q, db.TransitionIntentParams{ID: intentID, BrandID: brandID, ToStatus: "cancelled", FromStatuses: []string{in.Status}, Now: timestamptz(s.now())}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "publication_intent.cancelled", Brand: brandID, SubjectType: "publication_intent", SubjectID: intentID,
			Metadata: map[string]string{"status": in.Status, "scheduled_at": in.ScheduledAt.Time.UTC().Format(time.RFC3339)}})
	})
	if err != nil {
		return Intent{}, err
	}
	return s.oneIntent(ctx, brandID, intentID)
}

// deliverable says whether the account of a package version can be sent to: an Instagram account connected through the API with a
// token still valid, or a manual TikTok account, whose package is handed over upload-ready.
func (s *Service) deliverable(c db.GetVersionPublishContextRow) bool {
	return c.Channel == "instagram" && c.Mode == "api" && c.TokenExpiresAt.Valid && c.TokenExpiresAt.Time.After(s.now()) || c.Channel == "tiktok" && c.Mode == "manual"
}

// autoSchedule is Auto Publication (ADR-0012). Called in the transaction that gives a package version its final passed state
// (a submit under a mandate that waives Approval, or the decision that completes Approval), with the Brand locked, it makes the
// Publication Intent a Publisher would have made, to be sent now, and queues the same River job. It does nothing when the mandate
// in force has Auto Publication off, when Approval is still owed, or when the version has an automatic or live intent already. An
// account that cannot be sent to gets no intent, only an audit event, so a Publisher schedules it once the account is connected.
func (s *Service) autoSchedule(ctx context.Context, tx pgx.Tx, q *db.Queries, actorID, brandID, packageID, versionID int64) error {
	inForce, err := mandate.InForce(ctx, q, brandID)
	if err != nil || !inForce.AutoPublication {
		return err
	}
	c, err := q.GetVersionPublishContext(ctx, db.GetVersionPublishContextParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return err
	}
	if c.VideoPurgeState != "available" || c.VersionStatus != "submitted" || c.ApprovalRequired && (c.Revised || !c.Approved) {
		return nil
	}
	if !s.deliverable(c) {
		return audit.Record(ctx, q, audit.Event{Actor: actorID, Action: "publication_intent.auto_skipped", Brand: brandID, SubjectType: "publication_package", SubjectID: packageID,
			Metadata: map[string]string{"version": itoa(int64(c.Version)), "account_id": itoa(c.AccountID), "reason": ReasonAccount}})
	}
	rc, err := s.river()
	if err != nil {
		return err
	}
	at := s.now().UTC()
	id, err := q.InsertAutomaticIntent(ctx, db.InsertAutomaticIntentParams{BrandID: brandID, PackageID: packageID, PackageVersionID: versionID, AccountID: c.AccountID,
		LocalTime: pgtype.Timestamp{Time: at, Valid: true}, TimeZone: "UTC", ScheduledAt: timestamptz(at), CreatedBy: actorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := rc.InsertTx(ctx, tx, Args{IntentID: id}, &river.InsertOpts{ScheduledAt: at}); err != nil {
		return err
	}
	return audit.Record(ctx, q, audit.Event{Actor: actorID, Action: "publication_intent.scheduled", Brand: brandID, SubjectType: "publication_intent", SubjectID: id,
		Metadata: map[string]string{"package_id": itoa(packageID), "version": itoa(int64(c.Version)), "account_id": itoa(c.AccountID), "automatic": "true", "scheduled_at": at.Format(time.RFC3339)}})
}

func (s *Service) oneIntent(ctx context.Context, brandID, id int64) (Intent, error) {
	list, err := s.intents(ctx, db.New(s.Pool), brandID, id)
	if err != nil {
		return Intent{}, err
	}
	if len(list) == 0 {
		return Intent{}, access.ErrNotVisible
	}
	return list[0], nil
}

// intents reads the Brand's intents, or one of them, with their holds, tasks and attempts.
func (s *Service) intents(ctx context.Context, q *db.Queries, brandID, id int64) ([]Intent, error) {
	rows, err := q.ListIntents(ctx, db.ListIntentsParams{BrandID: brandID, IntentID: pgtype.Int8{Int64: id, Valid: id != 0}})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	holds, err := q.ListHolds(ctx, db.ListHoldsParams{BrandID: brandID, IntentIds: ids})
	if err != nil {
		return nil, err
	}
	tasks, err := q.ListTakedownTasks(ctx, db.ListTakedownTasksParams{BrandID: brandID, IntentIds: ids})
	if err != nil {
		return nil, err
	}
	attempts, err := q.ListAttempts(ctx, db.ListAttemptsParams{BrandID: brandID, IntentIds: ids})
	if err != nil {
		return nil, err
	}
	proofs, err := q.ListManualProofs(ctx, db.ListManualProofsParams{BrandID: brandID, IntentIds: ids})
	if err != nil {
		return nil, err
	}
	out := make([]Intent, len(rows))
	for i, r := range rows {
		out[i] = Intent{ListIntentsRow: r, OperationID: operationID(r.ID), Holds: []Hold{}, Takedowns: []Takedown{}, Attempts: []Attempt{}}
		for _, h := range holds {
			if h.IntentID == r.ID {
				out[i].Holds = append(out[i].Holds, Hold{Reason: h.Reason, CreatedAt: h.CreatedAt.Time})
			}
		}
		for _, t := range tasks {
			if t.IntentID == r.ID {
				task := Takedown{ID: t.ID, Reasons: t.Reasons, ExternalPostID: t.ExternalPostID, Status: t.Status, CreatedAt: t.CreatedAt.Time}
				if t.CompletedAt.Valid {
					task.CompletedAt = &t.CompletedAt.Time
				}
				out[i].Takedowns = append(out[i].Takedowns, task)
			}
		}
		for _, m := range proofs {
			if m.IntentID == r.ID {
				out[i].ManualProof = &ManualProof{PostLink: m.PostLink, PostedAt: m.PostedAt.Time, RecordedAt: m.RecordedAt.Time}
			}
		}
		for _, a := range attempts {
			if a.IntentID == r.ID {
				at := Attempt{Number: int(a.Attempt), OperationID: a.OperationID, Outcome: a.Outcome.String, StartedAt: a.StartedAt.Time}
				if a.FinishedAt.Valid {
					at.FinishedAt = &a.FinishedAt.Time
				}
				out[i].Attempts = append(out[i].Attempts, at)
			}
		}
	}
	return out, nil
}

// ListIntents lists the Brand's Publication Intents to anyone who may see its packages.
func (s *Service) ListIntents(ctx context.Context, actor access.Actor, brandID int64) (Intents, error) {
	q := db.New(s.Pool)
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return Intents{}, err
	}
	if err := access.AuthorizeBrand(brand.HeldRoles, access.ReadPublication); err != nil {
		return Intents{}, err
	}
	list, err := s.intents(ctx, q, brandID, 0)
	if err != nil {
		return Intents{}, err
	}
	in, err := mandate.InForce(ctx, q, brandID)
	return Intents{Brand: brand, CanSchedule: access.AuthorizeScheduling(brand.HeldRoles, in.SelectsPublisher(actor.UserID)) == nil, AutoPublication: in.AutoPublication, Intents: list}, err
}

// Retry asks the publish worker to settle an uncertain or failed intent: it first asks the channel whether the post exists and
// adopts it if so; only when the channel holds nothing does it send again, with the same operation ID, after revalidating.
func (s *Service) Retry(ctx context.Context, actor access.Actor, brandID, intentID int64) (Intent, error) {
	rc, err := s.river()
	if err != nil {
		return Intent{}, err
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorizeScheduling(ctx, q, actor, brandID); err != nil {
			return err
		}
		in, err := q.LockIntent(ctx, db.LockIntentParams{ID: intentID, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		if !slices.Contains([]string{"uncertain", "failed"}, in.Status) {
			return ErrNotRetryable
		}
		if _, err := rc.InsertTx(ctx, tx, Args{IntentID: intentID, Retry: true, Reschedules: in.Reschedules}, nil); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "publication_intent.retry_requested", Brand: brandID, SubjectType: "publication_intent", SubjectID: intentID,
			Metadata: map[string]string{"status": in.Status}})
	})
	if err != nil {
		return Intent{}, err
	}
	return s.oneIntent(ctx, brandID, intentID)
}

// CompleteTakedown records that a person took the material of an open Takedown Task down. The platform removes nothing itself.
func (s *Service) CompleteTakedown(ctx context.Context, actor access.Actor, brandID, taskID int64) (Intent, error) {
	var intentID int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorizeScheduling(ctx, q, actor, brandID); err != nil {
			return err
		}
		if _, err := q.GetTakedownTask(ctx, db.GetTakedownTaskParams{ID: taskID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		done, err := q.CompleteTakedownTask(ctx, db.CompleteTakedownTaskParams{ID: taskID, BrandID: brandID, CompletedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}, Now: timestamptz(s.now())})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotRetryable
		} else if err != nil {
			return err
		}
		intentID = done.IntentID
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "takedown_task.completed", Brand: brandID, SubjectType: "takedown_task", SubjectID: taskID,
			Metadata: map[string]string{"intent_id": itoa(intentID)}})
	})
	if err != nil {
		return Intent{}, err
	}
	return s.oneIntent(ctx, brandID, intentID)
}

// openTakedownTask opens the Takedown Task of a live intent and audits it (actorID 0: the system). ErrTakedownExists when it has one already.
func openTakedownTask(ctx context.Context, q *db.Queries, in db.LockIntentRow, reasons []string, actorID int64) (int64, error) {
	post := in.ExternalPostID.String
	if post == "" {
		post = in.ExternalRef.String
	}
	id, err := q.InsertTakedownTask(ctx, db.InsertTakedownTaskParams{BrandID: in.BrandID, IntentID: in.ID, Reasons: reasons, ExternalPostID: post})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrTakedownExists
	} else if err != nil {
		return 0, err
	}
	if err := notification.Tell(ctx, q, notification.Handoff{Kind: notification.TakedownTask, BrandID: in.BrandID, ActorID: actorID, IntentID: in.ID}); err != nil {
		return 0, err
	}
	return id, audit.Record(ctx, q, audit.Event{Actor: actorID, Action: "takedown_task.created", Brand: in.BrandID, SubjectType: "takedown_task", SubjectID: id,
		Metadata: map[string]string{"intent_id": itoa(in.ID), "reasons": join(reasons)}})
}

// OpenPurgeTakedownTask opens a Takedown Task for a Post whose media is being Purged, at the request of an Agency Admin (ADR-0007). The
// Publisher takes the post down on the channel; the platform never does. It is the same task the sweep opens, with the reason media_purged.
func (s *Service) OpenPurgeTakedownTask(ctx context.Context, actor access.Actor, brandID, intentID int64) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		brand, err := brandAccess(ctx, q, actor, brandID)
		if err != nil {
			return err
		}
		if err := access.AuthorizePurge(actor, brand.HeldRoles); err != nil {
			return err
		}
		in, err := q.LockIntent(ctx, db.LockIntentParams{ID: intentID, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		if in.Status != "published" {
			return ErrNotLive
		}
		id, err = openTakedownTask(ctx, q, in, []string{purge.ReasonPurged}, actor.UserID)
		return err
	})
	return id, err
}

// musicLicensed reports whether the licence of the music in a Video Version covers at. The track's stored period decides, and
// the manifest's only when the track is gone. A video whose manifest names no music (an external one too) has none to cover.
func musicLicensed(ctx context.Context, q *db.Queries, brandID int64, manifest []byte, at time.Time) (bool, error) {
	var m struct {
		Music *struct {
			TrackID               int64
			ValidFrom, ValidUntil time.Time
		}
	}
	if err := json.Unmarshal(manifest, &m); err != nil || m.Music == nil {
		return err == nil, err
	}
	from, until := m.Music.ValidFrom, m.Music.ValidUntil
	track, err := q.GetMusicTrackPeriod(ctx, db.GetMusicTrackPeriodParams{ID: m.Music.TrackID, BrandID: brandID})
	if err == nil {
		from, until = track.ValidFrom.Time, track.ValidUntil.Time
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	return !at.Before(from) && at.Before(until), nil
}

// revalidate says why a package version must not go out, or stay out, at the given time: an empty list means every dependency
// still holds. It re-reads the Approval, the Final Video QC result, the Approved Claims the video says and the Usage Grants of
// the Agency Character and Voice it shows, the licence of its music, and, for a send, the account. It runs as the system: no person is authorized.
func (s *Service) revalidate(ctx context.Context, q *db.Queries, brandID, versionID int64, at time.Time, forSend bool) (reasons []string, c db.GetVersionPublishContextRow, err error) {
	if c, err = q.GetVersionPublishContext(ctx, db.GetVersionPublishContextParams{VersionID: versionID, BrandID: brandID}); err != nil {
		return nil, c, err
	}
	if c.VersionStatus != "submitted" || c.ApprovalRequired && (c.Revised || !c.Approved) {
		reasons = append(reasons, ReasonApproval)
	}
	if !c.FinalQcResult.Valid || c.FinalQcResult.String != "PASS" {
		reasons = append(reasons, ReasonQC)
	}
	pairs, err := q.ListPublishedClaims(ctx, db.ListPublishedClaimsParams{VersionID: versionID, BrandID: brandID, StoryboardVersionID: c.StoryboardVersionID})
	if err != nil {
		return nil, c, err
	}
	for _, p := range pairs {
		v, err := s.Rights.ClaimValidityAt(ctx, q, brandID, p.ClaimID, p.SkuID.Int64, at)
		if err != nil {
			return nil, c, err
		}
		if !v.Valid {
			reasons = append(reasons, ReasonClaim)
			break
		}
	}
	lapsed, err := q.CountLapsedAgencyGrants(ctx, db.CountLapsedAgencyGrantsParams{StoryboardVersionID: c.StoryboardVersionID, BrandID: brandID, Now: timestamptz(at)})
	if err != nil {
		return nil, c, err
	}
	if lapsed > 0 {
		reasons = append(reasons, ReasonUsageGrant)
	}
	if ok, err := musicLicensed(ctx, q, brandID, c.VideoManifest, at); err != nil {
		return nil, c, err
	} else if !ok {
		reasons = append(reasons, ReasonMusic)
	}
	if forSend && c.Mode == "api" && (!c.TokenExpiresAt.Valid || !c.TokenExpiresAt.Time.After(at)) { // a manual account has no token
		reasons = append(reasons, ReasonAccount)
	}
	return reasons, c, nil
}
