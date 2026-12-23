package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
)

// Ticket #30: Approval of a Publication Package by a Brand Approver, and the Deliverable count.

type decisionJSON struct {
	Approver       string    `json:"approver"`
	Decision       string    `json:"decision"`
	Comment        string    `json:"comment"`
	MandateVersion int       `json:"mandateVersion"`
	DecidedAt      time.Time `json:"decidedAt"`
}

type approvalJSON struct {
	State          string         `json:"state"`
	Policy         string         `json:"policy"`
	MandateVersion int            `json:"mandateVersion"`
	CanDecide      bool           `json:"canDecide"`
	Decisions      []decisionJSON `json:"decisions"`
}

type packageDetailJSON struct {
	packageJSON
	Script []struct {
		Position int    `json:"position"`
		Role     string `json:"role"`
		Text     string `json:"text"`
	} `json:"script"`
}

func (b *browser) decide(brandID, packageID int64, decision, comment string) (packageJSON, int) {
	b.e.t.Helper()
	var p packageJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d/approvals", brandID, packageID), map[string]any{"decision": decision, "comment": comment}, &p)
	return p, st
}

func (b *browser) packageDetail(brandID, packageID int64) (packageDetailJSON, int) {
	b.e.t.Helper()
	var p packageDetailJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d", brandID, packageID), nil, &p)
	return p, st
}

type approvalFixture struct {
	*packageFixture
	approvers []*browser // brand_approver@..., all assigned the Brand Approver role
	emails    []string
}

func newApprovalFixture(t *testing.T, opts ...func(*api.Config)) *approvalFixture {
	t.Helper()
	f := &approvalFixture{packageFixture: newPackageFixture(t, opts...)}
	for i := 1; i <= 3; i++ {
		email := fmt.Sprintf("approver%d@mitra.test", i)
		f.emails = append(f.emails, email)
		f.approvers = append(f.approvers, f.e.joined(f.admin, f.brandID, email, "brand_approver"))
	}
	return f
}

// mandate records the next mandate version: whether Approval is required, the policy, and who is authorized to approve. The
// selected Publishers stay.
func (f *approvalFixture) mandate(required bool, policy string, approvers ...int) int {
	f.e.t.Helper()
	cur, st := f.manager.mandate(f.brandID)
	if st != http.StatusOK {
		f.e.t.Fatalf("mandate: status %d", st)
	}
	body := defaultMandate(cur.Version.Version)
	body.ApprovalAndQCRequired, body.ApprovalPolicy = required, policy
	for _, i := range approvers {
		body.BrandApproverIDs = append(body.BrandApproverIDs, f.e.userID(f.emails[i]))
	}
	for _, p := range cur.Version.Publishers {
		body.PublisherIDs = append(body.PublisherIDs, p.ID)
	}
	v, st := f.manager.putMandate(f.brandID, body)
	if st != http.StatusOK {
		f.e.t.Fatalf("change mandate: status %d, %s", st, f.manager.body)
	}
	return v.Version
}

// submitted passes the Variant in Final Video QC and submits its packages.
func (f *approvalFixture) submitted(v versionJSON) (instagram, tiktok packageJSON) {
	f.e.t.Helper()
	f.passVariant(v)
	return f.submitAll(v)
}

// submitAll submits the packages of a Variant that passed; it returns the Instagram and the TikTok one.
func (f *approvalFixture) submitAll(v versionJSON) (instagram, tiktok packageJSON) {
	f.e.t.Helper()
	list, st := f.other.packages(f.brandID, v.ID)
	if st != http.StatusOK || len(list.Packages) != 2 {
		f.e.t.Fatalf("packages: status %d, %s", st, f.other.body)
	}
	for _, p := range list.Packages {
		got, st := f.other.submitPackage(f.brandID, p.ID)
		if st != http.StatusOK {
			f.e.t.Fatalf("submit: status %d, %s", st, f.other.body)
		}
		if p.Account.ID == f.instagram.ID {
			instagram = got
		} else {
			tiktok = got
		}
	}
	return instagram, tiktok
}

// state is the Approval state of the package as the Account Manager sees it.
func (f *approvalFixture) state(v versionJSON, id int64) approvalJSON {
	f.e.t.Helper()
	list, st := f.manager.packages(f.brandID, v.ID)
	if st != http.StatusOK {
		f.e.t.Fatalf("packages: status %d", st)
	}
	for _, p := range list.Packages {
		if p.ID == id {
			if p.Approval == nil {
				f.e.t.Fatalf("package %d has no approval: %+v", id, p)
			}
			return *p.Approval
		}
	}
	f.e.t.Fatalf("package %d is not listed", id)
	return approvalJSON{}
}

func (f *approvalFixture) delivered() int {
	f.e.t.Helper()
	list, st := f.manager.campaigns(f.brandID)
	if st != http.StatusOK || len(list.Campaigns) != 1 {
		f.e.t.Fatalf("campaigns: status %d, %s", st, f.manager.body)
	}
	return list.Campaigns[0].DeliverablesDelivered
}

func TestSubmittingAPackageRecordsTheMandateVersionAndItsPolicy(t *testing.T) {
	f := newApprovalFixture(t)
	if n := f.mandate(true, "all", 0, 1); n != 2 {
		t.Fatalf("mandate version %d, want 2", n)
	}
	f.passVariant(f.vs[0])
	if d := f.draftPackage(f.vs[0], f.other); d.Approval != nil {
		t.Errorf("a draft has no Approval: %+v", d.Approval)
	}
	ig, _ := f.submitAll(f.vs[0])
	if ig.Approval == nil || ig.Approval.State != "pending" || ig.Approval.Policy != "all" || ig.Approval.MandateVersion != 2 {
		t.Fatalf("submitted package: %+v", ig.Approval)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_package_versions v JOIN brand_mandate_versions m ON m.id = v.mandate_id WHERE v.package_id = $1 AND v.status = 'submitted' AND m.version = 2`, ig.ID); n != 1 {
		t.Errorf("submission did not record mandate version 2")
	}

	// The policy of the version in force at submission rules the package, whatever the mandate becomes.
	f.mandate(true, "any", 0, 1)
	a, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", "")
	if st != http.StatusCreated || a.Approval == nil || a.Approval.State != "pending" || a.Approval.Policy != "all" || a.Approval.MandateVersion != 2 {
		t.Fatalf("first of ALL: status %d, %+v, %s", st, a.Approval, f.approvers[0].body)
	}
	b, st := f.approvers[1].decide(f.brandID, ig.ID, "approved", "Siap tayang")
	if st != http.StatusCreated || b.Approval.State != "approved" || len(b.Approval.Decisions) != 2 {
		t.Fatalf("second of ALL: status %d, %+v, %s", st, b.Approval, f.approvers[1].body)
	}
}

func TestOnlyAuthorizedBrandApproversDecideAndTheDecisionIsStored(t *testing.T) {
	f := newApprovalFixture(t)
	f.mandate(true, "any", 0) // approver 2 holds the role but the mandate does not authorize them
	f.passVariant(f.vs[0])
	draft := f.draftPackage(f.vs[0], f.other)
	if _, st := f.approvers[0].decide(f.brandID, draft.ID, "approved", ""); st != http.StatusConflict || !strings.Contains(f.approvers[0].body, "package_not_submitted") {
		t.Errorf("deciding on a draft: status %d, %s", st, f.approvers[0].body)
	}
	ig, _ := f.submitAll(f.vs[0])

	for name, who := range map[string]*browser{"Editor": f.other, "Account Manager": f.manager, "QC Reviewer": f.qc, "Client Viewer": f.viewer, "unauthorized Brand Approver": f.approvers[1]} {
		if _, st := who.decide(f.brandID, ig.ID, "approved", ""); st != http.StatusForbidden {
			t.Errorf("%s decides: status %d, want 403", name, st)
		}
	}
	if _, st := f.approvers[0].decide(f.brandID, 999999, "approved", ""); st != http.StatusNotFound {
		t.Errorf("unknown package: status %d, want 404", st)
	}
	if n := f.e.count(`SELECT count(*) FROM package_approvals WHERE brand_id = $1`, f.brandID); n != 0 {
		t.Fatalf("%d decisions stored by refused requests", n)
	}

	before := time.Now().Add(-time.Minute)
	got, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", "  Sudah sesuai brief  ")
	if st != http.StatusCreated || got.Approval == nil || got.Approval.State != "approved" || len(got.Approval.Decisions) != 1 {
		t.Fatalf("decide: status %d, %+v, %s", st, got.Approval, f.approvers[0].body)
	}
	d := got.Approval.Decisions[0]
	if d.Approver != f.emails[0] || d.Decision != "approved" || d.Comment != "Sudah sesuai brief" || d.MandateVersion != 2 || d.DecidedAt.Before(before) {
		t.Errorf("decision %+v", d)
	}
	if n := f.e.count(`SELECT count(*) FROM package_approvals d JOIN brand_mandate_versions m ON m.id = d.mandate_id WHERE d.approver_id = $1 AND d.decision = 'approved' AND m.version = 2 AND d.completes`, f.e.userID(f.emails[0])); n != 1 {
		t.Errorf("decision row not stored with approver and mandate version")
	}
	if _, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", ""); st != http.StatusConflict || !strings.Contains(f.approvers[0].body, "already_decided") {
		t.Errorf("deciding twice: status %d, %s", st, f.approvers[0].body)
	}
	if _, st := f.approvers[0].decide(f.brandID, ig.ID, "maybe", ""); st != http.StatusBadRequest {
		t.Errorf("unknown decision: status %d, want 400", st)
	}
	// The Editor sees the decision; the other account's package is untouched.
	if s := f.state(f.vs[0], ig.ID); s.State != "approved" || s.CanDecide {
		t.Errorf("Account Manager's view: %+v", s)
	}
	if a := f.e.auditActions(f.brandID, "publication_package.approved"); len(a) != 1 {
		t.Errorf("approval audit trail: %v", a)
	}
}

func TestARevisionRequestBlocksWhateverThePolicyAndNeedsAComment(t *testing.T) {
	for _, policy := range []string{"any", "all"} {
		t.Run(policy, func(t *testing.T) {
			f := newApprovalFixture(t)
			f.mandate(true, policy, 0, 1)
			ig, _ := f.submitted(f.vs[0])
			if policy == "any" { // approved first: the objection still blocks it
				if p, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", ""); st != http.StatusCreated || p.Approval.State != "approved" {
					t.Fatalf("approve: status %d, %+v", st, p.Approval)
				}
			}
			for _, comment := range []string{"", "   "} {
				if _, st := f.approvers[1].decide(f.brandID, ig.ID, "revision_requested", comment); st != http.StatusBadRequest || !strings.Contains(f.approvers[1].body, "comment_required") {
					t.Errorf("revision without a comment %q: status %d, %s", comment, st, f.approvers[1].body)
				}
			}
			if _, st := f.approvers[1].decide(f.brandID, ig.ID, "revision_requested", strings.Repeat("a", 1001)); st != http.StatusBadRequest {
				t.Errorf("revision with a long comment: status %d, want 400", st)
			}
			p, st := f.approvers[1].decide(f.brandID, ig.ID, "revision_requested", "Ganti klaim di caption")
			if st != http.StatusCreated || p.Approval.State != "revision_requested" {
				t.Fatalf("revision: status %d, %+v, %s", st, p.Approval, f.approvers[1].body)
			}
			if last := p.Approval.Decisions[len(p.Approval.Decisions)-1]; last.Decision != "revision_requested" || last.Comment != "Ganti klaim di caption" {
				t.Errorf("revision decision: %+v", last)
			}
			if policy == "all" { // nobody approves a blocked package
				if _, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", ""); st != http.StatusConflict || !strings.Contains(f.approvers[0].body, "package_revision_requested") {
					t.Errorf("approve after a revision: status %d, %s", st, f.approvers[0].body)
				}
			}
			if n := f.delivered(); n != 0 {
				t.Errorf("a blocked package delivers %d Deliverables", n)
			}
			// The Editor answers with the next version, which needs its own Approval.
			next, st := f.other.editPackage(f.brandID, ig.ID, edit("Versi dua tanpa klaim", nil, 0))
			if st != http.StatusCreated || next.Approval != nil {
				t.Fatalf("next version: status %d, %+v", st, next)
			}
			again, st := f.other.submitPackage(f.brandID, ig.ID)
			if st != http.StatusOK || again.Version != 2 || again.Approval.State != "pending" || len(again.Approval.Decisions) != 0 {
				t.Fatalf("resubmit: status %d, %+v", st, again.Approval)
			}
			if a := f.e.auditActions(f.brandID, "publication_package.revision_requested"); len(a) != 1 {
				t.Errorf("revision audit trail: %v", a)
			}
		})
	}
}

func TestAMandateThatWaivesApprovalNeedsNoDecision(t *testing.T) {
	f := newApprovalFixture(t)
	f.mandate(false, "any", 0)
	ig, _ := f.submitted(f.vs[0])
	if ig.Approval == nil || ig.Approval.State != "not_required" {
		t.Fatalf("submitted under a waiving mandate: %+v", ig.Approval)
	}
	if _, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", ""); st != http.StatusConflict || !strings.Contains(f.approvers[0].body, "approval_not_required") {
		t.Errorf("deciding: status %d, %s", st, f.approvers[0].body)
	}
	if n := f.delivered(); n != 1 {
		t.Errorf("%d Deliverables, want the Variant counted once for its two packages", n)
	}
}

func TestADeliverableIsAVariantCountedOnceWhateverItsChannels(t *testing.T) {
	f := newApprovalFixture(t)
	f.mandate(true, "any", 0)
	if n := f.delivered(); n != 0 {
		t.Fatalf("%d Deliverables before any package", n)
	}
	ig, tt := f.submitted(f.vs[0])
	if n := f.delivered(); n != 0 {
		t.Errorf("%d Deliverables while both packages wait for Approval", n)
	}
	if _, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve Instagram: status %d", st)
	}
	if n := f.delivered(); n != 1 {
		t.Errorf("%d Deliverables after one approved package, want 1", n)
	}
	if _, st := f.approvers[0].decide(f.brandID, tt.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve TikTok: status %d", st)
	}
	if n := f.delivered(); n != 1 {
		t.Errorf("%d Deliverables with both channels approved, want the Variant counted once", n)
	}
	// A second Variant counts on its own; a blocked package of it does not undo its approved one.
	ig2, tt2 := f.submitted(f.vs[1])
	if _, st := f.approvers[0].decide(f.brandID, ig2.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve Variant 2: status %d", st)
	}
	if _, st := f.approvers[0].decide(f.brandID, tt2.ID, "revision_requested", "Cover kurang jelas"); st != http.StatusCreated {
		t.Fatalf("revise Variant 2 on TikTok: status %d", st)
	}
	if n := f.delivered(); n != 2 {
		t.Errorf("%d Deliverables, want 2", n)
	}
	if list, st := f.viewer.campaigns(f.brandID); st != http.StatusOK || list.Campaigns[0].DeliverablesDelivered != 2 {
		t.Errorf("Client Viewer sees %+v (status %d)", list.Campaigns, st)
	}
}

func TestThePortalShowsTheScriptClaimsAndVideoWithoutCost(t *testing.T) {
	f := newApprovalFixture(t)
	f.mandate(true, "any", 0)
	ig, _ := f.submitted(f.vs[0])
	appr := f.approvers[0]

	p, st := appr.packageDetail(f.brandID, ig.ID)
	if st != http.StatusOK || p.ID != ig.ID || p.Caption == "" || len(p.Claims) != 1 || p.Account.Channel != "instagram" || p.Approval == nil || !p.Approval.CanDecide {
		t.Fatalf("detail: status %d, %+v, %s", st, p.packageJSON, appr.body)
	}
	if lower := strings.ToLower(appr.body); strings.Contains(lower, "cost") || strings.Contains(lower, "micros") {
		t.Errorf("a Brand Approver sees cost: %s", appr.body)
	}
	want := f.e.count(`SELECT count(*) FROM storyboard_shots ss JOIN shots s ON s.id = ss.shot_id WHERE ss.storyboard_version_id = $1 AND btrim(s.dialogue) <> ''`, f.vs[0].ID)
	if len(p.Script) != want || !slices.IsSortedFunc(p.Script, func(a, b struct {
		Position int    `json:"position"`
		Role     string `json:"role"`
		Text     string `json:"text"`
	}) int {
		return a.Position - b.Position
	}) {
		t.Errorf("script has %d lines, the Storyboard Version has %d lines of dialogue", len(p.Script), want)
	}

	video := fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d/video", f.brandID, ig.ID)
	for name, who := range map[string]*browser{"Brand Approver": appr, "Account Manager": f.manager, "Editor": f.other} {
		if st := who.do("GET", video, nil, nil); st != http.StatusOK || len(who.body) == 0 {
			t.Errorf("%s streams the package video: status %d", name, st)
		}
	}
	if st := f.viewer.do("GET", video, nil, nil); st != http.StatusForbidden {
		t.Errorf("Client Viewer streams the package video: status %d, want 403", st)
	}
	if st := appr.do("GET", fmt.Sprintf("/api/v1/brands/%d/publication-packages/999999/video", f.brandID), nil, nil); st != http.StatusNotFound {
		t.Errorf("unknown package video: status %d, want 404", st)
	}
	// The Approver may not reach production video that is not in a package.
	if st := appr.do("GET", fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/stream", f.brandID, ig.VideoVersionID), nil, nil); st != http.StatusForbidden {
		t.Errorf("Brand Approver streams a Video Version directly: status %d, want 403", st)
	}
}
