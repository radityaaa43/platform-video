package api_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Ticket #35: with Auto Publication on in the Brand Mandate (ADR 0012), a Publication Package that reaches its final passed state
// gets a Publication Intent without a Publisher, through the same path a Publisher's schedule takes. Everything is driven through
// the HTTP API and the publish worker.

// autoMandate records the next mandate version: Approval required or waived, ANY or ALL over the first two Brand Approvers, and
// Auto Publication on or off. It selects no Publisher: Auto Publication needs none.
func (f *publishFixture) autoMandate(required bool, policy string, auto bool) {
	f.e.t.Helper()
	cur, st := f.manager.mandate(f.brandID)
	if st != http.StatusOK {
		f.e.t.Fatalf("mandate: status %d", st)
	}
	body := defaultMandate(cur.Version.Version)
	body.ApprovalAndQCRequired, body.ApprovalPolicy, body.AutoPublication = required, policy, auto
	body.BrandApproverIDs = []int64{f.e.userID(f.emails[0]), f.e.userID(f.emails[1])}
	if _, st := f.manager.putMandate(f.brandID, body); st != http.StatusOK {
		f.e.t.Fatalf("change mandate: status %d, %s", st, f.manager.body)
	}
}

// allIntents lists the Brand's Publication Intents.
func (f *publishFixture) allIntents() []intentJSON {
	f.e.t.Helper()
	list, _, st := f.manager.intents(f.brandID)
	if st != http.StatusOK {
		f.e.t.Fatalf("intents: status %d, %s", st, f.manager.body)
	}
	return list
}

// tiktokSubmitted is the Variant's package for the manual TikTok account, written and submitted by the Editor.
func (f *publishFixture) tiktokSubmitted(v versionJSON) packageJSON {
	f.e.t.Helper()
	for _, c := range f.other.mustPackages(f, v) {
		if c.Account.ID != f.tiktok.ID {
			continue
		}
		if _, st := f.other.editPackage(f.brandID, c.ID, edit("Serum lembap. "+claimText, []int64{f.claimID}, 1500)); st != http.StatusOK {
			f.e.t.Fatalf("edit: status %d, %s", st, f.other.body)
		}
		got, st := f.other.submitPackage(f.brandID, c.ID)
		if st != http.StatusOK {
			f.e.t.Fatalf("submit: status %d, %s", st, f.other.body)
		}
		return got
	}
	f.e.t.Fatalf("no TikTok package for version %d", v.ID)
	return packageJSON{}
}

func TestAutoPublicationSchedulesAnApprovedPackageWithoutAPublisherAndTheWorkerSendsIt(t *testing.T) {
	f := newPublishFixture(t)
	f.autoMandate(true, "any", true)
	v := f.vs[0]
	f.submitted(v)
	tt := f.tiktokSubmitted(v)
	p := f.apiPackage(v)

	// A submitted package that waits for Approval has no intent yet.
	if got := f.allIntents(); len(got) != 0 {
		t.Fatalf("intents before any Approval: %+v", got)
	}
	if _, st := f.approvers[0].decide(f.brandID, p.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve: status %d, %s", st, f.approvers[0].body)
	}
	told(t, "scheduled by Auto Publication", "package_to_schedule", 0, map[string]*browser{"Account Manager": f.manager, "Publisher": f.publisher})
	if _, st := f.approvers[0].decide(f.brandID, tt.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve TikTok: status %d, %s", st, f.approvers[0].body)
	}

	got := f.allIntents()
	if len(got) != 2 {
		t.Fatalf("%d intents after Approval, want one per package: %s", len(got), f.manager.body)
	}
	byChannel := map[string]intentJSON{}
	for _, i := range got {
		if !i.Automatic || i.Status != "scheduled" {
			t.Errorf("automatic intent: %+v", i)
		}
		byChannel[i.Account.Channel] = i
	}
	if n := f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'publication_intent' AND queue = 'publish'`); n != 2 {
		t.Errorf("%d publish jobs queued, want 2", n)
	}
	if acts := f.e.auditActions(f.brandID, "publication_intent.scheduled"); len(acts) != 2 {
		t.Errorf("scheduling is audited: %v", acts)
	}

	// The worker sends Instagram through the adapter and leaves TikTok upload-ready for the Publisher.
	f.startWorker()
	ig2 := f.waitFor(byChannel["instagram"].ID, "published")
	tk := f.waitFor(byChannel["tiktok"].ID, "upload_ready")
	if f.reels.Total() != 1 || ig2.ExternalPostID == "" || tk.ExternalPostID != "" {
		t.Errorf("instagram %+v, tiktok %+v, %d Instagram posts", ig2, tk, f.reels.Total())
	}
	f.stays(tk.ID, "upload_ready")

	// The packages list says Auto Publication is on, for the package step's note.
	list, st := f.other.packages(f.brandID, v.ID)
	if st != http.StatusOK || !list.AutoPublication {
		t.Errorf("packages: status %d, autoPublication %v", st, list.AutoPublication)
	}
}

func TestAutoPublicationOffSchedulesNothingWithoutAPublisher(t *testing.T) {
	f := newPublishFixture(t)
	f.autoMandate(true, "any", false)
	f.selectPublishers("publisher@mitra.test")
	p := f.approved(f.vs[0])
	if got := f.allIntents(); len(got) != 0 {
		t.Fatalf("intents with Auto Publication off: %+v", got)
	}
	if list, st := f.other.packages(f.brandID, f.vs[0].ID); st != http.StatusOK || list.AutoPublication {
		t.Errorf("packages: status %d, autoPublication %v", st, list.AutoPublication)
	}
	i, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T10:00", "Asia/Jakarta")
	if st != http.StatusCreated || i.Automatic {
		t.Errorf("a Publisher still schedules by hand: status %d, %+v", st, i)
	}
}

func TestAutoPublicationWaitsForEveryApproverUnderPolicyAll(t *testing.T) {
	f := newPublishFixture(t)
	f.autoMandate(true, "all", true)
	p := f.submitted(f.vs[0])
	if _, st := f.approvers[0].decide(f.brandID, p.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve: status %d", st)
	}
	if got := f.allIntents(); len(got) != 0 {
		t.Fatalf("one of two approvals scheduled: %+v", got)
	}
	if _, st := f.approvers[1].decide(f.brandID, p.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve: status %d", st)
	}
	if got := f.allIntents(); len(got) != 1 || !got[0].Automatic {
		t.Fatalf("intents after both approvals: %+v", got)
	}
	// A later decision completes nothing, so it adds nothing.
	f.approvers[2].decide(f.brandID, p.ID, "approved", "")
	if got := f.allIntents(); len(got) != 1 {
		t.Fatalf("a late decision made %d intents", len(got))
	}
}

func TestAutoPublicationWithApprovalWaivedSubmitsAndSchedulesWithoutAnyone(t *testing.T) {
	f := newPublishFixture(t)
	f.autoMandate(false, "any", true)
	f.passVariant(f.vs[0])

	// Nobody pressed "Ajukan": both packages are submitted, each with its automatic intent.
	list, st := f.other.packages(f.brandID, f.vs[0].ID)
	if st != http.StatusOK || !list.AutoSubmit || len(list.Packages) == 0 {
		t.Fatalf("packages: status %d, autoSubmit %v, %d packages", st, list.AutoSubmit, len(list.Packages))
	}
	for _, p := range list.Packages {
		if p.Status != "submitted" || p.Version != 1 || p.Caption == "" || p.Approval == nil || p.Approval.State != "not_required" {
			t.Errorf("package %d: status %q, version %d, caption %q, approval %+v", p.ID, p.Status, p.Version, p.Caption, p.Approval)
		}
	}
	got := f.allIntents() // the account that cannot be sent to gets none (ADR 0012)
	if len(got) != 2 || !got[0].Automatic || !got[1].Automatic || got[0].Status != "scheduled" || got[1].Status != "scheduled" {
		t.Fatalf("intents: %+v", got)
	}
	n := len(list.Packages)
	// The submit is audited once per package, as the platform's own act.
	if a := f.e.auditActions(f.brandID, "publication_package.submitted"); len(a) != n {
		t.Errorf("the automatic submit is audited once per package: %v", a)
	}
	var automatic int
	if err := f.e.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE brand_id = $1 AND action = 'publication_package.submitted' AND metadata->>'automatic' = 'true'`, f.brandID).Scan(&automatic); err != nil || automatic != n {
		t.Errorf("the audit marks the submit automatic: %d of %d, %v", automatic, n, err)
	}
	// Asking for a caption draft again fires the draft step twice; the package stays submitted once.
	if _, st := f.other.draftCaption(f.brandID, list.Packages[0].ID); st != http.StatusConflict {
		t.Errorf("a second draft of a submitted package: status %d", st)
	}
	if a := f.e.auditActions(f.brandID, "publication_package.submitted"); len(a) != n {
		t.Errorf("still submitted once: %v", a)
	}
	f.startWorker()
	for _, i := range got {
		if i.PackageID == f.apiPackage(f.vs[0]).ID {
			f.waitFor(i.ID, "published")
		}
	}
}

func TestAutoSubmitNeedsApprovalWaivedAndAutoPublicationBoth(t *testing.T) {
	for name, c := range map[string]struct{ required, auto bool }{"approval required": {true, true}, "auto publication off": {false, false}} {
		t.Run(name, func(t *testing.T) {
			f := newPublishFixture(t)
			f.autoMandate(c.required, "any", c.auto)
			f.passVariant(f.vs[0])
			list, st := f.other.packages(f.brandID, f.vs[0].ID)
			if st != http.StatusOK || list.AutoSubmit {
				t.Fatalf("packages: status %d, autoSubmit %v", st, list.AutoSubmit)
			}
			for _, p := range list.Packages {
				if p.Status != "draft" {
					t.Errorf("package %d is %q: the Editor submits", p.ID, p.Status)
				}
			}
			if got := f.allIntents(); len(got) != 0 {
				t.Errorf("intents: %+v", got)
			}
		})
	}
}

func TestAutoPublicationRevalidatesBeforeSendingAndHoldsLikeAManualIntent(t *testing.T) {
	f := newPublishFixture(t)
	f.autoMandate(true, "any", true)
	f.approved(f.vs[0])
	got := f.allIntents()
	if len(got) != 1 {
		t.Fatalf("intents: %+v", got)
	}
	if _, st := f.manager.revokeClaim(f.brandID, f.claimID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	f.startWorker()
	held := f.waitFor(got[0].ID, "held")
	if r := strings.Join(held.reasons(), ","); r != "claim_revoked" || f.reels.Total() != 0 {
		t.Errorf("hold reasons %q, %d posts sent", r, f.reels.Total())
	}
	// A held intent is not replaced by another automatic one: a person decides what happens next.
	time.Sleep(200 * time.Millisecond)
	if all := f.allIntents(); len(all) != 1 {
		t.Errorf("%d intents after a hold, want 1", len(all))
	}
}

func TestAutoPublicationNeverMakesASecondAutomaticIntentForAVersion(t *testing.T) {
	f := newPublishFixture(t)
	f.autoMandate(true, "any", true)
	f.approved(f.vs[0])
	got := f.allIntents()
	if len(got) != 1 {
		t.Fatalf("intents: %+v", got)
	}
	// Whatever fires the trigger again, the database holds one automatic intent per package version, live or not.
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE publication_intents SET status = 'held' WHERE id = $1`, got[0].ID); err != nil {
		t.Fatal(err)
	}
	_, err := f.e.pool.Exec(t.Context(), `INSERT INTO publication_intents (brand_id, package_id, package_version_id, account_id, local_time, time_zone, scheduled_at, created_by, automatic)
		SELECT brand_id, package_id, package_version_id, account_id, local_time, time_zone, scheduled_at, created_by, true FROM publication_intents WHERE id = $1`, got[0].ID)
	if err == nil {
		t.Fatal("a second automatic intent for the version was accepted")
	}
}

func TestAutoPublicationSkipsAnAccountItCannotSendToAndAuditsWhy(t *testing.T) {
	f := newPublishFixture(t)
	f.autoMandate(true, "any", true)
	f.passVariant(f.vs[0])
	var manual packageJSON
	for _, p := range f.other.mustPackages(f, f.vs[0]) {
		if p.Account.Channel == "instagram" && p.Account.Mode == "manual" {
			manual = p
		}
	}
	if manual.ID == 0 {
		t.Fatal("no package of the manual Instagram account")
	}
	f.other.editPackage(f.brandID, manual.ID, edit("Serum lembap. "+claimText, []int64{f.claimID}, 0))
	f.other.submitPackage(f.brandID, manual.ID)
	if _, st := f.approvers[0].decide(f.brandID, manual.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve: status %d", st)
	}
	if got := f.allIntents(); len(got) != 0 {
		t.Errorf("an account the adapter cannot send to got an intent: %+v", got)
	}
	if got := f.e.auditActions(f.brandID, "publication_intent.auto_skipped"); len(got) != 1 {
		t.Errorf("the skip is audited once: %v", got)
	}
	// A Publisher cannot schedule it either, until the account is connected.
	f.selectPublishers("publisher@mitra.test")
	if _, st := f.publisher.schedule(f.brandID, manual.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusConflict {
		t.Errorf("Publisher schedules a manual Instagram account: status %d, want 409", st)
	}
}
