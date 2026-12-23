package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/publication"
	"github.com/radityaaa43/platform-video/internal/qc"
	"github.com/radityaaa43/platform-video/internal/rights"
)

// Ticket #31: Automated QC when the Brand Mandate waives Approval and human QC (ADR 0011).

// autoFixture is a produced Ad whose Brand mandate waives (or keeps) human QC. The worker has the Fake Automated QC Provider
// and no person ever reviews anything.
type autoFixture struct {
	*productionFixture
	fake *provider.FakeQC
	vs   []versionJSON
	body mandateBody
}

// newAutoFixture records the next mandate (human QC waived or required, Segregation of Duties on) and wires Automated QC into
// the worker; start locks the Variants.
func newAutoFixture(t *testing.T, waived bool) *autoFixture {
	t.Helper()
	fake := &provider.FakeQC{}
	f := newAutoFixtureWith(t, waived, fake)
	f.fake = fake
	return f
}

// newAutoFixtureWith is newAutoFixture with reviewer as the worker's Automated QC Provider.
func newAutoFixtureWith(t *testing.T, waived bool, reviewer provider.QCProvider) *autoFixture {
	t.Helper()
	f := &autoFixture{productionFixture: newIdleProductionFixture(t, nil)}
	cur, st := f.manager.mandate(f.brandID)
	if st != http.StatusOK {
		t.Fatalf("mandate: status %d", st)
	}
	f.body = defaultMandate(cur.Version.Version)
	f.body.ApprovalAndQCRequired, f.body.SegregationOfDuties = !waived, true
	if _, st := f.manager.putMandate(f.brandID, f.body); st != http.StatusOK {
		t.Fatalf("change mandate: status %d, %s", st, f.manager.body)
	}
	f.runner.Reviewer = reviewer
	f.runner.QC = &qc.Service{Pool: f.e.pool, Storage: f.runner.Storage, Assembly: f.runner, Animation: f.runner,
		Packages: &publication.Service{Pool: f.e.pool, Rights: &rights.Service{Pool: f.e.pool}}}
	f.work()
	for _, ch := range []string{"instagram", "tiktok"} {
		if _, st := f.manager.recordAccount(f.brandID, ch, "@lumbung.oat"); st != http.StatusCreated {
			t.Fatalf("account: status %d, %s", st, f.manager.body)
		}
	}
	return f
}

// fill makes the given number of Variants of one Ad ready to lock; lockAll locks them, which starts production.
func (f *autoFixture) fill(variants int, routes map[string]string) {
	f.e.t.Helper()
	f.vs = f.shotsForProduction(f.ad(f.other, "Pesan", variants), routes)
}

func (f *autoFixture) lockAll() {
	f.e.t.Helper()
	for _, v := range f.vs {
		f.lock(v)
	}
}

func (f *autoFixture) start(variants int) {
	f.e.t.Helper()
	f.fill(variants, nil)
	f.lockAll()
}

// videoVersions are the Video Versions of a Variant as the Editor's page shows them.
func (f *autoFixture) videoVersions(v versionJSON) []videoVersionJSON {
	f.e.t.Helper()
	var out videoView
	if _, st := f.other.storyboard(f.brandID, v.ID); st != http.StatusOK {
		f.e.t.Fatalf("storyboard: status %d", st)
	}
	if err := json.Unmarshal([]byte(f.other.body), &out); err != nil {
		f.e.t.Fatal(err)
	}
	if out.Video == nil {
		return nil
	}
	return out.Video.Versions
}

// failTakes makes Automated QC FAIL contact on the video Takes of the Shot for which fail answers true; it is given how many
// video Takes of the Shot are older than the one judged. Keyframe stills pass.
func (f *autoFixture) failTakes(shotID int64, fail func(earlier int) bool) {
	f.fake.Failing = func(r provider.QCRequest) []string {
		var shot int64
		var earlier int
		if r.Subject != provider.QCTake || f.e.pool.QueryRow(context.Background(), `SELECT t.shot_id, (SELECT count(*) FROM takes x WHERE x.shot_id = t.shot_id AND x.kind = 'video' AND x.id < t.id)::int
			FROM takes t WHERE t.id = $1 AND t.kind = 'video'`, r.ID).Scan(&shot, &earlier) != nil || shot != shotID || !fail(earlier) {
			return nil
		}
		return []string{"contact"}
	}
}

func (f *autoFixture) waitFor(what string, cond func() bool) {
	f.e.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			f.e.t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (f *autoFixture) final(kind, result string) int {
	return f.e.count(`SELECT count(*) FROM video_version_reviews WHERE brand_id = $1 AND kind = $2 AND result = $3`, f.brandID, kind, result)
}

func TestAutomatedQCPassesTakesSelectsTheFirstPassAndPackagesWithoutAnyPerson(t *testing.T) {
	f := newAutoFixture(t, true)
	f.start(2)
	f.waitFor("a PASS on both Video Versions", func() bool { return f.final("automated", "PASS") == 2 })

	listed := 0 // each Variant's version selects for every Shot it lists, shared or not (ADR-0016)
	for _, v := range f.vs {
		listed += len(v.Shots)
	}
	mandateVersion := f.e.count(`SELECT version FROM brand_mandate_versions WHERE brand_id = $1 ORDER BY version DESC LIMIT 1`, f.brandID)
	takes := f.e.count(`SELECT count(*) FROM takes WHERE brand_id = $1 AND kind IN ('video', 'image')`, f.brandID)
	if n := f.e.count(`SELECT count(*) FROM take_reviews r JOIN brand_mandate_versions m ON m.id = r.mandate_version_id
		WHERE r.brand_id = $1 AND r.kind = 'automated' AND r.reviewer_id IS NULL AND m.version = $2`, f.brandID, mandateVersion); n != takes {
		t.Errorf("%d automated reviews under mandate version %d for %d video Takes and keyframe stills", n, mandateVersion, takes)
	}
	if n := f.e.count(`SELECT count(*) FROM take_reviews WHERE kind <> 'automated' OR reviewer_id IS NOT NULL`); n != 0 {
		t.Errorf("%d human reviews, want none", n)
	}
	// The first PASS Take of every Shot is its Selected Take in each version, chosen by nobody; Segregation of Duties (on) is not applied.
	if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE brand_id = $1 AND selected_by IS NULL AND review_result = 'PASS'`, f.brandID); n != listed {
		t.Errorf("%d automated selections for %d listed Shots", n, listed)
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE selected_by IS NOT NULL`); n != 0 {
		t.Errorf("%d selections by a person, want none", n)
	}
	if calls := f.fake.Calls(); len(calls) != takes+2 {
		t.Errorf("%d QC calls, want one per video Take and keyframe still (%d) and per Video Version (2)", len(calls), takes)
	}
	// Final Video QC ran on every aspect, and the packages exist for both accounts of each Variant, made on behalf of the Editor who locked.
	if n := f.e.count(`SELECT count(*) FROM video_version_review_aspects a JOIN video_version_reviews r ON r.id = a.review_id WHERE r.brand_id = $1 AND r.kind = 'automated'`, f.brandID); n != 14 {
		t.Errorf("%d final aspects, want 14", n)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_package_versions pv JOIN publication_packages p ON p.id = pv.package_id
		JOIN video_versions vv ON vv.id = p.video_version_id JOIN storyboard_versions sv ON sv.id = vv.storyboard_version_id
		WHERE pv.brand_id = $1 AND pv.created_by = sv.locked_by`, f.brandID); n != 4 {
		t.Errorf("%d packages made for the Editor who locked, want 4", n)
	}
	for _, v := range f.vs {
		list, st := f.other.packages(f.brandID, v.ID)
		vvs := f.videoVersions(v)
		if st != http.StatusOK || len(list.Packages) != 2 || len(vvs) != 1 {
			t.Fatalf("variant %d: status %d, %d packages, %d Video Versions", v.ID, st, len(list.Packages), len(vvs))
		}
		vv := vvs[0]
		if vv.QC == nil || vv.QC.Kind != "automated" || vv.QC.Result != "PASS" || vv.QC.Reviewer != "" ||
			vv.QC.MandateVersion != mandateVersion || !vv.Packageable {
			t.Errorf("variant %d: %+v", v.ID, vv.QC)
		}
	}
	// The audit trail names no person and says automated.
	if n := f.e.count(`SELECT count(*) FROM audit_events WHERE brand_id = $1 AND action IN ('take.reviewed', 'video_version.reviewed')
		AND (metadata->>'kind' <> 'automated' OR actor_user_id IS NOT NULL)`, f.brandID); n != 0 {
		t.Errorf("%d QC audit events that are not automated", n)
	}
	// The Fake is not paid: nothing is charged for its decisions (ticket #233).
	f.adminOpensCampaigns()
	if c := f.qcCost().AutomatedQC; c != (totalsJSON{}) {
		t.Errorf("Automated QC cost %+v with the Fake, want nothing", c)
	}
}

func TestWithTheWaiverOffNoAutomatedQCRuns(t *testing.T) {
	f := newAutoFixture(t, false)
	f.start(1)
	f.await(f.vs[0].ID, 22)
	time.Sleep(500 * time.Millisecond) // a job that was going to run has had its chance
	// The stills await passed carry a person's review; Automated QC recorded nothing.
	if n := f.e.count(`SELECT count(*) FROM take_reviews WHERE kind = 'automated'`); n != 0 {
		t.Errorf("%d automated reviews, want none", n)
	}
	if c := f.fake.Calls(); len(c) != 0 {
		t.Errorf("%d QC calls, want none", len(c))
	}
	if n := f.e.count(`SELECT count(*) FROM takes WHERE kind = 'video'`); n == 0 {
		t.Error("no video Take was made")
	}
}

// A person's PASS and Automated QC's decision on the same keyframe still must not deadlock: both lock the Shot before they
// write the review. Automated QC holds the Shot while the person's request waits on it, then writes its review.
func TestAPersonAndAutomatedQCJudgingOneStillAtOnceDoNotDeadlock(t *testing.T) {
	f := newProductionFixture(t, nil)
	f.holdKeyframes = true
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v)
	f.await(v.ID, 15)
	cur, st := f.manager.mandate(f.brandID)
	if st != http.StatusOK {
		t.Fatalf("mandate: status %d", st)
	}
	body := defaultMandate(cur.Version.Version)
	body.ApprovalAndQCRequired = false // Automated QC decides only under a waiver
	if _, st := f.manager.putMandate(f.brandID, body); st != http.StatusOK {
		t.Fatalf("waive: status %d, %s", st, f.manager.body)
	}
	var takeID, shotID int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT id, shot_id FROM takes WHERE brand_id = $1 AND kind = 'image' ORDER BY id LIMIT 1`, f.brandID).Scan(&takeID, &shotID); err != nil {
		t.Fatal(err)
	}
	reviewer := f.e.joined(f.admin, f.brandID, "race@mitra.test", "qc_reviewer")
	svc := &qc.Service{Pool: f.e.pool, Storage: f.runner.Storage, Assembly: f.runner, Animation: f.runner}

	ctx := t.Context()
	tx, err := f.e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var pid int
	if err := tx.QueryRow(ctx, `SELECT pg_backend_pid() FROM shots WHERE id = $1 FOR NO KEY UPDATE`, shotID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	human := make(chan int, 1)
	go func() { _, st := reviewer.reviewTake(f.brandID, takeID, passAll()); human <- st }()
	(&autoFixture{productionFixture: f}).waitFor("the person's review to wait for the Shot", func() bool {
		return f.e.count(`SELECT count(*) FROM pg_stat_activity WHERE $1::int = ANY(pg_blocking_pids(pid))`, pid) > 0
	})
	if _, err := svc.RecordAutomatedTake(ctx, tx, f.brandID, takeID, passAll(), nil, nil); err != nil {
		t.Fatalf("automated decision: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if st := <-human; st != http.StatusConflict {
		t.Errorf("the person's review after Automated QC decided: status %d, %s", st, reviewer.body)
	}
}

func TestAnAutomatedFailCountsTowardTheLimitAndStartsTheNextAttempt(t *testing.T) {
	f := newAutoFixture(t, true)
	f.fill(1, nil)
	demo := f.vs[0].Shots[2].ID
	f.failTakes(demo, func(earlier int) bool { return earlier == 0 }) // the first attempt fails, the next one passes
	f.lockAll()
	p := f.await(f.vs[0].ID, 23) // 22 jobs, and the one the FAIL asked for
	if last := lastJob(p, demo); last.Step != "image_to_video" || last.Status != "succeeded" {
		t.Fatalf("the next attempt: %+v", last)
	}
	takes := f.takeIDs(demo)
	var first, second string
	f.e.pool.QueryRow(t.Context(), `SELECT result FROM take_reviews WHERE take_id = $1`, takes[len(takes)-2]).Scan(&first)
	f.waitFor("the second Take of the Shot to be judged", func() bool {
		return f.e.count(`SELECT count(*) FROM take_reviews WHERE take_id = $1 AND kind = 'automated' AND result = 'PASS'`, takes[len(takes)-1]) == 1
	})
	f.e.pool.QueryRow(t.Context(), `SELECT result FROM take_reviews WHERE take_id = $1`, takes[len(takes)-1]).Scan(&second)
	if first != "FAIL" || second != "PASS" {
		t.Errorf("reviews of the two attempts: %q then %q", first, second)
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE shot_id = $1 AND take_id = $2 AND selected_by IS NULL`, demo, takes[len(takes)-1]); n != 1 {
		t.Error("the PASS Take of the second attempt is not the Selected Take")
	}
	if s := f.shotProduction(f.vs[0].ID, demo); s.Attempts != 2 || s.AwaitingExtension {
		t.Errorf("the failed attempt counts: %+v", s)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs j JOIN storyboard_versions sv ON sv.id = $2 WHERE j.shot_id = $1 AND j.requested_by = sv.locked_by`, demo, f.vs[0].ID); n != 5 {
		t.Errorf("%d jobs of the Shot asked for by the Editor who locked, want 5", n) // 2 stills, its voice and 2 clips
	}
	f.waitFor("the Video Version to pass", func() bool { return f.final("automated", "PASS") == 1 })
}

func TestAtTheLimitTheShotWaitsForAnEditorExtension(t *testing.T) {
	f := newAutoFixture(t, true)
	f.fill(1, nil)
	reveal := f.vs[0].Shots[1].ID
	var allow atomic.Bool
	f.failTakes(reveal, func(int) bool { return !allow.Load() })
	f.lockAll()
	f.await(f.vs[0].ID, 23) // the limit is 2 attempts: both failed
	f.waitFor("the Shot to wait", func() bool { return f.shotProduction(f.vs[0].ID, reveal).AwaitingExtension })
	if s := f.shotProduction(f.vs[0].ID, reveal); s.Attempts != 2 {
		t.Errorf("%+v", s)
	}
	if n := f.other.notifications(); n.Unread != 3 || n.Notifications[0].Kind != "generation_limit_reached" || n.Notifications[0].ShotID != reveal {
		t.Errorf("the Editor is told once of the limit: %+v", n)
	}
	if got := f.other.notices("take_failed"); len(got) != 2 || got[0].ShotID != reveal || got[1].ShotID != reveal { // Automated QC failed both attempts
		t.Errorf("the Editor is told of each FAIL: %+v", got)
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE shot_id = $1`, reveal); n != 0 {
		t.Error("a failed Take was selected")
	}
	time.Sleep(300 * time.Millisecond)
	if n := f.e.count(`SELECT count(*) FROM video_versions`); n != 0 {
		t.Errorf("%d Video Versions while a Shot has no PASS Take", n)
	}

	allow.Store(true)
	var r regenerationJSON
	if st := f.other.extendLimit(f.brandID, reveal, "action", 1, &r); st != http.StatusOK || r.Outcome != "started" {
		t.Fatalf("extend: status %d, %s", st, f.other.body)
	}
	f.waitFor("the Video Version to pass", func() bool { return f.final("automated", "PASS") == 1 })
	takes := f.takeIDs(reveal)
	if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE shot_id = $1 AND take_id = $2`, reveal, takes[len(takes)-1]); n != 1 {
		t.Error("the Take of the extended attempt is not the Selected Take")
	}
}

func TestAnAutomatedFinalFailMakesNoPackage(t *testing.T) {
	f := newAutoFixture(t, true)
	f.fake.Failing = func(r provider.QCRequest) []string {
		if r.Subject == provider.QCVideoVersion {
			return []string{"audio"}
		}
		return nil
	}
	f.start(1)
	f.waitFor("a FAIL on the Video Version", func() bool { return f.final("automated", "FAIL") == 1 })
	if n := f.e.count(`SELECT count(*) FROM publication_packages`); n != 0 {
		t.Errorf("%d packages for a failed Video Version, want none", n)
	}
	told(t, "failed by Automated QC", "video_failed", 1, map[string]*browser{"Editor": f.other})
	if vvs := f.videoVersions(f.vs[0]); len(vvs) != 1 || vvs[0].QC == nil || vvs[0].QC.Aspects["audio"] != "FAIL" || vvs[0].Packageable {
		t.Errorf("the failed Video Version: %+v", vvs)
	}
}

func TestAnImportedClipAndAnExternalFinishAreJudgedAutomaticallyToo(t *testing.T) {
	f := newAutoFixture(t, true)
	f.fill(1, map[string]string{"demonstration": "real_footage"})
	demo := f.vs[0].Shots[2].ID
	f.lockAll()
	f.await(f.vs[0].ID, 18)
	var take takeJSON
	if st := f.other.importFootage(f.brandID, demo, "Lisensi stok #42", "clip.mp4", goodVideo(t), &take); st != http.StatusCreated {
		t.Fatalf("import: status %d, %s", st, f.other.body)
	}
	f.waitFor("the imported clip to be selected and the video to pass", func() bool {
		return f.e.count(`SELECT count(*) FROM selected_takes WHERE take_id = $1 AND selected_by IS NULL`, take.ID) == 1 && f.final("automated", "PASS") == 1
	})

	claim, st := f.manager.createClaim(f.brandID, claimBody(claimText, wholeBrand))
	if st != http.StatusCreated {
		t.Fatalf("claim: status %d, %s", st, f.manager.body)
	}
	var got videoVersionJSON
	if st := f.other.uploadFinish(f.brandID, f.vs[0].ID, musicAsset, []int64{claim.ID}, goodVideo(t), &got); st != http.StatusCreated {
		t.Fatalf("upload: status %d, %s", st, f.other.body)
	}
	f.waitFor("the External Finish to pass", func() bool {
		return f.e.count(`SELECT count(*) FROM video_version_reviews WHERE video_version_id = $1 AND kind = 'automated' AND result = 'PASS'`, got.ID) == 1
	})
	if n := f.e.count(`SELECT count(*) FROM publication_packages WHERE video_version_id = $1`, got.ID); n != 2 {
		t.Errorf("%d packages for the External Finish, want 2", n)
	}
}

// videoPending reads the Variant page's Video section the way its polling does: it says whether anything is still due.
func (f *autoFixture) videoPending(v versionJSON) (pending bool, versions []videoVersionJSON) {
	f.e.t.Helper()
	if _, st := f.other.storyboard(f.brandID, v.ID); st != http.StatusOK {
		f.e.t.Fatalf("storyboard: status %d", st)
	}
	var out videoView
	if err := json.Unmarshal([]byte(f.other.body), &out); err != nil {
		f.e.t.Fatal(err)
	}
	if out.Video == nil {
		f.e.t.Fatalf("no video section: %s", f.other.body)
	}
	if out.Video.Assembling && !out.Video.Pending {
		f.e.t.Errorf("assembling but not pending: the page would stop polling before the Video Version appears")
	}
	return out.Video.Pending, out.Video.Versions
}

// Ticket #104: the page polls while Automated QC still owes a decision, so the Video Version shows without a reload, and
// stops once nothing is due.
func TestTheVideoSectionIsPendingWhileAutomatedQCIsDueAndSettlesAfterIt(t *testing.T) {
	f := newAutoFixture(t, true)
	gate, once := make(chan struct{}), sync.Once{}
	release := func() { once.Do(func() { close(gate) }) }
	t.Cleanup(release)
	f.fake.Failing = func(provider.QCRequest) []string { <-gate; return nil } // every Automated QC call waits for the gate
	f.start(1)

	f.waitFor("a Take waiting for Automated QC to be pending", func() bool { p, _ := f.videoPending(f.vs[0]); return p })
	if _, versions := f.videoPending(f.vs[0]); len(versions) != 0 {
		t.Errorf("%d Video Versions before any Take was judged", len(versions))
	}

	release()
	f.waitFor("the Video Version and its Automated QC to settle", func() bool {
		p, versions := f.videoPending(f.vs[0])
		return !p && len(versions) == 1 && versions[0].QC != nil
	})
	time.Sleep(300 * time.Millisecond) // settled means settled: nothing makes it pending again
	if p, _ := f.videoPending(f.vs[0]); p {
		t.Error("pending again after everything was decided")
	}
}

func TestTheVideoSectionIsNotPendingWhenHumanQCIsRequired(t *testing.T) {
	f := newAutoFixture(t, false)
	f.start(1)
	f.await(f.vs[0].ID, 22)
	f.waitFor("the Automated QC jobs to be over", func() bool {
		return f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'auto_qc' AND state NOT IN ('completed', 'cancelled', 'discarded')`) == 0
	})
	if p, _ := f.videoPending(f.vs[0]); p {
		t.Error("pending while only a person can review the Takes: the page would poll for ever")
	}
}
