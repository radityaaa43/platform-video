package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/radityaaa43/platform-video/internal/api"
)

// Ticket #255: the packages of one Video Version are submitted, and decided, together.

type packageResultJSON struct {
	Outcome string      `json:"outcome"`
	Error   string      `json:"error"`
	Package packageJSON `json:"package"`
}

// seenDraft names a draft with what the Editor saw of it.
func seenDraft(p packageJSON) map[string]any {
	return map[string]any{"packageId": p.ID, "version": p.Version, "caption": p.Caption, "claimIds": p.claimIDs(), "coverMs": p.CoverMs}
}

func seenVersion(p packageJSON) map[string]any {
	return map[string]any{"packageId": p.ID, "version": p.Version}
}

func seenAll(one func(packageJSON) map[string]any, list []packageJSON) []map[string]any {
	out := []map[string]any{}
	for _, p := range list {
		out = append(out, one(p))
	}
	return out
}

func (b *browser) submitVideo(brandID, videoVersionID int64, packages []map[string]any) ([]packageResultJSON, int) {
	b.e.t.Helper()
	var out struct{ Results []packageResultJSON }
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/package-submissions", brandID, videoVersionID), map[string]any{"packages": packages}, &out)
	return out.Results, st
}

func (b *browser) decideVideo(brandID, videoVersionID int64, decision, comment string, packages []map[string]any) ([]packageResultJSON, int) {
	b.e.t.Helper()
	var out struct{ Results []packageResultJSON }
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/package-approvals", brandID, videoVersionID), map[string]any{"decision": decision, "comment": comment, "packages": packages}, &out)
	return out.Results, st
}

func outcomes(results []packageResultJSON) []string {
	out := []string{}
	for _, r := range results {
		out = append(out, r.Outcome+r.Error)
	}
	return out
}

// newVideoFixture is one video that passed Final Video QC with a draft package for each of three accounts, in id order.
func newVideoFixture(t *testing.T, opts ...func(*api.Config)) (*approvalFixture, []packageJSON) {
	t.Helper()
	f := newApprovalFixture(t, opts...)
	if _, st := f.manager.recordAccount(f.brandID, "instagram", "@lumbung.promo"); st != http.StatusCreated {
		t.Fatalf("third account: status %d", st)
	}
	f.mandate(true, "any", 0)
	f.passVariant(f.vs[0])
	return f, f.videoPackages()
}

func (f *approvalFixture) videoPackages() []packageJSON {
	f.e.t.Helper()
	list, st := f.other.packages(f.brandID, f.vs[0].ID)
	if st != http.StatusOK || len(list.Packages) != 3 {
		f.e.t.Fatalf("packages: status %d, %s", st, f.other.body)
	}
	slices.SortFunc(list.Packages, func(a, b packageJSON) int { return int(a.ID - b.ID) })
	return list.Packages
}

func (f *approvalFixture) rows(table string) int {
	f.e.t.Helper()
	return f.e.count(`SELECT count(*) FROM `+table+` WHERE brand_id = $1`, f.brandID)
}

func TestTheEditorSubmitsAllDraftsOfAVideoAndMayExcludeAnAccount(t *testing.T) {
	f, drafts := newVideoFixture(t)
	video := drafts[0].VideoVersionID
	got, st := f.other.submitVideo(f.brandID, video, seenAll(seenDraft, drafts[:2]))
	if st != http.StatusOK || !slices.Equal(outcomes(got), []string{"recorded", "recorded"}) {
		t.Fatalf("submit: status %d, %s", st, f.other.body)
	}
	for i, r := range got {
		if r.Package.ID != drafts[i].ID || r.Package.Status != "submitted" || r.Package.Approval == nil || r.Package.Approval.State != "pending" {
			t.Errorf("submitted: %+v", r.Package)
		}
	}
	if p := f.videoPackages()[2]; p.Status != "draft" {
		t.Errorf("the excluded account is %s, want draft", p.Status)
	}

	// The same request again changes nothing.
	got, st = f.other.submitVideo(f.brandID, video, seenAll(seenDraft, drafts[:2]))
	if st != http.StatusOK || !slices.Equal(outcomes(got), []string{"already_recorded", "already_recorded"}) {
		t.Errorf("repeat: status %d, %s", st, f.other.body)
	}
	if a := f.e.auditActions(f.brandID, "publication_package.submitted"); len(a) != 2 {
		t.Errorf("submission audit trail: %v", a)
	}
}

func TestADraftThatChangedSinceTheEditorSawItIsRefusedAndNamed(t *testing.T) {
	f, drafts := newVideoFixture(t)
	video := drafts[0].VideoVersionID
	// A draft changes in place, so its version number alone does not show the change.
	if _, st := f.manager.editPackage(f.brandID, drafts[0].ID, edit("Caption rekan", nil, 0)); st != http.StatusOK {
		t.Fatalf("edit: status %d", st)
	}
	if _, st := f.manager.editPackage(f.brandID, drafts[1].ID, edit("", nil, 0)); st != http.StatusOK {
		t.Fatalf("empty the caption: status %d", st)
	}
	drafts[1] = f.videoPackages()[1]
	got, st := f.other.submitVideo(f.brandID, video, seenAll(seenDraft, drafts))
	if st != http.StatusOK || !slices.Equal(outcomes(got), []string{"refusedpackage_changed", "refusedcaption_required", "recorded"}) {
		t.Fatalf("submit: status %d, %s", st, f.other.body)
	}
	if got[0].Package.Account.Handle == "" || got[0].Package.Caption != "Caption rekan" || got[0].Package.Status != "draft" {
		t.Errorf("the refused package is not named with what it says now: %+v", got[0].Package)
	}
}

func TestABrandApproverDecidesOncePerVideoAndMayExcludeAnAccount(t *testing.T) {
	f, drafts := newVideoFixture(t)
	video, appr := drafts[0].VideoVersionID, f.approvers[0]
	if _, st := f.other.submitVideo(f.brandID, video, seenAll(seenDraft, drafts)); st != http.StatusOK {
		t.Fatalf("submit: status %d", st)
	}
	got, st := appr.decideVideo(f.brandID, video, "approved", "Siap tayang", seenAll(seenVersion, drafts[:2]))
	if st != http.StatusOK || !slices.Equal(outcomes(got), []string{"recorded", "recorded"}) {
		t.Fatalf("approve: status %d, %s", st, appr.body)
	}
	// Each package has its own Approval, with the mandate version it was submitted under.
	for _, p := range drafts[:2] {
		if n := f.e.count(`SELECT count(*) FROM package_approvals d JOIN publication_package_versions v ON v.id = d.package_version_id JOIN brand_mandate_versions m ON m.id = d.mandate_id
			WHERE v.package_id = $1 AND d.decision = 'approved' AND d.completes AND m.version = 2`, p.ID); n != 1 {
			t.Errorf("package %d has %d approvals under mandate version 2, want 1", p.ID, n)
		}
	}
	if p := f.videoPackages()[2]; p.Approval.State != "pending" {
		t.Errorf("the excluded account is %s, want pending", p.Approval.State)
	}

	// A later caption change needs a new Approval for that package only.
	if _, st := f.other.editPackage(f.brandID, drafts[0].ID, edit("Caption baru", nil, 0)); st != http.StatusCreated {
		t.Fatalf("new version: status %d", st)
	}
	if p, st := f.other.submitPackage(f.brandID, drafts[0].ID); st != http.StatusOK || p.Approval.State != "pending" {
		t.Fatalf("resubmit: status %d, %+v", st, p.Approval)
	}
	if p := f.videoPackages()[1]; p.Approval.State != "approved" {
		t.Errorf("the other package is %s, want approved", p.Approval.State)
	}
}

func TestAPackageThatChangedIsRefusedAndTheOthersAreNotDecidedTwice(t *testing.T) {
	f, drafts := newVideoFixture(t)
	video, appr := drafts[0].VideoVersionID, f.approvers[0]
	if _, st := f.other.submitVideo(f.brandID, video, seenAll(seenDraft, drafts)); st != http.StatusOK {
		t.Fatalf("submit: status %d", st)
	}
	if _, st := f.other.editPackage(f.brandID, drafts[1].ID, edit("Caption baru", nil, 0)); st != http.StatusCreated {
		t.Fatalf("new version: status %d", st)
	}
	if _, st := f.other.submitPackage(f.brandID, drafts[1].ID); st != http.StatusOK {
		t.Fatalf("resubmit: status %d", st)
	}
	for i, want := range [][]string{{"recorded", "refusedpackage_changed", "recorded"}, {"already_recorded", "refusedpackage_changed", "already_recorded"}} {
		got, st := appr.decideVideo(f.brandID, video, "approved", "", seenAll(seenVersion, drafts))
		if st != http.StatusOK || !slices.Equal(outcomes(got), want) {
			t.Fatalf("request %d: status %d, %s", i+1, st, appr.body)
		}
		if got[1].Package.ID != drafts[1].ID || got[1].Package.Version != 2 || got[1].Package.Approval.State != "pending" {
			t.Errorf("the refused package: %+v", got[1].Package)
		}
	}
	if n := f.rows("package_approvals"); n != 2 {
		t.Errorf("%d decisions stored, want 2", n)
	}
	if a := f.e.auditActions(f.brandID, "publication_package.approved"); len(a) != 2 {
		t.Errorf("approval audit trail: %v", a)
	}
	// Another decision or comment on a decided version is refused, never written over it.
	for decision, comment := range map[string]string{"revision_requested": "Ganti", "approved": "Dengan catatan"} {
		got, st := appr.decideVideo(f.brandID, video, decision, comment, seenAll(seenVersion, drafts[:1]))
		if st != http.StatusOK || !slices.Equal(outcomes(got), []string{"refusedalready_decided"}) {
			t.Errorf("changing a decision to %s: status %d, %s", decision, st, appr.body)
		}
	}
}

func TestARevisionRequestForAVideoAppliesToTheNamedAccountsOnly(t *testing.T) {
	f, drafts := newVideoFixture(t)
	video, appr := drafts[0].VideoVersionID, f.approvers[0]
	if _, st := f.other.submitVideo(f.brandID, video, seenAll(seenDraft, drafts)); st != http.StatusOK {
		t.Fatalf("submit: status %d", st)
	}
	if _, st := appr.decideVideo(f.brandID, video, "revision_requested", "  ", seenAll(seenVersion, drafts[:2])); st != http.StatusBadRequest || f.rows("package_approvals") != 0 {
		t.Errorf("revision without a comment: status %d, %s", st, appr.body)
	}
	got, st := appr.decideVideo(f.brandID, video, "revision_requested", "Ganti cover", seenAll(seenVersion, drafts[:2]))
	if st != http.StatusOK || !slices.Equal(outcomes(got), []string{"recorded", "recorded"}) {
		t.Fatalf("revision: status %d, %s", st, appr.body)
	}
	for i, p := range f.videoPackages() {
		if want := []string{"revision_requested", "revision_requested", "pending"}[i]; p.Approval.State != want {
			t.Errorf("package %d is %s, want %s", i, p.Approval.State, want)
		}
		if i < 2 && p.Approval.Decisions[0].Comment != "Ganti cover" {
			t.Errorf("package %d: %+v", i, p.Approval.Decisions)
		}
	}
}

func TestDecidingAVideoFollowsTheRulesOfOnePackage(t *testing.T) {
	f, drafts := newVideoFixture(t)
	video, appr := drafts[0].VideoVersionID, f.approvers[0]
	for name, who := range map[string]*browser{"Brand Approver": appr, "QC Reviewer": f.qc, "Client Viewer": f.viewer} {
		if _, st := who.submitVideo(f.brandID, video, seenAll(seenDraft, drafts)); st != http.StatusForbidden {
			t.Errorf("%s submits: status %d, want 403", name, st)
		}
	}
	if got, st := appr.decideVideo(f.brandID, video, "approved", "", seenAll(seenVersion, drafts[:1])); st != http.StatusOK || !slices.Equal(outcomes(got), []string{"refusedpackage_not_submitted"}) {
		t.Errorf("deciding on a draft: status %d, %s", st, appr.body)
	}
	if _, st := f.other.submitVideo(f.brandID, video, seenAll(seenDraft, drafts)); st != http.StatusOK {
		t.Fatalf("submit: status %d", st)
	}
	all := seenAll(seenVersion, drafts)
	for name, who := range map[string]*browser{"Editor": f.other, "Account Manager": f.manager, "Client Viewer": f.viewer, "unauthorized Brand Approver": f.approvers[1]} {
		if _, st := who.decideVideo(f.brandID, video, "approved", "", all); st != http.StatusForbidden {
			t.Errorf("%s decides: status %d, want 403", name, st)
		}
	}
	for name, c := range map[string]struct {
		video    int64
		packages []map[string]any
		status   int
	}{
		"no package":             {video, nil, http.StatusBadRequest},
		"no version":             {video, []map[string]any{{"packageId": drafts[0].ID, "version": 0}}, http.StatusBadRequest},
		"the same package twice": {video, append(all[:1:1], all[0]), http.StatusBadRequest},
		"an unknown package":     {video, append(all[:1:1], map[string]any{"packageId": 999999, "version": 1}), http.StatusNotFound},
		"another video":          {video + 999, all, http.StatusNotFound},
	} {
		if _, st := appr.decideVideo(f.brandID, c.video, "approved", "", c.packages); st != c.status {
			t.Errorf("%s: status %d, want %d", name, st, c.status)
		}
	}
	if n := f.rows("package_approvals"); n != 0 {
		t.Errorf("%d decisions stored by refused requests", n)
	}
}
