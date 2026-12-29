package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/radityaaa43/platform-video/internal/provider"
)

type awaitingSpeech struct {
	Video struct {
		AwaitingSpeech []struct {
			ShotID   int64 `json:"shotId"`
			Position int   `json:"position"`
			Failed   bool  `json:"failed"`

			Unresolved bool `json:"unresolved"`
		} `json:"awaitingSpeech"`
	} `json:"video"`
}

func (f *qcFixture) awaiting(versionID int64) awaitingSpeech {
	f.e.t.Helper()
	f.video(f.other, versionID)
	var out awaitingSpeech
	if err := json.Unmarshal([]byte(f.other.body), &out); err != nil {
		f.e.t.Fatal(err)
	}
	return out
}

// speechFixture is two Variants of one Ad whose only spoken Shot, a shared voice-over one, has a voice job left in mode:
// refused (failed) or uncertain (the speech may still arrive). The other Shots are silent and have no voice job.
func speechFixture(t *testing.T, mode provider.FakeMode) (f *qcFixture, spoken int64) {
	t.Helper()
	f = &qcFixture{productionFixture: newIdleProductionFixture(t, nil), reviewer: "qc@mitra.test"}
	f.voice.Mode = mode
	f.work()
	ad := f.ad(f.other, "Pesan", 2)
	f.vs = f.versions(f.other, ad)
	asset := f.vs[0].Options.SKUs[0].Assets[0].ID
	spoken = f.vs[0].Shots[1].ID
	for _, v := range f.vs {
		for _, s := range v.Shots {
			body := shotBody(f.skuID, asset)
			// The action names the Shot: two Variants must differ in Hook and CTA.
			body["durationSeconds"], body["action"], body["dialogue"], body["audioMode"] = 6, fmt.Sprintf("Aksi %s %d", s.Role, s.ID), "", "silent"
			if s.ID == spoken {
				body["dialogue"], body["audioMode"] = "Coba sekarang", "voice_over"
			}
			if _, st := f.other.editShot(f.brandID, v.ID, s.ID, body); st != http.StatusOK {
				t.Fatalf("edit %s: status %d, %s", s.Role, st, f.other.body)
			}
		}
	}
	f.vs = f.versions(f.other, ad)
	if f.vs[1].Shots[1].ID != spoken {
		t.Fatalf("the Variants do not share the spoken Shot")
	}
	for _, v := range f.vs {
		if _, st := f.other.lockStoryboard(f.brandID, v.ID); st != http.StatusOK {
			t.Fatalf("lock: status %d, %s", st, f.other.body)
		}
	}
	// An uncertain voice job never settles, so wait for the other jobs instead of the page.
	deadline := time.Now().Add(20 * time.Second)
	for f.passKeyframes() > 0 || f.e.count(`SELECT count(*) FROM render_jobs WHERE status NOT IN ('succeeded', 'failed', 'needs_reconciliation')`) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("production did not finish")
		}
		time.Sleep(50 * time.Millisecond)
	}
	f.qc = f.e.joined(f.admin, f.brandID, f.reviewer, "qc_reviewer")
	return f, spoken
}

// selectShots passes and selects the first video Take of each of the first n Shots of v.
func (f *qcFixture) selectShots(v versionJSON, n int) {
	f.e.t.Helper()
	for i, ids := range f.takesOf(v)[:n] {
		if f.e.count(`SELECT count(*) FROM take_reviews WHERE take_id = $1`, ids[0]) == 0 {
			f.pass(ids[0])
		}
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			f.e.t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}
}

// A video waits for the speech it is owed: a failed voice job names its Shot, the retried one assembles every Storyboard
// Version listing the Shot with no further action, and migration 00109 leaves those Video Versions as they are.
func TestAVideoWaitsForOwedSpeechAndTheRetriedVoiceJobAssemblesIt(t *testing.T) {
	f, spoken := speechFixture(t, provider.FakeReject)
	for _, v := range f.vs {
		f.selectShots(v, len(v.Shots))
	}
	time.Sleep(500 * time.Millisecond) // an assembly started without the speech would show by now
	for _, v := range f.vs {
		got := f.video(f.other, v.ID).Video
		if len(got.Versions) != 0 || got.Assembling || got.Pending {
			t.Fatalf("version %d assembled or assembling without the speech: %+v", v.ID, got)
		}
		if w := f.awaiting(v.ID).Video.AwaitingSpeech; len(w) != 1 || w[0].ShotID != spoken || w[0].Position != 2 || !w[0].Failed {
			t.Fatalf("version %d awaits %+v", v.ID, w)
		}
	}

	f.voice.Mode = provider.FakeOK
	if st := f.other.regenerate(f.brandID, f.vs[0].ID, spoken, nil); st != http.StatusOK {
		t.Fatalf("retry: status %d, %s", st, f.other.body)
	}
	var audio int64
	for _, v := range f.vs {
		vv := f.waitForVideoVersions(v.ID, 1)[0]
		sh := vv.Manifest.Shots[1]
		if sh.Audio.Source != "audio_take" || sh.Audio.TakeID == nil {
			t.Fatalf("version %d was assembled without the speech: %+v", v.ID, sh.Audio)
		}
		audio = *sh.Audio.TakeID
		if w := f.awaiting(v.ID).Video.AwaitingSpeech; len(w) != 0 {
			t.Errorf("version %d still awaits %+v", v.ID, w)
		}
	}

	// The audio Take identifies the version's inputs, and the upgrade rewrites older keys without assembling anything.
	keys := func() int {
		return f.e.count(`SELECT count(*) FROM video_versions WHERE selection_key LIKE $1`, fmt.Sprintf("%%%d:%%:%d%%", spoken, audio))
	}
	if keys() != 2 {
		t.Fatalf("%d selection keys name audio Take %d", keys(), audio)
	}
	assemblies := f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'assemble'`)
	db := stdlib.OpenDBFromPool(f.e.pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../db/migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyVersion(t.Context(), 109, false); err != nil {
		t.Fatal(err)
	}
	if n := keys(); n != 0 {
		t.Fatalf("before 00109: %d keys name the audio Take", n)
	}
	if _, err := p.ApplyVersion(t.Context(), 109, true); err != nil {
		t.Fatal(err)
	}
	if keys() != 2 || f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'assemble'`) != assemblies {
		t.Errorf("after 00109: %d keys name the audio Take, assemblies changed", keys())
	}
	if got := f.video(f.other, f.vs[0].ID).Video; got.Assembling || len(got.Versions) != 1 {
		t.Errorf("after 00109: %+v", got)
	}
}

// The speech and the last Selected Take landing at once make one Video Version.
func TestSpeechAndTheLastSelectedTakeLandingTogetherMakeOneVideoVersion(t *testing.T) {
	f, spoken := speechFixture(t, provider.FakeAmbiguous)
	v := f.vs[0]
	last := len(v.Shots) - 1
	f.selectShots(v, last)
	lastTake := f.takesOf(v)[last][0]
	f.pass(lastTake)
	if w := f.awaiting(v.ID).Video.AwaitingSpeech; len(w) != 1 || w[0].Failed || !w[0].Unresolved || f.video(f.other, v.ID).Video.Pending {
		t.Fatalf("speech awaiting reconciliation: awaits %+v", w)
	}
	var job int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT id FROM render_jobs WHERE shot_id = $1 AND step = 'voice'`, spoken).Scan(&job); err != nil {
		t.Fatal(err)
	}
	a, err := (&provider.Fake{}).Synthesize(t.Context(), provider.Speech{Text: strings.Repeat("kata ", 3)})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := f.runner.Complete(t.Context(), job, "audio", ".wav", a.WAV, a.DurationMs, a.CostMicros, a.CostSource); err != nil {
			t.Error(err)
		}
	})
	wg.Go(func() {
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[last].ID, lastTake); st != http.StatusOK {
			t.Errorf("select: status %d, %s", st, f.other.body)
		}
	})
	wg.Wait()
	f.waitForVideoVersions(v.ID, 1)
	time.Sleep(500 * time.Millisecond) // a second assembly of the same inputs would show by now
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE storyboard_version_id = $1`, v.ID); n != 1 {
		t.Errorf("%d Video Versions, want one", n)
	}
}
