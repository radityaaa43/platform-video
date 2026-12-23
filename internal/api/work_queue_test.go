package api_test

import (
	"maps"
	"net/http"
	"slices"
	"testing"
)

type workItemJSON struct {
	Kind            string `json:"kind"`
	BrandID         int64  `json:"brandId"`
	BrandName       string `json:"brandName"`
	Count           int    `json:"count"`
	CampaignID      int64  `json:"campaignId"`
	AdID            int64  `json:"adId"`
	VariantID       int64  `json:"variantId"`
	VariantPosition int    `json:"variantPosition"`
	ShotPosition    int    `json:"shotPosition"`
	VideoVersionID  int64  `json:"videoVersionId"`
	VideoVersion    int    `json:"videoVersion"`
	PackageID       int64  `json:"packageId"`
	IntentID        int64  `json:"intentId"`
	CoreMessage     string `json:"coreMessage"`
	Channel         string `json:"channel"`
	AccountHandle   string `json:"accountHandle"`
}

func (b *browser) workQueue() []workItemJSON {
	b.e.t.Helper()
	var out struct {
		Items []workItemJSON `json:"items"`
	}
	if st := b.do("GET", "/api/v1/work-queue", nil, &out); st != http.StatusOK {
		b.e.t.Fatalf("work queue: status %d, %s", st, b.body)
	}
	if out.Items == nil {
		b.e.t.Fatalf("work queue items must be [] when empty: %s", b.body)
	}
	return out.Items
}

// ofKind returns the items of one kind and the sum of their counts.
func ofKind(items []workItemJSON, kind string) (got []workItemJSON, total int) {
	for _, i := range items {
		if i.Kind == kind {
			got = append(got, i)
			total += i.Count
		}
	}
	return got, total
}

func TestTheWorkQueueListsEachRolesOwnItemsOfItsOwnBrandsOnly(t *testing.T) {
	f := newQCFixture(t)
	drafts := f.ad(f.other, "Draf baru", 2) // two draft Storyboard Versions to lock
	var editorID int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT user_id FROM brand_assignments WHERE brand_id = $1 AND role = 'editor'`, f.brandID).Scan(&editorID); err != nil {
		t.Fatal(err)
	}
	shot := f.vs[0].Shots[0]
	if _, err := f.e.pool.Exec(t.Context(), `INSERT INTO notifications (user_id, brand_id, kind, shot_id, version_id, step) VALUES ($1, $2, 'generation_limit_reached', $3, $4, 'keyframe')`,
		editorID, f.brandID, shot.ID, f.vs[0].ID); err != nil {
		t.Fatal(err)
	}

	// Newer notifications, however many, never push an unread limit out of the queue.
	f.e.exec(`INSERT INTO notifications (user_id, brand_id, kind, shot_id, version_id, step, read_at)
		SELECT user_id, brand_id, kind, shot_id, version_id, step, now() FROM notifications, generate_series(1, 20) WHERE user_id = $1`, editorID)

	// The Editor works on drafts, Shots without a PASS Take and notifications, never on QC.
	items := f.other.workQueue()
	if got, _ := ofKind(items, "take_qc"); len(got) != 0 {
		t.Errorf("Editor sees a QC item: %+v", got)
	}
	got, _ := ofKind(items, "storyboard_draft")
	if len(got) != len(drafts.Ad.Variants) || got[0].BrandID != f.brandID || got[0].BrandName != "Kopi Pagi" || got[0].AdID != drafts.Ad.ID || got[0].VariantID == 0 {
		t.Errorf("draft Storyboard Versions: %+v, want one per Variant of the new Ad", got)
	}
	noPass, before := ofKind(items, "shot_without_pass")
	if len(noPass) != 2 || noPass[0].Count != len(f.vs[0].Shots) {
		t.Errorf("Shots without a PASS Take: %+v", noPass)
	}
	if got, _ := ofKind(items, "notification"); len(got) != 1 || got[0].ShotPosition != shot.Position {
		t.Errorf("unread notifications: %+v", got)
	}

	// The QC Reviewer works on exactly the Takes waiting in the Brand and on nothing else.
	items = f.qc.workQueue()
	if got, n := ofKind(items, "take_qc"); len(got) != 1 || n != len(f.videos) || got[0].BrandID != f.brandID {
		t.Errorf("QC items: %+v, want %d Takes", got, len(f.videos))
	}
	if len(items) != 1 {
		t.Errorf("QC Reviewer sees %+v, want only the QC item", items)
	}
	// A PASS review moves the Take out of the QC queue and its Shot out of the Shots without a PASS Take.
	if _, st := f.qc.reviewTake(f.brandID, f.plain[0].ID, passAll()); st != http.StatusCreated {
		t.Fatalf("review: status %d, %s", st, f.qc.body)
	}
	if _, n := ofKind(f.qc.workQueue(), "take_qc"); n != len(f.videos)-1 {
		t.Errorf("%d Takes waiting after one review, want %d", n, len(f.videos)-1)
	}
	if _, after := ofKind(f.other.workQueue(), "shot_without_pass"); after >= before {
		t.Errorf("Shots without a PASS Take: %d after a PASS review, was %d", after, before)
	}

	// Brand Teh Pagi has work of its own: a draft Storyboard Version, and a notification that was made for this Editor
	// before they lost their assignment there. None of it reaches Brand Kopi Pagi's people, and none of Kopi Pagi's reaches Teh Pagi's.
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	_, skuB := f.e.seedCatalog(other.ID)
	f.e.seedReference(other.ID, skuB, pngFile(t, 300, 300, 22))
	editorB := f.e.joined(f.admin, other.ID, "editor@teh.test", "editor")
	managerB := f.e.joined(f.admin, other.ID, "manager@teh.test", "account_manager")
	campaignB, st := managerB.createCampaign(other.ID, campaignBody("Kampanye Teh", f.e.lockedCharacterVersion(editorB, other.ID), skuB))
	if st != http.StatusCreated {
		t.Fatalf("campaign of the other Brand: status %d, %s", st, managerB.body)
	}
	adB, st := editorB.createAd(other.ID, campaignB.ID, "Pesan Teh", 1)
	if st != http.StatusCreated {
		t.Fatalf("storyboard of the other Brand: status %d, %s", st, editorB.body)
	}
	versionB, _ := editorB.storyboard(other.ID, adB.Ad.Variants[0].StoryboardVersionID)
	if _, err := f.e.pool.Exec(t.Context(), `INSERT INTO notifications (user_id, brand_id, kind, shot_id, version_id, step) VALUES ($1, $2, 'generation_limit_reached', $3, $4, 'keyframe')`,
		editorID, other.ID, versionB.Shots[0].ID, versionB.ID); err != nil {
		t.Fatal(err)
	}
	for _, i := range f.other.workQueue() {
		if i.BrandID != f.brandID {
			t.Errorf("an Editor of Kopi Pagi sees an item of another Brand: %+v", i)
		}
	}
	for _, i := range f.qc.workQueue() {
		if i.BrandID != f.brandID {
			t.Errorf("the QC Reviewer of Kopi Pagi sees an item of another Brand: %+v", i)
		}
	}
	if got := editorB.workQueue(); len(got) != 1 || got[0].Kind != "storyboard_draft" || got[0].BrandID != other.ID || got[0].BrandName != "Teh Pagi" {
		t.Errorf("the Editor of Teh Pagi sees %+v, want only its own draft", got)
	}
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "qc_reviewer")

	// Nothing reaches a Client Viewer, a QC Reviewer of the Brand that has no Takes, or an Agency Admin without an assignment.
	for name, b := range map[string]*browser{"Client Viewer": f.viewer, "QC Reviewer of another Brand": stranger, "Agency Admin": f.admin} {
		if got := b.workQueue(); len(got) != 0 {
			t.Errorf("%s sees %+v", name, got)
		}
	}
}

func TestTheWorkQueueListsVideoVersionsWaitingForFinalVideoQCForTheQCReviewerOnly(t *testing.T) {
	f := newQCFixture(t)
	vv := f.assembleVersion(f.vs[0])
	got, n := ofKind(f.qc.workQueue(), "final_video_qc")
	if len(got) != 1 || n != 1 || got[0].BrandID != f.brandID || got[0].BrandName != "Kopi Pagi" {
		t.Errorf("Final Video QC items: %+v, want one Video Version of Kopi Pagi", got)
	}
	for name, b := range map[string]*browser{"Editor": f.other, "Client Viewer": f.viewer} {
		if got, _ := ofKind(b.workQueue(), "final_video_qc"); len(got) != 0 {
			t.Errorf("%s sees %+v", name, got)
		}
	}
	if _, st := f.qc.reviewVideo(f.brandID, vv.ID, passFinal()); st != http.StatusCreated {
		t.Fatalf("review: status %d, %s", st, f.qc.body)
	}
	if got, _ := ofKind(f.qc.workQueue(), "final_video_qc"); len(got) != 0 {
		t.Errorf("a reviewed Video Version stays in the work queue: %+v", got)
	}
}

// Ticket #252: the queue covers every handoff between roles, so "all done" is only said when nothing waits.

// handoffKinds are the kinds ListHandoffs answers.
var handoffKinds = []string{"takedown_task", "package_to_decide", "publication_uncertain", "publication_hold", "manual_upload", "package_to_schedule", "revision_requested", "package_to_submit", "take_to_select", "campaign_without_storyboard"}

// handoffs returns the person's items of the handoff kinds, by kind; a kind that does not wait is absent.
func (b *browser) handoffs() map[string][]workItemJSON {
	b.e.t.Helper()
	out := map[string][]workItemJSON{}
	for _, i := range b.workQueue() {
		if slices.Contains(handoffKinds, i.Kind) {
			out[i.Kind] = append(out[i.Kind], i)
		}
	}
	return out
}

// handoffBrand is a Brand with one person per role, the Brand Approver and the Publisher selected in its mandate.
type handoffBrand struct {
	brandJSON
	manager, editor, publisher, approver, reviewer, viewer *browser
}

func newHandoffBrand(e *env, admin *browser, clientID int64, name, domain string) handoffBrand {
	e.t.Helper()
	b := handoffBrand{brandJSON: admin.createBrand(clientID, name)}
	join := func(role string) *browser { return e.joined(admin, b.ID, role+"@"+domain, role) }
	b.manager, b.editor, b.publisher, b.approver, b.reviewer, b.viewer = join("account_manager"), join("editor"), join("publisher"), join("brand_approver"), join("qc_reviewer"), join("client_viewer")
	m := defaultMandate(1)
	m.BrandApproverIDs, m.PublisherIDs = []int64{e.userID("brand_approver@" + domain)}, []int64{e.userID("publisher@" + domain)}
	if _, st := b.manager.putMandate(b.ID, m); st != http.StatusOK {
		e.t.Fatalf("mandate: status %d, %s", st, b.manager.body)
	}
	return b
}

// draft turns a seeded submitted package version back into a draft.
func (f *dashFixture) draft(versionID int64) {
	f.e.t.Helper()
	f.exec(`UPDATE publication_package_versions SET status = 'draft', submitted_by = NULL, submitted_at = NULL, mandate_id = NULL WHERE id = $1`, versionID)
}

func TestTheWorkQueueGivesEachHandoffToThePeopleWhoMayActOnItInTheirBrandOnly(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	f := newDashFixture(e)
	brands := []handoffBrand{
		newHandoffBrand(e, admin, admin.createClient("Kopi Lereng").ID, "Kopi Pagi", "kopi.test"),
		newHandoffBrand(e, admin, admin.createClient("Teh Hutan").ID, "Teh Pagi", "teh.test"),
	}
	// Both Brands hold one of each handoff but the Take to select, which needs a produced Shot. A Variant has an Instagram package on a
	// manual account, which nobody can schedule, and where the handoff needs it a TikTok one.
	const tiktok = 1
	type seeded struct{ campaign, empty, intentUncertain, intentHeld, intentReady, intentLive int64 }
	want := map[int64]seeded{}
	for _, b := range brands {
		var s seeded
		s.empty = f.campaign(b.ID, "Tanpa storyboard", adminEmail, "2027-01-10")
		s.campaign = f.campaign(b.ID, "Serum", adminEmail, "2027-01-10")
		_, v := f.variant(b.ID, s.campaign, 1, "")
		f.draft(v[0])                                                      // to submit
		f.variant(b.ID, s.campaign, 1, "")                                 // to decide
		f.variant(b.ID, s.campaign, 1, "revision_requested")               // to revise
		f.variant(b.ID, s.campaign, 2, "approved")                         // the TikTok one to schedule
		_, v = f.variant(b.ID, s.campaign, 2, "approved")                  // sent without an answer
		s.intentUncertain = f.intent(b.ID, v[tiktok], "uncertain")         //
		_, v = f.variant(b.ID, s.campaign, 2, "approved")                  // held
		s.intentHeld = f.intent(b.ID, v[tiktok], "held")                   //
		f.hold(b.ID, s.intentHeld, "claim_revoked", "account_unavailable") // two reasons, one item
		_, v = f.variant(b.ID, s.campaign, 2, "approved")                  // to upload by hand
		s.intentReady = f.intent(b.ID, v[tiktok], "upload_ready")          //
		_, v = f.variant(b.ID, s.campaign, 2, "approved")                  // live, to take down
		s.intentLive = f.intent(b.ID, v[tiktok], "published")              //
		f.takedown(b.ID, s.intentLive, "open")                             //
		_, v = f.variant(b.ID, s.campaign, 2, "approved")                  // live, taken down already
		f.takedown(b.ID, f.intent(b.ID, v[tiktok], "published"), "done")   //
		want[b.ID] = s
	}

	maker := []string{"campaign_without_storyboard", "package_to_submit", "revision_requested"}
	publish := []string{"manual_upload", "package_to_schedule", "publication_hold", "publication_uncertain", "takedown_task"}
	for _, b := range brands {
		s := want[b.ID]
		for _, p := range []struct {
			role  string
			who   *browser
			kinds []string
		}{
			{"Account Manager", b.manager, slices.Concat(maker, publish)}, {"Editor", b.editor, maker}, {"Publisher", b.publisher, publish},
			{"Brand Approver", b.approver, []string{"package_to_decide"}}, {"QC Reviewer", b.reviewer, nil}, {"Client Viewer", b.viewer, nil},
		} {
			got := p.who.handoffs()
			if kinds := slices.Sorted(maps.Keys(got)); !slices.Equal(kinds, slices.Sorted(slices.Values(p.kinds))) {
				t.Errorf("%s of %s has %v, want %v", p.role, b.Name, kinds, p.kinds)
			}
			for kind, items := range got {
				i := items[0]
				campaign := s.campaign
				if kind == "campaign_without_storyboard" {
					campaign = s.empty
				}
				if len(items) != 1 || i.Count != 1 || i.BrandID != b.ID || i.BrandName != b.Name || i.CampaignID != campaign {
					t.Errorf("%s of %s, %s: %+v, want one item of their own Brand", p.role, b.Name, kind, items)
				}
				if kind != "campaign_without_storyboard" && (i.AdID == 0 || i.VariantID == 0 || i.VariantPosition == 0 || i.PackageID == 0 || i.CoreMessage != "Pesan" || i.AccountHandle != "lumbung") {
					t.Errorf("%s: %+v does not say which package", kind, i)
				}
				if intent := map[string]int64{"publication_uncertain": s.intentUncertain, "publication_hold": s.intentHeld, "manual_upload": s.intentReady, "takedown_task": s.intentLive}[kind]; i.IntentID != intent {
					t.Errorf("%s points at intent %d, want %d", kind, i.IntentID, intent)
				}
			}
		}
	}
	// An Agency Admin administers both Brands but holds no assignment, so nothing here is theirs to do.
	if got := admin.handoffs(); len(got) != 0 {
		t.Errorf("Agency Admin has %+v", got)
	}
}

func TestAPackageMovesFromPersonToPersonInTheWorkQueue(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	f := newDashFixture(e)
	b := newHandoffBrand(e, admin, admin.createClient("Kopi Lereng").ID, "Kopi Pagi", "kopi.test")
	campaign := f.campaign(b.ID, "Serum", adminEmail, "2027-01-10")
	variantID, v := f.variant(b.ID, campaign, 2, "")
	// The TikTok package moves; the Instagram one stays pending throughout.
	packageID := f.id(`SELECT package_id FROM publication_package_versions WHERE id = $1`, v[1])
	has := func(step string, who *browser, kind string, want bool) {
		t.Helper()
		got := slices.ContainsFunc(who.handoffs()[kind], func(i workItemJSON) bool { return i.PackageID == packageID })
		if got != want {
			t.Errorf("%s: %s listed %v, want %v", step, kind, got, want)
		}
	}

	has("submitted", b.approver, "package_to_decide", true)
	has("submitted", b.publisher, "package_to_schedule", false)
	if _, st := b.approver.decide(b.ID, packageID, "revision_requested", "Ganti cover"); st != http.StatusCreated {
		t.Fatalf("revision: status %d, %s", st, b.approver.body)
	}
	has("revision requested", b.approver, "package_to_decide", false)
	has("revision requested", b.editor, "revision_requested", true)

	// The next version is a draft to submit; the Revision Request on the version before it is handled.
	next := f.id(`INSERT INTO publication_package_versions (brand_id, package_id, version, status, caption, caption_source, created_by) VALUES ($1, $2, 2, 'draft', 'Serum', 'editor', $3) RETURNING id`,
		b.ID, packageID, e.userID("editor@kopi.test"))
	has("new version", b.editor, "revision_requested", false)
	has("new version", b.editor, "package_to_submit", true)
	if _, st := b.editor.submitPackage(b.ID, packageID); st != http.StatusOK {
		t.Fatalf("submit: status %d, %s", st, b.editor.body)
	}
	has("submitted again", b.editor, "package_to_submit", false)
	if _, st := b.approver.decide(b.ID, packageID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("approve: status %d, %s", st, b.approver.body)
	}
	has("approved", b.approver, "package_to_decide", false)
	has("approved", b.publisher, "package_to_schedule", true)
	unselected := e.joined(admin, b.ID, "publisher2@kopi.test", "publisher")
	has("approved, a Publisher the mandate does not select", unselected, "package_to_schedule", false)

	// A scheduled one waits for nobody; a held one is a hold, not also a package to schedule; the next schedule settles the hold; a refused one is
	// free to schedule again.
	intent := f.intent(b.ID, next, "scheduled")
	has("scheduled", b.publisher, "package_to_schedule", false)
	f.exec(`UPDATE publication_intents SET status = 'held' WHERE id = $1`, intent)
	has("held", b.publisher, "publication_hold", true)
	has("held", b.publisher, "package_to_schedule", false)
	intent = f.intent(b.ID, next, "scheduled")
	has("scheduled again", b.publisher, "publication_hold", false)
	f.exec(`UPDATE publication_intents SET status = 'failed' WHERE id = $1`, intent)
	has("refused", b.publisher, "publication_hold", false)
	has("refused", b.publisher, "package_to_schedule", true)

	// Once a newer Video Version of the Variant has its package, the older one is no longer work.
	f.exec(`WITH vv AS (
			INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest)
			SELECT $1, sv.id, 2, 'k2', 'u2', 's2', 'c2', 1, 1, '{}' FROM storyboard_versions sv WHERE sv.variant_id = $2 RETURNING id
		) INSERT INTO publication_packages (brand_id, video_version_id, account_id) SELECT $1, vv.id, p.account_id FROM vv, publication_packages p WHERE p.id = $3`, b.ID, variantID, packageID)
	f.exec(`INSERT INTO publication_package_versions (brand_id, package_id, version, status, created_by) SELECT $1, max(id), 1, 'draft', $2 FROM publication_packages`, b.ID, e.userID("editor@kopi.test"))
	has("superseded", b.publisher, "package_to_schedule", false)

	// A send the channel did not answer may be live, so the newer Video Version does not hide it. It leaves once its result is known.
	f.exec(`UPDATE publication_intents SET status = 'uncertain' WHERE id = $1`, intent)
	has("not answered", b.publisher, "publication_uncertain", true)
	has("not answered", b.manager, "publication_uncertain", true)
	has("not answered, a Publisher the mandate does not select", unselected, "publication_uncertain", false)
	f.exec(`UPDATE publication_intents SET status = 'failed' WHERE id = $1`, intent)
	has("failed", b.publisher, "publication_uncertain", false)
}

func TestTheWorkQueueListsShotsWithAPassTakeAndNoSelectedTakeForTheEditor(t *testing.T) {
	f := newQCFixture(t)
	// The keyframe stills passed QC already; a still is no Take to select.
	if got := f.other.handoffs()["take_to_select"]; len(got) != 0 {
		t.Errorf("Takes to select before any review: %+v", got)
	}
	take := f.sharedShotTakes()[0]
	aspects := passAll()
	if take.Talking {
		aspects = passTalking()
	}
	if _, st := f.qc.reviewTake(f.brandID, take.ID, aspects); st != http.StatusCreated {
		t.Fatalf("review: status %d, %s", st, f.qc.body)
	}
	if got := f.other.handoffs()["take_to_select"]; len(got) != 2 || got[0].Count != 1 || got[0].BrandID != f.brandID || got[0].VariantID == got[1].VariantID {
		t.Errorf("Takes to select: %+v, want the shared Shot in each Variant", got)
	}
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	if got := f.e.joined(f.admin, other.ID, "editor@teh.test", "editor").handoffs(); len(got) != 0 {
		t.Errorf("an Editor of another Brand has %+v", got)
	}
	if got := f.qc.handoffs(); len(got) != 0 {
		t.Errorf("the QC Reviewer selects no Take: %+v", got)
	}
	if st := f.other.selectTake(f.brandID, f.vs[0].ID, take.ShotID, take.ID); st >= 300 {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	if got := f.other.handoffs()["take_to_select"]; len(got) != 1 {
		t.Errorf("Takes to select after one Variant has its own: %+v", got)
	}
}
