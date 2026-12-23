package api_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/instagram"
)

// Ticket #262: a schedule can be moved or cancelled until its post starts to be sent. Whoever gets the intent's row lock first,
// the person or the publish worker, decides; the other one finds nothing left to do.

func (b *browser) cancelIntent(brandID, intentID int64) (intentJSON, int) {
	b.e.t.Helper()
	var i intentJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/publication-intents/%d/cancellations", brandID, intentID), nil, &i)
	return i, st
}

func (b *browser) reschedule(brandID, intentID int64, localTime, zone string) (intentJSON, int) {
	b.e.t.Helper()
	var i intentJSON
	st := b.do("PUT", fmt.Sprintf("/api/v1/brands/%d/publication-intents/%d/schedule", brandID, intentID), map[string]any{"localTime": localTime, "timeZone": zone}, &i)
	return i, st
}

// refusesChanges asserts that the intent can be neither moved nor cancelled, for the reason given.
func (f *publishFixture) refusesChanges(id int64, code string) {
	f.e.t.Helper()
	if _, st := f.publisher.reschedule(f.brandID, id, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, code) {
		f.e.t.Errorf("reschedule: status %d, %s, want 409 %s", st, f.publisher.body, code)
	}
	if _, st := f.publisher.cancelIntent(f.brandID, id); st != http.StatusConflict || !strings.Contains(f.publisher.body, code) {
		f.e.t.Errorf("cancel: status %d, %s, want 409 %s", st, f.publisher.body, code)
	}
}

func TestACancelledScheduleIsNeverSentAndItsPackageCanBeScheduledAgain(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])

	if _, st := f.other.cancelIntent(f.brandID, i.ID); st != http.StatusForbidden {
		t.Errorf("an Editor cancels: status %d, want 403", st)
	}
	got, st := f.publisher.cancelIntent(f.brandID, i.ID)
	if st != http.StatusOK || got.Status != "cancelled" || got.PublicationStatus != "cancelled" {
		t.Fatalf("cancel: status %d, %+v, %s", st, got, f.publisher.body)
	}
	if n := f.e.auditActions(f.brandID, "publication_intent.cancelled"); len(n) != 1 {
		t.Errorf("cancelling is audited once: %v", n)
	}
	f.refusesChanges(i.ID, "schedule_ended")
	if p := f.apiPackage(f.vs[0]); p.PublicationStatus != "approved" {
		t.Errorf("the package is %s, want approved again", p.PublicationStatus)
	}
	if items := f.publisher.handoffs()["package_to_schedule"]; len(items) != 1 {
		t.Errorf("%d packages to schedule in the Publisher's queue, want 1", len(items))
	}

	f.startWorker()
	f.stays(i.ID, "cancelled")
	if f.reels.Total() != 0 {
		t.Fatal("a cancelled post was sent")
	}
	again, st := f.publisher.schedule(f.brandID, i.PackageID, "2026-12-14T17:00", "Asia/Jakarta")
	if st != http.StatusCreated || again.ID == i.ID {
		t.Fatalf("schedule again: status %d, %s", st, f.publisher.body)
	}
	f.waitFor(again.ID, "published")
	if f.intent(i.ID).Status != "cancelled" || f.reels.Total() != 1 {
		t.Errorf("%d posts, want the second schedule's only", f.reels.Total())
	}
}

func TestAMovedScheduleIsSentOnceAtItsNewTimeOnly(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0]) // 17:00 in Jakarta

	if _, st := f.other.reschedule(f.brandID, i.ID, "2026-12-14T19:00", "Asia/Jakarta"); st != http.StatusForbidden {
		t.Errorf("an Editor moves a schedule: status %d, want 403", st)
	}
	if _, st := f.publisher.reschedule(f.brandID, i.ID, "2026-12-14T15:59", "Asia/Jakarta"); st != http.StatusBadRequest {
		t.Errorf("into the past: status %d, want 400", st)
	}
	// A move passes the checks of a new schedule.
	f.e.exec(`UPDATE brand_account_connections SET token_expires_at = $2 WHERE account_id = $1`, f.account.ID, f.e.clock.Add(-time.Hour))
	if _, st := f.publisher.reschedule(f.brandID, i.ID, "2026-12-14T20:00", "Asia/Makassar"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "not_connected") {
		t.Errorf("an account whose token expired: status %d, %s", st, f.publisher.body)
	}
	f.e.exec(`UPDATE brand_account_connections SET token_expires_at = $2 WHERE account_id = $1`, f.account.ID, f.e.clock.Add(24*time.Hour))
	f.e.exec(`UPDATE package_approvals SET completes = false WHERE package_version_id = $1`, i.PackageVersionID)
	if _, st := f.publisher.reschedule(f.brandID, i.ID, "2026-12-14T20:00", "Asia/Makassar"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "package_not_approved") {
		t.Errorf("an Approval that no longer holds: status %d, %s", st, f.publisher.body)
	}
	f.e.exec(`UPDATE package_approvals SET completes = true WHERE package_version_id = $1`, i.PackageVersionID)
	if got := f.intent(i.ID); got.ScheduledAt != i.ScheduledAt {
		t.Errorf("a refused move changed the schedule: %+v", got)
	}

	got, st := f.publisher.reschedule(f.brandID, i.ID, "2026-12-14T20:00", "Asia/Makassar")
	if st != http.StatusOK || got.ID != i.ID || got.Status != "scheduled" || got.LocalTime != "2026-12-14T20:00" || got.TimeZone != "Asia/Makassar" || got.ScheduledAt != "2026-12-14T12:00:00Z" {
		t.Fatalf("reschedule: status %d, %+v, %s", st, got, f.publisher.body)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'publication_intent.rescheduled' AND subject_id = $1
		AND metadata->>'from' = '2026-12-14T10:00:00Z' AND metadata->>'scheduled_at' = '2026-12-14T12:00:00Z'`, i.ID); n != 1 {
		t.Errorf("%d audit events of the move with the old and the new time, want 1", n)
	}

	f.startWorker() // at the old time: the job of the old schedule ends, the new one waits
	f.waitForCount(1, `SELECT count(*) FROM river_job WHERE kind = 'publication_intent' AND state = 'completed'`)
	if f.reels.Total() != 0 {
		t.Fatal("a moved post was sent at its old time")
	}
	f.clock.set(sendTime.Add(2 * time.Hour))
	f.waitFor(i.ID, "published")
	if f.reels.Total() != 1 {
		t.Errorf("%d posts, want 1", f.reels.Total())
	}
	f.refusesChanges(i.ID, "send_started")
}

func TestAnUploadReadyPackageIsCancelledButNotMoved(t *testing.T) {
	f := newPublishFixture(t)
	i := f.tiktokScheduled(f.vs[0])
	f.startWorker()
	f.waitFor(i.ID, "upload_ready")
	if _, st := f.publisher.reschedule(f.brandID, i.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "send_started") {
		t.Errorf("move: status %d, %s", st, f.publisher.body)
	}
	if got, st := f.publisher.cancelIntent(f.brandID, i.ID); st != http.StatusOK || got.Status != "cancelled" {
		t.Fatalf("cancel: status %d, %s", st, f.publisher.body)
	}
	if _, st := f.publisher.recordProof(f.brandID, i.ID, tiktokLink, postedAt); st != http.StatusConflict {
		t.Errorf("proof for a cancelled package: status %d, want 409", st)
	}
}

// gatedReels is the fake channel with a send that waits, so a test acts while the post is on its way.
type gatedReels struct {
	*instagram.FakeReels
	started, release chan struct{}
}

func (g *gatedReels) Send(ctx context.Context, token string, in instagram.PublishRequest) (string, error) {
	g.started <- struct{}{}
	<-g.release
	return g.FakeReels.Send(ctx, token, in)
}

func TestAPostThatIsSendingOrUncertainRefusesTheChange(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	gate := &gatedReels{FakeReels: f.reels, started: make(chan struct{}, 1), release: make(chan struct{})}
	f.channel = gate
	f.reels.Drop(1)
	f.startWorker()
	<-gate.started
	f.refusesChanges(i.ID, "send_started") // the channel has the call and has not answered
	close(gate.release)
	f.waitFor(i.ID, "uncertain")
	f.refusesChanges(i.ID, "send_started")
	if _, st := f.publisher.retryIntent(f.brandID, i.ID); st != http.StatusAccepted {
		t.Fatalf("retry: status %d, %s", st, f.publisher.body)
	}
	f.waitFor(i.ID, "published")
	if f.reels.Total() != 1 {
		t.Errorf("%d posts, want 1", f.reels.Total())
	}
}

// race has a person and the publish worker reach for one due intent in the order given. The test holds the intent's row until both
// wait for it; PostgreSQL then serves them in that order, so the interleaving is chosen, not lucky. It returns the person's status.
func (f *publishFixture) race(id int64, person func() int, workerFirst bool) int {
	t := f.e.t
	t.Helper()
	tx, err := f.e.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck // released below; this is for a failed test
	if _, err := tx.Exec(t.Context(), `SELECT 1 FROM publication_intents WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	status := make(chan int, 1)
	steps := []func(){func() { go func() { status <- person() }() }, f.startWorker}
	if workerFirst {
		slices.Reverse(steps)
	}
	for n, step := range steps {
		step()
		f.waitForCount(n+1, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%name: LockIntent%'`)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	return <-status
}

func TestAChangeThatRacesWithThePublishWorkerNeverSendsTwiceNorSendsACancelledPost(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	cancel := func(id int64) func() int {
		return func() int { _, st := f.publisher.cancelIntent(f.brandID, id); return st }
	}

	if st := f.race(i.ID, cancel(i.ID), false); st != http.StatusOK {
		t.Fatalf("cancel before the worker: status %d, %s", st, f.publisher.body)
	}
	f.stays(i.ID, "cancelled")
	if f.reels.Total() != 0 {
		t.Fatal("a cancelled post was sent")
	}
	_ = f.worker.Stop(t.Context())

	i, st := f.publisher.schedule(f.brandID, i.PackageID, "2026-12-14T17:00", "Asia/Jakarta")
	if st != http.StatusCreated {
		t.Fatalf("schedule again: status %d, %s", st, f.publisher.body)
	}
	move := func() int {
		_, st := f.publisher.reschedule(f.brandID, i.ID, "2026-12-14T19:00", "Asia/Jakarta")
		return st
	}
	if st := f.race(i.ID, move, false); st != http.StatusOK {
		t.Fatalf("move before the worker: status %d, %s", st, f.publisher.body)
	}
	f.stays(i.ID, "scheduled")
	if f.reels.Total() != 0 {
		t.Fatal("a moved post was sent at its old time")
	}
	_ = f.worker.Stop(t.Context())

	f.clock.set(sendTime.Add(2 * time.Hour)) // the new time
	if st := f.race(i.ID, cancel(i.ID), true); st != http.StatusConflict || !strings.Contains(f.publisher.body, "send_started") {
		t.Errorf("cancel after the worker: status %d, %s, want 409 send_started", st, f.publisher.body)
	}
	f.waitFor(i.ID, "published")
	if f.reels.Total() != 1 {
		t.Errorf("%d posts, want 1", f.reels.Total())
	}
}

// waitForCount polls until the query counts n rows.
func (f *publishFixture) waitForCount(n int, query string) {
	f.e.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); f.e.count(query) != n; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.e.t.Fatalf("%d rows, want %d: %s", f.e.count(query), n, query)
		}
	}
}
