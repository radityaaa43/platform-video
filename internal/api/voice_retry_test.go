package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/provider"
)

// A failed voice job is retried by regenerating the Shot: a new voice job with its estimate, outside every Generation
// Limit, and never while another one may still succeed.
func TestRegeneratingAShotWhoseVoiceJobFailedBuysTheSpeechAgain(t *testing.T) {
	f := newIdleProductionFixture(t, nil)
	f.voice.Mode = provider.FakeReject
	f.work()
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	hook, reveal, cta := v.Shots[0].ID, v.Shots[1].ID, v.Shots[4].ID
	f.lock(v)
	f.await(v.ID, 18) // 10 stills, 5 refused voice jobs, 3 actions: no audio, so no talking job
	f.voice.Mode = provider.FakeOK

	shown := f.shotProduction(v.ID, hook)
	if shown.Step != "voice" || shown.Attempts != 1 || shown.RegenerationMicros == nil || *shown.RegenerationMicros <= 0 {
		t.Fatalf("the hook before the retry: %+v", shown)
	}
	var r regenerationJSON
	if st := f.other.regenerate(f.brandID, v.ID, hook, &r); st != http.StatusOK || r.Outcome != "started" || r.Step != "voice" || r.EstimatedMicros != *shown.RegenerationMicros {
		t.Fatalf("retry: status %d, %s (shown %d)", st, f.other.body, *shown.RegenerationMicros)
	}
	f.await(v.ID, 21) // the new voice job, then the two talking candidates
	if s := f.shotProduction(v.ID, hook); s.Step != "talking" || s.Attempts != 2 || s.Limit != 2 {
		t.Errorf("the voice attempts counted against the talking limit: %+v", s)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs j JOIN cost_entries c ON c.render_job_id = j.id WHERE j.operation_id = $1`, fmt.Sprintf("shot-%d-voice-2", hook)); n != 1 {
		t.Errorf("%d Cost Entries for the second voice job", n)
	}

	// Uncertain, then running: the speech may still arrive, so a second retry is refused and nothing is bought.
	// Two people pressing at once make one job.
	f.voice.Mode = provider.FakeAmbiguous
	for _, shot := range []int64{cta, reveal} { // a Talking and a voice-over Shot
		var wg sync.WaitGroup
		got := make([]int, 2)
		for i, b := range []*browser{f.other, f.manager} {
			wg.Go(func() { got[i] = b.regenerate(f.brandID, v.ID, shot, nil) })
		}
		wg.Wait()
		if slices.Sort(got); !slices.Equal(got, []int{http.StatusOK, http.StatusConflict}) {
			t.Errorf("two retries at once: %v", got)
		}
	}
	deadline := time.Now().Add(20 * time.Second)
	for f.e.count(`SELECT count(*) FROM render_jobs WHERE step = 'voice' AND status = 'needs_reconciliation'`) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("the voice jobs never waited for reconciliation")
		}
		time.Sleep(20 * time.Millisecond)
	}
	jobs, costs := f.e.count(`SELECT count(*) FROM render_jobs`), f.e.count(`SELECT count(*) FROM cost_entries`)
	for _, status := range []string{"needs_reconciliation", "processing"} {
		f.e.exec(`UPDATE render_jobs SET status = $1 WHERE step = 'voice' AND status IN ('needs_reconciliation', 'processing')`, status)
		for _, shot := range []int64{cta, reveal} {
			if st := f.other.regenerate(f.brandID, v.ID, shot, nil); st != http.StatusConflict {
				t.Errorf("%s voice job: status %d, %s", status, st, f.other.body)
			}
		}
	}
	if j, c := f.e.count(`SELECT count(*) FROM render_jobs`), f.e.count(`SELECT count(*) FROM cost_entries`); j != jobs || c != costs {
		t.Errorf("a refused retry created %d jobs and %d Cost Entries", j-jobs, c-costs)
	}
}
