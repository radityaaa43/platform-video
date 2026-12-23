package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/api"
)

type qcQueueItemJSON struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	BrandID   int64  `json:"brandId"`
	BrandName string `json:"brandName"`
	ShotID    int64  `json:"shotId"`
	ShotRole  string `json:"shotRole"`
	CanReview bool   `json:"canReview"`
	Talking   bool   `json:"talking"`
	PosterURL string `json:"posterUrl"`

	References []qcReferenceJSON `json:"references"`

	ShotPosition, VariantPosition, TakeNumber int
}

type qcReferenceJSON struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Version    int    `json:"version"`
	Media      string `json:"media"`
	PreviewURL string `json:"previewUrl"`
}

type reviewJSON struct {
	ID             int64  `json:"id"`
	TakeID         int64  `json:"takeId"`
	Kind           string `json:"kind"`
	Result         string `json:"result"`
	MandateVersion int    `json:"mandateVersion"`
}

type versionTakesJSON struct {
	Production struct {
		Takes []struct {
			ID        int64    `json:"id"`
			ShotID    int64    `json:"shotId"`
			Kind      string   `json:"kind"`
			QC        string   `json:"qc"`
			QCFailed  []string `json:"qcFailed"`
			QCNotes   string   `json:"qcNotes"`
			Selected  bool     `json:"selected"`
			PosterURL string   `json:"posterUrl"`
		} `json:"takes"`
		OtherVariants []otherVariantJSON `json:"otherVariants"`
	} `json:"production"`
}

type otherVariantJSON struct {
	ShotID              int64 `json:"shotId"`
	StoryboardVersionID int64 `json:"storyboardVersionId"`
	VariantPosition     int   `json:"variantPosition"`
	Version             int   `json:"version"`
	SelectedTakeID      int64 `json:"selectedTakeId"`
}

func (b *browser) qcQueue() ([]qcQueueItemJSON, int) {
	b.e.t.Helper()
	items, _, st := b.qcQueueMore()
	return items, st
}

// qcQueueMore also says whether Takes beyond the first hundred wait.
func (b *browser) qcQueueMore() ([]qcQueueItemJSON, bool, int) {
	b.e.t.Helper()
	var out struct {
		Takes []qcQueueItemJSON `json:"takes"`
		More  bool              `json:"more"`
	}
	st := b.do("GET", "/api/v1/qc/takes", nil, &out)
	return out.Takes, out.More, st
}

func (b *browser) reviewTake(brandID, takeID int64, aspects map[string]string) (reviewJSON, int) {
	b.e.t.Helper()
	var out reviewJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/takes/%d/review", brandID, takeID), map[string]any{"aspects": aspects, "notes": "Wajah konsisten"}, &out)
	return out, st
}

// selectTake makes takeID the Shot's Selected Take in Storyboard Version versionID and in the also versions.
func (b *browser) selectTake(brandID, versionID, shotID, takeID int64, also ...int64) int {
	b.e.t.Helper()
	return b.do("PUT", fmt.Sprintf("/api/v1/brands/%d/shots/%d/selected-take", brandID, shotID),
		map[string]any{"takeId": takeID, "storyboardVersionIds": append([]int64{versionID}, also...)}, nil)
}

// videoReviews counts the QC decisions on video Takes: the keyframe stills production passed are not this test's.
const videoReviews = `SELECT count(*) FROM take_reviews r JOIN takes t ON t.id = r.take_id WHERE t.kind = 'video'`

// passAll is a PASS for every aspect that applies to a Take that is not of a Talking Shot: lip-sync does not apply to it.
func passAll() map[string]string {
	return map[string]string{"identity": "PASS", "anatomy": "PASS", "contact": "PASS", "sku_colour_logo": "PASS", "claims": "PASS", "rights": "PASS"}
}

// passTalking adds the lip-sync a Take of a Talking Shot needs.
func passTalking() map[string]string {
	m := passAll()
	m["lip_sync"] = "PASS"
	return m
}

// qcFixture is a produced Ad of two Variants: its three shared Shots each have one generated video Take, which the Editor asked for.
type qcFixture struct {
	*productionFixture
	vs       []versionJSON
	qc       *browser
	videos   []qcQueueItemJSON // the queue as the first reviewer sees it before any review
	plain    []qcQueueItemJSON // those that are not of a Talking Shot (lip-sync does not apply)
	talkers  []qcQueueItemJSON // those that are
	reviewer string
}

func newQCFixture(t *testing.T, opts ...func(*api.Config)) *qcFixture {
	t.Helper()
	return qcFixtureOf(t, newProductionFixture(t, nil, opts...))
}

// qcFixtureOf produces the Ad on a production fixture whose worker already runs.
func qcFixtureOf(t *testing.T, pf *productionFixture) *qcFixture {
	t.Helper()
	f := &qcFixture{productionFixture: pf, reviewer: "qc@mitra.test"}
	f.vs = f.shotsForProduction(f.ad(f.other, "Pesan", 2), nil)
	f.lock(f.vs[0])
	f.lock(f.vs[1])
	f.settled(f.vs[0].ID)
	f.settled(f.vs[1].ID)
	f.qc = f.e.joined(f.admin, f.brandID, f.reviewer, "qc_reviewer")
	var st int
	if f.videos, st = f.qc.qcQueue(); st != http.StatusOK || len(f.videos) < 3 {
		t.Fatalf("queue: status %d, %d Takes, %s", st, len(f.videos), f.qc.body)
	}
	for _, q := range f.videos {
		if q.Talking {
			f.talkers = append(f.talkers, q)
		} else {
			f.plain = append(f.plain, q)
		}
	}
	if len(f.plain) < 3 || len(f.talkers) < 1 {
		t.Fatalf("%d Takes without lip-sync and %d of a Talking Shot, want 3 and 1", len(f.plain), len(f.talkers))
	}
	return f
}

// settled waits until production of the Variant has stopped, whatever number of Render Jobs its plan holds.
func (f *qcFixture) settled(versionID int64) {
	f.e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		f.other.storyboard(f.brandID, versionID)
		var p productionView
		if err := json.Unmarshal([]byte(f.other.body), &p); err != nil {
			f.e.t.Fatal(err)
		}
		if p.Production != nil && len(p.Production.RenderJobs) > 0 && !p.Production.Pending && f.passKeyframes() == 0 {
			return
		}
		if time.Now().After(deadline) {
			f.e.t.Fatalf("production of version %d did not finish: %s", versionID, f.other.body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// sharedShotTakes is one queued Take for each Shot both Variants list; the hook and CTA belong to one Variant, and a talking Shot queues two Takes.
func (f *qcFixture) sharedShotTakes() []qcQueueItemJSON {
	f.e.t.Helper()
	seen := map[int64]bool{}
	var out []qcQueueItemJSON
	for _, q := range f.videos {
		if q.ShotRole != "hook" && q.ShotRole != "cta" && !seen[q.ShotID] {
			seen[q.ShotID] = true
			out = append(out, q)
		}
	}
	if len(out) < 2 {
		f.e.t.Fatalf("%d shared Shots with a Take, want at least 2", len(out))
	}
	return out
}

func (f *qcFixture) takes(who *browser, v versionJSON) versionTakesJSON {
	f.e.t.Helper()
	var out versionTakesJSON
	if _, st := who.storyboard(f.brandID, v.ID); st != http.StatusOK {
		f.e.t.Fatalf("storyboard: status %d", st)
	}
	if err := json.Unmarshal([]byte(who.body), &out); err != nil {
		f.e.t.Fatal(err)
	}
	return out
}

// newerVersions adds, after the Ad pinned its versions, a second version of the Character with its own portrait and a second
// SKU reference file: neither may show in QC.
func (f *qcFixture) newerVersions() {
	f.e.t.Helper()
	for _, insert := range []struct {
		sql string
		id  int64
	}{
		{`WITH v AS (INSERT INTO character_versions (brand_id, character_id, version, created_by)
			SELECT brand_id, character_id, 2, created_by FROM character_versions WHERE id = $1 RETURNING id)
		 INSERT INTO character_images (brand_id, character_version_id, kind, object_key, original_filename, content_type, size_bytes, sha256, width, height, created_by)
		 SELECT i.brand_id, v.id, i.kind, i.object_key, i.original_filename, i.content_type, i.size_bytes, i.sha256, i.width, i.height, i.created_by
		 FROM character_images i, v WHERE i.character_version_id = $1 AND i.kind = 'master'`, f.version},
		{`INSERT INTO reference_files (brand_id, sku_id, version, kind, object_key, original_filename, content_type, size_bytes, sha256, width, height, imported_by)
		 SELECT brand_id, sku_id, 2, kind, object_key, original_filename, content_type, size_bytes, sha256, width, height, imported_by FROM reference_files WHERE sku_id = $1`, f.skuID},
	} {
		if _, err := f.e.pool.Exec(f.e.t.Context(), insert.sql, insert.id); err != nil {
			f.e.t.Fatal(err)
		}
	}
}

// expectPinnedReferences fails unless refs are the Character portrait and the SKU reference the Ad pinned, both at version 1, and the
// reviewer, but no reviewer of another Brand, can open them.
func (f *qcFixture) expectPinnedReferences(refs []qcReferenceJSON) {
	f.e.t.Helper()
	if len(refs) != 2 || refs[0].Kind != "character" || refs[0].Name != "Nadia" || refs[1].Kind != "sku" || refs[1].Name == "" {
		f.e.t.Fatalf("references: %+v, want the Character and one SKU", refs)
	}
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "qc_reviewer")
	for _, r := range refs {
		if r.Version != 1 || r.Media != "image" || !strings.Contains(r.PreviewURL, "/1/") {
			f.e.t.Errorf("%s: %+v, want the pinned version 1", r.Kind, r)
		}
		if st := f.qc.do("GET", r.PreviewURL, nil, nil); st != http.StatusOK {
			f.e.t.Errorf("%s: the reviewer opens %s: status %d", r.Kind, r.PreviewURL, st)
		}
		if st := stranger.do("GET", r.PreviewURL, nil, nil); st != http.StatusNotFound {
			f.e.t.Errorf("%s: a reviewer of another Brand opens %s: status %d, want 404", r.Kind, r.PreviewURL, st)
		}
	}
}

// hideReferences purges the SKU reference and gives the Character to the Agency, whose previews no Brand may open (ADR-0008).
func (f *qcFixture) hideReferences() {
	f.e.t.Helper()
	for _, sql := range []string{
		`UPDATE reference_files SET purge_state = 'purge_pending'`, `UPDATE character_images SET brand_id = NULL`,
		`UPDATE character_checks SET brand_id = NULL, scene_id = NULL, setting = 'latar ' || scene_id`, // the Agency's Scene test names a setting
		`UPDATE character_versions SET brand_id = NULL`, `UPDATE characters SET brand_id = NULL`,
	} {
		if _, err := f.e.pool.Exec(f.e.t.Context(), sql); err != nil {
			f.e.t.Fatal(err)
		}
	}
}

func namedWithoutPreview(refs []qcReferenceJSON) bool {
	return len(refs) == 2 && refs[0].Name != "" && refs[0].PreviewURL == "" && refs[1].Name != "" && refs[1].PreviewURL == ""
}

func TestTheQCQueueShowsTheReferencesTheShotPinned(t *testing.T) {
	f := newQCFixture(t)
	f.newerVersions()
	got, st := f.qc.qcQueue()
	if st != http.StatusOK || len(got) == 0 {
		t.Fatalf("queue: status %d, %d Takes", st, len(got))
	}
	f.expectPinnedReferences(got[0].References)

	// A file nobody in the Brand may open is named, without a link that would fail.
	f.hideReferences()
	if got, _ = f.qc.qcQueue(); !namedWithoutPreview(got[0].References) {
		t.Errorf("references that cannot be previewed: %+v", got[0].References)
	}

	// A Shot without a SKU has only its Character to compare with.
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE shots SET sku_asset_id = NULL, sku_id = NULL WHERE id = $1`, got[0].ShotID); err != nil {
		t.Fatal(err)
	}
	if got, _ = f.qc.qcQueue(); len(got[0].References) != 1 || got[0].References[0].Kind != "character" {
		t.Errorf("references of a Shot without a SKU: %+v", got[0].References)
	}
}

func TestTheQCQueueListsOnlyTakesOfTheReviewersBrands(t *testing.T) {
	f := newQCFixture(t)
	for _, q := range f.videos {
		if q.BrandID != f.brandID || q.BrandName != "Kopi Pagi" || !q.CanReview {
			t.Errorf("queue item %+v", q)
		}
	}
	// A reviewer of another Brand, an Editor and a Client Viewer see none of them.
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "qc_reviewer")
	for name, b := range map[string]*browser{"reviewer of another Brand": stranger, "Editor": f.other, "Client Viewer": f.viewer} {
		if got, st := b.qcQueue(); st != http.StatusOK || len(got) != 0 {
			t.Errorf("%s: status %d, %d Takes", name, st, len(got))
		}
	}
	// A reviewed Take leaves the queue.
	if _, st := f.qc.reviewTake(f.brandID, f.plain[0].ID, passAll()); st != http.StatusCreated {
		t.Fatalf("review: status %d, %s", st, f.qc.body)
	}
	if got, _ := f.qc.qcQueue(); len(got) != len(f.videos)-1 {
		t.Errorf("%d Takes after one review, want %d", len(got), len(f.videos)-1)
	}
}

func TestAReviewStoresTheAspectsTheReviewerKindAndTheMandateVersionAndOneFailFailsTheTake(t *testing.T) {
	f := newQCFixture(t)
	take := f.plain[0].ID
	r, st := f.qc.reviewTake(f.brandID, take, passAll())
	if st != http.StatusCreated || r.TakeID != take || r.Kind != "human" || r.Result != "PASS" || r.MandateVersion != 1 {
		t.Fatalf("review: status %d, %+v, %s", st, r, f.qc.body)
	}
	reviewer := f.e.userID(f.reviewer)
	if n := f.e.count(`SELECT count(*) FROM take_reviews r JOIN brand_mandate_versions v ON v.id = r.mandate_version_id
		WHERE r.take_id = $1 AND r.kind = 'human' AND r.reviewer_id = $2 AND r.result = 'PASS' AND v.version = 1 AND v.brand_id = $3`, take, reviewer, f.brandID); n != 1 {
		t.Errorf("%d matching review rows, want 1", n)
	}
	if n := f.e.count(`SELECT count(*) FROM take_review_aspects WHERE review_id = $1 AND result = 'PASS'`, r.ID); n != 6 {
		t.Errorf("%d PASS aspects, want 6: lip-sync does not apply to this Take", n)
	}
	if _, st := f.qc.reviewTake(f.brandID, take, passAll()); st != http.StatusConflict {
		t.Errorf("second review: status %d, want 409", st)
	}

	// One FAIL holds the Shot, whatever else passed.
	bad := passAll()
	bad["claims"] = "FAIL"
	if r, st := f.qc.reviewTake(f.brandID, f.plain[1].ID, bad); st != http.StatusCreated || r.Result != "FAIL" {
		t.Errorf("failed review: status %d, %+v", st, r)
	}
	// A FAIL needs no other judgement; a PASS must judge every aspect; nothing else is an aspect or a result.
	if r, st := f.qc.reviewTake(f.brandID, f.plain[2].ID, map[string]string{"identity": "FAIL"}); st != http.StatusCreated || r.Result != "FAIL" {
		t.Errorf("single FAIL: status %d, %+v", st, r)
	}
	if st := f.other.do("POST", fmt.Sprintf("/api/v1/brands/%d/takes/%d/review", f.brandID, f.plain[1].ID), map[string]any{"aspects": passAll()}, nil); st != http.StatusForbidden {
		t.Errorf("Editor reviews: status %d, want 403", st)
	}
	if _, st := f.qc.reviewTake(f.brandID, 999999, passAll()); st != http.StatusNotFound {
		t.Errorf("unknown Take: status %d, want 404", st)
	}
	// Notes may not be an essay.
	if st := f.qc.do("POST", fmt.Sprintf("/api/v1/brands/%d/takes/%d/review", f.brandID, f.plain[1].ID), map[string]any{"aspects": passAll(), "notes": strings.Repeat("x", 1001)}, nil); st == http.StatusCreated {
		t.Errorf("1001-character notes accepted")
	}
}

// Ticket #250: the Editor regenerates on the reviewer's word, so a FAIL says why and the version page shows it.
func TestAFailingReviewNeedsAReasonAndTheEditorReadsIt(t *testing.T) {
	f := newQCFixture(t)
	failed, passed := f.plain[0], f.plain[1]
	review := func(take int64, aspects map[string]string, notes string) int {
		return f.qc.do("POST", fmt.Sprintf("/api/v1/brands/%d/takes/%d/review", f.brandID, take), map[string]any{"aspects": aspects, "notes": notes}, nil)
	}
	bad := passAll()
	bad["claims"], bad["anatomy"] = "FAIL", "FAIL"
	for _, notes := range []string{"", " \n "} {
		if st := review(failed.ID, bad, notes); st != http.StatusBadRequest || !strings.Contains(f.qc.body, "reason_required") {
			t.Errorf("FAIL with notes %q: status %d, %s, want 400 reason_required", notes, st, f.qc.body)
		}
	}
	if n := f.e.count(videoReviews); n != 0 {
		t.Fatalf("%d reviews stored without a reason", n)
	}
	if st := review(failed.ID, bad, " Enam jari di tangan kiri. "); st != http.StatusCreated {
		t.Fatalf("FAIL with a reason: status %d, %s", st, f.qc.body)
	}
	if st := review(passed.ID, passAll(), ""); st != http.StatusCreated {
		t.Fatalf("PASS without a note: status %d, %s", st, f.qc.body)
	}
	seen := 0
	for _, tk := range f.takes(f.other, f.vs[0]).Production.Takes {
		switch tk.ID {
		case failed.ID:
			seen++
			if tk.QC != "FAIL" || !slices.Equal(tk.QCFailed, []string{"anatomy", "claims"}) || tk.QCNotes != "Enam jari di tangan kiri." {
				t.Errorf("failed Take as the Editor reads it: %+v", tk)
			}
		case passed.ID:
			seen++
			if tk.QC != "PASS" || tk.QCFailed != nil || tk.QCNotes != "" {
				t.Errorf("passed Take as the Editor reads it: %+v", tk)
			}
		}
	}
	if seen != 2 {
		t.Errorf("the version lists %d of the 2 reviewed Takes", seen)
	}
}

func TestInvalidAspectsAreRefusedBeforeAnythingIsStored(t *testing.T) {
	f := newQCFixture(t)
	take := f.plain[0].ID
	for name, aspects := range map[string]map[string]string{
		"missing aspect": {"identity": "PASS"}, "unknown aspect": {"smell": "FAIL"}, "unknown result": {"identity": "MAYBE"}, "none": {},
	} {
		if _, st := f.qc.reviewTake(f.brandID, take, aspects); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if n := f.e.count(videoReviews); n != 0 {
		t.Errorf("%d reviews stored", n)
	}
}

func TestSegregationOfDutiesStopsTheCreatorOfATakeFromReviewingIt(t *testing.T) {
	f := newQCFixture(t)
	editor := f.e.userID("editor@mitra.test")
	if st := f.admin.grant(f.brandID, "editor@mitra.test", "qc_reviewer"); st != http.StatusNoContent {
		t.Fatalf("grant: status %d, %s", st, f.admin.body)
	}
	if q, _ := f.other.qcQueue(); len(q) != len(f.videos) || !q[0].CanReview {
		t.Fatalf("with Segregation of Duties off the Editor may review: %+v", q)
	}

	m := defaultMandate(1)
	m.SegregationOfDuties = true
	if _, st := f.manager.putMandate(f.brandID, m); st != http.StatusOK {
		t.Fatalf("mandate: status %d, %s", st, f.manager.body)
	}
	q, _ := f.other.qcQueue()
	if len(q) != len(f.videos) || q[0].CanReview {
		t.Fatalf("the Editor created these Takes: %+v", q)
	}
	if _, st := f.other.reviewTake(f.brandID, f.plain[0].ID, passAll()); st != http.StatusForbidden {
		t.Errorf("creator reviews: status %d, want 403", st)
	}
	if n := f.e.count(videoReviews); n != 0 {
		t.Errorf("%d reviews stored after a refusal", n)
	}
	if a := f.e.auditActions(f.brandID, "access.denied"); len(a) == 0 {
		t.Errorf("the refusal left no audit entry")
	}
	// Someone else may, and the record names the new mandate version.
	if r, st := f.qc.reviewTake(f.brandID, f.plain[0].ID, passAll()); st != http.StatusCreated || r.MandateVersion != 2 {
		t.Errorf("other reviewer: status %d, %+v", st, r)
	}
	// An imported clip is "created" by whoever imported it.
	f.e.insertImportedTake(f.brandID, f.plain[1].ShotID, editor)
	var imported int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT max(id) FROM takes`).Scan(&imported); err != nil {
		t.Fatal(err)
	}
	if _, st := f.other.reviewTake(f.brandID, imported, passAll()); st != http.StatusForbidden {
		t.Errorf("importer reviews: status %d, want 403", st)
	}
}

// insertImportedTake adds a licensed clip to a Shot without the upload path, as imported by userID.
func (e *env) insertImportedTake(brandID, shotID, userID int64) {
	e.t.Helper()
	if _, err := e.pool.Exec(e.t.Context(), `INSERT INTO takes (kind, uri, checksum, duration_ms, brand_id, shot_id, source, license_note, imported_by)
		VALUES ('video', 'brands/x/clip', 'c', 1000, $1, $2, 'imported', 'Lisensi stok', $3)`, brandID, shotID, userID); err != nil {
		e.t.Fatal(err)
	}
}

// ADR-0016: the Selected Take belongs to one Storyboard Version and Shot.
func TestOnlyAPassTakeBecomesTheSelectedTakeAndOnlyInTheStoryboardVersionItIsChosenIn(t *testing.T) {
	f := newQCFixture(t)
	shots := f.sharedShotTakes()
	shared, other := shots[0], shots[1]
	v1, v2 := f.vs[0], f.vs[1]
	if st := f.other.selectTake(f.brandID, v1.ID, shared.ShotID, shared.ID); st != http.StatusConflict || !strings.Contains(f.other.body, "take_not_pass") {
		t.Errorf("unreviewed Take: status %d, %s", st, f.other.body)
	}
	bad := passAll()
	bad["claims"] = "FAIL"
	f.qc.reviewTake(f.brandID, shared.ID, bad)
	if st := f.other.selectTake(f.brandID, v1.ID, shared.ShotID, shared.ID); st != http.StatusConflict {
		t.Errorf("FAIL Take: status %d", st)
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes`); n != 0 {
		t.Fatalf("%d Selected Takes after refusals", n)
	}

	f.qc.reviewTake(f.brandID, other.ID, passAll())
	if st := f.other.selectTake(f.brandID, v1.ID, other.ShotID, other.ID); st != http.StatusOK {
		t.Fatalf("PASS Take: status %d, %s", st, f.other.body)
	}
	if st := f.other.selectTake(f.brandID, v1.ID, other.ShotID, other.ID); st != http.StatusOK { // choosing it again changes nothing
		t.Errorf("same Take again: status %d", st)
	}
	// The Take belongs to its Shot only, in a locked version that lists the Shot; the QC Reviewer does not choose.
	if st := f.other.selectTake(f.brandID, v1.ID, shared.ShotID, other.ID); st != http.StatusNotFound {
		t.Errorf("Take of another Shot: status %d, want 404", st)
	}
	hook := v1.Shots[0].ID // Variant 2 does not list Variant 1's hook
	if st := f.other.selectTake(f.brandID, v2.ID, hook, f.takesOf(v1)[0][0]); st != http.StatusNotFound {
		t.Errorf("version that does not list the Shot: status %d, want 404", st)
	}
	if st := f.other.do("PUT", fmt.Sprintf("/api/v1/brands/%d/shots/%d/selected-take", f.brandID, other.ShotID), map[string]any{"takeId": other.ID}, nil); st != http.StatusBadRequest {
		t.Errorf("no Storyboard Version: status %d, want 400", st)
	}
	if st := f.qc.selectTake(f.brandID, v1.ID, other.ShotID, other.ID); st != http.StatusForbidden {
		t.Errorf("QC Reviewer selects: status %d, want 403", st)
	}
	if st := f.viewer.selectTake(f.brandID, v1.ID, other.ShotID, other.ID); st != http.StatusForbidden {
		t.Errorf("Client Viewer selects: status %d, want 403", st)
	}

	// Both Variants list the Shot, but only Variant 1 chose: Variant 2 has no Selected Take, and both show the QC results.
	for i, v := range f.vs {
		var got []int64
		for _, tk := range f.takes(f.other, v).Production.Takes {
			if tk.Selected {
				got = append(got, tk.ID)
			}
			if tk.ID == other.ID && tk.QC != "PASS" || tk.ID == shared.ID && tk.QC != "FAIL" {
				t.Errorf("Variant %d: Take %d has QC %q", i+1, tk.ID, tk.QC)
			}
		}
		if want := map[int][]int64{0: {other.ID}, 1: nil}[i]; !slices.Equal(got, want) {
			t.Errorf("Variant %d: Selected Takes %v, want %v", i+1, got, want)
		}
	}
	// Variant 1's page names Variant 2's version for the shared Shot, without a Selected Take there yet.
	if got := f.takes(f.other, v1).Production.OtherVariants; !slices.Contains(got, otherVariantJSON{ShotID: other.ShotID, StoryboardVersionID: v2.ID, VariantPosition: 2, Version: 1}) {
		t.Errorf("other Variants %+v", got)
	}

	// A second PASS Take of the same Shot replaces it, and the change is audited with the version and the one it replaced.
	f.e.insertImportedTake(f.brandID, other.ShotID, f.e.userID("editor@mitra.test"))
	var second int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT max(id) FROM takes`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	f.qc.reviewTake(f.brandID, second, passAll())
	if st := f.other.selectTake(f.brandID, v1.ID, other.ShotID, second); st != http.StatusOK {
		t.Fatalf("second Take: status %d, %s", st, f.other.body)
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE shot_id = $1`, other.ShotID); n != 1 {
		t.Errorf("Shot has %d Selected Takes, want 1 (Variant 1's)", n)
	}
	stills := f.e.count(`SELECT count(*) FROM takes WHERE kind = 'image'`) // passed while production settled, before anything here
	if a := f.e.auditActions(f.brandID, "take."); !slices.Equal(a[stills:], []string{"take.reviewed", "take.reviewed", "take.selected", "take.reviewed", "take.selected"}) {
		t.Errorf("audit trail %v", a)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'take.selected' AND metadata->>'previous_take_id' = $1 AND metadata->>'storyboard_version_id' = $2`,
		fmt.Sprint(other.ID), fmt.Sprint(v1.ID)); n != 1 {
		t.Errorf("%d selection events name the replaced Take and the version", n)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'take.reviewed' AND actor_user_id = $1 AND metadata->>'kind' = 'human'`, f.e.userID(f.reviewer)); n != 3 {
		t.Errorf("%d human review events", n)
	}
}

// The database refuses a Selected Take that did not pass, whatever code writes it.
func TestTheDatabaseRefusesASelectedTakeWithoutAPassReview(t *testing.T) {
	f := newQCFixture(t)
	take := f.plain[0]
	insert := func() error {
		_, err := f.e.pool.Exec(t.Context(), `INSERT INTO selected_takes (storyboard_version_id, shot_id, brand_id, take_id, selected_by)
			SELECT storyboard_version_id, $1, $2, $3, $4 FROM storyboard_shots WHERE shot_id = $1 LIMIT 1`,
			take.ShotID, f.brandID, take.ID, f.e.userID("editor@mitra.test"))
		return err
	}
	if insert() == nil {
		t.Error("an unreviewed Take was selected")
	}
	bad := passAll()
	bad["rights"] = "FAIL"
	f.qc.reviewTake(f.brandID, take.ID, bad)
	if insert() == nil {
		t.Error("a FAIL Take was selected")
	}
}

func TestLipSyncAppliesOnlyToTakesOfATalkingShot(t *testing.T) {
	f := newQCFixture(t)
	for _, q := range f.talkers {
		if q.ShotRole != "hook" && q.ShotRole != "cta" {
			t.Errorf("a Take of a %s Shot is listed as talking", q.ShotRole)
		}
	}
	aspectsOf := func(reviewID int64) []string {
		rows, err := f.e.pool.Query(t.Context(), `SELECT aspect FROM take_review_aspects WHERE review_id = $1 ORDER BY aspect`, reviewID)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	// Any other Take: lip-sync is not asked for, not stored and refused when sent.
	plain := f.plain[0]
	r, st := f.qc.reviewTake(f.brandID, plain.ID, passAll())
	if st != http.StatusCreated || r.Result != "PASS" || slices.Contains(aspectsOf(r.ID), "lip_sync") {
		t.Errorf("plain Take without lip-sync: status %d, %+v, aspects %v", st, r, aspectsOf(r.ID))
	}
	if _, st := f.qc.reviewTake(f.brandID, f.plain[1].ID, passTalking()); st != http.StatusBadRequest {
		t.Errorf("plain Take with lip-sync: status %d, want 400", st)
	}

	// A Take of a Talking Shot: a PASS needs lip-sync too, and it is stored.
	talker := f.talkers[0]
	if _, st := f.qc.reviewTake(f.brandID, talker.ID, passAll()); st != http.StatusBadRequest {
		t.Errorf("talking Take without lip-sync: status %d, want 400", st)
	}
	r, st = f.qc.reviewTake(f.brandID, talker.ID, passTalking())
	if st != http.StatusCreated || r.Result != "PASS" || !slices.Contains(aspectsOf(r.ID), "lip_sync") {
		t.Errorf("talking Take with lip-sync: status %d, %+v, aspects %v", st, r, aspectsOf(r.ID))
	}
	if n := f.e.count(videoReviews); n != 2 {
		t.Errorf("%d reviews stored, want 2: the refused ones must leave nothing", n)
	}
}

func TestSegregationOfDutiesRefusesATakeNobodyIsRecordedToHaveCreated(t *testing.T) {
	f := newQCFixture(t)
	m := defaultMandate(1)
	m.SegregationOfDuties = true
	if _, st := f.manager.putMandate(f.brandID, m); st != http.StatusOK {
		t.Fatalf("mandate: status %d, %s", st, f.manager.body)
	}
	take := f.plain[0]
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE render_jobs SET requested_by = NULL WHERE id = (SELECT render_job_id FROM takes WHERE id = $1)`, take.ID); err != nil {
		t.Fatal(err)
	}
	if q, _ := f.qc.qcQueue(); !slices.ContainsFunc(q, func(i qcQueueItemJSON) bool { return i.ID == take.ID && !i.CanReview }) {
		t.Errorf("the Take without a creator is listed as reviewable: %+v", q)
	}
	if _, st := f.qc.reviewTake(f.brandID, take.ID, passAll()); st != http.StatusForbidden || !strings.Contains(f.qc.body, "creator_unknown") {
		t.Errorf("no recorded creator: status %d, %s, want 403 creator_unknown", st, f.qc.body)
	}
	if n := f.e.count(videoReviews); n != 0 {
		t.Errorf("%d reviews stored after a refusal", n)
	}
	// Switched off, the same Take may be reviewed: only the rule refuses it.
	m = defaultMandate(2)
	if _, st := f.manager.putMandate(f.brandID, m); st != http.StatusOK {
		t.Fatalf("mandate: status %d, %s", st, f.manager.body)
	}
	if _, st := f.qc.reviewTake(f.brandID, take.ID, passAll()); st != http.StatusCreated {
		t.Errorf("without Segregation of Duties: status %d, %s", st, f.qc.body)
	}
}

func TestTheQueueShowsAHundredTakesAndSaysWhenMoreWait(t *testing.T) {
	f := newQCFixture(t)
	if items, more, st := f.qc.qcQueueMore(); st != http.StatusOK || more || len(items) != len(f.videos) {
		t.Fatalf("a short queue: status %d, more %v, %d Takes", st, more, len(items))
	}
	if _, err := f.e.pool.Exec(t.Context(), `INSERT INTO takes (kind, uri, checksum, duration_ms, brand_id, shot_id, source, license_note, imported_by)
		SELECT 'video', 'brands/x/clip' || n, 'c' || n, 1000, $1, $2, 'imported', 'Lisensi stok', $3 FROM generate_series(1, 100) n`,
		f.brandID, f.plain[0].ShotID, f.e.userID("editor@mitra.test")); err != nil {
		t.Fatal(err)
	}
	items, more, st := f.qc.qcQueueMore()
	if st != http.StatusOK || !more || len(items) != 100 {
		t.Errorf("a long queue: status %d, more %v, %d Takes, want 100 and more", st, more, len(items))
	}
	// A row names its Shot and Take as the Variant page does.
	for _, q := range f.videos {
		if q.ShotPosition < 1 || q.VariantPosition < 1 || q.TakeNumber < 1 {
			t.Errorf("queue item without a position: %+v", q)
		}
	}
}

func TestOnlyAgencyStaffOfTheBrandPlayATake(t *testing.T) {
	f := newQCFixture(t)
	path := fmt.Sprintf("/api/v1/brands/%d/takes/%d/stream", f.brandID, f.videos[0].ID)
	for _, who := range []struct {
		name string
		b    *browser
		want int
	}{{"QC Reviewer", f.qc, http.StatusOK}, {"Editor", f.other, http.StatusOK}, {"Account Manager", f.manager, http.StatusOK}, {"Client Viewer", f.viewer, http.StatusForbidden}} {
		if st := who.b.characterBytes(path, ""); st != who.want {
			t.Errorf("%s: status %d, want %d", who.name, st, who.want)
		}
	}
	// The player seeks: a Range is answered with 206 and the MP4 type, and nothing but the file comes back.
	if st := f.qc.characterBytes(path, "bytes=0-31"); st != http.StatusPartialContent || len(f.qc.body) != 32 {
		t.Errorf("range: status %d, %d bytes, want 206 and 32", st, len(f.qc.body))
	}
	// A Take made before its size was kept still plays.
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE takes SET size_bytes = 0 WHERE id = $1`, f.videos[0].ID); err != nil {
		t.Fatal(err)
	}
	if st := f.qc.characterBytes(path, "bytes=0-31"); st != http.StatusPartialContent || len(f.qc.body) != 32 {
		t.Errorf("a Take without a stored size: status %d, %d bytes, want 206 and 32", st, len(f.qc.body))
	}
	// A person of another Brand, an id nobody has, and another Brand's Take under this Brand's path all find nothing.
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "editor")
	for _, p := range []string{path, fmt.Sprintf("/api/v1/brands/%d/takes/%d/stream", other.ID, f.videos[0].ID), fmt.Sprintf("/api/v1/brands/%d/takes/999999/stream", f.brandID)} {
		if st := stranger.characterBytes(p, ""); st != http.StatusNotFound {
			t.Errorf("stranger %s: status %d, want 404", p, st)
		}
	}
	if st := f.qc.characterBytes(fmt.Sprintf("/api/v1/brands/%d/takes/999999/stream", f.brandID), ""); st != http.StatusNotFound {
		t.Errorf("unknown id: status %d, want 404", st)
	}
}

func TestATakePosterIsServedUnderTheMediaPolicyAndAMissingOneIsAbsent(t *testing.T) {
	f := newQCFixture(t)
	take := f.videos[0]
	path := fmt.Sprintf("/api/v1/brands/%d/takes/%d/poster", f.brandID, take.ID)
	if take.PosterURL != path {
		t.Fatalf("queue poster URL %q, want %q", take.PosterURL, path)
	}
	if st := f.qc.characterBytes(path, ""); st != http.StatusOK || !strings.HasPrefix(f.qc.header.Get("Content-Type"), "image/jpeg") || !strings.HasPrefix(f.qc.body, "\xff\xd8") {
		t.Errorf("poster: status %d, type %q", st, f.qc.header.Get("Content-Type"))
	}
	if _, st := f.other.storyboard(f.brandID, f.vs[0].ID); st != http.StatusOK {
		t.Fatalf("storyboard: status %d", st)
	}
	var page versionTakesJSON
	if err := json.Unmarshal([]byte(f.other.body), &page); err != nil {
		t.Fatal(err)
	}
	for _, tk := range page.Production.Takes {
		if want := fmt.Sprintf("/api/v1/brands/%d/takes/%d/poster", f.brandID, tk.ID); tk.Kind == "video" && tk.PosterURL != want || tk.Kind != "video" && tk.PosterURL != "" {
			t.Errorf("Take %d (%s): poster URL %q, want %q for a video Take only", tk.ID, tk.Kind, tk.PosterURL, want)
		}
	}
	// The poster follows the media's policy: no Client Viewer, nobody of another Brand.
	if st := f.viewer.characterBytes(path, ""); st != http.StatusForbidden {
		t.Errorf("Client Viewer: status %d, want 403", st)
	}
	other := f.admin.createBrand(f.admin.createClient("Teh Hutan").ID, "Teh Pagi")
	stranger := f.e.joined(f.admin, other.ID, "stranger@teh.test", "editor")
	for _, p := range []string{path, fmt.Sprintf("/api/v1/brands/%d/takes/%d/poster", other.ID, take.ID), fmt.Sprintf("/api/v1/brands/%d/takes/999999/poster", f.brandID)} {
		if st := stranger.characterBytes(p, ""); st != http.StatusNotFound {
			t.Errorf("stranger %s: status %d, want 404", p, st)
		}
	}
	// A Take without a poster (an older row, a failed extraction) has no URL and nothing to fetch; its video still plays.
	if _, err := f.e.pool.Exec(t.Context(), `UPDATE takes SET poster_uri = '' WHERE id = $1`, take.ID); err != nil {
		t.Fatal(err)
	}
	items, _, st := f.qc.qcQueueMore()
	if st != http.StatusOK {
		t.Fatalf("queue: status %d", st)
	}
	for _, q := range items {
		if q.ID == take.ID && q.PosterURL != "" {
			t.Errorf("a Take without a poster has the URL %q", q.PosterURL)
		}
	}
	if st := f.qc.characterBytes(path, ""); st != http.StatusNotFound {
		t.Errorf("missing poster: status %d, want 404", st)
	}
	if st := f.qc.characterBytes(fmt.Sprintf("/api/v1/brands/%d/takes/%d/stream", f.brandID, take.ID), "bytes=0-31"); st != http.StatusPartialContent {
		t.Errorf("the Take without a poster does not play: status %d", st)
	}
}
