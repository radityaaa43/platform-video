package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// lazyStarter lets the API be built before its insert-only Runner: that needs the env's pool and Storage, which exist
// only once the env is.
type lazyStarter struct{ r *production.Runner }

func (l *lazyStarter) StartVersion(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error {
	return l.r.StartVersion(ctx, tx, brandID, versionID)
}

func (l *lazyStarter) StudyEstimateMicros() int64 { return l.r.StudyEstimateMicros() }

func (l *lazyStarter) LipSyncEstimateMicros() int64 { return l.r.LipSyncEstimateMicros() }

func (l *lazyStarter) VoiceStudyEstimates() (*int64, *int64) { return l.r.VoiceStudyEstimates() }

func (l *lazyStarter) QueueStudy(ctx context.Context, tx pgx.Tx, s catalog.StudyRequest) (int64, error) {
	return l.r.QueueStudy(ctx, tx, s)
}

func (l *lazyStarter) CreateVoice(ctx context.Context, name, description, generatedVoiceID string) (string, error) {
	return l.r.CreateVoice(ctx, name, description, generatedVoiceID)
}

func (l *lazyStarter) QueueTakeQC(ctx context.Context, tx pgx.Tx, brandID, takeID int64) error {
	return l.r.QueueTakeQC(ctx, tx, brandID, takeID)
}

func (l *lazyStarter) QueueFinalQC(ctx context.Context, tx pgx.Tx, brandID, videoVersionID int64) error {
	return l.r.QueueFinalQC(ctx, tx, brandID, videoVersionID)
}

func (l *lazyStarter) QueueAssembly(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error {
	return l.r.QueueAssembly(ctx, tx, brandID, versionID)
}

func (l *lazyStarter) QueueAnimation(ctx context.Context, tx pgx.Tx, brandID, takeID int64) error {
	return l.r.QueueAnimation(ctx, tx, brandID, takeID)
}

// productionFixture is a Storyboard fixture whose lock queues production through the API's insert-only Runner, as the
// API does everywhere. A second Runner, which is what cmd/worker runs, works the jobs with fake Providers; start it
// with work, or leave the jobs queued.
type productionFixture struct {
	*storyboardFixture
	kf      *provider.FakeKeyframes
	act     *provider.FakeActions
	voice   *provider.Fake
	talking *provider.FakeTalking
	runner  *production.Runner
	// keyframeQC passes the stills waiting in the QC queue while await waits, so a Shot is animated as after a reviewer's
	// PASS; holdKeyframes leaves them to the test.
	keyframeQC    *browser
	holdKeyframes bool
}

// passKeyframes passes every keyframe still of the Brand that waits for QC and says how many.
func (f *productionFixture) passKeyframes() (passed int) {
	f.e.t.Helper()
	if f.keyframeQC == nil {
		f.keyframeQC = f.e.joined(f.admin, f.brandID, "keyframes@mitra.test", "qc_reviewer")
	}
	queue, _ := f.keyframeQC.qcQueue()
	for _, q := range queue {
		if q.Kind == "image" && q.BrandID == f.brandID {
			if _, st := f.keyframeQC.reviewTake(f.brandID, q.ID, passAll()); st != http.StatusCreated && st != http.StatusConflict {
				f.e.t.Fatalf("pass still %d: status %d, %s", q.ID, st, f.keyframeQC.body)
			}
			passed++
		}
	}
	return passed
}

func newProductionFixture(t *testing.T, wrap func(*provider.FakeKeyframes) production.KeyframeProvider, opts ...func(*api.Config)) *productionFixture {
	t.Helper()
	f := newIdleProductionFixture(t, wrap, opts...)
	f.work()
	return f
}

// newIdleProductionFixture queues production but runs no worker until work is called.
func newIdleProductionFixture(t *testing.T, wrap func(*provider.FakeKeyframes) production.KeyframeProvider, opts ...func(*api.Config)) *productionFixture {
	t.Helper()
	lazy := &lazyStarter{}
	var store storage.Storage
	f := &productionFixture{kf: provider.NewFakeKeyframes(), act: provider.NewFakeActions(), voice: &provider.Fake{}, talking: provider.NewFakeTalking()}
	f.storyboardFixture = newStoryboardFixture(t, append([]func(*api.Config){func(c *api.Config) { c.Production, store = lazy, c.Storage }}, opts...)...)
	var kf production.KeyframeProvider = f.kf
	if wrap != nil {
		kf = wrap(f.kf)
	}
	svc := &production.Service{Pool: f.e.pool, Storage: store}
	in, err := production.NewInserter(svc, f.kf, f.act, f.voice, f.talking)
	if err != nil {
		t.Fatal(err)
	}
	lazy.r = in
	f.runner, err = production.NewRunner(svc, kf, f.act, f.voice, f.talking, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// work starts the worker Runner: it takes every job already queued and the ones a lock queues later.
func (f *productionFixture) work() {
	f.e.t.Helper()
	if err := f.runner.Start(context.Background()); err != nil {
		f.e.t.Fatal(err)
	}
	f.e.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = f.runner.Stop(ctx)
	})
}

type productionView struct {
	Production *struct {
		RenderJobs []renderJobJSON `json:"renderJobs"`
		Takes      []takeJSON      `json:"takes"`
		Pending    bool            `json:"pending"`
	} `json:"production"`
}

type renderJobJSON struct {
	ID              int64  `json:"id"`
	ShotID          int64  `json:"shotId"`
	VariantID       int64  `json:"variantId"`
	Step            string `json:"step"`
	Status          string `json:"status"`
	Provider        string `json:"provider"`
	EstimatedMicros int64  `json:"estimatedMicros"`
	ActualMicros    *int64 `json:"actualMicros"`
	FailureCode     string `json:"failureCode"`
	TakeID          *int64 `json:"takeId"`
}

type takeJSON struct {
	ID          int64             `json:"id"`
	ShotID      int64             `json:"shotId"`
	Kind        string            `json:"kind"`
	Source      string            `json:"source"`
	RenderJobID *int64            `json:"renderJobId"`
	QC          string            `json:"qc"`
	QCReasons   map[string]string `json:"qcReasons"`
	QCHeld      []string          `json:"qcHeld"`
}

// shotsForProduction fills every Shot as readyShots does, but the shared Shots have a voice-over, so they need a voice
// job and an action job after their keyframes; the hook and CTA talk, so their clips come from audio made first: a voice
// job, then two talking candidates.
func (f *productionFixture) shotsForProduction(ad adDetailJSON, routes map[string]string) []versionJSON {
	f.e.t.Helper()
	vs := f.versions(f.other, ad)
	asset := imageAsset(vs[0])
	for i, v := range vs {
		for _, s := range v.Shots {
			body := shotBody(f.skuID, asset)
			body["durationSeconds"], body["action"], body["dialogue"] = 6, "Aksi "+s.Role, "Dialog "+s.Role
			if s.Role == "hook" || s.Role == "cta" {
				body["dialogue"] = fmt.Sprintf("Varian %d %s", i+1, s.Role)
			} else {
				body["audioMode"] = "voice_over"
			}
			if r, ok := routes[s.Role]; ok {
				body["productionRoute"] = r
			}
			if _, st := f.other.editShot(f.brandID, v.ID, s.ID, body); st != http.StatusOK {
				f.e.t.Fatalf("edit %s: status %d, %s", s.Role, st, f.other.body)
			}
		}
	}
	return f.versions(f.other, ad)
}

// await polls a version until it lists want Render Jobs and every one has ended.
func (f *productionFixture) await(versionID int64, want int) productionView {
	f.e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if !f.holdKeyframes {
			f.passKeyframes()
		}
		f.other.storyboard(f.brandID, versionID)
		var p productionView
		if err := json.Unmarshal([]byte(f.other.body), &p); err != nil {
			f.e.t.Fatal(err)
		}
		if p.Production != nil && len(p.Production.RenderJobs) == want && !p.Production.Pending {
			return p
		}
		if time.Now().After(deadline) {
			f.e.t.Fatalf("production of version %d did not finish with %d jobs: %s", versionID, want, f.other.body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (f *productionFixture) lock(v versionJSON) {
	f.e.t.Helper()
	if _, st := f.other.lockStoryboard(f.brandID, v.ID); st != http.StatusOK {
		f.e.t.Fatalf("lock: status %d, %s", st, f.other.body)
	}
}

func countSteps(jobs []renderJobJSON) map[string]int {
	out := map[string]int{}
	for _, j := range jobs {
		out[j.Step]++
	}
	return out
}

func TestLockingStartsProductionAndEachResultIsANewTake(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]

	locked, st := f.other.lockStoryboard(f.brandID, v.ID)
	if st != http.StatusOK || locked.Plan.RenderJobs != 22 {
		t.Fatalf("lock: status %d, plan %+v", st, locked.Plan)
	}
	// No further user action: hook and CTA make two keyframes, a voice and two talking candidates each, the three voice-over
	// Shots two keyframes, a voice and an action video.
	p := f.await(v.ID, 22)
	if got := countSteps(p.Production.RenderJobs); got["keyframe"] != 10 || got["image_to_video"] != 3 || got["voice"] != 5 || got["talking_video"] != 4 {
		t.Errorf("steps: %v", got)
	}
	for _, j := range p.Production.RenderJobs {
		if j.Provider != "fake" || j.EstimatedMicros <= 0 || j.ActualMicros == nil || *j.ActualMicros != j.EstimatedMicros || j.TakeID == nil {
			t.Errorf("job %+v", j)
		}
	}
	kinds := map[string]int{}
	for _, tk := range p.Production.Takes {
		if tk.Source != "generated" || tk.RenderJobID == nil {
			t.Errorf("take %+v", tk)
		}
		kinds[tk.Kind]++
	}
	if len(p.Production.Takes) != 22 || kinds["image"] != 10 || kinds["video"] != 7 || kinds["audio"] != 5 {
		t.Errorf("takes: %v", kinds)
	}
	if n := f.e.count(`SELECT count(*) FROM cost_entries WHERE actual_micros IS NOT NULL`); n != 22 {
		t.Errorf("%d Cost Entries with an actual cost, want one per Render Job", n)
	}
	// The Render Job names its Brand, Campaign, Variant and Shot.
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1 AND campaign_id = $2 AND variant_id = $3 AND shot_id IS NOT NULL`, f.brandID, f.campaignID, v.VariantID); n != 22 {
		t.Errorf("%d jobs attributed", n)
	}
	// Vendor cost stays with Agency staff.
	f.viewer.storyboard(f.brandID, v.ID)
	if strings.Contains(f.viewer.body, `"production":`) || strings.Contains(f.viewer.body, "icros") {
		t.Errorf("the Client Viewer sees production cost: %s", f.viewer.body)
	}
}

func TestSharedShotsAreProducedAndChargedOnce(t *testing.T) {
	f := newProductionFixture(t, nil)
	vs := f.shotsForProduction(f.ad(f.other, "Pesan", 2), nil)
	f.lock(vs[0])
	f.lock(vs[1])

	// Variant 1 pays for the three shared Shots (4 jobs each) and its hook and CTA (5 each); Variant 2 only its own hook and CTA.
	f.await(vs[0].ID, 22)
	second := f.await(vs[1].ID, 22)
	if n := f.e.count(`SELECT count(*) FROM render_jobs`); n != 32 {
		t.Errorf("%d Render Jobs for two Variants, want 32", n)
	}
	if got := f.kf.Generations() + f.act.Generations() + f.voice.Generations() + f.talking.Generations(); got != 32 {
		t.Errorf("the Providers generated %d times, want once per job (32)", got)
	}
	for _, sh := range vs[1].Shots {
		own := sh.Role == "hook" || sh.Role == "cta"
		var jobs, entries, other int
		if err := f.e.pool.QueryRow(t.Context(), `SELECT count(*), (SELECT count(*) FROM cost_entries WHERE shot_id = $1), count(*) FILTER (WHERE variant_id = $2)
			FROM render_jobs WHERE shot_id = $1`, sh.ID, vs[1].VariantID).Scan(&jobs, &entries, &other); err != nil {
			t.Fatal(err)
		}
		want := 4
		if own {
			want = 5
		}
		if jobs != want || entries != want || (own && other != want) || (!own && other != 0) {
			t.Errorf("%s: %d jobs, %d Cost Entries, %d attributed to Variant 2; want %d each, shared ones attributed to Variant 1", sh.Role, jobs, entries, other, want)
		}
	}
	// Variant 2 sees the shared Shots' jobs, created by Variant 1's lock.
	if n := len(second.Production.RenderJobs); n != 22 {
		t.Errorf("Variant 2 lists %d jobs", n)
	}
}

func TestATimeoutAfterSubmitIsReconciledWithoutASecondGenerationOrCharge(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	hook, reveal := v.Shots[0].ID, v.Shots[1].ID
	f.kf.AmbiguousOnce(fmt.Sprintf("shot-%d-keyframe-1", hook))        // accepted, then the call timed out
	f.kf.LostOnce(fmt.Sprintf("shot-%d-keyframe-2", hook))             // never delivered: reconciliation finds nothing, a new submit is safe
	f.act.AmbiguousOnce(fmt.Sprintf("shot-%d-image_to_video", reveal)) // the paid action video times out after submit
	f.talking.AmbiguousOnce(fmt.Sprintf("shot-%d-talking-2", hook))    // so does a talking candidate

	f.lock(v)
	p := f.await(v.ID, 22)

	for _, j := range p.Production.RenderJobs {
		if j.Status != "succeeded" || j.ActualMicros == nil || *j.ActualMicros != j.EstimatedMicros {
			t.Errorf("job %+v", j)
		}
	}
	// One generation per operation, however many submits it took: the 10 stills, 3 action videos, 5 voices and
	// 4 talking videos were each made once.
	if f.kf.Generations() != 10 || f.act.Generations() != 3 || f.voice.Generations() != 5 || f.talking.Generations() != 4 {
		t.Errorf("generations: %d stills, %d videos, %d voices, %d talking videos", f.kf.Generations(), f.act.Generations(), f.voice.Generations(), f.talking.Generations())
	}
	if f.kf.Calls() != 11 { // the lost submit reached no vendor but is counted by the fake as a call; the accepted one was found, not repeated
		t.Errorf("keyframe submits: %d", f.kf.Calls())
	}
	var sum, est int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT sum(actual_micros), sum(estimated_micros) FROM cost_entries`).Scan(&sum, &est); err != nil || sum != est {
		t.Errorf("charged %d for an estimate of %d: %v", sum, est, err)
	}
	if n := f.e.count(`SELECT count(*) FROM render_job_attempts WHERE action = 'reconcile'`); n != 4 {
		t.Errorf("%d reconcile attempts, want 4", n)
	}
	if n := f.e.count(`SELECT count(*) FROM render_job_attempts WHERE outcome = 'ambiguous'`); n != 4 {
		t.Errorf("%d ambiguous submits recorded", n)
	}
}

func TestARefusedStillDoesNotStrandTheShotsActionJob(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	reveal := v.Shots[1].ID
	f.kf.Reject(fmt.Sprintf("shot-%d-keyframe-1", reveal))

	f.lock(v)
	p := f.await(v.ID, 22) // the other candidate still gets its action video
	var failed, succeeded int
	for _, j := range p.Production.RenderJobs {
		switch j.Status {
		case "failed":
			failed++
			if j.ActualMicros == nil || *j.ActualMicros != 0 {
				t.Errorf("a refused job charged %v", j.ActualMicros)
			}
		case "succeeded":
			succeeded++
		}
	}
	if failed != 1 || succeeded != 21 {
		t.Errorf("%d failed, %d succeeded", failed, succeeded)
	}
}

func TestADuplicateCompletionRecordsOneCostEntryAndOneTake(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v)
	p := f.await(v.ID, 22)

	job := p.Production.RenderJobs[0]
	for i := 0; i < 2; i++ { // a repeated callback, or a second worker finishing the same job
		if _, err := f.runner.Complete(t.Context(), job.ID, "image", ".png", []byte("late duplicate"), 0, 999_999, "provider"); err != nil {
			t.Fatal(err)
		}
	}
	var actual int64
	var entries, takes int
	if err := f.e.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM cost_entries WHERE render_job_id = $1), (SELECT actual_micros FROM cost_entries WHERE render_job_id = $1),
		(SELECT count(*) FROM takes WHERE render_job_id = $1)`, job.ID).Scan(&entries, &actual, &takes); err != nil {
		t.Fatal(err)
	}
	if entries != 1 || takes != 1 || actual != job.EstimatedMicros {
		t.Errorf("%d Cost Entries, %d Takes, actual %d (estimate %d)", entries, takes, actual, job.EstimatedMicros)
	}
}

// expensiveStills prices a still far beyond any sensible budget: cost is information and never stops a job (ADR 0013).
type expensiveStills struct{ *provider.FakeKeyframes }

func (expensiveStills) EstimateKeyframeMicros(provider.Keyframe) int64 { return 5_000_000_000_000 }

func TestCostNeverBlocksAJob(t *testing.T) {
	f := newProductionFixture(t, func(k *provider.FakeKeyframes) production.KeyframeProvider { return expensiveStills{k} })
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v)
	p := f.await(v.ID, 22)
	for _, j := range p.Production.RenderJobs {
		if j.Status != "succeeded" {
			t.Errorf("job %+v", j)
		}
	}
}

// The per-call ceiling of live Providers (PROVIDER_MAX_CALL_USD, ADR-0015) is no budget: it refuses one call whose own
// estimate is above it, before anything is sent, and the Render Job fails at no cost and says why.
func TestAStillAboveThePerCallCeilingIsRefusedBeforeItIsSentAndItsJobSaysWhy(t *testing.T) {
	f := newProductionFixture(t, func(k *provider.FakeKeyframes) production.KeyframeProvider {
		kf, _, _, _ := production.CallCeiling(5_000_000, expensiveStills{k}, nil, nil, nil)
		return kf
	})
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v)
	p := f.await(v.ID, 15) // ten refused stills, and the five voice jobs; no still, so no action or talking job
	for _, j := range p.Production.RenderJobs {
		if j.Step == "keyframe" && (j.Status != "failed" || j.FailureCode != "cost_ceiling" || j.ActualMicros == nil || *j.ActualMicros != 0) {
			t.Errorf("job %+v", j)
		}
	}
	if n := f.kf.Calls(); n != 0 {
		t.Errorf("%d stills reached the Provider", n)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1 AND step = 'keyframe' AND failure_code = 'cost_ceiling'
		AND failure_message = 'estimate US$5000000.0000 is above PROVIDER_MAX_CALL_USD US$5.0000: nothing was sent to fake'`, f.brandID); n != 10 {
		t.Errorf("%d keyframe jobs say why they were refused, want 10", n)
	}
	if strings.Contains(f.other.body, "PROVIDER_MAX_CALL_USD") {
		t.Error("the stored failure message reached the browser")
	}
	if st := f.viewer.do("GET", storyboardPath(f.brandID, v.ID), nil, nil); st != http.StatusOK || strings.Contains(f.viewer.body, "failureCode") {
		t.Errorf("a Client Viewer (status %d) sees why a job failed: %s", st, f.viewer.body)
	}
}

func (b *browser) importFootage(brandID, shotID int64, license, filename string, content []byte, out any) int {
	b.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if license != "-" {
		_ = mw.WriteField("license", license)
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filename}))
	h.Set("Content-Type", "application/octet-stream")
	part, _ := mw.CreatePart(h)
	part.Write(content)
	mw.Close()
	return b.send("POST", fmt.Sprintf("/api/v1/brands/%d/shots/%d/takes", brandID, shotID), mw.FormDataContentType(), &body, nil, out)
}

func TestRealFootageShotsTakeALicensedClipAsATakeInsteadOfARenderJob(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), map[string]string{"demonstration": "real_footage"})[0]
	demo, reveal := v.Shots[2].ID, v.Shots[1].ID
	clip := goodVideo(t)

	if st := f.other.importFootage(f.brandID, demo, "Lisensi stok #42", "clip.mp4", clip, nil); st != http.StatusConflict {
		t.Fatalf("import before the lock: status %d, %s", st, f.other.body)
	}
	locked, _ := f.other.lockStoryboard(f.brandID, v.ID)
	// The voice-over Real Footage Shot makes its speech only: 22 - 4 + 1 = 19.
	if locked.Plan.RenderJobs != 19 || locked.Plan.Shots[2].RenderJobs != 1 {
		t.Errorf("plan: %+v", locked.Plan)
	}
	f.await(v.ID, 19)
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE shot_id = $1 AND step <> 'voice'`, demo); n != 0 {
		t.Errorf("the Real Footage Shot has %d stills or clips", n)
	}

	var first, second takeJSON
	if st := f.other.importFootage(f.brandID, demo, "Lisensi stok #42", "clip.mp4", clip, &first); st != http.StatusCreated || first.Source != "imported" || first.Kind != "video" || first.ShotID != demo {
		t.Fatalf("import: status %d, %s", st, f.other.body)
	}
	if st := f.other.importFootage(f.brandID, demo, "Lisensi stok #43", "clip.mp4", clip, &second); st != http.StatusCreated || second.ID == first.ID {
		t.Fatalf("a second import is a new Take: status %d, %s", st, f.other.body)
	}
	p := f.await(v.ID, 19)
	if n := len(p.Production.Takes); n != 21 { // 19 generated and 2 imported
		t.Errorf("%d Takes", n)
	}
	if a := f.e.auditActions(f.brandID, "take.imported"); len(a) != 2 {
		t.Errorf("imports are audited: %v", a)
	}

	for name, c := range map[string]struct {
		who     *browser
		shot    int64
		license string
		file    []byte
		want    int
	}{
		"no license":              {f.other, demo, "-", clip, http.StatusBadRequest},
		"blank license":           {f.other, demo, "  ", clip, http.StatusBadRequest},
		"not a clip":              {f.other, demo, "Lisensi", []byte("not a video"), http.StatusBadRequest},
		"not a Real Footage Shot": {f.other, reveal, "Lisensi", clip, http.StatusConflict},
		"a Client Viewer":         {f.viewer, demo, "Lisensi", clip, http.StatusForbidden},
		"an unknown Shot":         {f.other, 999999, "Lisensi", clip, http.StatusNotFound},
	} {
		if st := c.who.importFootage(f.brandID, c.shot, c.license, "clip.mp4", c.file, nil); st != c.want {
			t.Errorf("%s: status %d, want %d, %s", name, st, c.want, c.who.body)
		}
	}
}

func TestAJobIsCancelledBeforeAnySubmitWhenTheAssignmentThatAskedForItIsGone(t *testing.T) {
	f := newIdleProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v) // the jobs are queued in the lock's transaction; no worker is running yet

	editor := int64(f.e.count(`SELECT user_id FROM brand_assignments WHERE brand_id = $1 AND role = 'editor'`, f.brandID))
	if st := f.admin.unassign(f.brandID, editor, "editor"); st != http.StatusNoContent {
		t.Fatalf("unassign: status %d", st)
	}
	f.work()

	deadline := time.Now().Add(20 * time.Second)
	for f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1 AND status = 'queued'`, f.brandID) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("queued jobs were never taken")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1 AND status = 'cancelled' AND failure_code = 'assignment_revoked' AND actual_cost_micros = 0`, f.brandID); n != 15 {
		t.Errorf("%d cancelled jobs, want the 10 keyframes and 5 voices", n)
	}
	if n := f.e.count(`SELECT count(*) FROM cost_entries WHERE actual_micros = 0`); n != 15 {
		t.Errorf("%d Cost Entries closed at 0", n)
	}
	if g := f.kf.Generations() + f.act.Generations() + f.voice.Generations() + f.talking.Generations(); g != 0 {
		t.Errorf("%d generations were paid for after the assignment was revoked", g)
	}
}

// One worker takes the jobs of two Brands. Only Brand A's requester lost the assignment: A's jobs are cancelled and B's
// are submitted and paid, so no permission, refusal or approval carries over from one job to the next.
func TestOneWorkerCancelsTheJobsOfTheBrandWhoseRequesterLostTheAssignmentAndSubmitsTheOthers(t *testing.T) {
	f := newIdleProductionFixture(t, nil)
	glow := f.admin.createBrand(f.admin.createClient("Glow Lab").ID, "Glow Skin")
	_, glowSKU := f.e.seedCatalog(glow.ID)
	glowEditor := f.e.joined(f.admin, glow.ID, "editor@glow.test", "editor")
	glowManager := f.e.joined(f.admin, glow.ID, "manager@glow.test", "account_manager")
	glowVersion := f.e.lockedCharacterVersion(glowEditor, glow.ID)
	f.e.seedReference(glow.ID, glowSKU, pngFile(t, 300, 300, 22))
	campaign, st := glowManager.createCampaign(glow.ID, campaignBody("Kampanye", glowVersion, glowSKU))
	if st != http.StatusCreated {
		t.Fatalf("campaign: status %d, %s", st, glowManager.body)
	}
	// The same fixture, pointed at Brand B (Glow Skin): its own Editor, SKU, Character Version and Campaign.
	b := *f
	b.storyboardFixture = &storyboardFixture{
		campaignFixture: &campaignFixture{e: f.e, brandID: glow.ID, skuID: glowSKU, version: glowVersion, admin: f.admin, manager: glowManager, other: glowEditor},
		campaignID:      campaign.ID,
	}
	vb := b.shotsForProduction(b.ad(glowEditor, "Pesan", 1), nil)[0]
	va := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	// B is queued first: a worker that carried the permission of its first job over would also submit A's.
	b.lock(vb)
	f.lock(va)

	editor := int64(f.e.count(`SELECT user_id FROM brand_assignments WHERE brand_id = $1 AND role = 'editor'`, f.brandID))
	if st := f.admin.unassign(f.brandID, editor, "editor"); st != http.StatusNoContent {
		t.Fatalf("unassign: status %d", st)
	}
	f.work()

	p := b.await(vb.ID, 22)
	for _, j := range p.Production.RenderJobs {
		if j.Status != "succeeded" || j.ActualMicros == nil || *j.ActualMicros != j.EstimatedMicros {
			t.Errorf("Brand B job %+v", j)
		}
	}
	deadline := time.Now().Add(20 * time.Second)
	for f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1 AND status = 'queued'`, f.brandID) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("Brand A's queued jobs were never taken")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1 AND status = 'cancelled' AND failure_code = 'assignment_revoked' AND actual_cost_micros = 0`, f.brandID); n != 15 {
		t.Errorf("%d of Brand A's jobs cancelled for the lost assignment, want the 10 keyframes and 5 voices", n)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1`, f.brandID); n != 15 {
		t.Errorf("Brand A has %d jobs, want only the 15 that were cancelled", n)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1 AND status <> 'succeeded'`, glow.ID); n != 0 {
		t.Errorf("%d of Brand B's jobs did not succeed", n)
	}
	if g := f.kf.Generations() + f.act.Generations() + f.voice.Generations() + f.talking.Generations(); g != 22 {
		t.Errorf("%d generations, want only Brand B's 22", g)
	}
}

func TestTalkingShotsMakeLockedAudioFirstThenTwoTalkingCandidatesAsSeparateTakes(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	hook := v.Shots[0].ID // "Varian 1 hook", three words
	f.lock(v)
	f.await(v.ID, 22)

	// The voice Render Job is made from the Character's Voice Version, and every talking job starts after it ended.
	if n := f.e.count(`SELECT count(*) FROM render_jobs j JOIN character_checks k ON k.check_key = 'voice_version'
		WHERE j.shot_id = $1 AND j.step = 'voice' AND (j.input->>'voice_version_id')::bigint = k.voice_version_id AND j.input->>'language' = 'id'`, hook); n != 1 {
		t.Errorf("%d voice jobs from the locked Voice Version", n)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs t JOIN render_jobs a ON a.shot_id = t.shot_id AND a.step = 'voice'
		WHERE t.step = 'talking_video' AND t.created_at >= a.completed_at`); n != 4 {
		t.Errorf("%d talking jobs queued after their voice job ended, want 4", n)
	}
	// The actual audio duration sits on the audio Take (the fake speaks 400 ms a word, 1 s at least) and prices the talking job.
	var audioID, audioMs int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT id, duration_ms FROM takes WHERE shot_id = $1 AND kind = 'audio'`, hook).Scan(&audioID, &audioMs); err != nil || audioMs != 1200 {
		t.Fatalf("audio Take %d of %d ms: %v", audioID, audioMs, err)
	}
	// Two talking candidates, both from that audio and its Shot, each ending as its own video Take.
	if n := f.e.count(`SELECT count(*) FROM render_jobs j JOIN takes t ON t.render_job_id = j.id
		WHERE j.shot_id = $1 AND j.step = 'talking_video' AND (j.input->>'audio_take_id')::bigint = $2
		  AND t.kind = 'video' AND t.shot_id = $1 AND j.estimated_cost_micros = 120000 AND j.actual_cost_micros = 120000`, hook, audioID); n != 2 {
		t.Errorf("%d talking jobs with their own Take from the Shot's audio, want 2", n)
	}
	if n := f.e.count(`SELECT count(DISTINCT checksum) FROM takes WHERE shot_id = $1 AND kind = 'video'`, hook); n != 2 {
		t.Errorf("%d distinct talking Takes", n)
	}
	// The render log in the job input: the Step 10 template, the model pin and its settings, and the Takes sent.
	if n := f.e.count(`SELECT count(*) FROM render_jobs j JOIN takes a ON a.id = $2
		JOIN takes k ON k.id = (j.input->>'keyframe_take_id')::bigint
		WHERE j.shot_id = $1 AND j.step = 'talking_video' AND j.input->>'template_id' = 'step10.talking' AND (j.input->>'template_version')::int = 1
		  AND j.input->>'model' = 'HeyGen Avatar IV' AND j.input->>'settings' LIKE 'Audio terkunci%'
		  AND j.input->'references' = jsonb_build_array(
		        jsonb_build_object('kind', 'audio_take', 'id', a.id, 'sha256', a.checksum),
		        jsonb_build_object('kind', 'keyframe_take', 'id', k.id, 'sha256', k.checksum))`, hook, audioID); n != 2 {
		t.Errorf("%d talking jobs with a complete render log, want 2", n)
	}
}

// Speech sends the ElevenLabs voice ID imported with the Voice Version, and the pinned model, and the voice Render Job
// records both. A Voice Version saved before voice IDs were asked for makes no new speech: the lock says why.
func TestSpeechSendsTheImportedElevenLabsVoiceIDAndAVoiceVersionWithoutOneIsRefused(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	hook, cta := v.Shots[0].ID, v.Shots[4].ID // every Shot speaks: the hook and CTA talk, the others have a voice-over
	f.e.exec(`UPDATE voice_versions SET provider = NULL, provider_voice_id = NULL`)

	_, st := f.other.lockStoryboard(f.brandID, v.ID)
	g := f.other.refusal()
	if st != http.StatusConflict || !slices.Equal(g.checks(), []string{"voice", "voice", "voice", "voice", "voice"}) || g.Missing[0].ShotID != hook || g.Missing[4].ShotID != cta {
		t.Fatalf("lock with a Voice Version without a voice ID: status %d, %s", st, f.other.body)
	}
	if want := "Shot 1, Hook: Voice Version Character ini belum punya ElevenLabs voice ID. Impor Voice Version baru dengan voice ID-nya."; g.Missing[0].Message != want {
		t.Errorf("reason %q, want %q", g.Missing[0].Message, want)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs`); n != 0 {
		t.Fatalf("a refused lock queued %d Render Jobs", n)
	}

	voice, _ := f.other.createVoice(f.brandID, "Nadia")
	vv, st := f.other.importVoiceVersion(f.brandID, voice.ID, map[string]string{"language": "id", "providerVoiceId": "21m00Tcm4TlvDq8ikWAM"}, "nadia.wav", wavFile(5))
	if st != http.StatusCreated || vv.Provider != "elevenlabs" || vv.ProviderVoiceID != "21m00Tcm4TlvDq8ikWAM" {
		t.Fatalf("import: status %d, %+v", st, vv)
	}
	f.e.exec(`UPDATE character_checks SET voice_version_id = $1 WHERE check_key = 'voice_version'`, vv.ID)
	f.lock(v)
	f.await(v.ID, 22)
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE step = 'voice' AND status = 'succeeded' AND (input->>'voice_version_id')::bigint = $1
		AND input->>'voice_id' = '21m00Tcm4TlvDq8ikWAM' AND input->>'model' = 'eleven_v3' AND input->>'language' = 'id'`, vv.ID); n != 5 {
		t.Errorf("%d voice jobs sent the imported voice ID with the pinned model, want 5", n)
	}
}

func TestATalkingJobWithoutTheLockedAudioOfItsShotIsRefused(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	hook, cta := v.Shots[0].ID, v.Shots[4].ID
	f.lock(v)
	f.await(v.ID, 22)
	calls := f.talking.Calls()

	var ownAudio, otherAudio, still int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT (SELECT id FROM takes WHERE shot_id = $1 AND kind = 'audio'), (SELECT id FROM takes WHERE shot_id = $2 AND kind = 'audio'),
		(SELECT id FROM takes WHERE shot_id = $1 AND kind = 'image' LIMIT 1)`, hook, cta).Scan(&ownAudio, &otherAudio, &still); err != nil {
		t.Fatal(err)
	}
	// run queues a talking job with the input of a job made before the render log existed, and waits for it to end as status.
	run := func(op string, audio int64, status string) int64 {
		var id int64
		if err := f.e.pool.QueryRow(t.Context(), `INSERT INTO render_jobs (operation_id, step, provider, status, input, input_checksum, live, estimated_cost_micros, max_cost_micros,
				brand_id, campaign_id, variant_id, shot_id, requested_by)
			SELECT $2, 'talking_video', 'fake', 'queued', jsonb_build_object('shot_id', shot_id, 'candidate', 3, 'audio_take_id', $3::bigint, 'keyframe_take_id', $4::bigint), 'x', false, 0, 0,
				brand_id, campaign_id, variant_id, shot_id, requested_by FROM render_jobs WHERE shot_id = $1 AND step = 'voice' RETURNING id`, hook, op, audio, still).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := f.e.pool.Exec(t.Context(), `INSERT INTO cost_entries (render_job_id, brand_id, campaign_id, variant_id, shot_id, estimated_micros)
			SELECT id, brand_id, campaign_id, variant_id, shot_id, 120000 FROM render_jobs WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := f.runner.Client.Insert(t.Context(), production.RenderArgs{RenderJobID: id}, nil); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(20 * time.Second)
		for f.e.count(`SELECT count(*) FROM render_jobs WHERE id = $1 AND status = $2`, id, status) == 0 {
			if time.Now().After(deadline) {
				t.Fatalf("%s: the talking job did not end %s", op, status)
			}
			time.Sleep(20 * time.Millisecond)
		}
		return id
	}
	run("no-audio", 0, "failed")
	run("another-shots-audio", otherAudio, "failed")
	if f.talking.Calls() != calls {
		t.Errorf("%d talking submits reached the Provider for jobs without the Shot's locked audio", f.talking.Calls()-calls)
	}
	// Such a job in flight during the upgrade, with its Shot's own audio, is still submitted, once.
	id := run("before-render-log", ownAudio, "succeeded")
	// Its River job running again, as after a worker restart, finds it done.
	again, err := f.runner.Client.Insert(t.Context(), production.RenderArgs{RenderJobID: id}, nil)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for f.e.count(`SELECT count(*) FROM river_job WHERE id = $1 AND state = 'completed'`, again.Job.ID) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the repeated River job did not complete")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := f.talking.Calls() - calls; n != 1 {
		t.Errorf("%d talking submits for a job queued before the render log", n)
	}
	if n := f.e.count(`SELECT count(*) FROM cost_entries WHERE render_job_id = $1 AND actual_micros > 0`, id); n != 1 {
		t.Errorf("%d charges for a job queued before the render log, want 1", n)
	}
}

func TestATimeoutOfTheVoiceProviderIsNeverRetriedAndStartsNoTalkingJob(t *testing.T) {
	f := newIdleProductionFixture(t, nil)
	f.voice.Mode = provider.FakeAmbiguous // every voice call times out after the Provider accepted it
	f.work()
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v)

	deadline := time.Now().Add(20 * time.Second)
	for f.e.count(`SELECT count(*) FROM render_jobs WHERE step = 'voice' AND status = 'needs_reconciliation'`) < 5 {
		if time.Now().After(deadline) {
			t.Fatal("the voice jobs never waited for reconciliation")
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond) // a worker that retried would have called again by now
	if f.voice.Calls() != 5 || f.e.count(`SELECT count(*) FROM render_jobs WHERE step = 'talking_video'`) != 0 {
		t.Errorf("%d voice calls, talking jobs queued without audio", f.voice.Calls())
	}
}

func (l *lazyStarter) Regenerate(ctx context.Context, a access.Actor, brandID, versionID, shotID int64, expressiveness string) (production.Attempt, error) {
	return l.r.Regenerate(ctx, a, brandID, versionID, shotID, expressiveness)
}

func (l *lazyStarter) ExtendLimit(ctx context.Context, a access.Actor, brandID, shotID int64, step string, attempts int, expressiveness string) (production.Attempt, error) {
	return l.r.ExtendLimit(ctx, a, brandID, shotID, step, attempts, expressiveness)
}
