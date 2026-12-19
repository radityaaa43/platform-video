package api_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/purge"
)

// Ticket #170: a published Video Version's file is Purged within 7 days of its first Post going live. Studio computes the Purge Deadline on
// read, refuses a schedule after it, reminds every Agency Admin on day 5 and when it has passed, and keeps the overdue Purge in the work
// queue. Everything is driven through the HTTP API over real PostgreSQL; the sweep is called directly with a fixed clock.

// firstLive is when the TikTok Post was recorded as posted: before the Instagram Post of the same Video Version goes live (10:00Z).
var firstLive = time.Date(2026, 12, 14, 8, 45, 0, 0, time.UTC)

// postedManually publishes the Variant's TikTok package through a manual upload proof (the first Post of its Video Version) and returns the
// Video Version.
func (f *publishFixture) postedManually(v versionJSON) videoVersionJSON {
	f.e.t.Helper()
	i := f.tiktokScheduled(v)
	f.clock.set(sendTime)
	f.startWorker()
	f.waitFor(i.ID, "upload_ready")
	if _, st := f.publisher.recordProof(f.brandID, i.ID, tiktokLink, postedAt); st != http.StatusOK && st != http.StatusCreated {
		f.e.t.Fatalf("proof: status %d, %s", st, f.publisher.body)
	}
	return f.video(f.other, v.ID).Video.Versions[0]
}

func (f *publishFixture) sweep(now time.Time) {
	f.e.t.Helper()
	if err := (&purge.Service{Pool: f.e.pool}).SweepDeadlines(context.Background(), now); err != nil {
		f.e.t.Fatal(err)
	}
}

func (f *publishFixture) reminders(who *browser) (stages []string, unread int) {
	f.e.t.Helper()
	in := who.notifications()
	for _, n := range in.Notifications {
		if n.Kind == "purge_deadline" {
			stages = append(stages, n.Stage)
		}
	}
	return stages, in.Unread
}

func TestThePurgeDeadlineIsSevenDaysAfterTheFirstPostAndALaterScheduleIsRefused(t *testing.T) {
	f := newPublishFixture(t)
	vv := f.postedManually(f.vs[0])
	other := f.video(f.other, f.vs[1].ID)
	if len(other.Video.Versions) > 0 && other.Video.Versions[0].PurgeDeadline != "" {
		t.Errorf("a Video Version with no live Post has a deadline: %q", other.Video.Versions[0].PurgeDeadline)
	}
	if want := firstLive.Add(7 * 24 * time.Hour).Format(time.RFC3339); vv.PurgeDeadline != want {
		t.Fatalf("Purge Deadline %q, want %q (7 days after the first Post, %s)", vv.PurgeDeadline, want, f.admin.body)
	}

	// The Instagram package of the same Video Version, approved; the first Post of the Video Version is the TikTok one.
	var ig packageJSON
	for _, p := range f.other.mustPackages(f, f.vs[0]) {
		if p.Account.ID == f.account.ID {
			ig = p
		}
	}
	if _, st := f.other.editPackage(f.brandID, ig.ID, edit("Serum lembap. "+claimText, []int64{f.claimID}, 0)); st != http.StatusOK {
		t.Fatalf("edit: status %d, %s", st, f.other.body)
	}
	if _, st := f.other.submitPackage(f.brandID, ig.ID); st != http.StatusOK {
		t.Fatalf("submit: status %d, %s", st, f.other.body)
	}
	if _, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve: status %d, %s", st, f.approvers[0].body)
	}
	// 16:00 in Jakarta is 09:00Z, after the deadline (21 December 08:45Z); 15:00 (08:00Z) is before it.
	if _, st := f.publisher.schedule(f.brandID, ig.ID, "2026-12-21T16:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "after_purge_deadline") {
		t.Fatalf("schedule after the deadline: status %d, %s", st, f.publisher.body)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_intents WHERE status = 'scheduled'`); n != 0 {
		t.Errorf("%d intents are scheduled after a refused schedule", n)
	}
	if i, st := f.publisher.schedule(f.brandID, ig.ID, "2026-12-21T15:00", "Asia/Jakarta"); st != http.StatusCreated {
		t.Fatalf("schedule before the deadline: status %d, %+v, %s", st, i, f.publisher.body)
	}
}

func TestTheSweepRemindsEveryAgencyAdminOncePerStageAndTheOverduePurgeStaysInTheWorkQueue(t *testing.T) {
	f := newPublishFixture(t)
	vv := f.postedManually(f.vs[0])
	admins := f.e.count(`SELECT count(*) FROM users WHERE agency_role = 'agency_admin' AND disabled_at IS NULL`)
	day5, deadline := firstLive.Add(5*24*time.Hour), firstLive.Add(7*24*time.Hour)

	f.sweep(day5.Add(-time.Minute))
	if stages, _ := f.reminders(f.admin); len(stages) != 0 {
		t.Fatalf("reminded before day 5: %v", stages)
	}

	f.sweep(day5)
	f.sweep(day5.Add(time.Hour)) // a second run tells nobody twice
	if stages, unread := f.reminders(f.admin); len(stages) != 1 || stages[0] != "day_5" || unread != 1 {
		t.Fatalf("on day 5: stages %v, unread %d", stages, unread)
	}
	if n := f.e.count(`SELECT count(*) FROM notifications WHERE kind = 'purge_deadline'`); n != admins {
		t.Errorf("%d reminders for %d Agency Admins", n, admins)
	}
	if stages, _ := f.reminders(f.manager); len(stages) != 0 {
		t.Errorf("an Account Manager was reminded: %v", stages)
	}
	if got, _ := ofKind(f.admin.workQueue(), "purge_overdue"); len(got) != 0 {
		t.Errorf("a Video Version before its deadline is in the work queue: %+v", got)
	}

	f.sweep(deadline)
	f.sweep(deadline)
	if stages, unread := f.reminders(f.admin); len(stages) != 2 || stages[0] != "overdue" || stages[1] != "day_5" || unread != 2 {
		t.Fatalf("past the deadline: stages %v, unread %d", stages, unread)
	}
	// Reading the reminders does not take the Video Version out of the work queue; only the Purge does.
	for _, n := range f.admin.notifications().Notifications {
		if st := f.admin.do("POST", fmt.Sprintf("/api/v1/notifications/%d/read", n.ID), nil, nil); st != http.StatusNoContent {
			t.Fatalf("read: status %d", st)
		}
	}
	queue, _ := ofKind(f.admin.workQueue(), "purge_overdue")
	if len(queue) != 1 || queue[0].VideoVersionID != vv.ID || queue[0].VideoVersion != vv.Version || queue[0].BrandID != f.brandID || queue[0].VariantID == 0 {
		t.Fatalf("work queue: %+v, want the one overdue Video Version %d (%s)", queue, vv.ID, f.admin.body)
	}
	if got, _ := ofKind(f.manager.workQueue(), "purge_overdue"); len(got) != 0 {
		t.Errorf("an Account Manager has the overdue Purge in their work queue: %+v", got)
	}
	if got, _ := ofKind(f.admin.workQueue(), "notification"); len(got) != 0 {
		t.Errorf("a Purge reminder shows as a generation-limit notice: %+v", got)
	}

	p, st := f.admin.previewPurge(f.brandID, vv.ID)
	if st != http.StatusOK {
		t.Fatalf("preview: status %d, %s", st, f.admin.body)
	}
	if st := f.admin.purgeVideoVersion(f.brandID, vv.ID, p.Name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}
	if got, _ := ofKind(f.admin.workQueue(), "purge_overdue"); len(got) != 0 {
		t.Errorf("a Purged Video Version is still in the work queue: %+v", got)
	}
}

func TestNoReminderIsSentForAVideoVersionThatIsAlreadyPurged(t *testing.T) {
	f := newPublishFixture(t)
	vv := f.postedManually(f.vs[0])
	p, st := f.admin.previewPurge(f.brandID, vv.ID)
	if st != http.StatusOK {
		t.Fatalf("preview: status %d, %s", st, f.admin.body)
	}
	if st := f.admin.purgeVideoVersion(f.brandID, vv.ID, p.Name); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}
	f.sweep(firstLive.Add(5 * 24 * time.Hour))
	f.sweep(firstLive.Add(8 * 24 * time.Hour))
	if n := f.e.count(`SELECT count(*) FROM notifications WHERE kind = 'purge_deadline'`); n != 0 {
		t.Errorf("%d reminders for a Purged Video Version", n)
	}
	if got, _ := ofKind(f.admin.workQueue(), "purge_overdue"); len(got) != 0 {
		t.Errorf("a Purged Video Version is in the work queue: %+v", got)
	}
}

func TestThePublishWorkerRunsTheSweepOnItsOwn(t *testing.T) {
	f := newPublishFixture(t)
	f.postedManually(f.vs[0]) // the worker runs on the fixture's clock
	f.clock.set(firstLive.Add(5 * 24 * time.Hour))
	f.until("the day 5 reminder", func() bool {
		stages, _ := f.reminders(f.admin)
		return len(stages) == 1
	})
}
