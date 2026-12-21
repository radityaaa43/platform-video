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
// a reason with each answer.

type visionAsk struct {
	subject    string
	aspects    []string
	frames     int
	jpeg       bool
	transcript string
}

type visionStub struct {
	mu    sync.Mutex
	fail  func(provider.QCRequest) map[string]string // the aspects to FAIL, with their reasons
	asked []visionAsk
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
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, ask)
	v := provider.QCVerdict{Results: map[string]string{}, Reasons: map[string]string{}}
	for _, a := range r.Aspects {
		v.Results[a], v.Reasons[a] = "PASS", "Sesuai." // a live answer gives a reason for a PASS too
	}
	if s.fail != nil {
		for a, why := range s.fail(r) {
			v.Results[a], v.Reasons[a] = "FAIL", why
		}
	}
	return v, nil
}

func TestAutomatedQCJudgesSampledFramesAndShowsTheEditorWhyATakeAndTheVideoFailed(t *testing.T) {
	stub := &visionStub{}
	f := newAutoFixtureWith(t, true, stub)
	f.fill(1, nil)
	demo := f.vs[0].Shots[2].ID
	firstClip := func(r provider.QCRequest) bool {
		var first bool
		f.e.pool.QueryRow(context.Background(), `SELECT t.shot_id = $2 AND t.kind = 'video' AND NOT EXISTS (SELECT 1 FROM takes x WHERE x.shot_id = t.shot_id AND x.kind = 'video' AND x.id < t.id)
			FROM takes t WHERE t.id = $1`, r.ID, demo).Scan(&first)
		return first
	}
	stub.mu.Lock()
	stub.fail = func(r provider.QCRequest) map[string]string {
		if r.Subject == provider.QCVideoVersion {
			return map[string]string{"cta": "CTA tidak terlihat di Shot penutup."}
		}
		if firstClip(r) {
			return map[string]string{"contact": "Jari menembus botol saat diangkat."}
		}
		return nil
	}
	stub.mu.Unlock()
	f.lockAll()
	f.await(f.vs[0].ID, 23) // 22 jobs, and the next attempt the FAIL asked for
	f.waitFor("the Video Version to fail", func() bool { return f.final("automated", "FAIL") == 1 })

	// The Editor's Storyboard page shows why the Take failed, and no reason for an aspect or a Take that passed.
	var p productionView
	if _, st := f.other.storyboard(f.brandID, f.vs[0].ID); st != http.StatusOK || json.Unmarshal([]byte(f.other.body), &p) != nil || p.Production == nil {
		t.Fatalf("storyboard: status %d, %s", st, f.other.body)
	}
	failed := 0
	for _, tk := range p.Production.Takes {
		switch {
		case tk.QC == "FAIL":
			failed++
			if tk.ShotID != demo || len(tk.QCReasons) != 1 || tk.QCReasons["contact"] != "Jari menembus botol saat diangkat." {
				t.Errorf("the failed Take: %+v", tk)
			}
		case tk.QCReasons != nil:
			t.Errorf("a Take that did not fail has reasons: %+v", tk)
		}
	}
	if failed != 1 {
		t.Errorf("%d failed Takes, want 1", failed)
	}
	// And the reason Automated QC gave for each aspect of the Video Version.
	vvs := f.videoVersions(f.vs[0])
	if len(vvs) != 1 || vvs[0].QC == nil || vvs[0].QC.Kind != "automated" || vvs[0].QC.Aspects["cta"] != "FAIL" ||
		vvs[0].QC.Reasons["cta"] != "CTA tidak terlihat di Shot penutup." || vvs[0].QC.Reasons["audio"] != "Sesuai." || vvs[0].Packageable {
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
