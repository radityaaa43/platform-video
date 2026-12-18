package api_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/instagram"
	"github.com/radityaaa43/platform-video/internal/publication"
	"github.com/radityaaa43/platform-video/internal/rights"
)

// Ticket #149 (spec #145): the daily Instagram Insights sync through a fake adapter, with the publisher's clock injected. A Post is
// synced once per calendar day (a Jakarta day) for 30 days after publication; a failure is recorded, not retried the same day, and
// synced the next day. Everything runs against real PostgreSQL; no Meta call is made.

// The Post's day and the Jakarta days after it. sendTime is 17:00 in Jakarta, so every added 24 hours is the next Jakarta day.
var day2 = sendTime.Add(24 * time.Hour)

// withInsights is a fixture whose publish worker also syncs Insights through a fake adapter.
func withInsights(t *testing.T) *publishFixture {
	t.Helper()
	f := newPublishFixture(t)
	f.insights = &instagram.FakeInsights{}
	return f
}

// until polls for up to 20 seconds.
func (f *publishFixture) until(what string, ok func() bool) {
	f.e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			f.e.t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// settles gives the worker's sweeps (every 200 ms in tests) time to act, for an assertion that nothing more happens.
func settles() { time.Sleep(700 * time.Millisecond) }

type syncRun struct {
	Status, Error string
}

func (f *publishFixture) syncRuns(intentID int64) []syncRun {
	f.e.t.Helper()
	rows, err := f.e.pool.Query(f.e.t.Context(), `SELECT status, COALESCE(error, '') FROM metric_sync_runs WHERE intent_id = $1 ORDER BY run_date`, intentID)
	if err != nil {
		f.e.t.Fatal(err)
	}
	defer rows.Close()
	var out []syncRun
	for rows.Next() {
		var r syncRun
		if err := rows.Scan(&r.Status, &r.Error); err != nil {
			f.e.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func (f *publishFixture) reportPost(channel, from, to string) reportPostJSON {
	f.e.t.Helper()
	r, st := f.manager.report(f.brandID, from, to)
	if st != 200 {
		f.e.t.Fatalf("report: status %d, %s", st, f.manager.body)
	}
	p, ok := r.post(channel)
	if !ok {
		f.e.t.Fatalf("the report has no %s Post: %s", channel, f.manager.body)
	}
	return p
}

func TestAPostIsSyncedOncePerDayForThirtyDaysAfterPublication(t *testing.T) {
	f := withInsights(t)
	post := f.livePost()
	media := post.ExternalPostID

	f.until("the first sync", func() bool { return f.insights.Calls(media) == 1 })
	settles() // many sweeps ran the same day
	f.clock.set(sendTime.Add(time.Hour))
	settles()
	if n := f.insights.Calls(media); n != 1 {
		t.Fatalf("a Post is synced once per day: %d reads on day 1, want 1", n)
	}
	if got := f.snapshotValues(post.ID, "views"); len(got) != 1 || got[0] != 1200 {
		t.Errorf("one sync writes one api snapshot per metric: views %v", got)
	}

	f.clock.set(day2)
	f.until("the next day's sync", func() bool { return f.insights.Calls(media) == 2 })

	f.clock.set(sendTime.Add(29 * 24 * time.Hour))
	f.until("the sync of day 30 after publication", func() bool { return f.insights.Calls(media) == 3 })

	f.clock.set(sendTime.Add(30 * 24 * time.Hour))
	settles()
	if n := f.insights.Calls(media); n != 3 {
		t.Errorf("a Post published 30 days ago is not synced: %d reads, want 3", n)
	}
}

func TestAFailedSyncIsRecordedWithoutTheTokenNotRetriedTheSameDayAndSyncedTheNextDay(t *testing.T) {
	f := withInsights(t)
	f.insights.Fail(1)
	post := f.livePost()
	media := post.ExternalPostID

	f.until("the failed run", func() bool { return len(f.syncRuns(post.ID)) == 1 && f.syncRuns(post.ID)[0].Status == "failed" })
	settles()
	if n := f.insights.Calls(media); n != 1 {
		t.Fatalf("a failure is not retried the same day: %d reads, want 1", n)
	}
	run := f.syncRuns(post.ID)[0]
	if run.Error != "instagram: insights request failed for token [redacted]" {
		t.Errorf("the error is kept without the token: %q", run.Error)
	}
	if n := f.snapshotCount(post.ID); n != 0 {
		t.Errorf("a failed sync writes no snapshot: %d rows", n)
	}
	if p := f.reportPost("instagram", day, day); p.LastSyncedAt != nil {
		t.Errorf("a Post that never synced has no last sync time: %v", *p.LastSyncedAt)
	}

	f.clock.set(day2)
	f.until("the next day's sync", func() bool { return f.insights.Calls(media) == 2 })
	f.until("the next day's run", func() bool { return len(f.syncRuns(post.ID)) == 2 && f.syncRuns(post.ID)[1].Status == "succeeded" })
	if got := f.syncRuns(post.ID); got[0].Status != "failed" || got[1].Status != "succeeded" {
		t.Errorf("runs: %+v, want failed then succeeded", got)
	}
}

func TestAFailingJobIsAttemptedOnceAndASecondInsertForTheSameDayIsDeduplicated(t *testing.T) {
	f := withInsights(t)
	f.insights.Fail(1)
	post := f.livePost()
	f.until("the failed run", func() bool { return len(f.syncRuns(post.ID)) == 1 && f.syncRuns(post.ID)[0].Status == "failed" })
	settles()

	var jobs, attempt int
	var state string
	if err := f.e.pool.QueryRow(f.e.t.Context(), `SELECT count(*), max(attempt), max(state::text) FROM river_job WHERE kind = 'insights_sync'`).Scan(&jobs, &attempt, &state); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 || attempt != 1 || state != "discarded" {
		t.Errorf("a failing job is attempted once and not rescheduled: %d jobs, %d attempts, state %q; want 1, 1, discarded", jobs, attempt, state)
	}

	res, err := f.worker.Client.Insert(t.Context(), publication.InsightsArgs{IntentID: post.ID, Day: "2026-12-14"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.UniqueSkippedAsDuplicate {
		t.Errorf("a second insert for the same Post and day is deduplicated, even after the first failed")
	}
	res, err = f.worker.Client.Insert(t.Context(), publication.InsightsArgs{IntentID: post.ID, Day: "2026-12-15"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.UniqueSkippedAsDuplicate {
		t.Errorf("the next day's job is not a duplicate")
	}
}

func TestTwoConcurrentSyncsOfAPostAndDayMakeOneRunAndOneSetOfSnapshots(t *testing.T) {
	f := newPublishFixture(t)
	post := f.livePost() // its worker has no adapter and syncs nothing
	insights := &instagram.FakeInsights{}
	svc := &publication.Service{Pool: f.e.pool, Rights: &rights.Service{Pool: f.e.pool, Now: f.clock.now}, TokenKey: testTokenKey, Now: f.clock.now}
	second, err := publication.NewPublisher(svc, f.reels, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	second.Insights = insights

	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if err := second.SyncInsights(context.Background(), publication.InsightsArgs{IntentID: post.ID, Day: "2026-12-14"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	if runs := f.syncRuns(post.ID); len(runs) != 1 || runs[0].Status != "succeeded" {
		t.Errorf("runs: %+v, want one succeeded", runs)
	}
	if n := insights.Total(); n != 1 {
		t.Errorf("Instagram was read %d times, want 1", n)
	}
	if n := f.snapshotCount(post.ID); n != 5 {
		t.Errorf("%d snapshots, want one per supported metric (5)", n)
	}
}

func TestASyncNeverWritesCompletionRateAndTheReportShowsEachSourceAndTheLastSyncTime(t *testing.T) {
	f := newPublishFixture(t)
	// This adapter returns a completion rate and no likes; the sync must keep the first out and cannot invent the second.
	f.insights = &instagram.FakeInsights{Default: []instagram.Insight{{Name: "views", Value: 500}, {Name: "completion_rate", Value: 99}}}
	post := f.livePost()
	if _, st := f.publisher.enterMetrics(f.brandID, post.ID, measured2, map[string]any{"completion_rate": 45.5, "views": 100}); st != 201 {
		t.Fatalf("enter: status %d, %s", st, f.publisher.body)
	}

	f.until("the report's last sync time", func() bool { return f.reportPost("instagram", day, day).LastSyncedAt != nil })
	p := f.reportPost("instagram", day, day)
	if *p.LastSyncedAt != "2026-12-14T10:00:00Z" {
		t.Errorf("last sync time %s, want 2026-12-14T10:00:00Z", *p.LastSyncedAt)
	}
	if r := p.metric("views").Reading; r == nil || r.Source != "api" || *r.Value != 500 {
		t.Errorf("views reads %+v, want the api reading 500 (measured after the manual 100)", r)
	}
	if r := p.metric("completion_rate").Reading; r == nil || r.Source != "manual" || *r.Value != 45.5 {
		t.Errorf("completion rate reads %+v, want the manual 45.5", r)
	}
	if r := p.metric("likes").Reading; r != nil {
		t.Errorf("the adapter returned no likes, so there is none: %+v", r)
	}
}

func TestATikTokPostIsNeverSynced(t *testing.T) {
	f := withInsights(t)
	ig, tt := f.bothLive()
	f.until("the Instagram sync", func() bool { return f.insights.Calls(ig.ExternalPostID) == 1 })
	settles()
	if n := f.insights.Total(); n != 1 {
		t.Errorf("%d reads, want only the Instagram Post's", n)
	}
	if runs := f.syncRuns(tt.ID); len(runs) != 0 {
		t.Errorf("a TikTok Post has no sync run: %+v", runs)
	}
}
