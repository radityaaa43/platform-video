package api_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
)

type auditEventJSON struct {
	ID          int64             `json:"id"`
	CreatedAt   string            `json:"createdAt"`
	Action      string            `json:"action"`
	ActorID     *int64            `json:"actorId"`
	ActorEmail  *string           `json:"actorEmail"`
	BrandID     *int64            `json:"brandId"`
	BrandName   *string           `json:"brandName"`
	SubjectType string            `json:"subjectType"`
	SubjectID   *int64            `json:"subjectId"`
	Metadata    map[string]string `json:"metadata"`
}

type auditPageJSON struct {
	Events     []auditEventJSON `json:"events"`
	NextBefore *int64           `json:"nextBefore"`
	Actions    []string         `json:"actions"`
	Brands     []struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		ClientName string `json:"clientName"`
	} `json:"brands"`
	People []struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
	} `json:"people"`
}

// audit reads the audit trail with the given query string ("brandId=3&action=x").
func (b *browser) audit(query string) (auditPageJSON, int) {
	b.e.t.Helper()
	var p auditPageJSON
	st := b.do("GET", "/api/v1/audit-events?"+query, nil, &p)
	return p, st
}

func (b *browser) mustAudit(query string) auditPageJSON {
	b.e.t.Helper()
	p, st := b.audit(query)
	if st != http.StatusOK {
		b.e.t.Fatalf("audit %q: status %d", query, st)
	}
	return p
}

func actions(events []auditEventJSON) []string {
	var out []string
	for _, ev := range events {
		out = append(out, ev.Action)
	}
	return out
}

func TestAgencyAdminBrowsesTheAuditTrailByBrandPersonAndAction(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	c := admin.createClient("Acme")
	aurora, borealis := admin.createBrand(c.ID, "Aurora"), admin.createBrand(c.ID, "Borealis")
	admin.grant(aurora.ID, adminEmail, "editor")
	editor := e.joined(admin, aurora.ID, "editor@agency.test", "editor")
	if _, st := editor.createProduct(aurora.ID, "Serum"); st != http.StatusCreated {
		t.Fatalf("create product: status %d", st)
	}
	editorID := e.userID("editor@agency.test")

	all := admin.mustAudit("")
	if len(all.Events) < 8 {
		t.Fatalf("only %d events: %v", len(all.Events), actions(all.Events))
	}
	for i := 1; i < len(all.Events); i++ {
		if all.Events[i-1].ID <= all.Events[i].ID {
			t.Fatalf("events are not newest first: %d then %d", all.Events[i-1].ID, all.Events[i].ID)
		}
	}

	for _, ev := range admin.mustAudit(fmt.Sprintf("brandId=%d", aurora.ID)).Events {
		if ev.BrandID == nil || *ev.BrandID != aurora.ID || ev.BrandName == nil || *ev.BrandName != "Aurora" {
			t.Errorf("brand filter returned %+v", ev)
		}
	}
	if got := admin.mustAudit(fmt.Sprintf("brandId=%d&action=brand.created", borealis.ID)).Events; len(got) != 1 || *got[0].BrandName != "Borealis" {
		t.Errorf("Borealis creation: %+v", got)
	}

	byPerson := admin.mustAudit(fmt.Sprintf("actorId=%d", editorID)).Events
	for _, ev := range byPerson {
		if ev.ActorEmail == nil || *ev.ActorEmail != "editor@agency.test" {
			t.Errorf("person filter returned %+v", ev)
		}
	}
	// accept() grants before it marks the Invitation accepted; newest first.
	if got, want := actions(byPerson), []string{"product.created", "auth.sign_in", "invitation.accepted", "brand_assignment.granted"}; !slices.Equal(got, want) {
		t.Errorf("editor's events %v, want %v", got, want)
	}

	byAction := admin.mustAudit("action=product.created").Events
	if len(byAction) != 1 || *byAction[0].BrandID != aurora.ID || byAction[0].Metadata["name"] != "Serum" || byAction[0].SubjectType != "product" {
		t.Errorf("product.created events: %+v", byAction)
	}
	if got := admin.mustAudit(fmt.Sprintf("brandId=%d&actorId=%d", borealis.ID, editorID)).Events; len(got) != 0 {
		t.Errorf("editor has no events on Borealis, got %+v", got)
	}

	// Walking the trail in pages of 3 visits every event exactly once, newest first.
	var walked []int64
	query := "limit=3"
	for {
		p := admin.mustAudit(query)
		if len(p.Events) > 3 {
			t.Fatalf("page of %d events, limit 3", len(p.Events))
		}
		for _, ev := range p.Events {
			walked = append(walked, ev.ID)
		}
		if p.NextBefore == nil {
			break
		}
		query = fmt.Sprintf("limit=3&before=%d", *p.NextBefore)
	}
	var want []int64
	for _, ev := range all.Events {
		want = append(want, ev.ID)
	}
	if !slices.Equal(walked, want) {
		t.Errorf("paging walked %v, want %v", walked, want)
	}

	// The filter choices list what the trail holds.
	if !slices.Contains(all.Actions, "product.created") || len(all.Brands) != 2 || all.Brands[0].Name != "Aurora" || all.Brands[0].ClientName != "Acme" {
		t.Errorf("choices: actions %v, brands %+v", all.Actions, all.Brands)
	}
	if !slices.ContainsFunc(all.People, func(p struct {
		ID    int64  `json:"id"`
		Email string `json:"email"`
	}) bool {
		return p.ID == editorID && p.Email == "editor@agency.test"
	}) {
		t.Errorf("people %+v lack the editor", all.People)
	}

	for _, q := range []string{"brandId=x", "actorId=1.5", "before=-", "limit=0", "limit=101", "limit=x"} {
		if _, st := admin.audit(q); st != http.StatusBadRequest {
			t.Errorf("audit?%s: status %d, want 400", q, st)
		}
	}
}

func TestOnlyAnAgencyAdminBrowsesTheAuditTrail(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	c := admin.createClient("Acme")
	brand := admin.createBrand(c.ID, "Aurora")
	manager := e.signedIn("manager@agency.test", "account_manager")
	editor := e.joined(admin, brand.ID, "editor@agency.test", "editor")
	for name, b := range map[string]*browser{"Account Manager": manager, "Editor": editor} {
		if _, st := b.audit(""); st != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, st)
		}
	}
	if _, st := e.browser().audit(""); st != http.StatusUnauthorized {
		t.Errorf("signed out: status %d, want 401", st)
	}
}

func TestDeniedBrandAccessIsRecordedAsAProbingAttempt(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	c := admin.createClient("Acme")
	aurora, borealis := admin.createBrand(c.ID, "Aurora"), admin.createBrand(c.ID, "Borealis")
	editor := e.joined(admin, aurora.ID, "editor@agency.test", "editor")
	editorID := e.userID("editor@agency.test")

	if _, st := editor.catalog(borealis.ID); st != http.StatusNotFound { // another Brand's
		t.Fatalf("other Brand: status %d, want 404", st)
	}
	if _, st := editor.invite(aurora.ID, "x@agency.test", "editor"); st != http.StatusForbidden { // own Brand, role insufficient
		t.Fatalf("editor invites: status %d, want 403", st)
	}
	if _, st := editor.catalog(999999); st != http.StatusNotFound { // missing, indistinguishable from another's
		t.Fatalf("missing Brand: status %d, want 404", st)
	}
	// None of these is a denied Brand access, though the missing Product is a 404 too.
	if st := editor.product(aurora.ID, 999999); st != http.StatusNotFound {
		t.Fatalf("missing Product in own Brand: status %d, want 404", st)
	}
	if _, st := editor.catalog(aurora.ID); st != http.StatusOK {
		t.Fatalf("own Brand: status %d", st)
	}
	if _, st := editor.users(); st != http.StatusForbidden {
		t.Fatalf("users: status %d, want 403", st)
	}
	if _, st := e.browser().catalog(aurora.ID); st != http.StatusUnauthorized {
		t.Fatalf("signed out: status %d, want 401", st)
	}

	got := admin.mustAudit("action=access.denied").Events
	if len(got) != 3 {
		t.Fatalf("%d denied events, want 3: %+v", len(got), got)
	}
	missing, forbidden, other := got[0], got[1], got[2] // newest first
	check := func(name string, ev auditEventJSON, brandID *int64, subjectID int64, status, method, route string) {
		t.Helper()
		if ev.ActorID == nil || *ev.ActorID != editorID || ev.SubjectType != "brand" || ev.SubjectID == nil || *ev.SubjectID != subjectID ||
			(brandID == nil) != (ev.BrandID == nil) || (brandID != nil && *ev.BrandID != *brandID) ||
			ev.Metadata["status"] != status || ev.Metadata["method"] != method || ev.Metadata["route"] != route {
			t.Errorf("%s: %+v", name, ev)
		}
	}
	check("another Brand", other, &borealis.ID, borealis.ID, "404", "GET", "/api/v1/brands/{brandID}/products")
	check("role insufficient", forbidden, &aurora.ID, aurora.ID, "403", "POST", "/api/v1/brands/{brandID}/invitations")
	check("missing Brand", missing, nil, 999999, "404", "GET", "/api/v1/brands/{brandID}/products")
	// An Agency Admin sees the probing when they filter by the Brand that was probed.
	if got := admin.mustAudit(fmt.Sprintf("brandId=%d&action=access.denied", borealis.ID)).Events; len(got) != 1 {
		t.Errorf("denied events on Borealis: %+v", got)
	}
}

// auditedActions is every action the app records. The completeness test fails when the app gains an action
// that is missing here, and when an action here leaves no entry.
var auditedActions = []string{
	"access.denied", "auth.sign_in", "auth.sign_out",
	"brand.created", "brand_music.added", "brand_assignment.granted", "brand_assignment.revoked", "brand_assignment.self_assigned", "brand_mandate.changed",
	"campaign.created", "campaign.updated",
	"client.created", "client.renamed", "client.retention_policy_changed",
	"invitation.accepted", "invitation.created", "invitation.issued", "invitation.revoked",
	"character.check_recorded", "character.created", "character.image_added", "character.studies_requested", "character.version_locked", "character.version_updated",
	"claim.created", "claim.revoked", "claim.versioned",
	"product.created", "reference.downloaded", "reference.imported", "scene.created", "scene.version_created", "shot.duplicated", "shot.forked", "shot.limit_extended", "shot.removed", "shot.updated", "sku.created",
	"storyboard.created", "storyboard.draft_failed", "storyboard.locked", "storyboard.reordered", "take.imported", "take.reviewed", "take.selected",
	"usage_grant.created", "usage_grant.revoked", "user.agency_role_granted", "user.disabled",
	"voice.created", "voice.version_locked",
}

// auditedByStudyTests are recorded once a Character Study is made, which needs the render worker or a Claude stub:
// character_studies_test.go, character_traits_test.go and voice_design_studies_test.go drive them.
var auditedByStudyTests = []string{"character.study_chosen", "character.reference_photo_uploaded", "character.traits_extracted", "character.study_voice_saved"}

// auditedByVideoTests are recorded by assembly and Final Video QC, which need the render worker and real clips: video_versions_test.go, final_video_qc_test.go and purge_test.go drive them.
var auditedByVideoTests = []string{"video_version.assembled", "video_version.assembly_failed", "video_version.downloaded", "video_version.external_finish_uploaded", "video_version.reassembly_requested", "video_version.reviewed", "purge.started", "purge.completed"}

// auditedByPublicationTests are recorded when a Video Version passes Final Video QC, which needs real clips (publication_test.go and approval_test.go drive them), or by connecting an Instagram account (connection_test.go), or by scheduling and publishing (publish_test.go, tiktok_test.go and metrics_test.go, which need the publish worker).
var auditedByPublicationTests = []string{"brand_account.recorded", "brand_account.connected", "brand_account.renewed", "brand_account.revoked", "publication_package.created", "publication_package.submitted", "publication_package.caption_drafted", "publication_package.caption_failed", "publication_package.approved", "publication_package.revision_requested",
	"publication_intent.scheduled", "publication_intent.auto_skipped", "publication_intent.send_started", "publication_intent.sent", "publication_intent.published", "publication_intent.held", "publication_intent.failed", "publication_intent.uncertain", "publication_intent.reconciled", "publication_intent.retry_requested", "publication_intent.rescheduled", "publication_intent.cancelled", "takedown_task.created", "takedown_task.completed", "manual_upload_proof.recorded", "metric_snapshots.recorded"}

// driveEveryAuditedAction does, through the API, each thing in auditedActions and returns every secret it
// handed out or received: passwords, Invitation tokens, session cookies and CSRF tokens.
func (e *env) driveEveryAuditedAction() (secrets []string) {
	t := e.t
	t.Helper()
	secrets = append(secrets, adminPassword)
	admin := e.bootstrapAdmin() // invitation.issued, invitation.accepted
	secrets = append(secrets, e.invitationToken)
	admin.signIn(adminEmail, adminPassword) // auth.sign_in

	c := admin.createClient("Acme")                                                                                                       // client.created
	if st := admin.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", c.ID), map[string]string{"name": "Acme Co"}, nil); st != http.StatusOK { // client.renamed
		t.Fatalf("rename: status %d", st)
	}
	if st := admin.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", c.ID), map[string]any{"contractEndDate": "2027-06-30", "retentionMonths": 12}, nil); st != http.StatusOK { // client.retention_policy_changed
		t.Fatalf("retention policy: status %d", st)
	}
	brand := admin.createBrand(c.ID, "Aurora")  // brand.created
	admin.grant(brand.ID, adminEmail, "editor") // brand_assignment.self_assigned

	join := func(email, role string) *browser {
		inv := admin.mustInvite(brand.ID, email, role) // invitation.created
		secrets = append(secrets, tokenFrom(t, inv.Link))
		b := e.browser()
		if st := b.accept(inv.Link, adminPassword); st != http.StatusNoContent { // invitation.accepted, brand_assignment.granted
			t.Fatalf("accept %s: status %d", email, st)
		}
		b.signIn(email, adminPassword)
		return b
	}
	editor := join("editor@agency.test", "editor")
	viewer := join("viewer@agency.test", "client_viewer")

	pending := admin.mustInvite(brand.ID, "qc@agency.test", "qc_reviewer")
	secrets = append(secrets, tokenFrom(t, pending.Link))
	if st := admin.revoke(brand.ID, pending.ID); st != http.StatusNoContent { // invitation.revoked
		t.Fatalf("revoke: status %d", st)
	}

	editorID := e.userID("editor@agency.test")
	if st := admin.grant(brand.ID, "editor@agency.test", "account_manager"); st != http.StatusNoContent { // user.agency_role_granted
		t.Fatalf("grant account_manager: status %d", st)
	}
	if st := admin.unassign(brand.ID, editorID, "account_manager"); st != http.StatusNoContent { // brand_assignment.revoked
		t.Fatalf("unassign: status %d", st)
	}

	p, st := admin.createProduct(brand.ID, "Serum") // product.created
	if st != http.StatusCreated {
		t.Fatalf("product: status %d", st)
	}
	sku, st := admin.createSKU(brand.ID, p.ID, "Serum 30 ml") // sku.created
	if st != http.StatusCreated {
		t.Fatalf("sku: status %d", st)
	}
	if _, st := admin.importRef(brand.ID, sku.ID, "serum.png", pngFile(t, 300, 300, 1)); st != http.StatusCreated { // reference.imported
		t.Fatalf("import: status %d", st)
	}
	if st := admin.content(brand.ID, sku.ID, 1, "download", ""); st != http.StatusOK { // reference.downloaded
		t.Fatalf("download: status %d", st)
	}
	scene, st := admin.createScene(brand.ID, "Dapur", "kitchen.png", pngFile(t, 300, 300, 2)) // scene.created
	if st != http.StatusCreated {
		t.Fatalf("scene: status %d", st)
	}
	if _, st := admin.replaceScene(brand.ID, scene.ID, "kitchen2.png", pngFile(t, 300, 300, 3)); st != http.StatusCreated { // scene.version_created
		t.Fatalf("scene version: status %d", st)
	}
	manager := join("manager@agency.test", "account_manager")
	claim, st := manager.createClaim(brand.ID, claimBody("Dermatologically tested", wholeBrand)) // claim.created
	if st != http.StatusCreated {
		t.Fatalf("claim: status %d", st)
	}
	if _, st := manager.versionClaim(brand.ID, claim.ID, claimBody("Dermatologically tested, 2024", wholeBrand)); st != http.StatusCreated { // claim.versioned
		t.Fatalf("claim version: status %d", st)
	}
	if _, st := manager.revokeClaim(brand.ID, claim.ID); st != http.StatusOK { // claim.revoked
		t.Fatalf("claim revoke: status %d", st)
	}
	voice, _ := manager.createVoiceAt("/api/v1/agency/voices", "Suara Agency")
	grant, st := admin.createGrant(brand.ID, grantBody("voice", voice.ID)) // usage_grant.created
	if st != http.StatusCreated {
		t.Fatalf("usage grant: status %d", st)
	}
	if _, st := admin.revokeGrant(brand.ID, grant.ID); st != http.StatusOK { // usage_grant.revoked
		t.Fatalf("usage grant revoke: status %d", st)
	}
	if _, st := manager.putMandate(brand.ID, defaultMandate(1)); st != http.StatusOK { // brand_mandate.changed
		t.Fatalf("change mandate: status %d", st)
	}
	if _, st := manager.addMusic(brand.ID, musicFields("Lisensi stok #1", 0, time.Hour), "latar.wav", toneFile(t, 1000, 1)); st != http.StatusCreated { // brand_music.added
		t.Fatalf("add music: status %d, %s", st, manager.body)
	}
	e.passGate(admin, brand.ID, scene.ID) // character.*, voice.*
	list, _ := admin.characters(brand.ID)
	campaign, st := manager.createCampaign(brand.ID, campaignBody("Peluncuran Serum", list.Characters[0].Versions[0].ID, sku.ID)) // campaign.created
	if st != http.StatusCreated {
		t.Fatalf("campaign: status %d", st)
	}
	if _, st := manager.editCampaign(brand.ID, campaign.ID, campaignBody("Peluncuran Serum 2", list.Characters[0].Versions[0].ID, sku.ID)); st != http.StatusOK { // campaign.updated
		t.Fatalf("campaign edit: status %d", st)
	}
	raka, _ := admin.createCharacter(brand.ID, "Raka", "", "raka.png", pngFile(t, 512, 640, 13))
	admin.setIdentity(brand.ID, raka.ID, "man", "he_him", "A portrait of a man.")
	if _, st := admin.generateStudies(versionPath(brand.ID, raka.ID, 1), "description", 1); st != http.StatusCreated { // character.studies_requested
		t.Fatalf("studies: status %d, %s", st, admin.body)
	}
	ad, st := manager.createAd(brand.ID, campaign.ID, "Serum Rose bikin kulit lembap", 2) // storyboard.created
	if st != http.StatusCreated {
		t.Fatalf("storyboard: status %d", st)
	}
	if _, st := manager.createAIAd(brand.ID, campaign.ID, "Serum Rose bikin kulit lembap", 2); st != http.StatusCreated { // storyboard.created, drafted by AI
		t.Fatalf("AI draft: status %d", st)
	}
	e.planner.Mode = provider.FakeReject
	if _, st := manager.createAIAd(brand.ID, campaign.ID, "Serum Rose bikin kulit lembap", 2); st != http.StatusBadGateway { // storyboard.draft_failed
		t.Fatalf("failed AI draft: status %d", st)
	}
	e.planner.Mode = provider.FakeOK
	version, _ := manager.storyboard(brand.ID, ad.Ad.Variants[0].StoryboardVersionID)
	if _, st := manager.editShot(brand.ID, version.ID, version.Shots[0].ID, shotBody(sku.ID, 0)); st != http.StatusOK { // shot.updated
		t.Fatalf("shot edit: status %d", st)
	}
	if _, st := manager.reorder(brand.ID, version.ID, append([]int64{version.Shots[4].ID}, version.shotIDs()[:4]...)); st != http.StatusOK { // storyboard.reordered
		t.Fatalf("reorder: status %d", st)
	}
	if _, st := manager.duplicateShot(brand.ID, version.ID, version.Shots[0].ID); st != http.StatusCreated { // shot.duplicated
		t.Fatalf("shot duplicate: status %d", st)
	}
	if st := manager.removeShot(brand.ID, version.ID, version.Shots[0].ID); st != http.StatusNoContent { // shot.removed
		t.Fatalf("shot removal: status %d", st)
	}
	second, _ := manager.storyboard(brand.ID, ad.Ad.Variants[1].StoryboardVersionID)
	readyShots(t, manager, brand.ID, sku.ID, second, "Varian 2")
	footage := shotBody(sku.ID, second.Options.SKUs[0].Assets[0].ID) // the hook becomes a Real Footage Shot
	footage["durationSeconds"], footage["productionRoute"], footage["dialogue"] = 6, "real_footage", "Varian 2 hook"
	if _, st := manager.editShot(brand.ID, second.ID, second.Shots[0].ID, footage); st != http.StatusOK {
		t.Fatalf("Real Footage Shot: status %d, %s", st, manager.body)
	}
	if _, st := manager.lockStoryboard(brand.ID, second.ID); st != http.StatusOK { // storyboard.locked
		t.Fatalf("lock: status %d, %s", st, manager.body)
	}
	if st := manager.importFootage(brand.ID, second.Shots[0].ID, "Lisensi stok #42", "clip.mp4", goodVideo(t), nil); st != http.StatusCreated { // take.imported
		t.Fatalf("import: status %d, %s", st, manager.body)
	}
	// shot.limit_extended: a Shot stopped at its limit (the stop itself is driven by a regeneration in generation_limit_test.go).
	stopped := second.Shots[1].ID
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO shot_limits (shot_id, brand_id, step, awaiting_extension, version_id) VALUES ($1, $2, 'keyframe', true, $3)`, stopped, brand.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	if st := editor.extendLimit(brand.ID, stopped, "keyframe", 1, nil); st != http.StatusOK {
		t.Fatalf("extend limit: status %d, %s", st, editor.body)
	}
	var clip int64
	if err := e.pool.QueryRow(t.Context(), `SELECT max(id) FROM takes`).Scan(&clip); err != nil {
		t.Fatal(err)
	}
	if _, st := join("qc@agency.test", "qc_reviewer").reviewTake(brand.ID, clip, passAll()); st != http.StatusCreated { // take.reviewed
		t.Fatalf("take review: status %d", st)
	}
	if st := manager.selectTake(brand.ID, second.ID, second.Shots[0].ID, clip); st != http.StatusOK { // take.selected
		t.Fatalf("select take: status %d", st)
	}
	if _, st := manager.editShot(brand.ID, version.ID, version.Shots[1].ID, shotBody(sku.ID, 0)); st != http.StatusCreated { // shot.forked
		t.Fatalf("fork: status %d, %s", st, manager.body)
	}
	editor.catalog(999999) // access.denied

	for _, b := range []*browser{admin, editor, viewer, manager} {
		secrets = append(secrets, b.csrf)
		for _, ck := range b.c.Jar.Cookies(mustURL(t, e.srv.URL)) {
			secrets = append(secrets, ck.Value)
		}
	}
	if st := viewer.do("DELETE", "/api/v1/session", nil, nil); st != http.StatusNoContent { // auth.sign_out
		t.Fatalf("sign out: status %d", st)
	}
	if st := admin.disable(e.userID("viewer@agency.test")); st != http.StatusNoContent { // user.disabled
		t.Fatalf("disable: status %d", st)
	}
	return secrets
}

// newAuditEnv is an env whose lock queues production, which an extension of the Generation Limit needs.
func newAuditEnv(t *testing.T) *env {
	lazy := &lazyStarter{}
	var store storage.Storage
	e := newEnv(t, func(c *api.Config) { c.Production, store = lazy, c.Storage })
	in, err := production.NewInserter(&production.Service{Pool: e.pool, Storage: store}, provider.NewFakeKeyframes(), provider.NewFakeActions(), &provider.Fake{}, provider.NewFakeTalking())
	if err != nil {
		t.Fatal(err)
	}
	lazy.r = in
	return e
}

func TestEveryAuditedActionLeavesAnEntry(t *testing.T) {
	e := newAuditEnv(t)
	e.driveEveryAuditedAction()
	for _, action := range auditedActions {
		if n := e.count(`SELECT count(*) FROM audit_events WHERE action = $1`, action); n == 0 {
			t.Errorf("action %q left no audit entry", action)
		}
	}
	// An action recorded in the code but missing from auditedActions would otherwise escape the check above.
	literal := regexp.MustCompile(`(?:Action:\s*|\baction\s*:?=\s*|audit\(ctx, q, [^,]+, )"([a-z_]+\.[a-z_]+)"`)
	files, err := filepath.Glob("../*/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("source files: %v %v", files, err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range literal.FindAllSubmatch(src, -1) {
			if !slices.Contains(auditedActions, string(m[1])) && !slices.Contains(auditedByVideoTests, string(m[1])) && !slices.Contains(auditedByStudyTests, string(m[1])) && !slices.Contains(auditedByPublicationTests, string(m[1])) {
				t.Errorf("%s records %q, which auditedActions does not list: add it and drive it in driveEveryAuditedAction", f, m[1])
			}
		}
	}
}

func TestNoAuditEntryHoldsAPasswordSessionIdentifierOrInvitationToken(t *testing.T) {
	e := newAuditEnv(t)
	secrets := e.driveEveryAuditedAction()
	if len(secrets) < 10 {
		t.Fatalf("only %d secrets collected", len(secrets))
	}
	e.noSecretIn(`SELECT a::text FROM audit_events a`, secrets)
}

// passGate creates a Character and a Voice in the Brand, records all five gate checks (one Scene test in sceneID,
// one in a second Scene) and locks the Character Version.
func (e *env) passGate(b *browser, brandID, sceneID int64) {
	t := e.t
	t.Helper()
	frame := pngFile(t, 300, 300, 11)
	char, st := b.createCharacter(brandID, "Nadia", "Presenter ramah.", "nadia.png", frame) // character.created
	if st != http.StatusCreated {
		t.Fatalf("character: status %d", st)
	}
	if _, st := b.addCharacterImage(brandID, char.ID, "angle", "side.png", pngFile(t, 300, 300, 12)); st != http.StatusCreated { // character.image_added
		t.Fatalf("angle: status %d", st)
	}
	voice, _ := b.createVoice(brandID, "Nadia ID")                                    // voice.created
	vv, st := b.lockVoiceVersion(brandID, voice.ID, "id-ID", "nadia.wav", wavFile(1)) // voice.version_locked
	if st != http.StatusCreated {
		t.Fatalf("voice version: status %d", st)
	}
	second, _ := b.createScene(brandID, "Kafe", "cafe.png", pngFile(t, 300, 300, 13))
	for _, check := range []string{"skin_texture", "reference_angles"} {
		if _, st := b.recordCheck(brandID, char.ID, check, nil, check+".png", frame); st != http.StatusCreated { // character.check_recorded
			t.Fatalf("%s: status %d", check, st)
		}
	}
	for _, id := range []int64{sceneID, second.ID} {
		if _, st := b.recordCheck(brandID, char.ID, "scene_test", map[string]string{"sceneId": fmt.Sprint(id)}, "scene.png", frame); st != http.StatusCreated {
			t.Fatalf("scene test: status %d", st)
		}
	}
	if _, st := b.recordVoiceCheck(brandID, char.ID, vv.ID); st != http.StatusCreated {
		t.Fatalf("voice check: status %d", st)
	}
	if _, st := b.recordCheck(brandID, char.ID, "lip_sync", nil, "lipsync.mp4", goodVideo(t)); st != http.StatusCreated {
		t.Fatalf("lip-sync: status %d", st)
	}
	if _, st := b.setIdentity(brandID, char.ID, "woman", "she_her", ""); st != http.StatusOK { // character.version_updated
		t.Fatalf("identity: status %d", st)
	}
	if _, _, st := b.lockCharacter(brandID, char.ID); st != http.StatusOK { // character.version_locked
		t.Fatalf("lock: status %d", st)
	}
}
