package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/provider"
)

// A voice-over Shot on Real Footage gets its speech and nothing else: the clip is imported, the voice is made from the
// dialogue, and the Shot lasts as long as the speech. A silent Real Footage Shot makes nothing.
func TestAVoiceOverShotOnRealFootageIsHeard(t *testing.T) {
	f := &qcFixture{productionFixture: newIdleProductionFixture(t, nil), reviewer: "qc@mitra.test"}
	f.voice.Mode = provider.FakeReject
	ad := f.ad(f.other, "Pesan", 1)
	v := f.versions(f.other, ad)[0]
	asset := v.Options.SKUs[0].Assets[0].ID
	heard, mute := v.Shots[2].ID, v.Shots[3].ID
	for _, s := range v.Shots {
		body := shotBody(f.skuID, asset)
		body["durationSeconds"], body["action"], body["dialogue"], body["audioMode"] = 6, "Aksi "+s.Role, "", "silent"
		if s.ID == heard || s.ID == mute {
			body["productionRoute"] = "real_footage"
		}
		if s.ID == heard { // the fake speaks 400 ms a word: 20 words last 8 s, past the 6 s target
			body["dialogue"], body["audioMode"] = strings.TrimSpace(strings.Repeat("kata ", 20)), "voice_over"
		}
		if _, st := f.other.editShot(f.brandID, v.ID, s.ID, body); st != http.StatusOK {
			t.Fatalf("edit %s: status %d, %s", s.Role, st, f.other.body)
		}
	}

	// 3 Shots of 2 stills and an action video, and 1 voice. The estimate before the lock includes the speech.
	before := f.versions(f.other, ad)[0].Plan
	if p := before.Shots[2]; before.RenderJobs != 10 || p.RenderJobs != 1 || p.EstimatedMicros == nil || *p.EstimatedMicros <= 0 {
		t.Fatalf("plan before the lock: %+v", before)
	}
	if p := before.Shots[3]; p.RenderJobs != 0 || p.EstimatedMicros == nil || *p.EstimatedMicros != 0 {
		t.Errorf("the silent Real Footage Shot is planned: %+v", p)
	}
	if _, st := f.other.lockStoryboard(f.brandID, v.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d, %s", st, f.other.body)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs j JOIN cost_entries c ON c.render_job_id = j.id WHERE j.shot_id = $1 AND j.step = 'voice'`, heard); n != 1 {
		t.Errorf("%d voice jobs with a Cost Entry, want 1", n)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE (shot_id = $1 AND step <> 'voice') OR shot_id = $2`, heard, mute); n != 0 {
		t.Errorf("%d jobs besides the voice job", n)
	}
	// The speech is still queued: nothing else is made for this Shot, and asking again buys nothing.
	if st := f.other.regenerate(f.brandID, v.ID, heard, nil); st != http.StatusConflict || !strings.Contains(f.other.body, "attempt_in_flight") {
		t.Errorf("regenerate with the speech in flight: status %d, %s", st, f.other.body)
	}

	f.work()
	f.settled(v.ID) // the voice job is refused
	f.voice.Mode = provider.FakeOK
	if s := f.shotProduction(v.ID, heard); s.Step != "voice" || s.Attempts != 1 {
		t.Fatalf("the Shot with failed speech: %+v", s)
	}
	var r regenerationJSON
	if st := f.other.regenerate(f.brandID, v.ID, heard, &r); st != http.StatusOK || r.Step != "voice" {
		t.Fatalf("retry: status %d, %s", st, f.other.body)
	}
	f.await(v.ID, 11)
	if st := f.other.regenerate(f.brandID, v.ID, heard, nil); st != http.StatusConflict || !strings.Contains(f.other.body, "not_regenerable") {
		t.Errorf("regenerate once heard: status %d, %s", st, f.other.body)
	}
	if st := f.other.regenerate(f.brandID, v.ID, mute, nil); st != http.StatusConflict {
		t.Errorf("regenerate the silent Real Footage Shot: status %d, %s", st, f.other.body)
	}

	for _, shot := range []int64{heard, mute} {
		if st := f.other.importFootage(f.brandID, shot, "Lisensi stok #42", "clip.mp4", goodVideo(t), nil); st != http.StatusCreated {
			t.Fatalf("import: status %d, %s", st, f.other.body)
		}
	}
	f.qc = f.e.joined(f.admin, f.brandID, f.reviewer, "qc_reviewer")
	for i, ids := range f.takesOf(v) {
		f.pass(ids[0])
		if st := f.other.selectTake(f.brandID, v.ID, v.Shots[i].ID, ids[0]); st != http.StatusOK {
			t.Fatalf("select: status %d, %s", st, f.other.body)
		}
	}
	for _, sh := range f.waitForVideoVersions(v.ID, 1)[0].Manifest.Shots {
		want, source := int64(6000), ""
		if sh.ShotID == heard {
			want, source = 8000, "audio_take"
		}
		if sh.ActualDurationMs != want || source != "" && sh.Audio.Source != source {
			t.Errorf("Shot %d lasts %d ms with %q sound, want %d ms", sh.ShotID, sh.ActualDurationMs, sh.Audio.Source, want)
		}
	}
}

// The speech of a Real Footage voice-over Shot needs a vendor voice like any other, so the lock refuses without one.
func TestAVoiceOverShotOnRealFootageNeedsAVoiceIDToLock(t *testing.T) {
	f := newIdleProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), map[string]string{"demonstration": "real_footage"})[0]
	f.e.exec(`UPDATE voice_versions SET provider = NULL, provider_voice_id = NULL`)
	_, st := f.other.lockStoryboard(f.brandID, v.ID)
	if g := f.other.refusal(); st != http.StatusConflict || len(g.Missing) != 5 || g.Missing[2].Check != "voice" || g.Missing[2].ShotID != v.Shots[2].ID {
		t.Fatalf("lock without a voice ID: status %d, %s", st, f.other.body)
	}
}

// A Real Footage Shot locked before its speech was made has no voice job. The next version that carries it buys the
// speech, so its estimate says so.
func TestAnUnheardSharedShotOnRealFootageIsEstimatedByTheLockThatBuysItsSpeech(t *testing.T) {
	f := newIdleProductionFixture(t, nil)
	vs := f.shotsForProduction(f.ad(f.other, "Pesan", 2), map[string]string{"demonstration": "real_footage"})
	demo := vs[0].Shots[2].ID
	f.lock(vs[0])
	f.e.exec(`DELETE FROM cost_entries WHERE shot_id = $1`, demo)
	f.e.exec(`DELETE FROM render_jobs WHERE shot_id = $1`, demo)

	v, _ := f.other.storyboard(f.brandID, vs[1].ID)
	if p := v.Plan.Shots[2]; p.RenderJobs != 1 || p.NotChargedAgain || p.EstimatedMicros == nil || *p.EstimatedMicros <= 0 {
		t.Errorf("the unheard Shot is planned as %+v", p)
	}
}
