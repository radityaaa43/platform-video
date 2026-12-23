package api_test

import (
	"net/http"
	"testing"
)

// Ticket #261: the Brand Mandate's Publisher list decides which Publishers may publish; an Account Manager always may.

// selectPublishers records the next mandate version with exactly these Publishers, everything else as it is in force.
func (f *publishFixture) selectPublishers(emails ...string) {
	f.e.t.Helper()
	cur, st := f.manager.mandate(f.brandID)
	if st != http.StatusOK {
		f.e.t.Fatalf("mandate: status %d", st)
	}
	v := cur.Version
	body := mandateBody{BaseVersion: v.Version, ApprovalAndQCRequired: v.ApprovalAndQCRequired, ApprovalPolicy: v.ApprovalPolicy, SegregationOfDuties: v.SegregationOfDuties,
		AutoPublication: v.AutoPublication, GenerationLimit: v.GenerationLimit, BrandApproverIDs: []int64{}, PublisherIDs: []int64{}}
	for _, p := range v.BrandApprovers {
		body.BrandApproverIDs = append(body.BrandApproverIDs, p.ID)
	}
	for _, email := range emails {
		body.PublisherIDs = append(body.PublisherIDs, f.e.userID(email))
	}
	if _, st := f.manager.putMandate(f.brandID, body); st != http.StatusOK {
		f.e.t.Fatalf("change mandate: status %d, %s", st, f.manager.body)
	}
}

func TestOnlyAPublisherSelectedInTheMandateMayPublishButAnAccountManagerAlwaysMay(t *testing.T) {
	f := newPublishFixture(t)
	p := f.approved(f.vs[0])
	const missing = 999999999 // authorization comes before the lookup: 403 without the right, 404 with it

	check := func(name string, who *browser, allowed bool) {
		t.Helper()
		want := http.StatusForbidden
		if allowed {
			want = http.StatusNotFound
		}
		_, schedule := who.schedule(f.brandID, missing, "2026-12-15T10:00", "Asia/Jakarta")
		_, retry := who.retryIntent(f.brandID, missing)
		_, move := who.reschedule(f.brandID, missing, "2026-12-15T10:00", "Asia/Jakarta")
		_, cancel := who.cancelIntent(f.brandID, missing)
		_, takedown := who.completeTakedown(f.brandID, missing)
		_, proof := who.recordProof(f.brandID, missing, tiktokLink, postedAt)
		for action, st := range map[string]int{"schedule": schedule, "move": move, "cancel": cancel, "retry": retry, "close a Takedown Task": takedown, "record a proof": proof, "download the upload package": who.uploadPackage(f.brandID, missing)} {
			if st != want {
				t.Errorf("%s, %s: status %d, want %d", name, action, st, want)
			}
		}
		if _, can, st := who.intents(f.brandID); st != http.StatusOK || can != allowed {
			t.Errorf("%s: status %d, canSchedule %v, want %v", name, st, can, allowed)
		}
	}

	f.selectPublishers()
	check("a Publisher with an empty list", f.publisher, false)
	check("the Account Manager with an empty list", f.manager, true)
	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusForbidden {
		t.Errorf("an unselected Publisher schedules an approved package: status %d, want 403", st)
	}

	f.e.joined(f.admin, f.brandID, "publisher2@mitra.test", "publisher")
	f.selectPublishers("publisher2@mitra.test")
	check("a Publisher while another one is selected", f.publisher, false)

	// Being selected as Brand Approver is not being selected as Publisher.
	if st := f.admin.grant(f.brandID, f.emails[0], "publisher"); st != http.StatusNoContent {
		t.Fatalf("grant: status %d", st)
	}
	check("a selected Brand Approver who is an unselected Publisher", f.approvers[0], false)

	f.selectPublishers("publisher@mitra.test")
	check("a selected Publisher", f.publisher, true)
	if _, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-15T10:00", "Asia/Jakarta"); st != http.StatusCreated {
		t.Errorf("a selected Publisher schedules: status %d, %s", st, f.publisher.body)
	}
	if st := f.admin.unassign(f.brandID, f.e.userID("publisher@mitra.test"), "publisher"); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	if _, st := f.publisher.retryIntent(f.brandID, missing); st != http.StatusNotFound || f.publisher.body != "{\"error\":\"not_found\"}\n" {
		t.Errorf("selected, but without the role any more: status %d, %s", st, f.publisher.body)
	}
}
