package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

type qcQueueItemJSON struct {
	ID        int64  `json:"id"`
	BrandID   int64  `json:"brandId"`
	BrandName string `json:"brandName"`
	ShotID    int64  `json:"shotId"`
	ShotRole  string `json:"shotRole"`
	CanReview bool   `json:"canReview"`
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
			ID       int64  `json:"id"`
			ShotID   int64  `json:"shotId"`
			Kind     string `json:"kind"`
			QC       string `json:"qc"`
			Selected bool   `json:"selected"`
		} `json:"takes"`
	} `json:"production"`
}

func (b *browser) qcQueue() ([]qcQueueItemJSON, int) {
	b.e.t.Helper()
	var out struct {
		Takes []qcQueueItemJSON `json:"takes"`
	}
	st := b.do("GET", "/api/v1/qc/takes", nil, &out)
	return out.Takes, st
}

func (b *browser) reviewTake(brandID, takeID int64, aspects map[string]string) (reviewJSON, int) {
	b.e.t.Helper()
	var out reviewJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/takes/%d/review", brandID, takeID), map[string]any{"aspects": aspects, "notes": "Wajah konsisten"}, &out)
	return out, st
}

func (b *browser) selectTake(brandID, shotID, takeID int64) int {
	b.e.t.Helper()
	return b.do("PUT", fmt.Sprintf("/api/v1/brands/%d/shots/%d/selected-take", brandID, shotID), map[string]any{"takeId": takeID}, nil)
}

func passAll() map[string]string {
	return map[string]string{"identity": "PASS", "anatomy": "PASS", "contact": "PASS", "sku_colour_logo": "PASS", "claims": "PASS", "rights": "PASS", "lip_sync": "PASS"}
}

// qcFixture is a produced Ad of two Variants: its three shared Shots each have one generated video Take, which the Editor asked for.
type qcFixture struct {
	*productionFixture
	vs       []versionJSON
	qc       *browser
	videos   []qcQueueItemJSON // the queue as the first reviewer sees it before any review
	reviewer string
}

func newQCFixture(t *testing.T) *qcFixture {
	t.Helper()
	f := &qcFixture{productionFixture: newProductionFixture(t, nil), reviewer: "qc@mitra.test"}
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
		if p.Production != nil && len(p.Production.RenderJobs) > 0 && !p.Production.Pending {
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
	if _, st := f.qc.reviewTake(f.brandID, f.videos[0].ID, passAll()); st != http.StatusCreated {
		t.Fatalf("review: status %d, %s", st, f.qc.body)
	}
	if got, _ := f.qc.qcQueue(); len(got) != len(f.videos)-1 {
		t.Errorf("%d Takes after one review, want %d", len(got), len(f.videos)-1)
	}
}

func TestAReviewStoresTheAspectsTheReviewerKindAndTheMandateVersionAndOneFailFailsTheTake(t *testing.T) {
	f := newQCFixture(t)
	take := f.videos[0].ID
	r, st := f.qc.reviewTake(f.brandID, take, passAll())
	if st != http.StatusCreated || r.TakeID != take || r.Kind != "human" || r.Result != "PASS" || r.MandateVersion != 1 {
		t.Fatalf("review: status %d, %+v, %s", st, r, f.qc.body)
	}
	reviewer := f.e.userID(f.reviewer)
	if n := f.e.count(`SELECT count(*) FROM take_reviews r JOIN brand_mandate_versions v ON v.id = r.mandate_version_id
		WHERE r.take_id = $1 AND r.kind = 'human' AND r.reviewer_id = $2 AND r.result = 'PASS' AND v.version = 1 AND v.brand_id = $3`, take, reviewer, f.brandID); n != 1 {
		t.Errorf("%d matching review rows, want 1", n)
	}
	if n := f.e.count(`SELECT count(*) FROM take_review_aspects WHERE review_id = $1 AND result = 'PASS'`, r.ID); n != 7 {
		t.Errorf("%d PASS aspects, want 7", n)
	}
	if _, st := f.qc.reviewTake(f.brandID, take, passAll()); st != http.StatusConflict {
		t.Errorf("second review: status %d, want 409", st)
	}

	// One FAIL holds the Shot, whatever else passed.
	bad := passAll()
	bad["lip_sync"] = "FAIL"
	if r, st := f.qc.reviewTake(f.brandID, f.videos[1].ID, bad); st != http.StatusCreated || r.Result != "FAIL" {
		t.Errorf("failed review: status %d, %+v", st, r)
	}
	// A FAIL needs no other judgement; a PASS must judge every aspect; nothing else is an aspect or a result.
	if r, st := f.qc.reviewTake(f.brandID, f.videos[2].ID, map[string]string{"identity": "FAIL"}); st != http.StatusCreated || r.Result != "FAIL" {
		t.Errorf("single FAIL: status %d, %+v", st, r)
	}
	if st := f.other.do("POST", fmt.Sprintf("/api/v1/brands/%d/takes/%d/review", f.brandID, f.videos[1].ID), map[string]any{"aspects": passAll()}, nil); st != http.StatusForbidden {
		t.Errorf("Editor reviews: status %d, want 403", st)
	}
	if _, st := f.qc.reviewTake(f.brandID, 999999, passAll()); st != http.StatusNotFound {
		t.Errorf("unknown Take: status %d, want 404", st)
	}
	// Notes may not be an essay.
	if st := f.qc.do("POST", fmt.Sprintf("/api/v1/brands/%d/takes/%d/review", f.brandID, f.videos[1].ID), map[string]any{"aspects": passAll(), "notes": strings.Repeat("x", 1001)}, nil); st == http.StatusCreated {
		t.Errorf("1001-character notes accepted")
	}
}

func TestInvalidAspectsAreRefusedBeforeAnythingIsStored(t *testing.T) {
	f := newQCFixture(t)
	take := f.videos[0].ID
	for name, aspects := range map[string]map[string]string{
		"missing aspect": {"identity": "PASS"}, "unknown aspect": {"smell": "FAIL"}, "unknown result": {"identity": "MAYBE"}, "none": {},
	} {
		if _, st := f.qc.reviewTake(f.brandID, take, aspects); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM take_reviews`); n != 0 {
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
	if _, st := f.other.reviewTake(f.brandID, q[0].ID, passAll()); st != http.StatusForbidden {
		t.Errorf("creator reviews: status %d, want 403", st)
	}
	if n := f.e.count(`SELECT count(*) FROM take_reviews`); n != 0 {
		t.Errorf("%d reviews stored after a refusal", n)
	}
	if a := f.e.auditActions(f.brandID, "access.denied"); len(a) == 0 {
		t.Errorf("the refusal left no audit entry")
	}
	// Someone else may, and the record names the new mandate version.
	if r, st := f.qc.reviewTake(f.brandID, q[0].ID, passAll()); st != http.StatusCreated || r.MandateVersion != 2 {
		t.Errorf("other reviewer: status %d, %+v", st, r)
	}
	// An imported clip is "created" by whoever imported it.
	f.e.insertImportedTake(f.brandID, q[1].ShotID, editor)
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

func TestOnlyAPassTakeBecomesTheSelectedTakeAndEveryVariantOfTheAdReusesIt(t *testing.T) {
	f := newQCFixture(t)
	shots := f.sharedShotTakes()
	shared, other := shots[0], shots[1]
	if st := f.other.selectTake(f.brandID, shared.ShotID, shared.ID); st != http.StatusConflict || !strings.Contains(f.other.body, "take_not_pass") {
		t.Errorf("unreviewed Take: status %d, %s", st, f.other.body)
	}
	bad := passAll()
	bad["claims"] = "FAIL"
	f.qc.reviewTake(f.brandID, shared.ID, bad)
	if st := f.other.selectTake(f.brandID, shared.ShotID, shared.ID); st != http.StatusConflict {
		t.Errorf("FAIL Take: status %d", st)
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes`); n != 0 {
		t.Fatalf("%d Selected Takes after refusals", n)
	}

	f.qc.reviewTake(f.brandID, other.ID, passAll())
	if st := f.other.selectTake(f.brandID, other.ShotID, other.ID); st != http.StatusOK {
		t.Fatalf("PASS Take: status %d, %s", st, f.other.body)
	}
	if st := f.other.selectTake(f.brandID, other.ShotID, other.ID); st != http.StatusOK { // choosing it again changes nothing
		t.Errorf("same Take again: status %d", st)
	}
	// The Take belongs to its Shot only; the QC Reviewer does not choose.
	if st := f.other.selectTake(f.brandID, shared.ShotID, other.ID); st != http.StatusNotFound {
		t.Errorf("Take of another Shot: status %d, want 404", st)
	}
	if st := f.qc.selectTake(f.brandID, other.ShotID, other.ID); st != http.StatusForbidden {
		t.Errorf("QC Reviewer selects: status %d, want 403", st)
	}
	if st := f.viewer.selectTake(f.brandID, other.ShotID, other.ID); st != http.StatusForbidden {
		t.Errorf("Client Viewer selects: status %d, want 403", st)
	}

	// Both Variants list the shared Shot, so both show the one Selected Take, with its QC result.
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
		if !slices.Equal(got, []int64{other.ID}) {
			t.Errorf("Variant %d: Selected Takes %v, want [%d]", i+1, got, other.ID)
		}
	}

	// A second PASS Take of the same Shot replaces it, and the change is audited with the one it replaced.
	f.e.insertImportedTake(f.brandID, other.ShotID, f.e.userID("editor@mitra.test"))
	var second int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT max(id) FROM takes`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	f.qc.reviewTake(f.brandID, second, passAll())
	if st := f.other.selectTake(f.brandID, other.ShotID, second); st != http.StatusOK {
		t.Fatalf("second Take: status %d, %s", st, f.other.body)
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE shot_id = $1 AND take_id = $2`, other.ShotID, second); n != 1 {
		t.Errorf("Shot has %d rows for the new Take", n)
	}
	if a := f.e.auditActions(f.brandID, "take."); !slices.Equal(a, []string{"take.reviewed", "take.reviewed", "take.selected", "take.reviewed", "take.selected"}) {
		t.Errorf("audit trail %v", a)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'take.selected' AND metadata->>'previous_take_id' = $1`, fmt.Sprint(other.ID)); n != 1 {
		t.Errorf("%d selection events name the replaced Take", n)
	}
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE action = 'take.reviewed' AND actor_user_id = $1 AND metadata->>'kind' = 'human'`, f.e.userID(f.reviewer)); n != 3 {
		t.Errorf("%d human review events", n)
	}
}

// The database refuses a Selected Take that did not pass, whatever code writes it.
func TestTheDatabaseRefusesASelectedTakeWithoutAPassReview(t *testing.T) {
	f := newQCFixture(t)
	take := f.videos[0]
	insert := func() error {
		_, err := f.e.pool.Exec(t.Context(), `INSERT INTO selected_takes (shot_id, brand_id, take_id, selected_by) VALUES ($1, $2, $3, $4)`,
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
