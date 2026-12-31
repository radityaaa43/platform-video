package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/radityaaa43/platform-video/internal/provider"
)

// Ticket #193: with live Providers, Automated QC is Claude vision (provider.ClaudeQC, proven against an httptest server in
// internal/provider). visionStub stands in for that adapter: it samples the media the way the adapter gets it, and gives
// a reason with each answer. An aspect it cannot verify from the frames gets no verdict: it is held for a QC Reviewer.

type visionAsk struct {
	subject                    string
	aspects                    []string
	frames                     int
	jpeg                       bool
	transcript                 string
	portrait, product, footage bool // which references came with it, as JPEGs, and whether it is Real Footage
}

type visionStub struct {
	mu sync.Mutex
	// answer names the aspects to FAIL, with their reasons, and the aspects it cannot verify; every other aspect passes.
	answer func(provider.QCRequest) (fail map[string]string, held []string)
	asked  []visionAsk
}

func (s *visionStub) Name() string { return "claude" }

func (s *visionStub) Review(ctx context.Context, r provider.QCRequest) (provider.QCVerdict, error) {
	m, err := r.Media(ctx)
	if err != nil {
		return provider.QCVerdict{}, err
	}
	ask := visionAsk{subject: r.Subject, aspects: r.Aspects, frames: len(m.Frames), jpeg: len(m.Frames) > 0, transcript: m.Transcript}
	for _, f := range m.Frames {
		ask.jpeg = ask.jpeg && bytes.HasPrefix(f, []byte{0xff, 0xd8})
	}
	ask.portrait, ask.product, ask.footage = bytes.HasPrefix(m.Portrait, []byte{0xff, 0xd8}), bytes.HasPrefix(m.Product, []byte{0xff, 0xd8}), m.Footage
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, ask)
	var fail map[string]string
	var held []string
	if s.answer != nil {
		fail, held = s.answer(r)
	}
	v := provider.QCVerdict{Results: map[string]string{}, Reasons: map[string]string{}, Held: held}
	for _, a := range r.Aspects {
		if why, ok := fail[a]; ok {
			v.Results[a], v.Reasons[a] = "FAIL", why
		} else if !slices.Contains(held, a) {
			v.Results[a], v.Reasons[a] = "PASS", "Sesuai." // a live answer gives a reason for a PASS too
		}
	}
	return v, nil
}

// newVisionFixture is a waived-mandate Ad of one Variant, ready to lock, whose worker judges with stub.
func newVisionFixture(t *testing.T, stub *visionStub) *autoFixture {
	t.Helper()
	f := newAutoFixtureWith(t, true, stub)
	f.fill(1, nil)
	return f
}

// firstTakeOf says whether the request judges the first video Take of the Shot.
func (f *autoFixture) firstTakeOf(r provider.QCRequest, shotID int64) bool {
	var first bool
	f.e.pool.QueryRow(context.Background(), `SELECT t.shot_id = $2 AND t.kind = 'video' AND NOT EXISTS (SELECT 1 FROM takes x WHERE x.shot_id = t.shot_id AND x.kind = 'video' AND x.id < t.id)
		FROM takes t WHERE t.id = $1`, r.ID, shotID).Scan(&first)
	return first
}

func (f *autoFixture) production(v versionJSON) productionView {
	f.e.t.Helper()
	var p productionView
	if _, st := f.other.storyboard(f.brandID, v.ID); st != http.StatusOK || json.Unmarshal([]byte(f.other.body), &p) != nil || p.Production == nil {
		f.e.t.Fatalf("storyboard: status %d, %s", st, f.other.body)
	}
	return p
}

func TestAutomatedQCJudgesSampledFramesAndShowsTheEditorWhyATakeAndTheVideoFailed(t *testing.T) {
	stub := &visionStub{}
	f := newVisionFixture(t, stub)
	demo := f.vs[0].Shots[2].ID
	stub.mu.Lock()
	stub.answer = func(r provider.QCRequest) (map[string]string, []string) {
		if r.Subject == provider.QCVideoVersion { // a FAIL Claude can see is a FAIL, even with aspects it could not verify
			return map[string]string{"cta": "CTA tidak terlihat di Shot penutup."}, []string{"audio", "subtitles"}
		}
		if f.firstTakeOf(r, demo) {
			return map[string]string{"contact": "Jari menembus botol saat diangkat."}, nil
		}
		return nil, nil
	}
	stub.mu.Unlock()
	f.lockAll()
	f.await(f.vs[0].ID, 23) // 22 jobs, and the next attempt the FAIL asked for
	f.waitFor("the Video Version to fail", func() bool { return f.final("automated", "FAIL") == 1 })

	// The Editor's Storyboard page shows why the Take failed, and no reason for an aspect or a Take that passed.
	failed := 0
	for _, tk := range f.production(f.vs[0]).Production.Takes {
		switch {
		case tk.QC == "FAIL":
			failed++
			if tk.ShotID != demo || len(tk.QCReasons) != 1 || tk.QCReasons["contact"] != "Jari menembus botol saat diangkat." {
				t.Errorf("the failed Take: %+v", tk)
			}
		case tk.QCReasons != nil || tk.QCHeld != nil:
			t.Errorf("a Take that did not fail has reasons or waits: %+v", tk)
		}
	}
	if failed != 1 {
		t.Errorf("%d failed Takes, want 1", failed)
	}
	// And the reason Automated QC gave for each aspect it judged of the Video Version; the ones it could not verify have none.
	vvs := f.videoVersions(f.vs[0])
	if len(vvs) != 1 || vvs[0].QC == nil || vvs[0].QC.Kind != "automated" || vvs[0].QC.Result != "FAIL" || vvs[0].QC.Aspects["cta"] != "FAIL" ||
		vvs[0].QC.Reasons["cta"] != "CTA tidak terlihat di Shot penutup." || vvs[0].QC.Reasons["continuity"] != "Sesuai." ||
		vvs[0].QC.Aspects["audio"] != "" || vvs[0].QCHeld != nil || vvs[0].Packageable {
		t.Errorf("the failed Video Version: %+v", vvs)
	}

	// Every judgement saw JPEG frames sampled from the stored file; a Talking Shot's Take also got its spoken line.
	stub.mu.Lock()
	defer stub.mu.Unlock()
	var takes, talking, videos int
	for _, a := range stub.asked {
		if !a.jpeg {
			t.Errorf("not JPEG frames: %+v", a)
		}
		if isTake := a.subject == provider.QCTake; a.portrait != isTake || a.product != isTake || a.footage {
			t.Errorf("the master portrait and SKU reference go with a Take, and only with a Take: %+v", a)
		}
		switch {
		case a.subject == provider.QCVideoVersion:
			videos++
			if a.frames < 2 || a.transcript != "" {
				t.Errorf("the Video Version's judgement: %+v", a)
			}
		case slices.Contains(a.aspects, "lip_sync"):
			talking++
			if a.transcript != "Varian 1 hook" && a.transcript != "Varian 1 cta" {
				t.Errorf("a talking Take's transcript: %+v", a)
			}
		default:
			takes++
			if a.transcript != "" {
				t.Errorf("a Take with no lip-sync got a transcript: %+v", a)
			}
		}
	}
	if videos != 1 || talking == 0 || takes == 0 {
		t.Errorf("judged %d Video Versions, %d talking Takes, %d other Takes", videos, talking, takes)
	}
}

// A Real Footage clip shows a licensed actor, who need not look like the Character, so it is judged without the master
// portrait. A SKU reference that is no longer available is not sent either.
func TestAutomatedQCJudgesRealFootageWithoutThePortraitAndSkipsAPurgedReference(t *testing.T) {
	stub := &visionStub{}
	f := newAutoFixtureWith(t, true, stub)
	f.fill(1, map[string]string{"demonstration": "real_footage"})
	f.lockAll()
	footage := func() (asks []visionAsk) {
		stub.mu.Lock()
		defer stub.mu.Unlock()
		for _, a := range stub.asked {
			if a.footage {
				asks = append(asks, a)
			}
		}
		return asks
	}
	demo, clip := f.vs[0].Shots[2].ID, goodVideo(t)
	for i, purge := range []bool{false, true} {
		if purge {
			f.e.exec(`UPDATE reference_files SET purge_state = 'purge_pending'`)
		}
		if st := f.other.importFootage(f.brandID, demo, "Lisensi stok", "clip.mp4", clip, nil); st != http.StatusCreated {
			t.Fatalf("import: status %d, %s", st, f.other.body)
		}
		f.waitFor("the clip's Automated QC", func() bool { return len(footage()) == i+1 })
		if a := footage()[i]; a.portrait || a.product == purge || !a.jpeg {
			t.Errorf("SKU reference purged %t: judged with %+v", purge, a)
		}
	}
}

// What Automated QC cannot verify is never a PASS (owner decision on #193): with nothing it saw failing, the Take or Video
// Version stays unreviewed and waits for a QC Reviewer, even under the waived mandate. It cannot be selected or packaged,
// and the Editor sees which aspects need that person.
func TestWhatAutomatedQCCannotVerifyWaitsForAQCReviewer(t *testing.T) {
	stub := &visionStub{}
	f := newVisionFixture(t, stub)
	hook := f.vs[0].Shots[0]
	if hook.Role != "hook" {
		t.Fatalf("the first Shot is %q", hook.Role)
	}
	stub.mu.Lock()
	stub.answer = func(r provider.QCRequest) (map[string]string, []string) {
		if r.Subject == provider.QCVideoVersion {
			return nil, []string{"audio", "subtitles"}
		}
		if f.firstTakeOf(r, hook.ID) { // the hook's first talking candidate: every visible aspect passes
			return nil, []string{"lip_sync"}
		}
		return nil, nil
	}
	stub.mu.Unlock()
	f.lockAll()
	f.await(f.vs[0].ID, 22)
	f.waitFor("the Video Version to be judged", func() bool {
		return f.e.count(`SELECT count(*) FROM automated_qc_holds WHERE video_version_id IS NOT NULL`) == 1
	})

	var held *takeJSON
	for _, tk := range f.production(f.vs[0]).Production.Takes {
		if slices.Equal(tk.QCHeld, []string{"lip_sync"}) {
			held = &tk
		} else if tk.QCHeld != nil {
			t.Errorf("a Take waits that Automated QC fully judged: %+v", tk)
		}
	}
	if held == nil || held.ShotID != hook.ID || held.QC != "" || held.QCReasons != nil {
		t.Fatalf("the held Take: %+v", held)
	}
	if n := f.e.count(`SELECT count(*) FROM take_reviews WHERE take_id = $1`, held.ID); n != 0 {
		t.Errorf("%d reviews of the held Take, want none", n)
	}
	if st := f.other.selectTake(f.brandID, f.vs[0].ID, hook.ID, held.ID); st != http.StatusConflict {
		t.Errorf("selecting the held Take: status %d, want 409", st)
	}
	reviewer := f.e.joined(f.admin, f.brandID, "reviewer@mitra.test", "qc_reviewer")
	if queue, _ := reviewer.qcQueue(); !slices.ContainsFunc(queue, func(q qcQueueItemJSON) bool { return q.ID == held.ID }) {
		t.Errorf("the held Take is not in the QC Reviewer's queue: %+v", queue)
	}

	vvs := f.videoVersions(f.vs[0])
	if len(vvs) != 1 || vvs[0].QC != nil || vvs[0].Packageable || !slices.Equal(vvs[0].QCHeld, []string{"audio", "subtitles"}) {
		t.Fatalf("the held Video Version: %+v", vvs)
	}
	if n := f.e.count(`SELECT count(*) FROM publication_packages`); n != 0 {
		t.Errorf("%d packages of a Video Version nobody passed", n)
	}
	if queue, _ := reviewer.finalQueue(); !slices.ContainsFunc(queue, func(q finalQueueItemJSON) bool { return q.ID == vvs[0].ID }) {
		t.Errorf("the held Video Version is not in the Final Video QC queue: %+v", queue)
	}
}
