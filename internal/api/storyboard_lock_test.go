package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type planShotJSON struct {
	ShotID          int64  `json:"shotId"`
	Position        int    `json:"position"`
	NotChargedAgain bool   `json:"notChargedAgain"`
	RenderJobs      int    `json:"renderJobs"`
	EstimatedMicros *int64 `json:"estimatedMicros"`
}

type planJSON struct {
	RenderJobs int `json:"renderJobs"`
	Estimate   *struct {
		Currency string `json:"currency"`
		Micros   int64  `json:"micros"`
	} `json:"estimate"`
	Shots []planShotJSON `json:"shots"`
}

type gapJSON struct {
	Check   string `json:"check"`
	Message string `json:"message"`
	ShotID  int64  `json:"shotId"`
}

type gateFailureJSON struct {
	Error   string    `json:"error"`
	Missing []gapJSON `json:"missing"`
}

func (b *browser) lockStoryboard(brandID, versionID int64) (versionJSON, int) {
	b.e.t.Helper()
	var v versionJSON
	st := b.do("POST", storyboardPath(brandID, versionID)+"/lock", nil, &v)
	return v, st
}

// refusal decodes the 409 body of the last request.
func (b *browser) refusal() gateFailureJSON {
	b.e.t.Helper()
	var g gateFailureJSON
	if err := json.Unmarshal([]byte(b.body), &g); err != nil {
		b.e.t.Fatalf("refusal %q: %v", b.body, err)
	}
	return g
}

func (g gateFailureJSON) checks() []string {
	var out []string
	for _, m := range g.Missing {
		out = append(out, m.Check)
	}
	return out
}

func (g gateFailureJSON) messages() string {
	var out []string
	for _, m := range g.Missing {
		out = append(out, m.Message)
	}
	return strings.Join(out, "\n")
}

// readyShots completes every Shot of v: each says something, has the SKU's reference file and lasts 6 s, so five Shots
// meet a 30 s target. The hook and CTA text carries tag, so two Variants with different tags differ.
func readyShots(t *testing.T, who *browser, brandID, skuID int64, v versionJSON, tag string) {
	t.Helper()
	asset := imageAsset(v)
	for _, s := range v.Shots {
		body := shotBody(skuID, asset)
		body["durationSeconds"] = 6
		body["action"] = "Aksi " + s.Role
		body["dialogue"] = "Dialog " + s.Role
		if s.Role == "hook" || s.Role == "cta" {
			body["dialogue"] = tag + " " + s.Role
		}
		if _, st := who.editShot(brandID, v.ID, s.ID, body); st != http.StatusOK {
			t.Fatalf("edit %s: status %d, %s", s.Role, st, who.body)
		}
	}
}

// imageAsset is the SKU's newest reference image among the choices, which also list videos.
func imageAsset(v versionJSON) int64 {
	for _, a := range v.Options.SKUs[0].Assets {
		if a.Kind == "image" {
			return a.ID
		}
	}
	return 0
}

func (f *storyboardFixture) ready(who *browser, v versionJSON, tag string) {
	f.e.t.Helper()
	readyShots(f.e.t, who, f.brandID, f.skuID, v, tag)
}

func (f *storyboardFixture) lockable(ad adDetailJSON) []versionJSON {
	f.e.t.Helper()
	vs := f.versions(f.other, ad)
	for i, v := range vs {
		f.ready(f.other, v, fmt.Sprintf("Varian %d", i+1))
	}
	return f.versions(f.other, ad)
}

func TestLockingARawStoryboardIsRefusedWithEveryUnmetCondition(t *testing.T) {
	f := newStoryboardFixture(t)
	v := f.versions(f.other, f.ad(f.other, "Pesan", 2))[0]

	_, st := f.other.lockStoryboard(f.brandID, v.ID)
	g := f.other.refusal()
	want := []string{"timeline", "shot_purpose", "shot_purpose", "shot_purpose", "shot_purpose", "shot_purpose"}
	if st != http.StatusConflict || g.Error != "gate_failed" || !slices.Equal(g.checks(), want) {
		t.Fatalf("lock: status %d, %s", st, f.other.body)
	}
	if !strings.Contains(g.Missing[0].Message, "20 detik") || !strings.Contains(g.Missing[0].Message, "30 detik") || g.Missing[0].ShotID != 0 {
		t.Errorf("timeline gap: %+v", g.Missing[0])
	}
	if g.Missing[1].ShotID != v.Shots[0].ID || g.Missing[5].ShotID != v.Shots[4].ID {
		t.Errorf("purpose gaps name the Shots in order: %+v", g.Missing)
	}
	if after, _ := f.other.storyboard(f.brandID, v.ID); after.LockedAt != nil || after.LockedBy != nil {
		t.Errorf("a refused lock left a mark: %+v", after)
	}
}

func TestTheGateChecksAssetsClaimsAndThatVariantsDiffer(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.versions(f.other, f.ad(f.other, "Pesan", 2))
	f.ready(f.other, vs[0], "Sama")
	f.ready(f.other, vs[1], "Sama")
	v := vs[0]
	asset := v.Options.SKUs[0].Assets[0].ID

	var productID int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT product_id FROM skus WHERE id = $1`, f.skuID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	otherSKU := f.e.seedSKU(f.brandID, productID, "Serum 100 ml")
	revoked, _ := f.manager.createClaim(f.brandID, claimBody("Klaim dicabut", wholeBrand))
	f.manager.revokeClaim(f.brandID, revoked.ID)
	elsewhere, _ := f.manager.createClaim(f.brandID, claimBody("Klaim SKU lain", scopeJSON{Kind: "skus", ProductIDs: []int64{}, SkuIDs: []int64{otherSKU}}))
	past := claimBody("Klaim lampau", wholeBrand)
	past["validFrom"], past["validUntil"] = "2026-01-01T00:00:00Z", "2026-06-01T00:00:00Z"
	expired, st := f.manager.createClaim(f.brandID, past)
	if st != http.StatusCreated {
		t.Fatalf("expired claim: status %d, %s", st, f.manager.body)
	}
	good, _ := f.manager.createClaim(f.brandID, claimBody("Klaim sah", wholeBrand))

	cite := func(i int, mutate func(map[string]any), claims ...int64) {
		body := shotBody(f.skuID, asset)
		body["durationSeconds"], body["action"], body["dialogue"] = 6, "Aksi "+v.Shots[i].Role, "Dialog "+v.Shots[i].Role
		if i == 0 || i == 4 {
			body["dialogue"] = "Sama " + v.Shots[i].Role
		}
		body["claimIds"] = claims
		mutate(body)
		if _, st := f.other.editShot(f.brandID, v.ID, v.Shots[i].ID, body); st != http.StatusOK {
			t.Fatalf("cite on shot %d: status %d, %s", i, st, f.other.body)
		}
	}
	none := func(map[string]any) {}
	cite(0, none, revoked.ID, good.ID)
	cite(1, none, elsewhere.ID)
	cite(2, func(b map[string]any) { b["skuAssetId"] = nil }, expired.ID)
	cite(3, none, good.ID) // a valid Claim passes

	_, st = f.other.lockStoryboard(f.brandID, v.ID)
	g := f.other.refusal()
	want := []string{"claim", "claim", "shot_assets", "claim", "hook", "cta"}
	if st != http.StatusConflict || !slices.Equal(g.checks(), want) {
		t.Fatalf("lock: status %d, checks %v, %s", st, g.checks(), f.other.body)
	}
	for _, word := range []string{"dicabut", "SKU", "kedaluwarsa", "Variant 2"} {
		if !strings.Contains(g.messages(), word) {
			t.Errorf("no gap says %q:\n%s", word, g.messages())
		}
	}
	if got, _ := f.other.storyboard(f.brandID, v.ID); got.Shots[0].Claims[0].ID != revoked.ID {
		t.Errorf("the Shot does not list the Claims it cites: %+v", got.Shots[0].Claims)
	}

	// A Claim of another Brand is not one the Shot may cite.
	body := shotBody(f.skuID, asset)
	body["claimIds"] = []int64{f.e.seedClaim(f.admin.createBrand(f.admin.createClient("Glow").ID, "Glow Skin").ID)}
	if _, st := f.other.editShot(f.brandID, v.ID, v.Shots[0].ID, body); st != http.StatusBadRequest || !strings.Contains(f.other.body, `"claimIds"`) {
		t.Errorf("another Brand's Claim: status %d, %s", st, f.other.body)
	}
}

func TestLockingRecordsWhoAndWhenAndShowsTheRenderJobsAsInformation(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))

	got, st := f.other.lockStoryboard(f.brandID, vs[0].ID)
	if st != http.StatusOK || got.LockedAt == nil || got.LockedBy == nil || *got.LockedBy != "editor@mitra.test" || got.ID != vs[0].ID {
		t.Fatalf("lock: status %d, %s", st, f.other.body)
	}
	// Five Shots, all talking after readyShots: two keyframe candidates, a voice job and two talking candidates each.
	if got.Plan.RenderJobs != 25 || len(got.Plan.Shots) != 5 || got.Plan.Estimate == nil || got.Plan.Estimate.Micros <= 0 {
		t.Fatalf("plan of the first lock: %+v", got.Plan)
	}
	for i, p := range got.Plan.Shots {
		if p.ShotID != got.Shots[i].ID || p.Position != i+1 || p.NotChargedAgain || p.RenderJobs != 5 || p.EstimatedMicros == nil {
			t.Errorf("plan shot %d: %+v", i, p)
		}
	}
	if a := f.e.auditActions(f.brandID, "storyboard.locked"); len(a) != 1 {
		t.Errorf("the lock is audited: %v", a)
	}
	// This fixture wires no production, so the lock queues nothing (production_test.go covers the wired lock).
	if n := f.e.count(`SELECT count(*) FROM render_jobs`); n != 0 {
		t.Errorf("the lock created %d Render Jobs", n)
	}

	// The second Variant shares three Shots with the first, which production already covers: they are not charged again.
	second, st := f.other.lockStoryboard(f.brandID, vs[1].ID)
	if st != http.StatusOK || second.Plan.RenderJobs != 10 {
		t.Fatalf("second lock: status %d, %+v", st, second.Plan)
	}
	for i, p := range second.Plan.Shots {
		shared := i >= 1 && i <= 3
		if p.NotChargedAgain != shared || (shared && (p.RenderJobs != 0 || p.EstimatedMicros == nil || *p.EstimatedMicros != 0)) {
			t.Errorf("second plan shot %d: %+v", i, p)
		}
	}
	// The first version still reads as the one that pays for them.
	if again, _ := f.other.storyboard(f.brandID, vs[0].ID); again.Plan.RenderJobs != 25 || again.LockedAt == nil || *again.LockedAt != *got.LockedAt {
		t.Errorf("first plan after the second lock: %+v", again.Plan)
	}

	// The estimate is for the roles that may lock; the Client Viewer sees the jobs and the lock but no money.
	seen, _ := f.viewer.storyboard(f.brandID, vs[0].ID)
	if seen.LockedAt == nil || seen.Plan.RenderJobs != 25 || seen.Plan.Estimate != nil || strings.Contains(f.viewer.body, "icros") {
		t.Errorf("the Client Viewer's plan: %s", f.viewer.body)
	}
}

func TestShotDurationsAreTargetsSoTheLockNeedsNoActualDuration(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 1))
	// Nothing about audio or a Take exists yet, and the gate still passes on targets alone.
	if _, st := f.other.lockStoryboard(f.brandID, vs[0].ID); st != http.StatusOK {
		t.Fatalf("lock: status %d, %s", st, f.other.body)
	}
}

func TestOnlyEditorAndAccountManagerLock(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 1))
	if _, st := f.viewer.lockStoryboard(f.brandID, vs[0].ID); st != http.StatusForbidden {
		t.Errorf("Client Viewer: status %d, want 403", st)
	}
	if _, st := f.manager.lockStoryboard(f.brandID, vs[0].ID); st != http.StatusOK {
		t.Errorf("Account Manager: status %d, %s", st, f.manager.body)
	}
}

func TestALockedStoryboardVersionIsImmutable(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))
	locked := vs[0]
	if _, st := f.other.lockStoryboard(f.brandID, locked.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d", st)
	}
	asset := locked.Options.SKUs[0].Assets[0].ID
	body := shotBody(f.skuID, asset)
	body["action"] = "Aksi lain"
	for name, st := range map[string]int{
		"edit a Shot":      statusOf(f.other.editShot(f.brandID, locked.ID, locked.Shots[0].ID, body)),
		"edit a shared":    statusOf(f.other.editShot(f.brandID, locked.ID, locked.Shots[1].ID, body)),
		"duplicate a Shot": statusOf(f.other.duplicateShot(f.brandID, locked.ID, locked.Shots[0].ID)),
		"remove a Shot":    f.other.removeShot(f.brandID, locked.ID, locked.Shots[0].ID),
		"reorder":          statusOf(f.other.reorder(f.brandID, locked.ID, locked.shotIDs())),
		"spread":           statusOf(f.other.spread(f.brandID, locked.ID)),
		"lock again":       statusOf(f.other.lockStoryboard(f.brandID, locked.ID)),
	} {
		if st != http.StatusConflict || !strings.Contains(f.other.body, "version_locked") {
			t.Errorf("%s: status %d, %s", name, st, f.other.body)
		}
	}
	if after, _ := f.other.storyboard(f.brandID, locked.ID); !slices.Equal(after.shotIDs(), locked.shotIDs()) || after.Shots[0].Action != "Aksi hook" {
		t.Errorf("a refused edit changed the version: %+v", after.Shots[0])
	}
}

func TestChangingAUsedShotForksItAndLeavesTheLockedVersionAlone(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))
	first, second := vs[0], vs[1]
	if _, st := f.other.lockStoryboard(f.brandID, first.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d", st)
	}
	shared := second.Shots[1] // the product reveal both Variants list; Variant 1's locked version uses it
	asset := second.Options.SKUs[0].Assets[0].ID

	// The same specification is no change: nothing forks.
	same := shotBody(f.skuID, asset)
	same["durationSeconds"], same["action"], same["dialogue"] = 6, "Aksi product_reveal", "Dialog product_reveal"
	if got, st := f.other.editShot(f.brandID, second.ID, shared.ID, same); st != http.StatusOK || got.ID != shared.ID || got.ParentShotID != nil {
		t.Fatalf("unchanged edit: status %d, %+v", st, got)
	}

	// A changed one forks: a new Shot linked to its parent, in this version's place only.
	changed := shotBody(f.skuID, asset)
	changed["durationSeconds"], changed["action"], changed["dialogue"] = 6, "Aksi baru", "Dialog product_reveal"
	fork, st := f.other.editShot(f.brandID, second.ID, shared.ID, changed)
	if st != http.StatusCreated || fork.ID == shared.ID || fork.ParentShotID == nil || *fork.ParentShotID != shared.ID || fork.Action != "Aksi baru" ||
		fork.Role != "product_reveal" || fork.Position != 2 || fork.VariantID == nil || *fork.VariantID != second.VariantID || fork.UsedBy != 1 {
		t.Fatalf("fork: status %d, %+v", st, fork)
	}
	nowSecond, _ := f.other.storyboard(f.brandID, second.ID)
	nowFirst, _ := f.other.storyboard(f.brandID, first.ID)
	if nowSecond.Shots[1].ID != fork.ID || len(nowSecond.Shots) != 5 {
		t.Errorf("the fork is not in the draft's place: %v", nowSecond.shotIDs())
	}
	if !slices.Equal(nowFirst.shotIDs(), first.shotIDs()) || nowFirst.Shots[1].Action != "Aksi product_reveal" || nowFirst.Shots[1].UsedBy != 1 {
		t.Errorf("the locked version moved: %+v", nowFirst.Shots[1])
	}

	if a := f.e.auditActions(f.brandID, "shot.forked"); len(a) != 1 {
		t.Errorf("the fork is audited: %v", a)
	}
	// The fork is not used yet, so the next change edits it in place; the original stays as it was.
	changed["action"] = "Aksi terbaru"
	if got, st := f.other.editShot(f.brandID, second.ID, fork.ID, changed); st != http.StatusOK || got.ID != fork.ID || got.Action != "Aksi terbaru" {
		t.Errorf("edit of the unused fork: status %d, %+v", st, got)
	}
	// Once the second version is locked, its fork is used too, and a change forks again.
	if g, st := f.other.lockStoryboard(f.brandID, second.ID); st != http.StatusOK {
		t.Fatalf("second lock: status %d, %s", st, f.other.body)
	} else if g.Plan.Shots[1].NotChargedAgain || g.Plan.Shots[2].NotChargedAgain != true {
		t.Errorf("the fork is a new Shot to charge, the other shared Shots are not: %+v", g.Plan.Shots)
	}
}

// A change of the spoken words alone is a creative change: it forks, and the draft's other four Shots keep their IDs.
func TestADialogueOnlyChangeToAUsedShotForksItAndTheOtherFourShotsKeepTheirIDs(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))
	first, second := vs[0], vs[1]
	if _, st := f.other.lockStoryboard(f.brandID, first.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d", st)
	}
	shared := second.Shots[1] // used by Variant 1's locked version
	body := shotBody(f.skuID, second.Options.SKUs[0].Assets[0].ID)
	body["durationSeconds"], body["action"], body["dialogue"] = 6, "Aksi product_reveal", "Dialog baru" // the words are all that differ

	fork, st := f.other.editShot(f.brandID, second.ID, shared.ID, body)
	if st != http.StatusCreated || fork.ID == shared.ID || fork.ParentShotID == nil || *fork.ParentShotID != shared.ID || fork.Dialogue != "Dialog baru" {
		t.Fatalf("dialogue-only edit: status %d, %+v", st, fork)
	}
	want := second.shotIDs()
	want[1] = fork.ID
	if now, _ := f.other.storyboard(f.brandID, second.ID); !slices.Equal(now.shotIDs(), want) {
		t.Errorf("the draft's Shots %v, want %v: only the edited Shot is replaced", now.shotIDs(), want)
	}
	if now, _ := f.other.storyboard(f.brandID, first.ID); !slices.Equal(now.shotIDs(), first.shotIDs()) || now.Shots[1].Dialogue != "Dialog product_reveal" {
		t.Errorf("the locked version moved: %v, %+v", now.shotIDs(), now.Shots[1])
	}
}

func TestEditingAShotNoLockedVersionListsChangesItInPlaceForEveryDraft(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))
	asset := vs[0].Options.SKUs[0].Assets[0].ID
	body := shotBody(f.skuID, asset)
	body["action"] = "Aksi bersama"
	if got, st := f.other.editShot(f.brandID, vs[0].ID, vs[0].Shots[1].ID, body); st != http.StatusOK || got.ID != vs[0].Shots[1].ID || got.ParentShotID != nil {
		t.Fatalf("edit: status %d, %+v", st, got)
	}
	if other, _ := f.other.storyboard(f.brandID, vs[1].ID); other.Shots[1].Action != "Aksi bersama" {
		t.Errorf("the other draft does not show the shared change: %+v", other.Shots[1])
	}
}

func TestADraftNamesItsUnmetLockConditionsBeforeAnyLockAttempt(t *testing.T) {
	f := newStoryboardFixture(t)
	ad := f.ad(f.other, "Pesan", 2)
	v := f.versions(f.other, ad)[0]

	// The same conditions a refused lock lists, in the same order, without asking for the lock.
	_, st := f.other.lockStoryboard(f.brandID, v.ID)
	refused := f.other.refusal()
	got, _ := f.other.storyboard(f.brandID, v.ID)
	if st != http.StatusConflict || got.LockGaps == nil || len(*got.LockGaps) != len(refused.Missing) {
		t.Fatalf("lock gaps %+v, refusal %+v", got.LockGaps, refused)
	}
	for i, g := range *got.LockGaps {
		if g != refused.Missing[i] {
			t.Errorf("gap %d: %+v, the refusal says %+v", i, g, refused.Missing[i])
		}
	}

	// Complete, the list is empty (present, so a page can tell "none" from "not shown"); only an Editor sees it.
	f.ready(f.other, v, "Varian 1")
	ready, _ := f.other.storyboard(f.brandID, v.ID)
	if ready.LockGaps == nil || len(*ready.LockGaps) != 0 {
		t.Errorf("a complete draft: %+v", ready.LockGaps)
	}
	if viewed, _ := f.viewer.storyboard(f.brandID, v.ID); viewed.LockGaps != nil {
		t.Errorf("a Client Viewer sees lock gaps: %+v", viewed.LockGaps)
	}
	if _, st := f.other.lockStoryboard(f.brandID, v.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d, %s", st, f.other.body)
	}
	if locked, _ := f.other.storyboard(f.brandID, v.ID); locked.LockGaps != nil {
		t.Errorf("a locked version lists gaps: %+v", locked.LockGaps)
	}
}

func TestTheAdListSaysHowFarEachVariantIs(t *testing.T) {
	f := newStoryboardFixture(t)
	ad := f.ad(f.other, "Pesan", 3)
	vs := f.lockable(ad)
	for _, v := range vs[:2] {
		if _, st := f.other.lockStoryboard(f.brandID, v.ID); st != http.StatusOK {
			t.Fatalf("lock: status %d, %s", st, f.other.body)
		}
	}
	if _, err := f.e.pool.Exec(t.Context(), `INSERT INTO video_versions (brand_id, storyboard_version_id, version, selection_key, uri, subtitles_uri, checksum, size_bytes, duration_ms, manifest)
		VALUES ($1, $2, 1, 'k', 'u', 's', 'c', 1, 1, '{}')`, f.brandID, vs[0].ID); err != nil {
		t.Fatal(err)
	}

	states := func(who *browser) []string {
		var list struct{ Ads []adJSON }
		if st := who.do("GET", adsPath(f.brandID, f.campaignID), nil, &list); st != http.StatusOK || len(list.Ads) != 1 {
			t.Fatalf("list: status %d, %s", st, who.body)
		}
		var out []string
		for _, v := range list.Ads[0].Variants {
			out = append(out, v.State)
		}
		return out
	}
	if got := states(f.other); !slices.Equal(got, []string{"video_ready", "locked", "draft"}) {
		t.Errorf("Editor sees %v", got)
	}
	// A role that may not see video learns only that the version is locked.
	if got := states(f.viewer); !slices.Equal(got, []string{"locked", "locked", "draft"}) {
		t.Errorf("Client Viewer sees %v", got)
	}
}

func TestNewShotStartsOnTheSKUsNewestReferenceImage(t *testing.T) {
	f := newStoryboardFixture(t)
	if _, st := f.other.importRef(f.brandID, f.skuID, "gerakan.mp4", goodVideo(t)); st != http.StatusCreated {
		t.Fatalf("video reference: status %d, %s", st, f.other.body)
	}
	for _, s := range f.versions(f.other, f.ad(f.other, "Pesan", 1))[0].Shots {
		if s.SKUAsset == nil || s.SKUAsset.Kind != "image" || s.SKUAsset.Version != 1 {
			t.Errorf("shot %s starts on %+v, want the image", s.Role, s.SKUAsset)
		}
	}

	// A SKU with only videos: the Shot starts without a file.
	g := newCampaignFixture(t)
	if _, st := g.other.importRef(g.brandID, g.skuID, "gerakan.mp4", goodVideo(t)); st != http.StatusCreated {
		t.Fatalf("video reference: status %d, %s", st, g.other.body)
	}
	c, st := g.manager.createCampaign(g.brandID, g.body("Kampanye"))
	if st != http.StatusCreated {
		t.Fatalf("campaign: status %d", st)
	}
	only := &storyboardFixture{campaignFixture: g, campaignID: c.ID}
	for _, s := range only.versions(g.other, only.ad(g.other, "Pesan", 1))[0].Shots {
		if s.SKUAsset != nil {
			t.Errorf("shot %s starts on %+v, want none", s.Role, s.SKUAsset)
		}
	}
}

func TestLockRefusesAssetsThatDoNotFitTheProductionRoute(t *testing.T) {
	f := newStoryboardFixture(t)
	_, st := f.other.importRef(f.brandID, f.skuID, "gerakan.mp4", goodVideo(t))
	if st != http.StatusCreated {
		t.Fatalf("video reference: status %d, %s", st, f.other.body)
	}
	v := f.versions(f.other, f.ad(f.other, "Pesan", 1))[0]
	image, clip := v.Shots[0].SKUAsset.ID, v.Options.SKUs[0].Assets[0] // choices are newest first
	edit := func(i int, asset int64, route string, sources ...int64) {
		t.Helper()
		s := v.Shots[i]
		body := shotBody(f.skuID, asset)
		body["durationSeconds"], body["audioMode"], body["productionRoute"] = 6, "voice_over", route
		body["action"], body["dialogue"] = "Aksi "+s.Role, "Dialog "+s.Role
		body["sourceAssetIds"] = append([]int64{}, sources...)
		if _, st := f.other.editShot(f.brandID, v.ID, s.ID, body); st != http.StatusOK {
			t.Fatalf("edit %s: status %d, %s", s.Role, st, f.other.body)
		}
	}
	edit(0, clip.ID, "full_ai")
	edit(1, image, "motion_transfer", image)
	edit(2, image, "motion_transfer", clip.ID)
	edit(3, clip.ID, "real_footage") // nothing is generated from it
	edit(4, image, "full_ai")

	_, st = f.other.lockStoryboard(f.brandID, v.ID)
	g := f.other.refusal()
	if st != http.StatusConflict || !slices.Equal(g.checks(), []string{"sku_image", "motion_reference"}) {
		t.Fatalf("lock: status %d, checks %v, %s", st, g.checks(), f.other.body)
	}
	for _, word := range []string{"Shot 1, Hook: aset SKU bukan gambar", "Shot 2, Product reveal: belum ada video referensi gerakan"} {
		if !strings.Contains(g.messages(), word) {
			t.Errorf("no gap says %q:\n%s", word, g.messages())
		}
	}

	edit(0, image, "full_ai")
	edit(1, image, "motion_transfer", clip.ID)

	// A file that is being purged is no longer an asset, neither as the SKU asset nor as the motion reference.
	f.e.exec(`UPDATE reference_files SET purge_state = 'purge_pending'`)
	_, st = f.other.lockStoryboard(f.brandID, v.ID)
	g = f.other.refusal()
	want := []string{"shot_assets", "shot_assets", "motion_reference", "shot_assets", "motion_reference", "shot_assets", "shot_assets"}
	if st != http.StatusConflict || !slices.Equal(g.checks(), want) {
		t.Fatalf("lock with purged files: status %d, checks %v, %s", st, g.checks(), f.other.body)
	}
	for _, s := range f.versions(f.other, f.ad(f.other, "Pesan lain", 1))[0].Shots {
		if s.SKUAsset != nil {
			t.Errorf("shot %s starts on a purged file: %+v", s.Role, s.SKUAsset)
		}
	}
	f.e.exec(`UPDATE reference_files SET purge_state = 'available'`)

	if _, st := f.other.lockStoryboard(f.brandID, v.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d, %s", st, f.other.body)
	}
}

// A Shot that is spoken gets a voice job made from its dialogue. Without one the vendor refuses the job, and a locked Shot
// can no longer be given its words, so the lock refuses it first. A silent Shot, and a Real Footage clip that keeps its own
// sound, need none.
func TestLockRefusesASpokenShotWithoutDialogue(t *testing.T) {
	f := newStoryboardFixture(t)
	v := f.versions(f.other, f.ad(f.other, "Pesan", 1))[0]
	edit := func(i int, audio, route, dialogue string) {
		t.Helper()
		body := shotBody(f.skuID, imageAsset(v))
		body["durationSeconds"], body["audioMode"], body["productionRoute"] = 6, audio, route
		body["action"], body["dialogue"] = "Aksi "+v.Shots[i].Role, dialogue
		if _, st := f.other.editShot(f.brandID, v.ID, v.Shots[i].ID, body); st != http.StatusOK {
			t.Fatalf("edit %d: status %d, %s", i, st, f.other.body)
		}
	}
	edit(0, "talking", "full_ai", "")
	edit(1, "voice_over", "full_ai", "  ")
	edit(2, "voice_over", "real_footage", "")
	edit(3, "silent", "full_ai", "")
	edit(4, "talking", "real_footage", "")

	_, st := f.other.lockStoryboard(f.brandID, v.ID)
	g := f.other.refusal()
	if st != http.StatusConflict || !slices.Equal(g.checks(), []string{"shot_purpose", "shot_purpose", "shot_purpose"}) {
		t.Fatalf("lock: status %d, checks %v, %s", st, g.checks(), f.other.body)
	}
	for i, m := range g.Missing {
		if m.ShotID != v.Shots[i].ID || !strings.Contains(m.Message, "dialog belum ditulis") {
			t.Errorf("gap %d: %+v", i, m)
		}
	}

	edit(0, "talking", "full_ai", "Coba sekarang")
	edit(1, "voice_over", "full_ai", "Coba serumnya")
	edit(2, "voice_over", "real_footage", "Lihat hasilnya")
	if _, st := f.other.lockStoryboard(f.brandID, v.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d, %s", st, f.other.body)
	}
}
