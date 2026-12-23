package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/instagram"
	"github.com/radityaaa43/platform-video/internal/publication"
	"github.com/radityaaa43/platform-video/internal/rights"
)

// Ticket #33: a Publisher schedules an approved package, and a publish worker, apart from the render worker, revalidates and sends
// it through the Instagram adapter (instagram.FakeReels here). Everything is driven through the HTTP API and the worker's River
// queue; the worker's clock is the test's own, so "just before sending" can be any moment.

type workerClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *workerClock) now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *workerClock) set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

type intentJSON struct {
	ID                int64      `json:"id"`
	PackageID         int64      `json:"packageId"`
	PackageVersionID  int64      `json:"packageVersionId"`
	Version           int        `json:"version"`
	LocalTime         string     `json:"localTime"`
	TimeZone          string     `json:"timeZone"`
	ScheduledAt       string     `json:"scheduledAt"`
	Status            string     `json:"status"`
	PublicationStatus string     `json:"publicationStatus"`
	OperationID       string     `json:"operationId"`
	ExternalPostID    string     `json:"externalPostId"`
	PublishedAt       string     `json:"publishedAt"`
	ManualProof       *proofJSON `json:"manualProof"`
	Automatic         bool       `json:"automatic"`
	Account           struct {
		ID      int64  `json:"id"`
		Channel string `json:"channel"`
	} `json:"account"`
	Holds []struct {
		Reason string `json:"reason"`
	} `json:"holds"`
	Takedowns []struct {
		ID             int64    `json:"id"`
		Reasons        []string `json:"reasons"`
		ExternalPostID string   `json:"externalPostId"`
		Status         string   `json:"status"`
	} `json:"takedownTasks"`
	Attempts []struct {
		Number      int    `json:"number"`
		OperationID string `json:"operationId"`
		Outcome     string `json:"outcome"`
	} `json:"attempts"`
}

func (i intentJSON) reasons() []string {
	out := []string{}
	for _, h := range i.Holds {
		out = append(out, h.Reason)
	}
	slices.Sort(out)
	return out
}

func (i intentJSON) outcomes() []string {
	out := []string{}
	for _, a := range i.Attempts {
		out = append(out, a.Outcome)
	}
	return out
}

func (b *browser) schedule(brandID, packageID int64, localTime, zone string) (intentJSON, int) {
	b.e.t.Helper()
	var i intentJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d/intents", brandID, packageID), map[string]any{"localTime": localTime, "timeZone": zone}, &i)
	return i, st
}

func (b *browser) intents(brandID int64) ([]intentJSON, bool, int) {
	b.e.t.Helper()
	var out struct {
		CanSchedule bool         `json:"canSchedule"`
		Intents     []intentJSON `json:"intents"`
	}
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/publication-intents", brandID), nil, &out)
	return out.Intents, out.CanSchedule, st
}

func (b *browser) retryIntent(brandID, intentID int64) (intentJSON, int) {
	b.e.t.Helper()
	var i intentJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/publication-intents/%d/retries", brandID, intentID), nil, &i)
	return i, st
}

func (b *browser) completeTakedown(brandID, taskID int64) (intentJSON, int) {
	b.e.t.Helper()
	var i intentJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/takedown-tasks/%d/completions", brandID, taskID), nil, &i)
	return i, st
}

// publishFixture is the approval fixture with an Instagram account connected through the API (the fake authorization server), a
// Publisher, and a publish worker that is started by the test once the stage is set.
type publishFixture struct {
	*approvalFixture
	fake      *instagram.Fake
	reels     *instagram.FakeReels
	channel   publication.Channel     // what the worker sends through; nil: reels
	insights  *instagram.FakeInsights // nil: the worker syncs no Insights
	clock     *workerClock
	publisher *browser
	account   accountJSON // the connected Instagram account
	worker    *publication.Publisher
}

var sendTime = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC) // 17:00 in Jakarta, an hour after the API's clock

func newPublishFixture(t *testing.T) *publishFixture {
	t.Helper()
	fake := &instagram.Fake{Username: "Lumbung.Oat"}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	f := &publishFixture{fake: fake, reels: &instagram.FakeReels{}, clock: &workerClock{t: sendTime}}
	f.approvalFixture = newApprovalFixture(t, func(c *api.Config) {
		c.Instagram = fake.Client(srv.URL, nil)
		c.TokenKey = testTokenKey
	})
	f.publisher = f.e.joined(f.admin, f.brandID, "publisher@mitra.test", "publisher")
	if st, loc := f.manager.connect(f.brandID); st != http.StatusSeeOther || !strings.Contains(loc, "instagram=connected") {
		t.Fatalf("connect: status %d, Location %q", st, loc)
	}
	accounts, _ := f.manager.connectedAccounts(f.brandID)
	for _, a := range accounts {
		if a.Mode == "api" {
			f.account = a.accountJSON
		}
	}
	if f.account.ID == 0 {
		t.Fatalf("no connected account: %+v", accounts)
	}
	f.mandate(true, "any", 0, 1)
	f.selectPublishers("publisher@mitra.test")
	return f
}

// startWorker starts the publish worker over the fake channel, with the test's clock.
func (f *publishFixture) startWorker() {
	f.e.t.Helper()
	svc := &publication.Service{Pool: f.e.pool, Rights: &rights.Service{Pool: f.e.pool, Now: f.clock.now}, TokenKey: testTokenKey, Now: f.clock.now}
	if f.channel == nil {
		f.channel = f.reels
	}
	var err error
	if f.worker, err = publication.NewPublisher(svc, f.channel, 10*time.Millisecond); err != nil {
		f.e.t.Fatal(err)
	}
	if f.insights != nil {
		f.worker.Insights = f.insights
	}
	if err := f.worker.Start(context.Background()); err != nil {
		f.e.t.Fatal(err)
	}
	f.e.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = f.worker.Stop(ctx)
	})
}

// apiPackage is the Variant's package for the connected account.
func (f *publishFixture) apiPackage(v versionJSON) packageJSON {
	f.e.t.Helper()
	list, st := f.other.packages(f.brandID, v.ID)
	if st != http.StatusOK {
		f.e.t.Fatalf("packages: status %d", st)
	}
	for _, p := range list.Packages {
		if p.Account.ID == f.account.ID {
			return p
		}
	}
	f.e.t.Fatalf("no package of the connected account for version %d: %s", v.ID, f.other.body)
	return packageJSON{}
}

// submitted passes the Variant in Final Video QC, writes the connected account's caption citing the Approved Claim and submits it.
func (f *publishFixture) submitted(v versionJSON) packageJSON {
	f.e.t.Helper()
	f.passVariant(v)
	p := f.apiPackage(v)
	if _, st := f.other.editPackage(f.brandID, p.ID, edit("Serum lembap. "+claimText, []int64{f.claimID}, 0)); st != http.StatusOK {
		f.e.t.Fatalf("edit: status %d, %s", st, f.other.body)
	}
	got, st := f.other.submitPackage(f.brandID, p.ID)
	if st != http.StatusOK {
		f.e.t.Fatalf("submit: status %d, %s", st, f.other.body)
	}
	return got
}

// approved is submitted, then approved by the first Brand Approver.
func (f *publishFixture) approved(v versionJSON) packageJSON {
	f.e.t.Helper()
	p := f.submitted(v)
	if _, st := f.approvers[0].decide(f.brandID, p.ID, "approved", ""); st != http.StatusCreated {
		f.e.t.Fatalf("approve: status %d, %s", st, f.approvers[0].body)
	}
	return p
}

// scheduled is approved, then scheduled by the Publisher at sendTime (17:00 in Jakarta).
func (f *publishFixture) scheduled(v versionJSON) intentJSON {
	f.e.t.Helper()
	p := f.approved(v)
	i, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-14T17:00", "Asia/Jakarta")
	if st != http.StatusCreated {
		f.e.t.Fatalf("schedule: status %d, %s", st, f.publisher.body)
	}
	return i
}

func (f *publishFixture) intent(id int64) intentJSON {
	f.e.t.Helper()
	list, _, st := f.manager.intents(f.brandID)
	if st != http.StatusOK {
		f.e.t.Fatalf("intents: status %d, %s", st, f.manager.body)
	}
	for _, i := range list {
		if i.ID == id {
			return i
		}
	}
	f.e.t.Fatalf("intent %d is not listed: %s", id, f.manager.body)
	return intentJSON{}
}

// waitFor polls until the intent has one of the statuses.
func (f *publishFixture) waitFor(id int64, statuses ...string) intentJSON {
	f.e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if i := f.intent(id); slices.Contains(statuses, i.Status) {
			return i
		} else if time.Now().After(deadline) {
			f.e.t.Fatalf("intent %d is %s, wanted one of %v: %s", id, i.Status, statuses, f.manager.body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// stays asserts an intent keeps its status for a while: the worker has had time to act and did not.
func (f *publishFixture) stays(id int64, status string) {
	f.e.t.Helper()
	time.Sleep(400 * time.Millisecond)
	if i := f.intent(id); i.Status != status {
		f.e.t.Fatalf("intent %d is %s, want it to stay %s", id, i.Status, status)
	}
}

func TestPublisherSchedulesAnApprovedPackageAtALocalTimeStoredWithUTC(t *testing.T) {
	f := newPublishFixture(t)
	v := f.vs[0]
	f.passVariant(v)
	p := f.apiPackage(v)

	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "package_not_submitted") {
		t.Fatalf("a draft: status %d, %s", st, f.publisher.body)
	}
	f.other.editPackage(f.brandID, p.ID, edit("Serum lembap. "+claimText, []int64{f.claimID}, 0))
	f.other.submitPackage(f.brandID, p.ID)
	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "package_not_approved") {
		t.Fatalf("a package that waits for Approval: status %d, %s", st, f.publisher.body)
	}
	if _, st := f.approvers[0].decide(f.brandID, p.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve: status %d", st)
	}

	// An Editor, who changes packages, does not schedule them; a Client Viewer sees no intents.
	if _, st := f.other.schedule(f.brandID, p.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusForbidden {
		t.Errorf("Editor schedules: status %d, want 403", st)
	}
	for name, c := range map[string]struct{ local, zone string }{
		"in the past": {"2026-12-14T08:59", "UTC"}, "not an IANA zone": {"2026-12-15T10:00", "Mars/Olympus"}, "no zone": {"2026-12-15T10:00", " "},
		"not a time": {"15/12/2026 10:00", "Asia/Jakarta"}, "an offset in place of a zone": {"2026-12-15T10:00", "+07:00"},
	} {
		if _, st := f.publisher.schedule(f.brandID, p.ID, c.local, c.zone); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}

	i, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T10:00", "Asia/Jakarta")
	if st != http.StatusCreated || i.Status != "scheduled" || i.LocalTime != "2026-12-15T10:00" || i.TimeZone != "Asia/Jakarta" || i.ScheduledAt != "2026-12-15T03:00:00Z" ||
		i.PackageID != p.ID || i.Account.ID != f.account.ID || i.Version != 1 || i.OperationID == "" {
		t.Fatalf("schedule: status %d, %+v, %s", st, i, f.publisher.body)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_intents WHERE id = $1 AND time_zone = 'Asia/Jakarta' AND local_time = '2026-12-15 10:00' AND scheduled_at = '2026-12-15 03:00+00' AND account_id = $2`, i.ID, f.account.ID); n != 1 {
		t.Errorf("the intent stores local time, zone and UTC: %d rows", n)
	}
	if n := f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'publication_intent' AND queue = 'publish' AND scheduled_at = '2026-12-15 03:00+00'`); n != 1 {
		t.Errorf("%d publish jobs queued for the scheduled instant, want 1", n)
	}
	if n := f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'publication_intent' AND queue <> 'publish'`); n != 0 {
		t.Errorf("a publish job is on the render worker's queue")
	}
	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-16T10:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "already_scheduled") {
		t.Errorf("a second live intent for the version: status %d, %s", st, f.publisher.body)
	}

	// Only an Instagram account connected through the API is published to.
	for _, other := range f.other.mustPackages(f, f.vs[0]) {
		if other.Account.ID != f.account.ID {
			if _, st := f.publisher.schedule(f.brandID, other.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusConflict {
				t.Errorf("the %s %s package: status %d, want 409", other.Account.Channel, other.Account.Handle, st)
			}
		}
	}

	list, can, st := f.publisher.intents(f.brandID)
	if st != http.StatusOK || !can || len(list) != 1 || list[0].ID != i.ID {
		t.Errorf("Publisher lists: status %d, can %v, %d intents", st, can, len(list))
	}
	if list, can, st := f.other.intents(f.brandID); st != http.StatusOK || can || len(list) != 1 {
		t.Errorf("Editor lists: status %d, can %v, %d intents", st, can, len(list))
	}
	if _, _, st := f.viewer.intents(f.brandID); st != http.StatusForbidden {
		t.Errorf("Client Viewer lists: status %d, want 403", st)
	}
	if got := f.e.auditActions(f.brandID, "publication_intent.scheduled"); len(got) != 1 {
		t.Errorf("scheduling is audited once: %v", got)
	}

	// A package that needs no Approval is scheduled without anyone deciding.
	f.mandate(false, "any")
	w := f.submitted(f.vs[1])
	if w.Approval == nil || w.Approval.State != "not_required" {
		t.Fatalf("the waived package: %+v", w.Approval)
	}
	if _, st := f.publisher.schedule(f.brandID, w.ID, "2026-12-15T11:00", "Asia/Jakarta"); st != http.StatusCreated {
		t.Errorf("a package that needs no Approval: status %d, %s", st, f.publisher.body)
	}
}

// mustPackages lists the Variant's packages as the Editor sees them.
func (b *browser) mustPackages(f *publishFixture, v versionJSON) []packageJSON {
	b.e.t.Helper()
	list, st := b.packages(f.brandID, v.ID)
	if st != http.StatusOK {
		b.e.t.Fatalf("packages: status %d", st)
	}
	return list.Packages
}

func TestPublishWorkerSendsAtTheScheduledTimeWithAnOperationIDAndRecordsEveryAttempt(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	f.clock.set(sendTime.Add(-time.Minute)) // a minute early
	f.reels.Processing(2)
	f.startWorker()

	f.stays(i.ID, "scheduled")
	if f.reels.Total() != 0 {
		t.Fatalf("a post was sent before its time")
	}
	f.clock.set(sendTime)
	got := f.waitFor(i.ID, "published")
	op := fmt.Sprintf("publication-intent-%d", i.ID)
	if got.OperationID != op || got.ExternalPostID != "reel-1" || f.reels.Posts(op) != 1 || f.reels.Total() != 1 {
		t.Fatalf("published: %+v, %d posts", got, f.reels.Total())
	}
	if len(got.Attempts) != 1 || got.Attempts[0].Outcome != "accepted" || got.Attempts[0].OperationID != op || len(got.Holds) != 0 {
		t.Errorf("attempts: %+v", got.Attempts)
	}
	for _, action := range []string{"publication_intent.scheduled", "publication_intent.send_started", "publication_intent.sent", "publication_intent.published"} {
		if got := f.e.auditActions(f.brandID, action); len(got) != 1 {
			t.Errorf("%s is audited once: %v", action, got)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'publication_intent'`); n != 1 {
		t.Errorf("%d publish jobs, want 1", n)
	}

	// Nothing the worker or the API wrote holds a token of the account.
	for _, token := range f.fake.Tokens() {
		for _, q := range []string{`SELECT count(*) FROM audit_events WHERE metadata::text LIKE '%' || $1 || '%'`, `SELECT count(*) FROM river_job WHERE args::text LIKE '%' || $1 || '%'`} {
			if n := f.e.count(q, token); n != 0 {
				t.Errorf("a token is in %q", q)
			}
		}
		if strings.Contains(f.manager.body, token) {
			t.Errorf("a token is in the intents answer")
		}
	}
}

// The caption is not part of the Video Version: editing it after approval makes the next package version, which needs its
// own Approval before anyone can schedule it, while the video (checksum and all) stays what was approved.
func TestACaptionEditedAfterApprovalIsANewVersionThatNeedsItsOwnApprovalBeforeItIsScheduled(t *testing.T) {
	f := newPublishFixture(t)
	p := f.approved(f.vs[0])
	checksum := func() string {
		var sum string
		if err := f.e.pool.QueryRow(t.Context(), `SELECT v.checksum FROM video_versions v JOIN publication_packages p ON p.video_version_id = v.id WHERE p.id = $1`, p.ID).Scan(&sum); err != nil {
			t.Fatal(err)
		}
		return sum
	}
	before := checksum()

	next, st := f.other.editPackage(f.brandID, p.ID, edit("Serum lembap seharian. "+claimText, []int64{f.claimID}, 0))
	if st != http.StatusCreated || next.Version != 2 || next.Status != "draft" || next.Approval != nil {
		t.Fatalf("caption edit after approval: status %d, %+v, %s", st, next, f.other.body)
	}
	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-14T17:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "package_not_submitted") {
		t.Errorf("schedule of the unsubmitted version 2: status %d, %s", st, f.publisher.body)
	}
	again, st := f.other.submitPackage(f.brandID, p.ID)
	if st != http.StatusOK || again.Version != 2 || again.Approval == nil || again.Approval.State != "pending" || len(again.Approval.Decisions) != 0 {
		t.Fatalf("submit of version 2: status %d, %+v, %s", st, again.Approval, f.other.body)
	}
	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-14T17:00", "Asia/Jakarta"); st != http.StatusConflict || !strings.Contains(f.publisher.body, "package_not_approved") {
		t.Errorf("schedule of version 2 that waits for Approval: status %d, %s", st, f.publisher.body)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_intents`); n != 0 {
		t.Errorf("%d Publication Intents after refused schedules", n)
	}
	if after := checksum(); after != before {
		t.Errorf("the Video Version's checksum changed with the caption: %s, was %s", after, before)
	}
}

func TestRevalidationBeforeSendingCreatesAPublicationHoldWithItsReason(t *testing.T) {
	png := pngFile(t, 300, 300, 21)
	cases := []struct {
		name   string
		want   []string
		change func(f *publishFixture, i intentJSON)
	}{
		{"a claim was revoked", []string{"claim_revoked"}, func(f *publishFixture, _ intentJSON) {
			if _, st := f.manager.revokeClaim(f.brandID, f.claimID); st != http.StatusOK {
				t.Fatalf("revoke: status %d", st)
			}
		}},
		{"a Brand Approver withdrew approval with a Revision Request", []string{"approval_withdrawn"}, func(f *publishFixture, i intentJSON) {
			if _, st := f.approvers[1].decide(f.brandID, i.PackageID, "revision_requested", "Ganti musik latar"); st != http.StatusCreated {
				t.Fatalf("revision: status %d, %s", st, f.approvers[1].body)
			}
		}},
		{"a critical QC failure exists", []string{"qc_failed"}, func(f *publishFixture, i intentJSON) {
			if n := f.e.exec(`UPDATE video_version_reviews SET result = 'FAIL' WHERE video_version_id = (SELECT video_version_id FROM publication_packages WHERE id = $1)`, i.PackageID); n != 1 {
				t.Fatalf("%d reviews failed", n)
			}
		}},
		{"a Usage Grant of the Agency Character expired", []string{"usage_grant_expired"}, func(f *publishFixture, _ intentJSON) {
			agency, _ := f.admin.createCharacterAt("/api/v1/agency/characters", "Maya", "", "maya.png", png)
			f.e.lockSQL(agency.ID)
			grant := grantBody("character", agency.ID)
			grant["validFrom"], grant["validUntil"] = "2026-12-01T00:00:00Z", "2026-12-14T09:30:00Z" // it ends before the send
			if _, st := f.manager.createGrant(f.brandID, grant); st != http.StatusCreated {
				t.Fatalf("grant: status %d, %s", st, f.manager.body)
			}
			if n := f.e.exec(`UPDATE ads SET character_version_id = $1 WHERE brand_id = $2`, agency.Versions[0].ID, f.brandID); n < 1 {
				t.Fatalf("no Ad pinned the Agency Character")
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newPublishFixture(t)
			i := f.scheduled(f.vs[0])
			c.change(f, i)
			f.startWorker()

			got := f.waitFor(i.ID, "held")
			if !slices.Equal(got.reasons(), c.want) {
				t.Errorf("hold reasons %v, want %v", got.reasons(), c.want)
			}
			if f.reels.Total() != 0 || len(got.Attempts) != 0 {
				t.Errorf("a held intent was sent: %d posts, %d attempts", f.reels.Total(), len(got.Attempts))
			}
			if a := f.e.auditActions(f.brandID, "publication_intent.held"); len(a) != 1 {
				t.Errorf("the hold is audited once: %v", a)
			}
			// A hold is not a dead end: with its cause gone the version can be scheduled again.
			if _, st := f.publisher.schedule(f.brandID, i.PackageID, "2026-12-16T10:00", "Asia/Jakarta"); st != http.StatusCreated && c.want[0] != "approval_withdrawn" {
				t.Errorf("a new intent after a hold: status %d, %s", st, f.publisher.body)
			}
		})
	}
}

// The Ad's Character is the Brand's own, but the Voice its Version pinned is the Agency's: the Usage Grant of that Voice
// is valid when the package is scheduled and over by the time the worker would send it.
func TestAnAgencyVoiceGrantThatExpiresBetweenSchedulingAndSendingHoldsTheIntentAndSendsNothing(t *testing.T) {
	f := newPublishFixture(t)
	voice, st := f.manager.createVoiceAt("/api/v1/agency/voices", "Suara Agency")
	if st != http.StatusCreated {
		t.Fatalf("Agency Voice: status %d, %s", st, f.manager.body)
	}
	var versionID int64
	if err := f.e.pool.QueryRow(t.Context(), `INSERT INTO voice_versions (voice_id, version, language, object_key, original_filename, content_type, size_bytes, sha256, created_by)
		SELECT id, 1, 'id', 'agency/voices/sample', 'sample.wav', 'audio/wave', 1, repeat('0', 64), created_by FROM voices WHERE id = $1 RETURNING id`, voice.ID).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	// The Brand's Character Version pins the Agency's Voice Version.
	if n := f.e.exec(`UPDATE character_checks SET voice_version_id = $1 WHERE check_key = 'voice_version' AND character_version_id IN (SELECT character_version_id FROM ads WHERE brand_id = $2)`, versionID, f.brandID); n != 1 {
		t.Fatalf("%d Character Versions pinned the Agency Voice", n)
	}
	grant := grantBody("voice", voice.ID)
	grant["validFrom"], grant["validUntil"] = "2026-12-01T00:00:00Z", "2026-12-14T09:30:00Z" // valid at 09:00 when scheduled, over at the 10:00 send
	if _, st := f.manager.createGrant(f.brandID, grant); st != http.StatusCreated {
		t.Fatalf("grant: status %d, %s", st, f.manager.body)
	}

	i := f.scheduled(f.vs[0]) // the grant still holds: nothing refuses the schedule
	f.startWorker()

	got := f.waitFor(i.ID, "held")
	if !slices.Equal(got.reasons(), []string{"usage_grant_expired"}) {
		t.Errorf("hold reasons %v, want [usage_grant_expired]", got.reasons())
	}
	f.stays(i.ID, "held")
	if f.reels.Total() != 0 || len(got.Attempts) != 0 {
		t.Errorf("a held intent was sent: %d posts, %d attempts", f.reels.Total(), len(got.Attempts))
	}
	if a := f.e.auditActions(f.brandID, "publication_intent.held"); len(a) != 1 {
		t.Errorf("the hold is audited once: %v", a)
	}
}

func TestAnUncertainSendIsReconciledWithTheChannelBeforeAnyRetryAndNeverPostsTwice(t *testing.T) {
	t.Run("the answer was lost and the channel holds the post", func(t *testing.T) {
		f := newPublishFixture(t)
		i := f.scheduled(f.vs[0])
		f.reels.LoseReplies(1)
		f.reels.StatusFails(2) // the first reconciliations cannot reach the channel either
		f.reels.Processing(2)  // the post it holds is not live yet when found: it is adopted as sent, then confirmed
		f.startWorker()

		got := f.waitFor(i.ID, "published")
		if f.reels.Total() != 1 || f.reels.Posts(got.OperationID) != 1 {
			t.Fatalf("%d posts, want exactly 1", f.reels.Total())
		}
		if len(got.Attempts) != 1 || got.Attempts[0].Outcome != "accepted" {
			t.Errorf("the one attempt is settled by reconciliation: %+v", got.Attempts)
		}
		if a := f.e.auditActions(f.brandID, "publication_intent.uncertain"); len(a) != 1 {
			t.Errorf("the doubt is audited: %v", a)
		}
		if a := f.e.auditActions(f.brandID, "publication_intent.reconciled"); len(a) != 1 {
			t.Errorf("the reconciliation is audited: %v", a)
		}
		if items := f.publisher.handoffs()["publication_uncertain"]; len(items) != 0 {
			t.Errorf("an adopted post stays in the work queue: %+v", items)
		}
	})

	t.Run("the send never reached the channel: a person decides, then it is sent once", func(t *testing.T) {
		f := newPublishFixture(t)
		i := f.scheduled(f.vs[0])
		f.reels.Drop(1)
		f.startWorker()

		got := f.waitFor(i.ID, "uncertain")
		f.stays(i.ID, "uncertain") // reconciled, found nothing, and did not send again by itself
		if f.reels.Total() != 0 || len(got.Attempts) != 1 || got.Attempts[0].Outcome != "unknown" {
			t.Fatalf("%d posts, attempts %+v", f.reels.Total(), got.Attempts)
		}
		if items := f.publisher.handoffs()["publication_uncertain"]; len(items) != 1 || items[0].IntentID != i.ID {
			t.Errorf("work queue while the result is unknown: %+v, want intent %d", items, i.ID)
		}
		if _, st := f.other.retryIntent(f.brandID, i.ID); st != http.StatusForbidden {
			t.Errorf("Editor retries: status %d, want 403", st)
		}
		if _, st := f.publisher.retryIntent(f.brandID, i.ID); st != http.StatusAccepted {
			t.Fatalf("retry: status %d, %s", st, f.publisher.body)
		}
		got = f.waitFor(i.ID, "published")
		if f.reels.Total() != 1 || f.reels.Posts(got.OperationID) != 1 || !slices.Equal(got.outcomes(), []string{"unknown", "accepted"}) {
			t.Errorf("%d posts, attempts %v", f.reels.Total(), got.outcomes())
		}
		if items := f.publisher.handoffs()["publication_uncertain"]; len(items) != 0 {
			t.Errorf("a post that was sent again stays in the work queue: %+v", items)
		}
		if _, st := f.publisher.retryIntent(f.brandID, i.ID); st != http.StatusConflict || !strings.Contains(f.publisher.body, "not_retryable") {
			t.Errorf("retry of a published intent: status %d, %s", st, f.publisher.body)
		}
	})

	t.Run("the channel refused the post: it failed, and a retry sends it once", func(t *testing.T) {
		f := newPublishFixture(t)
		i := f.scheduled(f.vs[0])
		f.reels.Refuse(1)
		f.startWorker()

		got := f.waitFor(i.ID, "failed")
		f.stays(i.ID, "failed")
		if f.reels.Total() != 0 || !slices.Equal(got.outcomes(), []string{"refused"}) {
			t.Fatalf("%d posts, attempts %v", f.reels.Total(), got.outcomes())
		}
		if _, st := f.publisher.retryIntent(f.brandID, i.ID); st != http.StatusAccepted {
			t.Fatalf("retry: status %d", st)
		}
		got = f.waitFor(i.ID, "published")
		if f.reels.Total() != 1 || !slices.Equal(got.outcomes(), []string{"refused", "accepted"}) || got.Attempts[1].OperationID != got.Attempts[0].OperationID {
			t.Errorf("%d posts, attempts %+v", f.reels.Total(), got.Attempts)
		}
	})
}

func TestARevokedClaimOrGrantOnLiveMaterialCreatesATakedownTaskAndNothingIsDeleted(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	f.startWorker()
	live := f.waitFor(i.ID, "published")
	if len(live.Takedowns) != 0 {
		t.Fatalf("a task before anything was lost: %+v", live.Takedowns)
	}

	if _, st := f.manager.revokeClaim(f.brandID, f.claimID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	got := f.intent(i.ID)
	if len(got.Takedowns) != 1 || got.Takedowns[0].Status != "open" || !slices.Equal(got.Takedowns[0].Reasons, []string{"claim_revoked"}) || got.Takedowns[0].ExternalPostID != live.ExternalPostID {
		t.Fatalf("the Takedown Task: %+v", got.Takedowns)
	}
	if got.Status != "published" || f.reels.Total() != 1 {
		t.Errorf("the platform leaves the post alone: status %s, %d posts", got.Status, f.reels.Total())
	}
	time.Sleep(300 * time.Millisecond) // the worker's own sweeps do not open a second task for it
	if got := f.intent(i.ID); len(got.Takedowns) != 1 {
		t.Errorf("%d tasks, want 1", len(got.Takedowns))
	}
	if a := f.e.auditActions(f.brandID, "takedown_task.created"); len(a) != 1 {
		t.Errorf("the task is audited: %v", a)
	}

	task := got.Takedowns[0].ID
	if _, st := f.other.completeTakedown(f.brandID, task); st != http.StatusForbidden {
		t.Errorf("Editor closes the task: status %d, want 403", st)
	}
	done, st := f.publisher.completeTakedown(f.brandID, task)
	if st != http.StatusOK || done.Takedowns[0].Status != "done" {
		t.Fatalf("complete: status %d, %+v", st, done.Takedowns)
	}
	if _, st := f.publisher.completeTakedown(f.brandID, task); st != http.StatusConflict {
		t.Errorf("a task closed twice: status %d, want 409", st)
	}
	if a := f.e.auditActions(f.brandID, "takedown_task.completed"); len(a) != 1 {
		t.Errorf("closing is audited: %v", a)
	}
}

func TestTheWorkerSweepOpensATakedownTaskForLiveMaterialWhoseClaimExpired(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	f.startWorker()
	f.waitFor(i.ID, "published")

	f.clock.set(time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)) // far past the end of the Approved Claim
	deadline := time.Now().Add(15 * time.Second)
	for {
		got := f.intent(i.ID)
		if len(got.Takedowns) == 1 {
			if got.Takedowns[0].Status != "open" || !slices.Contains(got.Takedowns[0].Reasons, "claim_revoked") || got.Status != "published" {
				t.Fatalf("the task: %+v, status %s", got.Takedowns, got.Status)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the sweep opened no task: %+v", got.Takedowns)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// exec runs a statement the test needs to stage a state the API cannot reach, and says how many rows it changed.
func (e *env) exec(query string, args ...any) int64 {
	e.t.Helper()
	tag, err := e.pool.Exec(e.t.Context(), query, args...)
	if err != nil {
		e.t.Fatal(err)
	}
	return tag.RowsAffected()
}

// Two workers (or a worker and a person's retry) that both read the intent as scheduled must not both move it on: the transition
// that finds the status already changed fails, so it can never go on to send.
func TestTwoTransitionsRacingOnOneIntentLetExactlyOneWin(t *testing.T) {
	f := newPublishFixture(t) // no worker is started: the intent stays scheduled
	i := f.scheduled(f.vs[0])
	ctx := context.Background()

	start, results := make(chan struct{}), make(chan error, 2)
	for _, to := range []string{"sent", "held"} {
		go func() {
			<-start
			results <- pgx.BeginFunc(ctx, f.e.pool, func(tx pgx.Tx) error {
				return publication.Transition(ctx, db.New(tx), db.TransitionIntentParams{ID: i.ID, BrandID: f.brandID, ToStatus: to, FromStatuses: []string{"scheduled"}, Now: pgtype.Timestamptz{Time: f.e.clock, Valid: true}})
			})
		}()
	}
	close(start)
	var won, stale int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			won++
		case errors.Is(err, publication.ErrStaleTransition):
			stale++
		default:
			t.Fatalf("transition: %v", err)
		}
	}
	if won != 1 || stale != 1 {
		t.Errorf("%d won and %d failed as stale, want exactly one of each", won, stale)
	}
}

func TestAnUncertainIntentMayBeLiveSoLosingRightsOpensItsTakedownTask(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	f.reels.Drop(1) // the send's answer is lost, and the channel holds nothing: a person has to decide
	f.startWorker()
	f.waitFor(i.ID, "uncertain")
	f.stays(i.ID, "uncertain")

	if _, st := f.manager.revokeClaim(f.brandID, f.claimID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	got := f.intent(i.ID)
	if got.Status != "uncertain" || len(got.Takedowns) != 1 || got.Takedowns[0].Status != "open" || !slices.Equal(got.Takedowns[0].Reasons, []string{"claim_revoked"}) {
		t.Fatalf("an uncertain intent that lost its claim: status %s, tasks %+v", got.Status, got.Takedowns)
	}
	if f.reels.Total() != 0 {
		t.Errorf("%d posts: nothing is sent or deleted by the sweep", f.reels.Total())
	}
	if work := f.publisher.handoffs(); len(work["takedown_task"]) != 1 || len(work["publication_uncertain"]) != 0 {
		t.Errorf("work queue: %+v, want the post once, as its Takedown Task", work)
	}
	if _, st := f.publisher.completeTakedown(f.brandID, got.Takedowns[0].ID); st != http.StatusOK {
		t.Fatalf("complete the Takedown Task: status %d", st)
	}
	if work := f.publisher.handoffs(); len(work["takedown_task"]) != 0 || len(work["publication_uncertain"]) != 0 {
		t.Errorf("work queue: %+v, want nothing that invites a retry of a post a person took down", work)
	}
}
