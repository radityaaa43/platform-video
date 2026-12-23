package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
)

// Ticket #251: one status per package that follows approval, schedule and publication, and a Variant status that agrees with
// the Deliverable count.

// statusWorld is a Brand with one Campaign and a browser for each role that reads its packages or Variants.
type statusWorld struct {
	*dashFixture
	brandID, campaignID     int64
	staff, approver, viewer *browser
}

func newStatusWorld(t *testing.T) *statusWorld {
	t.Helper()
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	w := &statusWorld{dashFixture: newDashFixture(e), brandID: brand.ID}
	w.staff = e.joined(admin, brand.ID, "manager@agency.test", "account_manager")
	w.approver = e.joined(admin, brand.ID, "approver@mitra.test", "brand_approver")
	w.viewer = e.joined(admin, brand.ID, "viewer@mitra.test", "client_viewer")
	w.campaignID = w.campaign(brand.ID, "Serum", "manager@agency.test", "2027-01-10")
	return w
}

// variantStatuses is publicationStatus per Variant of the Campaign's Ads, as who sees it.
func (w *statusWorld) variantStatuses(who *browser) map[int64]string {
	w.e.t.Helper()
	var list struct {
		Ads []struct {
			Variants []struct {
				ID                int64  `json:"id"`
				PublicationStatus string `json:"publicationStatus"`
			} `json:"variants"`
		} `json:"ads"`
	}
	if st := who.do("GET", adsPath(w.brandID, w.campaignID), nil, &list); st != http.StatusOK {
		w.e.t.Fatalf("ads: status %d, %s", st, who.body)
	}
	out := map[int64]string{}
	for _, a := range list.Ads {
		for _, v := range a.Variants {
			out[v.ID] = v.PublicationStatus
		}
	}
	return out
}

func (w *statusWorld) delivered(who *browser) int {
	w.e.t.Helper()
	list, st := who.campaigns(w.brandID)
	if st != http.StatusOK || len(list.Campaigns) != 1 {
		w.e.t.Fatalf("campaigns: status %d, %s", st, who.body)
	}
	return list.Campaigns[0].DeliverablesDelivered
}

// nextVersion adds a version to the package of the given one, in the given status.
func (w *statusWorld) nextVersion(versionID int64, status string) int64 {
	w.e.t.Helper()
	return w.id(`INSERT INTO publication_package_versions (brand_id, package_id, version, status, created_by, submitted_by, submitted_at, mandate_id)
		SELECT brand_id, package_id, version + 1, $2::text, created_by, CASE WHEN $2::text = 'submitted' THEN created_by END,
		       CASE WHEN $2::text = 'submitted' THEN now() END, CASE WHEN $2::text = 'submitted' THEN mandate_id END
		FROM publication_package_versions WHERE id = $1 RETURNING id`, versionID, status)
}

func TestAPackageAndItsVariantHaveOneStatusThatAgreesWithTheDeliverableCount(t *testing.T) {
	w := newStatusWorld(t)
	type row struct {
		name, decision, intent string
		pkg, variant, viewer   string // of the package; of its Variant for a Brand Approver and staff; for a Client Viewer
		delivered              bool
	}
	rows := []row{
		{"waiting", "", "", "waiting_for_approval", "waiting_for_approval", "waiting_for_approval", false},
		{"revision", "revision_requested", "", "revision_requested", "revision_requested", "revision_requested", false},
		{"revision with a held schedule", "revision_requested", "held", "revision_requested", "revision_requested", "revision_requested", false},
		{"approved", "approved", "", "approved", "approved", "approved", true},
		{"scheduled", "approved", "scheduled", "scheduled", "scheduled", "scheduled", true},
		{"to upload by hand", "approved", "upload_ready", "upload_ready", "upload_ready", "scheduled", true},
		{"sending", "approved", "sent", "sending", "sending", "scheduled", true},
		{"unknown outcome", "approved", "uncertain", "uncertain", "uncertain", "scheduled", true},
		{"failed", "approved", "failed", "failed", "failed", "approved", true},
		{"on hold", "approved", "held", "on_hold", "on_hold", "approved", true},
		{"live", "approved", "published", "live", "live", "live", true},
	}
	want := 0
	packages, variants := map[int64]string{}, map[int64]row{}
	names, schedules := map[int64]string{}, map[int64]string{}
	for _, r := range rows {
		variantID, versions := w.variant(w.brandID, w.campaignID, 1, r.decision)
		if r.intent != "" {
			w.intent(w.brandID, versions[0], r.intent)
		}
		id := w.id(`SELECT package_id FROM publication_package_versions WHERE id = $1`, versions[0])
		packages[id], names[id], variants[variantID] = r.pkg, r.name, r
		if r.intent != "" {
			schedules[id] = r.pkg
			if r.intent == "held" {
				schedules[id] = "on_hold" // the schedule itself, also where a Revision Request decides the package
			}
		}
		if r.delivered {
			want++
		}
	}

	for who, b := range map[string]*browser{"Brand Approver": w.approver, "Account Manager": w.staff} {
		list, st := b.packages(w.brandID, 0)
		if st != http.StatusOK || len(list.Packages) != len(rows) {
			t.Fatalf("%s's packages: status %d, %s", who, st, b.body)
		}
		for _, p := range list.Packages {
			if p.PublicationStatus != packages[p.ID] {
				t.Errorf("%s, %s: package status %q, want %q", who, names[p.ID], p.PublicationStatus, packages[p.ID])
			}
		}
	}
	// The schedule uses the same words.
	intents, _, st := w.approver.intents(w.brandID)
	if st != http.StatusOK || len(intents) != len(schedules) {
		t.Fatalf("schedules: status %d, %s", st, w.approver.body)
	}
	for _, i := range intents {
		if i.PublicationStatus != schedules[i.PackageID] {
			t.Errorf("%s: schedule status %q, want %q", names[i.PackageID], i.PublicationStatus, schedules[i.PackageID])
		}
	}
	// One package read alone says the same as the list.
	for id, status := range packages {
		if p, st := w.approver.packageDetail(w.brandID, id); st != http.StatusOK || p.PublicationStatus != status {
			t.Errorf("%s alone: status %d, %q, want %q", names[id], st, p.PublicationStatus, status)
		}
	}

	notDelivered := []string{"", "waiting_for_approval", "revision_requested"}
	for who, b := range map[string]*browser{"Brand Approver": w.approver, "Client Viewer": w.viewer, "Account Manager": w.staff} {
		shown := 0
		for id, got := range w.variantStatuses(b) {
			r := variants[id]
			status := r.variant
			if b == w.viewer {
				status = r.viewer
			}
			if got != status {
				t.Errorf("%s, %s: Variant status %q, want %q", who, r.name, got, status)
			}
			if !slices.Contains(notDelivered, got) {
				shown++
			}
		}
		if n := w.delivered(b); n != want || shown != want {
			t.Errorf("%s: %d Variants shown as delivered beside a count of %d, want %d", who, shown, n, want)
		}
	}
}

func TestAVariantStaysDeliveredWhileANewerVersionIsUndecided(t *testing.T) {
	w := newStatusWorld(t)
	// Approved, then a new version waits for approval; the Deliverable count still has the approved one.
	superseded, versions := w.variant(w.brandID, w.campaignID, 1, "approved")
	w.nextVersion(versions[0], "submitted")
	// Asked to revise; the next version is still a draft, so the Client is still waiting for it.
	revising, versions := w.variant(w.brandID, w.campaignID, 1, "revision_requested")
	w.nextVersion(versions[0], "draft")
	// Asked to revise; the next version is submitted.
	resubmitted, versions := w.variant(w.brandID, w.campaignID, 1, "revision_requested")
	w.nextVersion(versions[0], "submitted")
	// Two channels: Instagram is live while TikTok still waits.
	mixed, versions := w.variant(w.brandID, w.campaignID, 2, "")
	w.exec(`INSERT INTO package_approvals (brand_id, package_version_id, approver_id, mandate_id, decision, completes)
		SELECT brand_id, id, created_by, mandate_id, 'approved', true FROM publication_package_versions WHERE id = $1`, versions[0])
	w.intent(w.brandID, versions[0], "published")

	want := map[int64]string{superseded: "approved", revising: "revision_requested", resubmitted: "waiting_for_approval", mixed: "live"}
	for who, b := range map[string]*browser{"Brand Approver": w.approver, "Client Viewer": w.viewer} {
		if got := w.variantStatuses(b); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: %v, want %v", who, got, want)
		}
		if n := w.delivered(b); n != 2 {
			t.Errorf("%s: %d delivered, want 2", who, n)
		}
	}

	// The package itself is judged by its newest version: a draft that follows a Revision Request is a draft.
	list, _ := w.staff.packages(w.brandID, 0)
	var drafts int
	for _, p := range list.Packages {
		if p.PublicationStatus == "draft" {
			drafts++
		}
	}
	if drafts != 1 {
		t.Errorf("%d packages are drafts, want 1: %s", drafts, w.staff.body)
	}
}

func TestAPackageUnderAMandateThatWaivesApprovalIsApprovedOnceSubmitted(t *testing.T) {
	w := newStatusWorld(t)
	waived := defaultMandate(1)
	waived.ApprovalAndQCRequired = false
	if _, st := w.staff.putMandate(w.brandID, waived); st != http.StatusOK {
		t.Fatalf("mandate: status %d, %s", st, w.staff.body)
	}
	variantID, _ := w.variant(w.brandID, w.campaignID, 1, "")
	if list, st := w.approver.packages(w.brandID, 0); st != http.StatusOK || len(list.Packages) != 1 || list.Packages[0].PublicationStatus != "approved" {
		t.Errorf("package: status %d, %s", st, w.approver.body)
	}
	if got := w.variantStatuses(w.viewer)[variantID]; got != "approved" || w.delivered(w.viewer) != 1 {
		t.Errorf("Variant status %q beside a count of %d", got, w.delivered(w.viewer))
	}
}
