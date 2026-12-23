package api_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// envCaptioner is the env's Fake caption writer, with its answer editable by a test: it plays a Provider that cites
// what it should not.
type envCaptioner struct{ e *env }

func (c envCaptioner) Name() string { return c.e.captioner.Name() }
func (c envCaptioner) EstimateCaptionMicros(r provider.CaptionRequest) int64 {
	return c.e.captioner.EstimateCaptionMicros(r)
}
func (c envCaptioner) WriteCaption(ctx context.Context, r provider.CaptionRequest) (provider.Caption, error) {
	out, err := c.e.captioner.WriteCaption(ctx, r)
	if err == nil && c.e.editCaption != nil {
		c.e.editCaption(&out)
	}
	return out, err
}

type accountJSON struct {
	ID      int64  `json:"id"`
	Channel string `json:"channel"`
	Handle  string `json:"handle"`
	Mode    string `json:"mode"`
}

type packageJSON struct {
	ID                  int64       `json:"id"`
	VideoVersionID      int64       `json:"videoVersionId"`
	StoryboardVersionID int64       `json:"storyboardVersionId"`
	DurationMs          int64       `json:"durationMs"`
	Account             accountJSON `json:"account"`
	Variant             struct {
		ID         int64 `json:"id"`
		Position   int   `json:"position"`
		CampaignID int64 `json:"campaignId"`
	} `json:"variant"`
	Version           int    `json:"version"`
	Status            string `json:"status"`
	PublicationStatus string `json:"publicationStatus"`
	Caption           string `json:"caption"`
	CaptionSource     string `json:"captionSource"`
	Claims            []struct {
		ID      int64  `json:"id"`
		Version int    `json:"version"`
		Text    string `json:"text"`
	} `json:"claims"`
	CoverMs      int           `json:"coverMs"`
	AIDisclosure bool          `json:"aiDisclosure"`
	SubmittedAt  *time.Time    `json:"submittedAt"`
	Approval     *approvalJSON `json:"approval"`
}

func (p packageJSON) claimIDs() []int64 {
	ids := []int64{}
	for _, c := range p.Claims {
		ids = append(ids, c.ID)
	}
	return ids
}

type packagesJSON struct {
	CanManage       bool          `json:"canManage"`
	AutoPublication bool          `json:"autoPublication"`
	AutoSubmit      bool          `json:"autoSubmit"`
	Packages        []packageJSON `json:"packages"`
}

func (b *browser) recordAccount(brandID int64, channel, handle string) (accountJSON, int) {
	b.e.t.Helper()
	var a accountJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/accounts", brandID), map[string]any{"channel": channel, "handle": handle, "mode": "manual"}, &a)
	return a, st
}

func (b *browser) accounts(brandID int64) (accounts []accountJSON, canManage bool, status int) {
	b.e.t.Helper()
	var out struct {
		CanManage bool          `json:"canManage"`
		Accounts  []accountJSON `json:"accounts"`
	}
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/accounts", brandID), nil, &out)
	return out.Accounts, out.CanManage, st
}

// packages lists the Brand's packages, those of one Storyboard Version when storyboardVersionID is not 0.
func (b *browser) packages(brandID, storyboardVersionID int64) (packagesJSON, int) {
	b.e.t.Helper()
	path := fmt.Sprintf("/api/v1/brands/%d/publication-packages", brandID)
	if storyboardVersionID != 0 {
		path += fmt.Sprintf("?storyboardVersionId=%d", storyboardVersionID)
	}
	var out packagesJSON
	st := b.do("GET", path, nil, &out)
	return out, st
}

func (b *browser) editPackage(brandID, packageID int64, body map[string]any) (packageJSON, int) {
	b.e.t.Helper()
	var p packageJSON
	st := b.do("PUT", fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d", brandID, packageID), body, &p)
	return p, st
}

func (b *browser) submitPackage(brandID, packageID int64) (packageJSON, int) {
	b.e.t.Helper()
	var p packageJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d/submissions", brandID, packageID), nil, &p)
	return p, st
}

func (b *browser) draftCaption(brandID, packageID int64) (packageJSON, int) {
	b.e.t.Helper()
	var p packageJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d/caption-drafts", brandID, packageID), nil, &p)
	return p, st
}

func edit(caption string, claimIDs []int64, coverMs int) map[string]any {
	if claimIDs == nil {
		claimIDs = []int64{}
	}
	return map[string]any{"caption": caption, "claimIds": claimIDs, "coverMs": coverMs}
}

const claimText = "Kulit terasa lembap 24 jam"

// packageFixture is a produced Ad with an Approved Claim for the whole Brand and an Instagram and a TikTok account; no Video
// Version has passed Final Video QC yet.
type packageFixture struct {
	*qcFixture
	claimID   int64
	instagram accountJSON
	tiktok    accountJSON
}

func newPackageFixture(t *testing.T, opts ...func(*api.Config)) *packageFixture {
	t.Helper()
	f := &packageFixture{qcFixture: newQCFixture(t, opts...)}
	c, st := f.manager.createClaim(f.brandID, claimBody(claimText, wholeBrand))
	if st != http.StatusCreated {
		t.Fatalf("claim: status %d, %s", st, f.manager.body)
	}
	f.claimID = c.ID
	var st1, st2 int
	f.instagram, st1 = f.manager.recordAccount(f.brandID, "instagram", "@lumbung.oat")
	f.tiktok, st2 = f.manager.recordAccount(f.brandID, "tiktok", "@lumbung.oat")
	if st1 != http.StatusCreated || st2 != http.StatusCreated {
		t.Fatalf("accounts: status %d and %d, %s", st1, st2, f.manager.body)
	}
	return f
}

// passVariant assembles the Variant's Video Version and passes it in Final Video QC as the QC Reviewer.
func (f *packageFixture) passVariant(v versionJSON) videoVersionJSON {
	f.e.t.Helper()
	vv := f.assembleVersion(v)
	if r, st := f.qc.reviewVideo(f.brandID, vv.ID, passFinal()); st != http.StatusCreated || r.Result != "PASS" {
		f.e.t.Fatalf("review: status %d, %s", st, f.qc.body)
	}
	return vv
}

// draftPackage is the instagram package of the Variant, which passed Final Video QC.
func (f *packageFixture) draftPackage(v versionJSON, who *browser) packageJSON {
	f.e.t.Helper()
	list, st := who.packages(f.brandID, v.ID)
	if st != http.StatusOK {
		f.e.t.Fatalf("packages: status %d, %s", st, who.body)
	}
	for _, p := range list.Packages {
		if p.Account.ID == f.instagram.ID {
			return p
		}
	}
	f.e.t.Fatalf("no Instagram package for version %d: %s", v.ID, who.body)
	return packageJSON{}
}

func TestAccountManagerRecordsManualAccountsPerChannel(t *testing.T) {
	f := newCampaignFixture(t)
	a, st := f.manager.recordAccount(f.brandID, "instagram", "  @lumbung.oat ")
	if st != http.StatusCreated || a.Channel != "instagram" || a.Handle != "@lumbung.oat" || a.Mode != "manual" {
		t.Fatalf("record: status %d, %+v, %s", st, a, f.manager.body)
	}
	if _, st := f.manager.recordAccount(f.brandID, "tiktok", "@lumbung.oat"); st != http.StatusCreated {
		t.Fatalf("the same handle on another channel: status %d", st)
	}
	if _, st := f.manager.recordAccount(f.brandID, "instagram", "@LUMBUNG.oat"); st != http.StatusConflict || !strings.Contains(f.manager.body, "account_exists") {
		t.Errorf("same channel and handle ignoring case: status %d, %s", st, f.manager.body)
	}
	for name, body := range map[string]map[string]any{
		"unknown channel": {"channel": "myspace", "handle": "@x", "mode": "manual"},
		"api mode":        {"channel": "instagram", "handle": "@y", "mode": "api"},
		"no mode":         {"channel": "instagram", "handle": "@y"},
		"blank handle":    {"channel": "instagram", "handle": "  ", "mode": "manual"},
		"long handle":     {"channel": "instagram", "handle": strings.Repeat("a", 101), "mode": "manual"},
	} {
		if st := f.manager.do("POST", fmt.Sprintf("/api/v1/brands/%d/accounts", f.brandID), body, nil); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM brand_accounts WHERE brand_id = $1`, f.brandID); n != 2 {
		t.Errorf("%d accounts stored, want 2", n)
	}
	if got := f.e.auditActions(f.brandID, "brand_account.recorded"); len(got) != 2 {
		t.Errorf("recording is audited: %v", got)
	}

	list, canManage, st := f.manager.accounts(f.brandID)
	if st != http.StatusOK || !canManage || len(list) != 2 || list[0].Channel != "instagram" || list[1].Channel != "tiktok" {
		t.Errorf("manager list: status %d, %v, canManage %v", st, list, canManage)
	}
	if list, canManage, st := f.other.accounts(f.brandID); st != http.StatusOK || canManage || len(list) != 2 {
		t.Errorf("Editor list: status %d, %d accounts, canManage %v", st, len(list), canManage)
	}
	if _, st := f.other.recordAccount(f.brandID, "instagram", "@editor"); st != http.StatusForbidden {
		t.Errorf("Editor records an account: status %d, want 403", st)
	}
	if _, _, st := f.viewer.accounts(f.brandID); st != http.StatusForbidden {
		t.Errorf("Client Viewer lists accounts: status %d, want 403", st)
	}
}

func TestPassingFinalVideoQCMakesOneDraftPackagePerAccountWithAnAICaption(t *testing.T) {
	f := newPackageFixture(t)
	vv := f.passVariant(f.vs[0])

	list, st := f.other.packages(f.brandID, f.vs[0].ID)
	if st != http.StatusOK || len(list.Packages) != 2 || !list.CanManage {
		t.Fatalf("packages: status %d, %s", st, f.other.body)
	}
	channels := []string{}
	for _, p := range list.Packages {
		channels = append(channels, p.Account.Channel)
		if p.VideoVersionID != vv.ID || p.StoryboardVersionID != f.vs[0].ID || p.Version != 1 || p.Status != "draft" || !p.AIDisclosure || p.CoverMs != 0 || p.SubmittedAt != nil {
			t.Errorf("%s package: %+v", p.Account.Channel, p)
		}
		// The caption was drafted by the Fake writer from the Approved Claim, which it cites.
		if p.CaptionSource != "ai" || !strings.Contains(p.Caption, claimText) || !slices.Equal(p.claimIDs(), []int64{f.claimID}) || p.Claims[0].Text != claimText || p.Claims[0].Version != 1 {
			t.Errorf("%s caption: %+v", p.Account.Channel, p)
		}
	}
	slices.Sort(channels)
	if !slices.Equal(channels, []string{"instagram", "tiktok"}) {
		t.Errorf("channels %v, want one package each for instagram and tiktok", channels)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_packages WHERE video_version_id = $1`, vv.ID); n != 2 {
		t.Errorf("%d package rows, want 2", n)
	}
	if a := f.e.auditActions(f.brandID, "publication_package."); len(a) != 4 { // 2 created, 2 caption_drafted
		t.Errorf("package audit trail: %v", a)
	}
	// Each Provider call is one operation row with its estimated and actual cost, charged to the Variant (information only).
	if n := f.e.count(`SELECT count(*) FROM caption_drafts WHERE status = 'succeeded' AND provider = 'fake' AND estimated_cost_micros = 5000 AND actual_cost_micros = 5000 AND cost_source = 'provider'`); n != 2 {
		t.Errorf("%d succeeded caption operations, want 2", n)
	}
	if n := f.e.count(`SELECT COALESCE(sum(actual_micros), 0) FROM cost_ledger WHERE variant_id = $1 AND campaign_id IS NOT NULL AND NOT shared AND actual_micros = 5000`, list.Packages[0].Variant.ID); n != 10000 {
		t.Errorf("caption cost on the Variant: %d, want 10000", n)
	}
	if got := f.captioner().Calls(); got != 2 {
		t.Errorf("%d Provider calls, want one per package", got)
	}

	// A decision that fails makes no package, and nobody sees the Variant's other Video Version's packages in this list.
	second := f.assembleVersion(f.vs[1])
	bad := passFinal()
	bad["cta"] = "FAIL"
	if r, st := f.qc.reviewVideo(f.brandID, second.ID, bad); st != http.StatusCreated || r.Result != "FAIL" {
		t.Fatalf("failing review: status %d", st)
	}
	if list, _ := f.other.packages(f.brandID, f.vs[1].ID); len(list.Packages) != 0 {
		t.Errorf("a failed Video Version has packages: %s", f.other.body)
	}
	all, _ := f.manager.packages(f.brandID, 0)
	if len(all.Packages) != 2 {
		t.Errorf("Brand list: %d packages, want 2", len(all.Packages))
	}
}

func (f *packageFixture) captioner() *provider.Fake { return f.e.captioner }

func TestBrandWithoutAccountsGetsNoPackagesWhenQCPasses(t *testing.T) {
	f := newQCFixture(t)
	vv := f.assembleVersion(f.vs[0])
	if r, st := f.qc.reviewVideo(f.brandID, vv.ID, passFinal()); st != http.StatusCreated || r.Result != "PASS" {
		t.Fatalf("review: status %d", st)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_packages`); n != 0 {
		t.Errorf("%d packages without an account", n)
	}
	if got := f.e.captioner.Calls(); got != 0 {
		t.Errorf("%d paid Provider calls with nothing to caption", got)
	}
}

func TestCaptionMayCiteOnlyValidApprovedClaims(t *testing.T) {
	f := newPackageFixture(t)
	other := f.admin.createBrand(f.admin.createClient("Glow Lab").ID, "Glow Skin")
	foreign := f.e.seedClaim(other.ID)
	revoked, st := f.manager.createClaim(f.brandID, claimBody("Klaim dicabut", wholeBrand))
	if st != http.StatusCreated {
		t.Fatalf("claim: status %d", st)
	}
	if _, st := f.manager.revokeClaim(f.brandID, revoked.ID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}

	// A Provider that cites a Claim of another Brand, and one that was revoked, is refused and saves nothing, but the call is paid.
	f.e.editCaption = func(c *provider.Caption) { c.ClaimIDs = []int64{foreign, revoked.ID} }
	f.passVariant(f.vs[0]) // the automatic draft is refused; the decision stands
	p := f.draftPackage(f.vs[0], f.other)
	if p.Caption != "" || p.CaptionSource != "none" || len(p.Claims) != 0 {
		t.Fatalf("a refused caption was saved: %+v", p)
	}
	if n := f.e.count(`SELECT count(*) FROM caption_drafts WHERE status = 'failed' AND failure_code = 'claims' AND actual_cost_micros = 5000`); n != 2 {
		t.Errorf("%d refused operations on record, want 2 (one per package)", n)
	}
	got, st := f.other.draftCaption(f.brandID, p.ID)
	if st != http.StatusUnprocessableEntity || !strings.Contains(f.other.body, `"caption_claim_not_approved"`) || !strings.Contains(f.other.body, fmt.Sprint(revoked.ID)) || !strings.Contains(f.other.body, fmt.Sprint(foreign)) {
		t.Errorf("draft citing invalid Claims: status %d, %s", st, f.other.body)
	}
	if got.Caption != "" {
		t.Errorf("caption saved: %+v", got)
	}
	if n := f.e.count(`SELECT count(*) FROM caption_drafts WHERE status = 'failed' AND failure_code = 'claims'`); n != 3 {
		t.Errorf("the repeated paid call is on record too: %d refused operations, want 3", n)
	}

	// The same writer, behaving, drafts the caption on request.
	f.e.editCaption = nil
	p, st = f.other.draftCaption(f.brandID, p.ID)
	if st != http.StatusOK || p.CaptionSource != "ai" || !slices.Equal(p.claimIDs(), []int64{f.claimID}) {
		t.Fatalf("draft: status %d, %+v, %s", st, p, f.other.body)
	}

	// An Editor's own caption is held to the same rule: only valid Approved Claims may be cited.
	for name, ids := range map[string][]int64{"another Brand's Claim": {foreign}, "a revoked Claim": {revoked.ID}, "an unknown Claim": {999999}, "valid and invalid": {f.claimID, revoked.ID}} {
		if _, st := f.other.editPackage(f.brandID, p.ID, edit("Klaim bebas", ids, 0)); st != http.StatusUnprocessableEntity || !strings.Contains(f.other.body, `"caption_claim_not_approved"`) {
			t.Errorf("edit citing %s: status %d, %s", name, st, f.other.body)
		}
	}
	if q := f.draftPackage(f.vs[0], f.other); q.Caption != p.Caption || !slices.Equal(q.claimIDs(), []int64{f.claimID}) {
		t.Errorf("a refused edit changed the package: %+v", q)
	}
	if _, st := f.other.editPackage(f.brandID, p.ID, edit("Kulit lembap, tanpa klaim", nil, 0)); st != http.StatusOK {
		t.Errorf("a caption that cites nothing: status %d", st)
	}
}

func TestPackagesNeverDisableAIDisclosure(t *testing.T) {
	f := newPackageFixture(t)
	f.passVariant(f.vs[0])
	p := f.draftPackage(f.vs[0], f.other)

	body := edit("Serum Rose lembap seharian", []int64{f.claimID}, 0)
	body["aiDisclosure"] = false
	got, st := f.other.editPackage(f.brandID, p.ID, body)
	if st != http.StatusOK || !got.AIDisclosure {
		t.Errorf("a request to turn it off: status %d, %+v", st, got)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_package_versions WHERE NOT ai_disclosure`); n != 0 {
		t.Errorf("%d versions with AI Disclosure off", n)
	}
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE publication_package_versions SET ai_disclosure = false`); err == nil {
		t.Error("the database accepted a version with AI Disclosure off")
	}
}

func TestDraftPackagesAreEditableAndSubmittedOnesChangeOnlyByNewVersion(t *testing.T) {
	f := newPackageFixture(t)
	vv := f.passVariant(f.vs[0])
	p := f.draftPackage(f.vs[0], f.other)

	// A draft is edited in place: caption, cited Claim and cover.
	cover := int(vv.DurationMs / 2)
	edited, st := f.other.editPackage(f.brandID, p.ID, edit("Serum Rose lembap seharian #ad", []int64{f.claimID}, cover))
	if st != http.StatusOK || edited.Version != 1 || edited.Status != "draft" || edited.Caption != "Serum Rose lembap seharian #ad" || edited.CaptionSource != "editor" || edited.CoverMs != cover || !slices.Equal(edited.claimIDs(), []int64{f.claimID}) {
		t.Fatalf("edit: status %d, %+v, %s", st, edited, f.other.body)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_package_versions WHERE package_id = $1`, p.ID); n != 1 {
		t.Errorf("%d versions after editing a draft, want 1", n)
	}
	// Only the cover changes: the caption keeps its source.
	if again, st := f.other.editPackage(f.brandID, p.ID, edit(edited.Caption, []int64{f.claimID}, 0)); st != http.StatusOK || again.CaptionSource != "editor" || again.CoverMs != 0 {
		t.Errorf("cover only: status %d, %+v", st, again)
	}

	for name, body := range map[string]map[string]any{
		"cover past the end":   edit("x", nil, int(vv.DurationMs)+1),
		"negative cover":       edit("x", nil, -1),
		"caption too long":     edit(strings.Repeat("a", 2201), nil, 0),
		"too many Claims":      edit("x", slices.Repeat([]int64{f.claimID}, 11), 0),
		"Claim ID not integer": {"caption": "x", "claimIds": []string{"a"}, "coverMs": 0},
	} {
		if _, st := f.other.editPackage(f.brandID, p.ID, body); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if _, st := f.other.submitPackage(f.brandID, p.ID); st != http.StatusOK {
		t.Fatalf("submit: status %d, %s", st, f.other.body)
	}
	sub, _ := f.other.packages(f.brandID, f.vs[0].ID)
	var v1 packageJSON
	for _, q := range sub.Packages {
		if q.ID == p.ID {
			v1 = q
		}
	}
	if v1.Status != "submitted" || v1.SubmittedAt == nil || v1.Version != 1 {
		t.Fatalf("submitted package: %+v", v1)
	}
	if _, st := f.other.submitPackage(f.brandID, p.ID); st != http.StatusConflict || !strings.Contains(f.other.body, "package_not_draft") {
		t.Errorf("second submit: status %d, %s", st, f.other.body)
	}
	if _, st := f.other.draftCaption(f.brandID, p.ID); st != http.StatusConflict || !strings.Contains(f.other.body, "package_not_draft") {
		t.Errorf("AI draft on a submitted package: status %d, %s", st, f.other.body)
	}

	// Any change after submission is the next version; the submitted one stays as it was.
	next, st := f.other.editPackage(f.brandID, p.ID, edit("Versi dua", []int64{f.claimID}, 0))
	if st != http.StatusCreated || next.Version != 2 || next.Status != "draft" || next.Caption != "Versi dua" || next.SubmittedAt != nil || !next.AIDisclosure {
		t.Fatalf("change after submit: status %d, %+v, %s", st, next, f.other.body)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_package_versions WHERE package_id = $1 AND version = 1 AND status = 'submitted' AND caption = $2 AND cover_ms = 0`, p.ID, v1.Caption); n != 1 {
		t.Errorf("version 1 changed")
	}
	if n := f.e.count(`SELECT count(*) FROM publication_package_claims c JOIN publication_package_versions v ON v.id = c.package_version_id WHERE v.package_id = $1`, p.ID); n != 2 {
		t.Errorf("%d citations over both versions, want 1 each", n)
	}
	// The new draft is editable in place again, and the list shows the newest version of the package.
	if again, st := f.other.editPackage(f.brandID, p.ID, edit("Versi dua, revisi", nil, 0)); st != http.StatusOK || again.Version != 2 {
		t.Errorf("edit of version 2: status %d, %+v", st, again)
	}
	if q := f.draftPackage(f.vs[0], f.manager); q.Version != 2 || q.Caption != "Versi dua, revisi" {
		t.Errorf("list shows %+v", q)
	}
	if a := f.e.auditActions(f.brandID, "publication_package."); !slices.Contains(a, "publication_package.submitted") || !slices.Contains(a, "publication_package.versioned") || !slices.Contains(a, "publication_package.edited") {
		t.Errorf("package audit trail: %v", a)
	}

	// A package with no caption is not submitted.
	blank := f.draftPackage(f.vs[0], f.other)
	for _, q := range sub.Packages {
		if q.ID != p.ID {
			blank = q
		}
	}
	if _, st := f.other.editPackage(f.brandID, blank.ID, edit("", nil, 0)); st != http.StatusOK {
		t.Fatalf("clear caption: status %d", st)
	}
	if _, st := f.other.submitPackage(f.brandID, blank.ID); st != http.StatusConflict || !strings.Contains(f.other.body, "caption_required") {
		t.Errorf("submit with no caption: status %d, %s", st, f.other.body)
	}
}

func TestConcurrentChangesAfterSubmissionMakeOneNextVersion(t *testing.T) {
	f := newPackageFixture(t)
	f.passVariant(f.vs[0])
	p := f.draftPackage(f.vs[0], f.other)
	if _, st := f.other.submitPackage(f.brandID, p.ID); st != http.StatusOK {
		t.Fatalf("submit: status %d", st)
	}
	editors := []*browser{f.other, f.manager}
	statuses := make(chan int, len(editors))
	for i, who := range editors {
		go func() {
			var out packageJSON
			statuses <- who.do("PUT", fmt.Sprintf("/api/v1/brands/%d/publication-packages/%d", f.brandID, p.ID), edit(fmt.Sprintf("Revisi %d", i), nil, 0), &out)
		}()
	}
	got := []int{<-statuses, <-statuses}
	slices.Sort(got)
	// One request makes version 2; the other finds that draft and edits it in place.
	if !slices.Equal(got, []int{http.StatusOK, http.StatusCreated}) {
		t.Errorf("statuses %v, want one 201 and one 200", got)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_package_versions WHERE package_id = $1`, p.ID); n != 2 {
		t.Errorf("%d versions, want 2", n)
	}
}

func TestCaptionProviderFailuresLeaveTheDecisionAndAnEditableDraft(t *testing.T) {
	f := newPackageFixture(t)
	f.e.captioner.Mode = provider.FakeAmbiguous
	f.passVariant(f.vs[0]) // the review stands although the automatic caption is unknown
	p := f.draftPackage(f.vs[0], f.other)
	if p.Caption != "" || p.Status != "draft" {
		t.Fatalf("package after a failed caption: %+v", p)
	}
	if n := f.e.count(`SELECT count(*) FROM caption_drafts WHERE status = 'failed' AND failure_code = 'outcome_unknown' AND actual_cost_micros IS NULL`); n != 2 {
		t.Errorf("%d operations on record as unknown, want 2", n)
	}
	// An uncertain outcome is shown as such and never retried by the server.
	calls := f.e.captioner.Calls()
	if _, st := f.other.draftCaption(f.brandID, p.ID); st != http.StatusBadGateway || !strings.Contains(f.other.body, "caption_outcome_unknown") {
		t.Errorf("ambiguous: status %d, %s", st, f.other.body)
	}
	if got := f.e.captioner.Calls(); got != calls+1 {
		t.Errorf("one request made %d Provider calls", got-calls)
	}
	f.e.captioner.Mode = provider.FakeReject
	if _, st := f.other.draftCaption(f.brandID, p.ID); st != http.StatusBadGateway || !strings.Contains(f.other.body, "caption_provider_failed") {
		t.Errorf("rejected: status %d, %s", st, f.other.body)
	}
	if got, st := f.other.editPackage(f.brandID, p.ID, edit("Ditulis sendiri", nil, 0)); st != http.StatusOK || got.CaptionSource != "editor" {
		t.Errorf("the Editor writes it by hand: status %d, %+v", st, got)
	}
	if a := f.e.auditActions(f.brandID, "publication_package.caption_failed"); len(a) != 4 { // 2 automatic, 2 asked for
		t.Errorf("failed caption drafts on record: %v", a)
	}
}

// A draft still running for the version stops a second paid call; one left pending by a crash stops counting after ten minutes.
func TestOnlyOneCaptionDraftOfAVersionRunsAtATime(t *testing.T) {
	f := newPackageFixture(t)
	f.passVariant(f.vs[0])
	p := f.draftPackage(f.vs[0], f.other)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := f.e.pool.Exec(t.Context(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	pending := func(age string) {
		exec(`UPDATE caption_drafts SET status = 'failed', failure_code = 'provider_failed' WHERE status = 'pending'`)
		exec(`INSERT INTO caption_drafts (brand_id, package_version_id, status, provider, estimated_cost_micros, created_by, created_at)
			SELECT brand_id, id, 'pending', 'fake', 5000, created_by, now() - $1::interval FROM publication_package_versions WHERE package_id = $2 AND status = 'draft'`, age, p.ID)
	}
	pending("1 minute")
	calls := f.e.captioner.Calls()
	if _, st := f.other.draftCaption(f.brandID, p.ID); st != http.StatusConflict || !strings.Contains(f.other.body, "caption_in_flight") {
		t.Errorf("second draft while one runs: status %d, %s", st, f.other.body)
	}
	if got := f.e.captioner.Calls(); got != calls {
		t.Errorf("the refused request made %d Provider calls", got-calls)
	}
	pending("11 minutes")
	if _, st := f.other.draftCaption(f.brandID, p.ID); st != http.StatusOK {
		t.Errorf("draft after a stale pending one: status %d, %s", st, f.other.body)
	}
}

func TestCaptionDraftAnswers503WithoutAWriter(t *testing.T) {
	f := newStoryboardFixture(t, func(c *api.Config) { c.Captioner = nil })
	v := f.versions(f.other, f.ad(f.other, "Pesan", 1))[0]
	account, _ := f.manager.recordAccount(f.brandID, "instagram", "@lumbung.oat")
	packageID := f.e.seedPackage(f.brandID, v.ID, account.ID)
	if _, st := f.other.draftCaption(f.brandID, packageID); st != http.StatusServiceUnavailable || !strings.Contains(f.other.body, "captioner_unavailable") {
		t.Errorf("no writer: status %d, %s", st, f.other.body)
	}
	if got, st := f.other.editPackage(f.brandID, packageID, edit("Ditulis sendiri", nil, 0)); st != http.StatusOK || got.CaptionSource != "editor" {
		t.Errorf("by hand: status %d, %+v", st, got)
	}
}

// seedPackage inserts a Video Version of the Storyboard Version and a draft package of it for the account, straight into the
// database, as a fixture that needs no assembly and no Final Video QC.
func (e *env) seedPackage(brandID, storyboardVersionID, accountID int64) (packageID int64) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.t.Context(), `WITH vv AS (
			INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest)
			SELECT $1, $2, COALESCE(max(version), 0) + 1, '', 'seed', '', 'seed', 1, 10000, '{}' FROM video_versions WHERE storyboard_version_id = $2 RETURNING id
		), p AS (
			INSERT INTO publication_packages (brand_id, video_version_id, account_id) SELECT $1, id, $3 FROM vv RETURNING id
		), v AS (
			INSERT INTO publication_package_versions (brand_id, package_id, version, status, created_by)
			SELECT $1, id, 1, 'draft', (SELECT id FROM users WHERE email = $4) FROM p
		) SELECT id FROM p`, brandID, storyboardVersionID, accountID, adminEmail).Scan(&packageID); err != nil {
		e.t.Fatal(err)
	}
	return packageID
}

func TestOnlyEditorAndAccountManagerChangePackages(t *testing.T) {
	f := newPackageFixture(t)
	f.passVariant(f.vs[0])
	p := f.draftPackage(f.vs[0], f.other)
	for name, who := range map[string]*browser{"QC Reviewer": f.qc, "Client Viewer": f.viewer} {
		if _, st := who.editPackage(f.brandID, p.ID, edit("x", nil, 0)); st != http.StatusForbidden {
			t.Errorf("%s edits: status %d, want 403", name, st)
		}
		if _, st := who.submitPackage(f.brandID, p.ID); st != http.StatusForbidden {
			t.Errorf("%s submits: status %d, want 403", name, st)
		}
		if _, st := who.draftCaption(f.brandID, p.ID); st != http.StatusForbidden {
			t.Errorf("%s drafts a caption: status %d, %s", name, st, who.body)
		}
	}
	if list, st := f.qc.packages(f.brandID, 0); st != http.StatusOK || list.CanManage || len(list.Packages) != 2 {
		t.Errorf("QC Reviewer reads: status %d, %+v", st, list)
	}
	if _, st := f.viewer.packages(f.brandID, 0); st != http.StatusForbidden {
		t.Errorf("Client Viewer reads: status %d, want 403", st)
	}
	if st := f.manager.do("GET", fmt.Sprintf("/api/v1/brands/%d/publication-packages?storyboardVersionId=abc", f.brandID), nil, nil); st != http.StatusBadRequest {
		t.Errorf("bad filter: status %d, want 400", st)
	}
	if _, st := f.manager.editPackage(f.brandID, p.ID, edit("Ditulis Account Manager", nil, 0)); st != http.StatusOK {
		t.Errorf("Account Manager edits: status %d", st)
	}
}
