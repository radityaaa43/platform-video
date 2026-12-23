package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/notification"
)

// Ticket #253: each handoff from one person to the next is told in the app, once per person, to those who act next. Everything is driven
// through the HTTP API and the workers over real PostgreSQL.

type noticeJSON struct {
	Kind           string `json:"kind"`
	BrandID        int64  `json:"brandId"`
	CampaignID     int64  `json:"campaignId"`
	AdID           int64  `json:"adId"`
	VariantID      int64  `json:"variantId"`
	ShotID         int64  `json:"shotId"`
	ShotPosition   int    `json:"shotPosition"`
	VideoVersionID int64  `json:"videoVersionId"`
	VideoVersion   int    `json:"videoVersion"`
	PackageID      int64  `json:"packageId"`
	IntentID       int64  `json:"intentId"`
	Channel        string `json:"channel"`
	AccountHandle  string `json:"accountHandle"`
}

// notices are the person's notifications of one kind, newest first.
func (b *browser) notices(kind string) (got []noticeJSON) {
	b.e.t.Helper()
	var in struct {
		Notifications []noticeJSON `json:"notifications"`
	}
	if st := b.do("GET", "/api/v1/notifications", nil, &in); st != http.StatusOK {
		b.e.t.Fatalf("notifications: status %d, %s", st, b.body)
	}
	for _, n := range in.Notifications {
		if n.Kind != kind {
			continue
		}
		if n.BrandID == 0 || n.CampaignID == 0 || n.AdID == 0 || n.VariantID == 0 {
			b.e.t.Errorf("%s does not say where it is: %+v", kind, n)
		}
		got = append(got, n)
	}
	return got
}

// told checks that each person has the given number of notifications of the kind.
func told(t *testing.T, step, kind string, want int, people map[string]*browser) {
	t.Helper()
	for name, b := range people {
		if got := b.notices(kind); len(got) != want {
			t.Errorf("%s: %s has %d %s notifications, want %d: %+v", step, name, len(got), kind, want, got)
		}
	}
}

func TestAQCFailTellsTheEditorsOfTheBrandOnce(t *testing.T) {
	f := newQCFixture(t)
	second := f.e.joined(f.admin, f.brandID, "editor2@mitra.test", "editor")
	f.e.joined(f.admin, f.brandID, "editor3@mitra.test", "editor")
	f.e.exec(`UPDATE users SET disabled_at = now() WHERE email = $1`, "editor3@mitra.test")
	f.e.exec(`INSERT INTO brand_assignments (brand_id, user_id, role) VALUES ($1, $2, 'editor')`, f.brandID, f.e.userID(f.reviewer)) // the reviewer is an Editor too
	editors := map[string]*browser{"Editor": f.other, "second Editor": second}
	others := map[string]*browser{"the reviewer who failed it": f.qc, "Account Manager": f.manager, "Client Viewer": f.viewer}

	failed, passed := f.plain[0], f.plain[1]
	bad := passAll()
	bad["anatomy"] = "FAIL"
	if _, st := f.qc.reviewTake(f.brandID, passed.ID, passAll()); st != http.StatusCreated {
		t.Fatalf("PASS: status %d, %s", st, f.qc.body)
	}
	told(t, "after a PASS", "take_failed", 0, editors)
	if _, st := f.qc.reviewTake(f.brandID, failed.ID, bad); st != http.StatusCreated {
		t.Fatalf("FAIL: status %d, %s", st, f.qc.body)
	}
	if _, st := f.qc.reviewTake(f.brandID, failed.ID, bad); st != http.StatusConflict {
		t.Fatalf("the same FAIL again: status %d, want 409", st)
	}
	told(t, "after a FAIL", "take_failed", 1, editors)
	told(t, "after a FAIL", "take_failed", 0, others)
	if got := f.other.notices("take_failed"); len(got) == 1 && (got[0].ShotID != failed.ShotID || got[0].ShotPosition == 0) {
		t.Errorf("the notification points at %+v, want Shot %d", got[0], failed.ShotID)
	}
	if n := f.e.count(`SELECT count(*) FROM notifications WHERE user_id = $1`, f.e.userID("editor3@mitra.test")); n != 0 {
		t.Errorf("a disabled Editor has %d notifications", n)
	}
}

func TestAPackageTellsItsApproversThenTheEditorOrWhoeverMaySchedule(t *testing.T) {
	f := newPublishFixture(t) // the mandate selects approvers 0 and 1 (policy any) and this Publisher
	unselected := f.e.joined(f.admin, f.brandID, "publisher2@mitra.test", "publisher")
	selected := map[string]*browser{"approver 1": f.approvers[0], "approver 2": f.approvers[1]}
	schedulers := map[string]*browser{"Account Manager": f.manager, "Publisher": f.publisher}

	p := f.submitted(f.vs[0])
	told(t, "submitted", "package_to_decide", 1, selected)
	told(t, "submitted", "package_to_decide", 0, map[string]*browser{"an approver the mandate does not select": f.approvers[2], "Editor": f.other, "Client Viewer": f.viewer})
	if got := f.approvers[0].notices("package_to_decide"); len(got) == 1 && (got[0].PackageID != p.ID || got[0].Channel != "instagram" || got[0].AccountHandle == "") {
		t.Errorf("the notification points at %+v, want package %d", got[0], p.ID)
	}
	if strings.Contains(f.approvers[0].body, "@mitra.test") {
		t.Errorf("a Brand Approver reads a staff email: %s", f.approvers[0].body)
	}

	if _, st := f.approvers[0].decide(f.brandID, p.ID, "revision_requested", "Ganti cover"); st != http.StatusCreated {
		t.Fatalf("revision: status %d, %s", st, f.approvers[0].body)
	}
	told(t, "revision requested", "revision_requested", 1, map[string]*browser{"Editor": f.other})
	told(t, "revision requested", "revision_requested", 0, schedulers)
	told(t, "revision requested", "package_to_schedule", 0, schedulers)

	// The next version is a new event for the approvers; its approval is one for the people who may schedule it.
	if _, st := f.other.editPackage(f.brandID, p.ID, edit("Serum baru. "+claimText, []int64{f.claimID}, 0)); st != http.StatusCreated {
		t.Fatalf("edit: status %d, %s", st, f.other.body)
	}
	if _, st := f.other.submitPackage(f.brandID, p.ID); st != http.StatusOK {
		t.Fatalf("submit: status %d, %s", st, f.other.body)
	}
	told(t, "submitted again", "package_to_decide", 2, selected)
	for _, a := range f.approvers[:2] { // the second approval of policy any completes nothing, so it tells nobody again
		if _, st := a.decide(f.brandID, p.ID, "approved", ""); st != http.StatusCreated {
			t.Fatalf("approve: status %d, %s", st, a.body)
		}
		told(t, "approved", "package_to_schedule", 1, schedulers)
	}
	told(t, "approved", "package_to_schedule", 0, map[string]*browser{"a Publisher the mandate does not select": unselected, "Editor": f.other, "approver": f.approvers[0]})
	if got := f.publisher.notices("package_to_schedule"); len(got) == 1 && got[0].PackageID != p.ID {
		t.Errorf("the notification points at %+v, want package %d", got[0], p.ID)
	}
}

func TestAnUploadReadyPackageAndItsHoldTellWhoeverMayScheduleOnce(t *testing.T) {
	f := newPublishFixture(t)
	unselected := f.e.joined(f.admin, f.brandID, "publisher2@mitra.test", "publisher")
	schedulers := map[string]*browser{"Account Manager": f.manager, "Publisher": f.publisher}
	others := map[string]*browser{"a Publisher the mandate does not select": unselected, "Editor": f.other, "approver": f.approvers[0]}
	i := f.tiktokScheduled(f.vs[0])
	f.startWorker()
	f.waitFor(i.ID, "upload_ready")
	if err := notification.Tell(t.Context(), db.New(f.e.pool), notification.Handoff{Kind: notification.ManualUpload, BrandID: f.brandID, IntentID: i.ID}); err != nil { // a job that runs again
		t.Fatal(err)
	}
	told(t, "due", "manual_upload", 1, schedulers)
	told(t, "due", "manual_upload", 0, others)

	if _, st := f.manager.revokeClaim(f.brandID, f.claimID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	f.waitFor(i.ID, "held")
	told(t, "held", "publication_hold", 1, schedulers)
	told(t, "held", "publication_hold", 0, others)
	if got := f.publisher.notices("publication_hold"); len(got) == 1 && (got[0].IntentID != i.ID || got[0].PackageID == 0 || got[0].Channel != "tiktok") {
		t.Errorf("the notification points at %+v, want intent %d", got[0], i.ID)
	}
}

func TestATakedownTaskTellsWhoeverMaySchedule(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	f.startWorker()
	f.waitFor(i.ID, "published")
	if _, st := f.manager.revokeClaim(f.brandID, f.claimID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	if err := f.worker.SweepLive(t.Context(), 0); err != nil { // the timer's sweep finds the same Post again
		t.Fatal(err)
	}
	told(t, "rights lost", "takedown_task", 1, map[string]*browser{"Account Manager": f.manager, "Publisher": f.publisher})
	told(t, "rights lost", "takedown_task", 0, map[string]*browser{"Editor": f.other, "approver": f.approvers[0]})
	if got := f.publisher.notices("takedown_task"); len(got) == 1 && got[0].IntentID != i.ID {
		t.Errorf("the notification points at %+v, want intent %d", got[0], i.ID)
	}
}

func TestAPurgeThatHoldsAScheduledPackageTellsWhoeverMaySchedule(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0])
	vv := f.video(f.other, f.vs[0].ID).Video.Versions[0]
	if st := f.admin.purgeVideoVersion(f.brandID, vv.ID, "Video Version 1"); st != http.StatusOK {
		t.Fatalf("purge: status %d, %s", st, f.admin.body)
	}
	told(t, "purged", "publication_hold", 1, map[string]*browser{"Account Manager": f.manager, "Publisher": f.publisher})
	if got := f.publisher.notices("publication_hold"); !slices.ContainsFunc(got, func(n noticeJSON) bool { return n.IntentID == i.ID }) {
		t.Errorf("the notifications point at %+v, want intent %d", got, i.ID)
	}
}
