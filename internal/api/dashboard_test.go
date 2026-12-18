package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Ticket #147: the Dashboard's Campaign section is one endpoint with filters, an approved Deliverable count and a published
// Post count, each traceable to its records.

type dashRowJSON struct {
	ID                    int64  `json:"id"`
	Name                  string `json:"name"`
	BrandID               int64  `json:"brandId"`
	BrandName             string `json:"brandName"`
	ClientID              int64  `json:"clientId"`
	ClientName            string `json:"clientName"`
	Deadline              string `json:"deadline"`
	DeliverableTarget     int    `json:"deliverableTarget"`
	DeliverablesDelivered int    `json:"deliverablesDelivered"`
	Held                  bool   `json:"held"`
}

type dashJSON struct {
	Campaigns []dashRowJSON `json:"campaigns"`
	Totals    struct {
		ApprovedDeliverables int `json:"approvedDeliverables"`
		PublishedPosts       int `json:"publishedPosts"`
	} `json:"totals"`
	Owners []struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
	} `json:"owners"`
}

func (d dashJSON) names() []string {
	out := []string{}
	for _, c := range d.Campaigns {
		out = append(out, c.Name)
	}
	return out
}

func (b *browser) dashboard(query string) (dashJSON, int) {
	b.e.t.Helper()
	var d dashJSON
	st := b.do("GET", "/api/v1/dashboard/campaigns?"+query, nil, &d)
	return d, st
}

type dashRecordJSON struct {
	CampaignID   int64  `json:"campaignId"`
	CampaignName string `json:"campaignName"`
	BrandID      int64  `json:"brandId"`
	VariantID    int64  `json:"variantId"`
}

// records reads the list behind a total: "deliverables" or "posts".
func (b *browser) dashboardRecords(kind, query string) ([]dashRecordJSON, int) {
	b.e.t.Helper()
	var out map[string][]dashRecordJSON
	st := b.do("GET", "/api/v1/dashboard/"+kind+"?"+query, nil, &out)
	return out[kind], st
}

// dashFixture seeds Campaigns and what hangs off them straight into the database: a Campaign made through the API would need
// a locked Character, a Storyboard and a Final Video QC pass for every Variant.
type dashFixture struct {
	e       *env
	version int64
	account map[int64][2]int64 // Brand to its Instagram and TikTok account
}

func newDashFixture(e *env) *dashFixture {
	e.t.Helper()
	f := &dashFixture{e: e, account: map[int64][2]int64{}}
	if err := e.pool.QueryRow(e.t.Context(), `WITH c AS (
			INSERT INTO characters (name, created_by) VALUES ('Nadia', (SELECT id FROM users ORDER BY id LIMIT 1)) RETURNING id
		) INSERT INTO character_versions (character_id, version, created_by) SELECT id, 1, (SELECT id FROM users ORDER BY id LIMIT 1) FROM c RETURNING id`).Scan(&f.version); err != nil {
		e.t.Fatal(err)
	}
	return f
}

func (f *dashFixture) exec(sql string, args ...any) {
	f.e.t.Helper()
	if _, err := f.e.pool.Exec(f.e.t.Context(), sql, args...); err != nil {
		f.e.t.Fatal(err)
	}
}

func (f *dashFixture) id(sql string, args ...any) (id int64) {
	f.e.t.Helper()
	if err := f.e.pool.QueryRow(f.e.t.Context(), sql, args...).Scan(&id); err != nil {
		f.e.t.Fatal(err)
	}
	return id
}

func (f *dashFixture) accounts(brandID int64) [2]int64 {
	f.e.t.Helper()
	if a, ok := f.account[brandID]; ok {
		return a
	}
	var a [2]int64
	for i, channel := range []string{"instagram", "tiktok"} {
		a[i] = f.id(`INSERT INTO brand_accounts (brand_id, channel, handle, created_by) VALUES ($1, $2, 'lumbung', (SELECT id FROM users ORDER BY id LIMIT 1)) RETURNING id`, brandID, channel)
	}
	f.account[brandID] = a
	return a
}

func (f *dashFixture) campaign(brandID int64, name, owner, deadline string) int64 {
	f.e.t.Helper()
	return f.id(`INSERT INTO campaigns (brand_id, name, goal, audience, channels, target_duration_seconds, language, tone, cta, deadline, deliverable_target, default_character_version_id, created_by)
		VALUES ($1, $2, 'Goal', 'Audience', ARRAY['instagram', 'tiktok'], 30, 'id', 'Tone', 'CTA', $4::date, 6, $5, (SELECT id FROM users WHERE email = $3)) RETURNING id`,
		brandID, name, owner, deadline, f.version)
}

// variant adds an Ad with one Variant to the Campaign, a Video Version of it and one submitted package per channel (1 = Instagram
// only, 2 = both). decision is the Approval it got: "approved", "revision_requested" or "" for none. It returns the Variant and the
// package versions in channel order.
func (f *dashFixture) variant(brandID, campaignID int64, channels int, decision string) (variantID int64, versions []int64) {
	f.e.t.Helper()
	adID := f.id(`INSERT INTO ads (brand_id, campaign_id, core_message, character_version_id, created_by) VALUES ($1, $2, 'Pesan', $3, (SELECT id FROM users ORDER BY id LIMIT 1)) RETURNING id`, brandID, campaignID, f.version)
	variantID = f.id(`INSERT INTO variants (brand_id, ad_id, position) VALUES ($1, $2, 1) RETURNING id`, brandID, adID)
	sb := f.id(`INSERT INTO storyboard_versions (brand_id, variant_id, version, created_by) VALUES ($1, $2, 1, (SELECT id FROM users ORDER BY id LIMIT 1)) RETURNING id`, brandID, variantID)
	video := f.id(`INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest)
		VALUES ($1, $2, 1, 'k', 'u', 's', 'c', 1, 1, '{}') RETURNING id`, brandID, sb)
	accounts := f.accounts(brandID)
	for _, account := range accounts[:channels] {
		pkg := f.id(`INSERT INTO publication_packages (brand_id, video_version_id, account_id) VALUES ($1, $2, $3) RETURNING id`, brandID, video, account)
		pv := f.id(`INSERT INTO publication_package_versions (brand_id, package_id, version, status, created_by, submitted_by, submitted_at, mandate_id)
			VALUES ($1, $2, 1, 'submitted', (SELECT id FROM users ORDER BY id LIMIT 1), (SELECT id FROM users ORDER BY id LIMIT 1), now(),
			        (SELECT max(id) FROM brand_mandate_versions WHERE brand_id = $1)) RETURNING id`, brandID, pkg)
		if decision != "" {
			f.exec(`INSERT INTO package_approvals (brand_id, package_version_id, approver_id, mandate_id, decision, comment, completes)
				VALUES ($1, $2, (SELECT id FROM users ORDER BY id LIMIT 1), (SELECT mandate_id FROM publication_package_versions WHERE id = $2), $3, CASE WHEN $3 = 'approved' THEN '' ELSE 'Cover' END, $3 = 'approved')`, brandID, pv, decision)
		}
		versions = append(versions, pv)
	}
	return variantID, versions
}

// intent schedules the package version in the given status; a published one has its post ID and time.
func (f *dashFixture) intent(brandID, versionID int64, status string) int64 {
	f.e.t.Helper()
	return f.id(`INSERT INTO publication_intents (brand_id, package_id, package_version_id, account_id, local_time, time_zone, scheduled_at, status, external_post_id, created_by, published_at)
		SELECT v.brand_id, v.package_id, v.id, p.account_id, now(), 'Asia/Jakarta', now(), $2::text, CASE WHEN $2::text = 'published' THEN 'post-' || v.id END, v.created_by, CASE WHEN $2::text = 'published' THEN now() END
		FROM publication_package_versions v JOIN publication_packages p ON p.id = v.package_id AND p.brand_id = v.brand_id WHERE v.id = $1 AND v.brand_id = $3 RETURNING id`, versionID, status, brandID)
}

func (f *dashFixture) hold(brandID, intentID int64, reasons ...string) {
	f.e.t.Helper()
	for _, r := range reasons {
		f.exec(`INSERT INTO publication_holds (brand_id, intent_id, reason) VALUES ($1, $2, $3)`, brandID, intentID, r)
	}
}

func (f *dashFixture) takedown(brandID, intentID int64, status string) {
	f.e.t.Helper()
	f.exec(`INSERT INTO takedown_tasks (brand_id, intent_id, reasons, external_post_id, status, completed_by, completed_at)
		VALUES ($1, $2, ARRAY['claim_revoked'], 'post', $3::text, CASE WHEN $3::text = 'done' THEN (SELECT id FROM users ORDER BY id LIMIT 1) END, CASE WHEN $3::text = 'done' THEN now() END)`, brandID, intentID, status)
}

type dashWorld struct {
	e                *env
	admin, am1, am2  *browser
	viewer           *browser
	a1, a2, b1, b2   brandJSON
	clientA, clientB clientJSON
}

// dashboardWorld is two Clients with four Brands. am1 is assigned to a1, a2 and b1 (not b2); am2 owns two Campaigns but is
// assigned nowhere; the Client Viewer sees a1 only.
//
//	Campaign  Brand  Owner  Deadline    Deliverables  Posts  Held material
//	Serum     a1     am1    2027-01-10  1             2      none (one Variant on two channels, both published)
//	Toner     a1     am2    2027-03-01  0             0      two held intents, one with two holds
//	Masker    a2     am1    2027-02-01  1             1      an open Takedown Task on its post
//	Lip Tint  b1     am2    2027-02-15  1             1      a Takedown Task that is done
//	Body Wash b2     am1    2027-01-05  1             1      none (am1 has no assignment on b2)
func dashboardWorld(t *testing.T) *dashWorld {
	t.Helper()
	e := newEnv(t)
	w := &dashWorld{e: e, admin: e.bootstrapAdmin()}
	w.admin.signIn(adminEmail, adminPassword)
	w.am1 = e.signedIn("am1@agency.test", "account_manager")
	w.am2 = e.signedIn("am2@agency.test", "account_manager")
	w.viewer = e.signedIn("viewer@mitra.test", "")
	w.clientA, w.clientB = w.admin.createClient("Kopi Lereng"), w.admin.createClient("Glow Lab")
	w.a1, w.a2 = w.admin.createBrand(w.clientA.ID, "Kopi Pagi"), w.admin.createBrand(w.clientA.ID, "Kopi Senja")
	w.b1, w.b2 = w.admin.createBrand(w.clientB.ID, "Glow Skin"), w.admin.createBrand(w.clientB.ID, "Glow Body")
	for _, b := range []brandJSON{w.a1, w.a2, w.b1} {
		if st := w.admin.grant(b.ID, "am1@agency.test", "account_manager"); st != http.StatusNoContent {
			t.Fatalf("assign am1: status %d", st)
		}
	}
	if st := w.admin.grant(w.a1.ID, "viewer@mitra.test", "client_viewer"); st != http.StatusNoContent {
		t.Fatalf("assign viewer: status %d", st)
	}

	f := newDashFixture(e)
	serum := f.campaign(w.a1.ID, "Serum", "am1@agency.test", "2027-01-10")
	toner := f.campaign(w.a1.ID, "Toner", "am2@agency.test", "2027-03-01")
	masker := f.campaign(w.a2.ID, "Masker", "am1@agency.test", "2027-02-01")
	lip := f.campaign(w.b1.ID, "Lip Tint", "am2@agency.test", "2027-02-15")
	wash := f.campaign(w.b2.ID, "Body Wash", "am1@agency.test", "2027-01-05")

	// Serum: one Variant, two approved packages, two channels, two Posts. A second Variant is blocked by a Revision Request.
	_, pvs := f.variant(w.a1.ID, serum, 2, "approved")
	f.intent(w.a1.ID, pvs[0], "published")
	f.intent(w.a1.ID, pvs[1], "published")
	f.variant(w.a1.ID, serum, 1, "revision_requested")
	// Toner: nothing approved; both packages are held, one for two reasons.
	_, pvs = f.variant(w.a1.ID, toner, 2, "revision_requested")
	f.hold(w.a1.ID, f.intent(w.a1.ID, pvs[0], "held"), "usage_grant_expired", "claim_revoked")
	f.hold(w.a1.ID, f.intent(w.a1.ID, pvs[1], "held"), "approval_withdrawn")
	// Masker: approved and published, with a Takedown Task still open.
	_, pvs = f.variant(w.a2.ID, masker, 1, "approved")
	f.takedown(w.a2.ID, f.intent(w.a2.ID, pvs[0], "published"), "open")
	// Lip Tint: approved and published; its Takedown Task is done, so nothing is held.
	_, pvs = f.variant(w.b1.ID, lip, 1, "approved")
	f.takedown(w.b1.ID, f.intent(w.b1.ID, pvs[0], "published"), "done")
	// Body Wash is in a Brand am1 is not assigned to.
	_, pvs = f.variant(w.b2.ID, wash, 1, "approved")
	f.intent(w.b2.ID, pvs[0], "published")
	return w
}

func TestEachDashboardFilterWorksAloneAndTheTotalsCoverExactlyTheFilteredRows(t *testing.T) {
	w := dashboardWorld(t)
	am1, am2 := w.e.userID("am1@agency.test"), w.e.userID("am2@agency.test")
	for _, tc := range []struct {
		name, query         string
		campaigns           []string // by nearest deadline first
		deliverables, posts int
	}{
		{"no filter", "", []string{"Serum", "Masker", "Lip Tint", "Toner"}, 3, 4},
		{"Client", fmt.Sprintf("clientId=%d", w.clientA.ID), []string{"Serum", "Masker", "Toner"}, 2, 3},
		{"Brand", fmt.Sprintf("brandId=%d", w.a1.ID), []string{"Serum", "Toner"}, 1, 2},
		{"owner", fmt.Sprintf("ownerId=%d", am2), []string{"Lip Tint", "Toner"}, 1, 1},
		{"deadline on or before", "deadline=2027-02-01", []string{"Serum", "Masker"}, 2, 3},
		{"held material", "held=true", []string{"Masker", "Toner"}, 1, 1},
		{"held false is no filter", "held=false", []string{"Serum", "Masker", "Lip Tint", "Toner"}, 3, 4},
		{"Client and held", fmt.Sprintf("clientId=%d&held=true", w.clientA.ID), []string{"Masker", "Toner"}, 1, 1},
		{"Brand and held", fmt.Sprintf("brandId=%d&held=true", w.a1.ID), []string{"Toner"}, 0, 0},
		{"owner and held", fmt.Sprintf("ownerId=%d&held=true", am1), []string{"Masker"}, 1, 1},
		{"Client, owner and deadline", fmt.Sprintf("clientId=%d&ownerId=%d&deadline=2027-02-01", w.clientA.ID, am1), []string{"Serum", "Masker"}, 2, 3},
		{"filters that exclude each other", fmt.Sprintf("brandId=%d&ownerId=%d", w.a2.ID, am2), []string{}, 0, 0},
		{"a Brand the person is not assigned to", fmt.Sprintf("brandId=%d", w.b2.ID), []string{}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, st := w.am1.dashboard(tc.query)
			if st != http.StatusOK {
				t.Fatalf("status %d, %s", st, w.am1.body)
			}
			if !slices.Equal(got.names(), tc.campaigns) || got.Totals.ApprovedDeliverables != tc.deliverables || got.Totals.PublishedPosts != tc.posts {
				t.Errorf("rows %v, %d Deliverables, %d Posts; want %v, %d, %d", got.names(), got.Totals.ApprovedDeliverables, got.Totals.PublishedPosts, tc.campaigns, tc.deliverables, tc.posts)
			}
			// Each total opens the list of the records it counts, over the same filtered rows.
			ids := map[int64]bool{}
			for _, c := range got.Campaigns {
				ids[c.ID] = true
			}
			deliverables, st1 := w.am1.dashboardRecords("deliverables", tc.query)
			posts, st2 := w.am1.dashboardRecords("posts", tc.query)
			if st1 != http.StatusOK || st2 != http.StatusOK || len(deliverables) != tc.deliverables || len(posts) != tc.posts {
				t.Fatalf("records: status %d and %d, %d Deliverables and %d Posts, want %d and %d (%s)", st1, st2, len(deliverables), len(posts), tc.deliverables, tc.posts, w.am1.body)
			}
			for _, r := range append(deliverables, posts...) {
				if !ids[r.CampaignID] || r.CampaignName == "" || r.BrandID == 0 || r.VariantID == 0 {
					t.Errorf("record %+v is not of a filtered Campaign", r)
				}
			}
		})
	}
}

func TestADashboardRowCarriesItsBrandClientDeliverablesAndHeldFlag(t *testing.T) {
	w := dashboardWorld(t)
	got, st := w.am1.dashboard("")
	if st != http.StatusOK || len(got.Campaigns) != 4 {
		t.Fatalf("status %d, %+v", st, got)
	}
	want := dashRowJSON{Name: "Masker", BrandID: w.a2.ID, BrandName: "Kopi Senja", ClientID: w.clientA.ID, ClientName: "Kopi Lereng", Deadline: "2027-02-01", DeliverableTarget: 6, DeliverablesDelivered: 1, Held: true}
	row := got.Campaigns[1]
	row.ID = 0
	if row != want {
		t.Errorf("Masker row %+v, want %+v", row, want)
	}
	for _, c := range got.Campaigns {
		if c.Held != (c.Name == "Masker" || c.Name == "Toner") {
			t.Errorf("%s held = %v", c.Name, c.Held)
		}
	}
	if len(got.Owners) != 2 || got.Owners[0].Email != "am1@agency.test" || got.Owners[1].Email != "am2@agency.test" {
		t.Errorf("owners %+v", got.Owners)
	}
}

func TestAVariantOnTwoChannelsIsOneDeliverableAndItsPostsAreCountedApart(t *testing.T) {
	w := dashboardWorld(t)
	got, _ := w.am1.dashboard(fmt.Sprintf("brandId=%d", w.a1.ID))
	// Serum: one approved Variant with two approved packages and two channels, plus a blocked Variant; Toner has none.
	if got.Totals.ApprovedDeliverables != 1 || got.Totals.PublishedPosts != 2 {
		t.Errorf("%+v", got.Totals)
	}
	if got.Campaigns[0].Name != "Serum" || got.Campaigns[0].DeliverablesDelivered != 1 {
		t.Errorf("Serum row %+v", got.Campaigns[0])
	}
	posts, _ := w.am1.dashboardRecords("posts", fmt.Sprintf("brandId=%d", w.a1.ID))
	deliverables, _ := w.am1.dashboardRecords("deliverables", fmt.Sprintf("brandId=%d", w.a1.ID))
	if len(posts) != 2 || len(deliverables) != 1 || posts[0].VariantID != deliverables[0].VariantID || posts[1].VariantID != deliverables[0].VariantID {
		t.Errorf("posts %+v, deliverables %+v", posts, deliverables)
	}
}

func TestDashboardRowsFollowBrandAssignmentsForEveryRoleTheAgencyAdminIncluded(t *testing.T) {
	w := dashboardWorld(t)

	// An Agency Admin without a Brand Assignment sees no Campaign, but the cost box (Clients) still answers.
	got, st := w.admin.dashboard("")
	if st != http.StatusOK || len(got.Campaigns) != 0 || got.Totals.ApprovedDeliverables != 0 || got.Totals.PublishedPosts != 0 {
		t.Errorf("Agency Admin without assignments: status %d, %+v", st, got)
	}
	if st := w.admin.do("GET", "/api/v1/clients", nil, nil); st != http.StatusOK || !strings.Contains(w.admin.body, `"total"`) {
		t.Errorf("cost box: status %d, %s", st, w.admin.body)
	}
	// Self-assignment (ADR 0008) opens one Brand and only that one.
	if st := w.admin.grant(w.b2.ID, adminEmail, "editor"); st != http.StatusNoContent {
		t.Fatalf("self-assign: status %d", st)
	}
	if got, _ := w.admin.dashboard(""); !slices.Equal(got.names(), []string{"Body Wash"}) || got.Totals.ApprovedDeliverables != 1 || got.Totals.PublishedPosts != 1 {
		t.Errorf("Agency Admin assigned to one Brand: %+v", got)
	}

	// A Client Viewer sees the Campaigns of the Brand assigned, with the counts, and learns nothing held, no owner.
	got, st = w.viewer.dashboard("")
	if st != http.StatusOK || !slices.Equal(got.names(), []string{"Serum", "Toner"}) || got.Totals.ApprovedDeliverables != 1 || got.Totals.PublishedPosts != 2 {
		t.Errorf("Client Viewer: status %d, %+v", st, got)
	}
	for _, c := range got.Campaigns {
		if c.Held {
			t.Errorf("Client Viewer sees %s held", c.Name)
		}
	}
	if held, _ := w.viewer.dashboard("held=true"); len(held.Campaigns) != 0 || held.Totals.PublishedPosts != 0 {
		t.Errorf("Client Viewer filtering held material: %+v", held)
	}
	if len(got.Owners) != 0 || strings.Contains(w.viewer.body, "@agency.test") {
		t.Errorf("Client Viewer learns who owns Campaigns: %s", w.viewer.body)
	}

	// A revoked assignment ends the next request.
	if st := w.admin.unassign(w.a1.ID, w.e.userID("am1@agency.test"), "account_manager"); st != http.StatusNoContent {
		t.Fatalf("unassign: status %d", st)
	}
	if got, _ := w.am1.dashboard(""); !slices.Equal(got.names(), []string{"Masker", "Lip Tint"}) {
		t.Errorf("after revoking a1: %v", got.names())
	}
	if recs, _ := w.am1.dashboardRecords("posts", ""); len(recs) != 2 {
		t.Errorf("after revoking a1, %d Posts listed", len(recs))
	}
}

func TestTheDashboardEndpointsCarryNoCostForAnyRole(t *testing.T) {
	w := dashboardWorld(t)
	w.admin.grant(w.a1.ID, adminEmail, "editor")
	for who, b := range map[string]*browser{"Agency Admin": w.admin, "Account Manager": w.am1, "Client Viewer": w.viewer} {
		for _, path := range []string{"campaigns", "deliverables", "posts"} {
			if st := b.do("GET", "/api/v1/dashboard/"+path, nil, nil); st != http.StatusOK || strings.Contains(strings.ToLower(b.body), "cost") {
				t.Errorf("%s reads %s: status %d, %s", who, path, st, b.body)
			}
		}
	}
}

func TestAnInvalidDashboardFilterIsRefused(t *testing.T) {
	w := dashboardWorld(t)
	for _, q := range []string{"clientId=abc", "brandId=0", "ownerId=-1", "deadline=31-01-2027", "deadline=2027-02-30", "held=maybe"} {
		if _, st := w.am1.dashboard(q); st != http.StatusBadRequest {
			t.Errorf("%s: status %d", q, st)
		}
		for _, kind := range []string{"deliverables", "posts"} {
			if _, st := w.am1.dashboardRecords(kind, q); st != http.StatusBadRequest {
				t.Errorf("%s %s: status %d", kind, q, st)
			}
		}
	}
}
