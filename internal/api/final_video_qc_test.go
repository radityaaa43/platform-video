package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"testing"
)

type finalReviewJSON struct {
	ID             int64  `json:"id"`
	VideoVersionID int64  `json:"videoVersionId"`
	Kind           string `json:"kind"`
	Result         string `json:"result"`
	MandateVersion int    `json:"mandateVersion"`
	Packageable    bool   `json:"packageable"`
}

func (b *browser) reviewVideo(brandID, videoVersionID int64, aspects map[string]string) (finalReviewJSON, int) {
	b.e.t.Helper()
	var out finalReviewJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/review", brandID, videoVersionID), map[string]any{"aspects": aspects, "notes": "Audio jernih"}, &out)
	return out, st
}

// passFinal is a PASS for every aspect of Final Video QC.
func passFinal() map[string]string {
	return map[string]string{"continuity": "PASS", "audio": "PASS", "subtitles": "PASS", "cta": "PASS", "ai_disclosure": "PASS", "claims": "PASS", "export_spec": "PASS"}
}

// assembleVersion passes and selects the first Take of every Shot of the Variant and waits for its Video Version.
func (f *qcFixture) assembleVersion(v versionJSON) videoVersionJSON {
	f.e.t.Helper()
	for i, ids := range f.takesOf(v) {
		if f.e.count(`SELECT count(*) FROM take_reviews WHERE take_id = $1`, ids[0]) == 0 { // a Shot both Variants list is passed once
			f.pass(ids[0])
		}
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			f.e.t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}
	return f.waitForVideoVersions(v.ID, 1)[0]
}

func (f *qcFixture) videoVersion(who *browser, v versionJSON, id int64) videoVersionJSON {
	f.e.t.Helper()
	for _, vv := range f.video(who, v.ID).Video.Versions {
		if vv.ID == id {
			return vv
		}
	}
	f.e.t.Fatalf("Video Version %d is not on the page of version %d: %s", id, v.ID, who.body)
	return videoVersionJSON{}
}

func TestFinalVideoQCRecordsPerAspectResultsAndOneFailBlocksPackaging(t *testing.T) {
	f := newQCFixture(t)
	first, second := f.assembleVersion(f.vs[0]), f.assembleVersion(f.vs[1])
	if vv := f.videoVersion(f.other, f.vs[0], first.ID); vv.QC != nil || vv.Packageable || vv.Origin != "assembled" {
		t.Fatalf("a Video Version nobody reviewed is not packageable: %+v", vv)
	}

	r, st := f.qc.reviewVideo(f.brandID, first.ID, passFinal())
	if st != http.StatusCreated || r.VideoVersionID != first.ID || r.Kind != "human" || r.Result != "PASS" || r.MandateVersion != 1 || !r.Packageable {
		t.Fatalf("review: status %d, %+v, %s", st, r, f.qc.body)
	}
	reviewer := f.e.userID(f.reviewer)
	if n := f.e.count(`SELECT count(*) FROM video_version_reviews r JOIN brand_mandate_versions v ON v.id = r.mandate_version_id
		WHERE r.video_version_id = $1 AND r.kind = 'human' AND r.reviewer_id = $2 AND r.result = 'PASS' AND v.version = 1 AND v.brand_id = $3`, first.ID, reviewer, f.brandID); n != 1 {
		t.Errorf("%d matching review rows, want 1", n)
	}
	if n := f.e.count(`SELECT count(*) FROM video_version_review_aspects WHERE review_id = $1 AND result = 'PASS'`, r.ID); n != 7 {
		t.Errorf("%d PASS aspects, want 7", n)
	}
	// The page shows the decision to every role that sees video, and the Video Version is packageable.
	for name, who := range map[string]*browser{"Editor": f.other, "QC Reviewer": f.qc} {
		vv := f.videoVersion(who, f.vs[0], first.ID)
		if vv.QC == nil || vv.QC.Result != "PASS" || vv.QC.Reviewer != f.reviewer || vv.QC.MandateVersion != 1 || len(vv.QC.Aspects) != 7 || !vv.Packageable {
			t.Errorf("%s sees %+v", name, vv)
		}
	}
	if a := f.e.auditActions(f.brandID, "video_version.reviewed"); len(a) != 1 {
		t.Errorf("the review is audited: %v", a)
	}
	if _, st := f.qc.reviewVideo(f.brandID, first.ID, passFinal()); st != http.StatusConflict {
		t.Errorf("second review: status %d, want 409", st)
	}

	// One FAIL blocks packaging, whatever else passed.
	bad := passFinal()
	bad["ai_disclosure"] = "FAIL"
	if r, st := f.qc.reviewVideo(f.brandID, second.ID, bad); st != http.StatusCreated || r.Result != "FAIL" || r.Packageable {
		t.Fatalf("failed review: status %d, %+v, %s", st, r, f.qc.body)
	}
	vv := f.videoVersion(f.other, f.vs[1], second.ID)
	if vv.QC == nil || vv.QC.Result != "FAIL" || vv.QC.Aspects["ai_disclosure"] != "FAIL" || vv.Packageable {
		t.Errorf("a failed Video Version is not packageable: %+v", vv)
	}
	told(t, "failed", "video_failed", 1, map[string]*browser{"Editor": f.other})
	told(t, "failed", "video_failed", 0, map[string]*browser{"the reviewer who failed it": f.qc, "Account Manager": f.manager, "Client Viewer": f.viewer})
	if n := f.other.notices("video_failed"); len(n) == 1 && (n[0].VideoVersionID != second.ID || n[0].VideoVersion != 1) { // the PASS told nobody
		t.Errorf("the notification points at %+v, want Video Version %d", n[0], second.ID)
	}
}

func TestFinalVideoQCRefusesWhatIsNotAJudgementOfEveryAspect(t *testing.T) {
	f := newQCFixture(t)
	vv := f.assembleVersion(f.vs[0])
	for name, aspects := range map[string]map[string]string{
		"missing aspect": {"continuity": "PASS"}, "a Take aspect": {"identity": "FAIL"}, "unknown result": {"audio": "MAYBE"}, "none": {},
	} {
		if _, st := f.qc.reviewVideo(f.brandID, vv.ID, aspects); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if st := f.qc.do("POST", fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/review", f.brandID, vv.ID), map[string]any{"aspects": passFinal(), "notes": strings.Repeat("x", 1001)}, nil); st == http.StatusCreated {
		t.Errorf("1001-character notes accepted")
	}
	// A single FAIL needs no other judgement.
	if r, st := f.qc.reviewVideo(f.brandID, vv.ID, map[string]string{"cta": "FAIL"}); st != http.StatusCreated || r.Result != "FAIL" || r.Packageable {
		t.Errorf("single FAIL: status %d, %+v", st, r)
	}
	if n := f.e.count(`SELECT count(*) FROM video_version_reviews`); n != 1 {
		t.Errorf("%d reviews stored, want only the FAIL", n)
	}
}

func TestAFailingFinalVideoReviewNeedsAReasonAndTheEditorReadsIt(t *testing.T) {
	f := newQCFixture(t)
	failed, passed := f.assembleVersion(f.vs[0]), f.assembleVersion(f.vs[1])
	review := func(id int64, aspects map[string]string, notes string) int {
		return f.qc.do("POST", fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/review", f.brandID, id), map[string]any{"aspects": aspects, "notes": notes}, nil)
	}
	for _, notes := range []string{"", " \n "} {
		if st := review(failed.ID, map[string]string{"cta": "FAIL"}, notes); st != http.StatusBadRequest || !strings.Contains(f.qc.body, "reason_required") {
			t.Errorf("FAIL with notes %q: status %d, %s, want 400 reason_required", notes, st, f.qc.body)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM video_version_reviews`); n != 0 {
		t.Fatalf("%d reviews stored for refused decisions, want 0", n)
	}
	if st := review(failed.ID, map[string]string{"cta": "FAIL"}, "Ajakan terpotong"); st != http.StatusCreated {
		t.Fatalf("FAIL with a reason: status %d, want 201", st)
	}
	if vv := f.videoVersion(f.other, f.vs[0], failed.ID); vv.QC == nil || vv.QC.Result != "FAIL" || vv.QC.Aspects["cta"] != "FAIL" || vv.QC.Notes != "Ajakan terpotong" {
		t.Errorf("the Editor does not read why Final Video QC failed: %+v", vv.QC)
	}
	approver := f.e.joined(f.admin, f.brandID, "approver@teh.test", "brand_approver")
	for name, who := range map[string]*browser{"Client Viewer": f.viewer, "Brand Approver": approver} {
		if got := f.video(who, f.vs[0].ID); got.Video != nil || strings.Contains(who.body, "Ajakan terpotong") {
			t.Errorf("the %s reads the failed Final Video QC: %s", name, who.body)
		}
	}
	if st := review(passed.ID, passFinal(), ""); st != http.StatusCreated {
		t.Errorf("PASS without a note: status %d, want 201", st)
	}
}

func TestFinalVideoQCIsForQCReviewersOfTheVideoVersionsBrand(t *testing.T) {
	f := newQCFixture(t)
	vv := f.assembleVersion(f.vs[0])
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "qc_reviewer")
	for name, c := range map[string]struct {
		who  *browser
		want int
	}{"Editor": {f.other, http.StatusForbidden}, "Client Viewer": {f.viewer, http.StatusForbidden}} {
		if _, st := c.who.reviewVideo(f.brandID, vv.ID, passFinal()); st != c.want {
			t.Errorf("%s: status %d, want %d", name, st, c.want)
		}
	}
	// Another Brand's reviewer cannot reach it through their own Brand or through ours: it is simply not there.
	if _, st := stranger.reviewVideo(f.brandID, vv.ID, passFinal()); st != http.StatusNotFound {
		t.Errorf("reviewer of another Brand, our Brand: status %d, want 404", st)
	}
	if _, st := stranger.reviewVideo(other.ID, vv.ID, passFinal()); st != http.StatusNotFound {
		t.Errorf("reviewer of another Brand, their Brand: status %d, want 404", st)
	}
	if _, st := f.qc.reviewVideo(f.brandID, 999999, passFinal()); st != http.StatusNotFound {
		t.Errorf("unknown Video Version: status %d, want 404", st)
	}
	if n := f.e.count(`SELECT count(*) FROM video_version_reviews`); n != 0 {
		t.Errorf("%d reviews stored after refusals", n)
	}
}

type finalQueueItemJSON struct {
	ID                  int64  `json:"id"`
	BrandID             int64  `json:"brandId"`
	StoryboardVersionID int64  `json:"storyboardVersionId"`
	VariantPosition     int    `json:"variantPosition"`
	Version             int    `json:"version"`
	Origin              string `json:"origin"`
	CanReview           bool   `json:"canReview"`
	External            *struct {
		Claims []struct {
			ID   int64  `json:"id"`
			Text string `json:"text"`
		} `json:"claims"`
	} `json:"external"`
	References []qcReferenceJSON `json:"references"`
}

func (b *browser) finalQueue() ([]finalQueueItemJSON, int) {
	b.e.t.Helper()
	var out struct {
		VideoVersions []finalQueueItemJSON `json:"videoVersions"`
	}
	st := b.do("GET", "/api/v1/qc/video-versions", nil, &out)
	return out.VideoVersions, st
}

func TestTheFinalQCQueueListsOnlyVideoVersionsOfTheReviewersBrandsAndAReviewedOneLeaves(t *testing.T) {
	f := newQCFixture(t)
	vv := f.assembleVersion(f.vs[0])
	got, st := f.qc.finalQueue()
	if st != http.StatusOK || len(got) != 1 || got[0].ID != vv.ID || got[0].BrandID != f.brandID || got[0].Origin != "assembled" || got[0].VariantPosition != 1 || got[0].Version != 1 || !got[0].CanReview || got[0].StoryboardVersionID != f.vs[0].ID {
		t.Fatalf("queue: status %d, %+v, %s", st, got, f.qc.body)
	}
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "qc_reviewer")
	for name, b := range map[string]*browser{"reviewer of another Brand": stranger, "Editor": f.other, "Client Viewer": f.viewer} {
		if got, st := b.finalQueue(); st != http.StatusOK || len(got) != 0 {
			t.Errorf("%s: status %d, %d Video Versions", name, st, len(got))
		}
	}
	if _, st := f.qc.reviewVideo(f.brandID, vv.ID, passFinal()); st != http.StatusCreated {
		t.Fatalf("review: status %d", st)
	}
	if got, _ := f.qc.finalQueue(); len(got) != 0 {
		t.Errorf("a reviewed Video Version stays in the queue: %+v", got)
	}
}

func TestTheFinalQCQueueShowsTheReferencesTheStoryboardPinned(t *testing.T) {
	f := newQCFixture(t)
	f.assembleVersion(f.vs[0])
	f.newerVersions()
	got, st := f.qc.finalQueue()
	if st != http.StatusOK || len(got) != 1 {
		t.Fatalf("queue: status %d, %+v", st, got)
	}
	f.expectPinnedReferences(got[0].References) // every Shot pins the same SKU reference: it is listed once
	f.hideReferences()
	if got, _ = f.qc.finalQueue(); !namedWithoutPreview(got[0].References) {
		t.Errorf("references that cannot be previewed: %+v", got[0].References)
	}
}

func TestTheFinalQCQueueSkipsAnAssembledVersionAChangedSelectedTakeSuperseded(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	first := f.assembleVersion(v)
	takes := f.takesOf(v)
	spare := slices.IndexFunc(takes, func(ids []int64) bool { return len(ids) > 1 })
	if spare < 0 {
		t.Fatal("no Shot has a second Take")
	}
	f.pass(takes[spare][1])
	if st := f.other.selectTake(f.brandID, v.ID, v.Shots[spare].ID, takes[spare][1]); st != http.StatusOK {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	versions := f.waitForVideoVersions(v.ID, 2)
	got, _ := f.qc.finalQueue()
	if len(got) != 1 || got[0].ID != versions[0].ID || got[0].ID == first.ID {
		t.Errorf("only the newest assembled version waits: %+v", got)
	}
	// The write path agrees with the queue: a stale version cannot be made packageable.
	if _, st := f.qc.reviewVideo(f.brandID, first.ID, passFinal()); st != http.StatusConflict || !strings.Contains(f.qc.body, "video_version_superseded") {
		t.Errorf("review of a superseded version: status %d, %s", st, f.qc.body)
	}
}

// uploadFinish sends an External Finish as the form the API reads: "assets" and "claimIds" before the "file" part.
func (b *browser) uploadFinish(brandID, versionID int64, assets []map[string]string, claimIDs []int64, content []byte, out any) int {
	b.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	rawAssets, _ := json.Marshal(assets)
	rawClaims, _ := json.Marshal(claimIDs)
	_ = mw.WriteField("assets", string(rawAssets))
	_ = mw.WriteField("claimIds", string(rawClaims))
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="finishing.mp4"`)
	h.Set("Content-Type", "application/octet-stream")
	part, _ := mw.CreatePart(h)
	part.Write(content)
	mw.Close()
	return b.send("POST", fmt.Sprintf("/api/v1/brands/%d/storyboard-versions/%d/external-finishes", brandID, versionID), mw.FormDataContentType(), &body, nil, out)
}

var musicAsset = []map[string]string{{"label": "Musik latar", "license": "Lisensi stok #7"}}

func TestAnExternalFinishIsAVideoVersionThatDeclaresItsAssetsAndClaimsAndIsNeverAssumedToMatchItsBase(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	base := f.assembleVersion(v)
	claim := f.manager.mustClaim(f, "Kulit terasa lembap 24 jam")
	// The base is reviewed and PASSes; that says nothing about a file finished elsewhere.
	if _, st := f.qc.reviewVideo(f.brandID, base.ID, passFinal()); st != http.StatusCreated {
		t.Fatalf("base review: status %d", st)
	}

	clip := goodVideo(t) // 320x256, 2 s: nothing like the 1080x1920 assembled base
	var got videoVersionJSON
	if st := f.other.uploadFinish(f.brandID, v.ID, musicAsset, []int64{claim}, clip, &got); st != http.StatusCreated {
		t.Fatalf("upload: status %d, %s", st, f.other.body)
	}
	if got.Version != 2 || got.Origin != "external" || got.Checksum != sha(clip) || got.SizeBytes != int64(len(clip)) || got.Packageable || got.QC != nil || got.External == nil {
		t.Fatalf("External Finish: %+v", got)
	}
	// It records what was declared and what the file measures, not the base manifest.
	ext := got.External
	if ext.Width != 320 || ext.Height != 256 || len(ext.Assets) != 1 || ext.Assets[0].Label != "Musik latar" || ext.Assets[0].License != "Lisensi stok #7" || len(ext.Claims) != 1 || ext.Claims[0].ID != claim || ext.Claims[0].Text != "Kulit terasa lembap 24 jam" {
		t.Errorf("declarations: %+v", ext)
	}
	if got.DurationMs == base.DurationMs || got.Checksum == base.Checksum || len(got.Manifest.Shots) != 0 {
		t.Errorf("an External Finish is not its base: %+v vs %+v", got, base)
	}
	// It is listed with the base, which is still reviewed and packageable; the External Finish is neither until its own QC passes.
	page := f.video(f.other, v.ID).Video
	if len(page.Versions) != 2 || page.Versions[0].ID != got.ID || !page.CanFinish || page.Assembling || page.Failure != nil {
		t.Fatalf("page: %+v", page)
	}
	if page.Versions[1].ID != base.ID || !page.Versions[1].Packageable || page.Versions[0].Packageable {
		t.Errorf("packageable: %+v", page.Versions)
	}
	if a := f.e.auditActions(f.brandID, "video_version.external_finish_uploaded"); len(a) != 1 {
		t.Errorf("the upload is audited: %v", a)
	}
	// It joins the Final Video QC queue next to nothing else, and its own review decides.
	queue, _ := f.qc.finalQueue()
	if len(queue) != 1 || queue[0].ID != got.ID || queue[0].Origin != "external" || queue[0].External == nil || len(queue[0].External.Claims) != 1 {
		t.Fatalf("queue: %+v", queue)
	}
	bad := passFinal()
	bad["claims"] = "FAIL"
	if r, st := f.qc.reviewVideo(f.brandID, got.ID, bad); st != http.StatusCreated || r.Packageable {
		t.Fatalf("review: status %d, %+v", st, r)
	}
	if vv := f.videoVersion(f.other, v, got.ID); vv.Packageable || vv.QC == nil || vv.QC.Result != "FAIL" {
		t.Errorf("a failed External Finish is not packageable: %+v", vv)
	}
	// The uploaded file streams, and it has no sidecar subtitles.
	if st, data := f.get(f.qc, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/stream", f.brandID, got.ID)); st != http.StatusOK || sha(data) != got.Checksum {
		t.Errorf("stream: status %d", st)
	}
	if st, _ := f.get(f.qc, fmt.Sprintf("/api/v1/brands/%d/video-versions/%d/subtitles", f.brandID, got.ID)); st != http.StatusNotFound {
		t.Errorf("subtitles of an External Finish: status %d, want 404", st)
	}
	// A later assembly is not confused by it: still one assembled version, nothing assembling.
	if p := f.video(f.other, v.ID).Video; p.Assembling {
		t.Errorf("an External Finish makes the page assemble: %+v", p)
	}
}

func TestAnExternalFinishIsValidatedLikeOtherImportsAndItsClaimsMustBeValid(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	good := f.manager.mustClaim(f, "Kulit terasa lembap 24 jam")
	revoked := f.manager.mustClaim(f, "Tahan air 12 jam")
	if _, st := f.manager.revokeClaim(f.brandID, revoked); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	expired, st := f.manager.createClaim(f.brandID, map[string]any{"text": "Diskon 50%", "sources": []string{"Brief"}, "scope": wholeBrand, "validFrom": "2026-01-01T00:00:00Z", "validUntil": "2026-06-01T00:00:00Z"})
	if st != http.StatusCreated {
		t.Fatalf("claim: status %d, %s", st, f.manager.body)
	}
	otherBrand := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	strangerClaim := f.e.seedClaim(otherBrand.ID)
	clip := goodVideo(t)

	var refused struct {
		Error    string  `json:"error"`
		ClaimIDs []int64 `json:"claimIds"`
	}
	for name, claims := range map[string][]int64{"revoked": {revoked}, "expired": {expired.ID}, "unknown": {999999}, "another Brand's": {strangerClaim}} {
		if st := f.other.uploadFinish(f.brandID, v.ID, nil, append([]int64{good}, claims...), clip, nil); st != http.StatusUnprocessableEntity {
			t.Errorf("%s Claim: status %d, want 422, %s", name, st, f.other.body)
		} else if err := json.Unmarshal([]byte(f.other.body), &refused); err != nil || refused.Error != "claim_not_approved" || !slices.Equal(refused.ClaimIDs, claims) {
			t.Errorf("%s Claim: %s", name, f.other.body)
		}
	}
	type try struct {
		who     *browser
		version int64
		assets  []map[string]string
		file    []byte
		want    int
	}
	for name, c := range map[string]try{
		"not a video":                {f.other, v.ID, nil, []byte("not a video"), http.StatusBadRequest},
		"an asset without a license": {f.other, v.ID, []map[string]string{{"label": "Musik", "license": " "}}, clip, http.StatusBadRequest},
		"too many assets":            {f.other, v.ID, make([]map[string]string, 21), clip, http.StatusBadRequest},
		"a Client Viewer":            {f.viewer, v.ID, nil, clip, http.StatusForbidden},
		"a QC Reviewer":              {f.qc, v.ID, nil, clip, http.StatusForbidden},
		"an unknown version":         {f.other, 999999, nil, clip, http.StatusNotFound},
	} {
		if st := c.who.uploadFinish(f.brandID, c.version, c.assets, nil, c.file, nil); st != c.want {
			t.Errorf("%s: status %d, want %d, %s", name, st, c.want, c.who.body)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE origin = 'external'`); n != 0 {
		t.Errorf("%d External Finishes stored after refusals", n)
	}
	// With valid Claims, and none declared, it is accepted.
	if st := f.other.uploadFinish(f.brandID, v.ID, nil, []int64{good, good}, clip, nil); st != http.StatusCreated {
		t.Errorf("valid: status %d, %s", st, f.other.body)
	}
}

func TestAnExternalFinishClaimMustCoverEverySKUTheStoryboardUses(t *testing.T) {
	f := newQCFixture(t)
	v := f.vs[0]
	productID := f.e.count(`SELECT product_id FROM skus WHERE id = $1`, f.skuID)
	other, st := f.manager.createSKU(f.brandID, int64(productID), "Varian lain")
	if st != http.StatusCreated {
		t.Fatalf("sku: status %d, %s", st, f.manager.body)
	}
	forOther, st := f.manager.createClaim(f.brandID, map[string]any{"text": "Khusus varian lain", "sources": []string{"Brief"},
		"scope": scopeJSON{Kind: "skus", ProductIDs: []int64{}, SkuIDs: []int64{other.ID}}, "validFrom": "2026-01-01T00:00:00Z", "validUntil": "2030-01-01T00:00:00Z"})
	if st != http.StatusCreated {
		t.Fatalf("claim: status %d, %s", st, f.manager.body)
	}
	forUsed, st := f.manager.createClaim(f.brandID, map[string]any{"text": "Khusus varian ini", "sources": []string{"Brief"},
		"scope": scopeJSON{Kind: "skus", ProductIDs: []int64{}, SkuIDs: []int64{f.skuID}}, "validFrom": "2026-01-01T00:00:00Z", "validUntil": "2030-01-01T00:00:00Z"})
	if st != http.StatusCreated {
		t.Fatalf("claim: status %d, %s", st, f.manager.body)
	}
	clip := goodVideo(t)
	// A Claim cleared for another SKU of the same Brand is not approved for this storyboard.
	var refused struct {
		Error    string  `json:"error"`
		ClaimIDs []int64 `json:"claimIds"`
	}
	if st := f.other.uploadFinish(f.brandID, v.ID, nil, []int64{forOther.ID}, clip, nil); st != http.StatusUnprocessableEntity {
		t.Fatalf("Claim of another SKU: status %d, want 422, %s", st, f.other.body)
	} else if err := json.Unmarshal([]byte(f.other.body), &refused); err != nil || refused.Error != "claim_not_approved" || !slices.Equal(refused.ClaimIDs, []int64{forOther.ID}) {
		t.Errorf("Claim of another SKU: %s", f.other.body)
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE origin = 'external'`); n != 0 {
		t.Errorf("%d External Finishes stored after the refusal", n)
	}
	if st := f.other.uploadFinish(f.brandID, v.ID, nil, []int64{forUsed.ID}, clip, nil); st != http.StatusCreated {
		t.Errorf("Claim of the SKU the Shots use: status %d, %s", st, f.other.body)
	}
	// When the Shots are about two SKUs, a Claim has to cover both: one SKU's Claim does not clear the other's Shot.
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE shots SET sku_id = $1, sku_asset_id = NULL WHERE id = (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = $2 ORDER BY position LIMIT 1)`, other.ID, v.ID); err != nil {
		t.Fatal(err)
	}
	if st := f.other.uploadFinish(f.brandID, v.ID, nil, []int64{forUsed.ID}, clip, nil); st != http.StatusUnprocessableEntity {
		t.Errorf("Claim of one of two SKUs: status %d, want 422, %s", st, f.other.body)
	}
	both := f.manager.mustClaim(f, "Untuk semua varian")
	if st := f.other.uploadFinish(f.brandID, v.ID, nil, []int64{both}, clip, nil); st != http.StatusCreated {
		t.Errorf("Claim of the whole Brand: status %d, %s", st, f.other.body)
	}
}

func TestAnExternalFinishReferencesALockedStoryboardVersionOfTheUsersBrand(t *testing.T) {
	f := newQCFixture(t)
	draft := f.shotsForProduction(f.ad(f.other, "Pesan lain", 1), nil)[0]
	clip := goodVideo(t)
	if st := f.other.uploadFinish(f.brandID, draft.ID, nil, nil, clip, nil); st != http.StatusConflict {
		t.Errorf("a draft version: status %d, want 409, %s", st, f.other.body)
	}
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "editor@teh.test", "editor")
	if st := stranger.uploadFinish(other.ID, f.vs[0].ID, nil, nil, clip, nil); st != http.StatusNotFound {
		t.Errorf("another Brand's version through their Brand: status %d, want 404", st)
	}
	if st := stranger.uploadFinish(f.brandID, f.vs[0].ID, nil, nil, clip, nil); st != http.StatusNotFound {
		t.Errorf("another Brand's version through ours: status %d, want 404", st)
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions`); n != 0 {
		t.Errorf("%d Video Versions stored after refusals", n)
	}
}

func TestSegregationOfDutiesStopsTheUploaderOfAnExternalFinishFromReviewingIt(t *testing.T) {
	f := newQCFixture(t)
	if st := f.admin.grant(f.brandID, "editor@mitra.test", "qc_reviewer"); st != http.StatusNoContent {
		t.Fatalf("grant: status %d, %s", st, f.admin.body)
	}
	var got videoVersionJSON
	if st := f.other.uploadFinish(f.brandID, f.vs[0].ID, nil, nil, goodVideo(t), &got); st != http.StatusCreated {
		t.Fatalf("upload: status %d, %s", st, f.other.body)
	}
	if q, _ := f.other.finalQueue(); len(q) != 1 || !q[0].CanReview {
		t.Fatalf("with Segregation of Duties off the Editor may review: %+v", q)
	}
	m := defaultMandate(1)
	m.SegregationOfDuties = true
	if _, st := f.manager.putMandate(f.brandID, m); st != http.StatusOK {
		t.Fatalf("mandate: status %d, %s", st, f.manager.body)
	}
	if q, _ := f.other.finalQueue(); len(q) != 1 || q[0].CanReview {
		t.Fatalf("the Editor uploaded it: %+v", q)
	}
	if _, st := f.other.reviewVideo(f.brandID, got.ID, passFinal()); st != http.StatusForbidden {
		t.Errorf("uploader reviews: status %d, want 403", st)
	}
	if n := f.e.count(`SELECT count(*) FROM video_version_reviews`); n != 0 {
		t.Errorf("%d reviews stored after a refusal", n)
	}
	if r, st := f.qc.reviewVideo(f.brandID, got.ID, passFinal()); st != http.StatusCreated || r.MandateVersion != 2 {
		t.Errorf("other reviewer: status %d, %+v", st, r)
	}
}

// mustClaim creates a Brand-wide Approved Claim valid now and returns its ID.
func (b *browser) mustClaim(f *qcFixture, text string) int64 {
	f.e.t.Helper()
	c, st := b.createClaim(f.brandID, claimBody(text, wholeBrand))
	if st != http.StatusCreated {
		f.e.t.Fatalf("claim: status %d, %s", st, b.body)
	}
	return c.ID
}
