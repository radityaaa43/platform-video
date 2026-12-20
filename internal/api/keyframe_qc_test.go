package api_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/radityaaa43/platform-video/internal/provider"
)

// Ticket #186: keyframe stills are Takes and go through Take QC; a Shot's action job or talking candidates start from its
// first keyframe that passes, never from an unreviewed or failed still (Production SOP V2 Step 08).

// animated counts the Render Jobs that animate a still of the Shot, in total and from the given keyframe Take.
func (f *productionFixture) animated(shotID, fromTakeID int64) (all, from int) {
	f.e.t.Helper()
	q := `SELECT count(*) FROM render_jobs WHERE shot_id = $1 AND step IN ('image_to_video', 'motion_transfer', 'talking_video')`
	return f.e.count(q, shotID), f.e.count(q+` AND (input->>'keyframe_take_id')::bigint = $2`, shotID, fromTakeID)
}

func TestAShotIsAnimatedOnlyFromItsFirstKeyframeThatPassesTakeQC(t *testing.T) {
	f := newProductionFixture(t, nil)
	f.holdKeyframes = true
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v)
	// The stills and the locked audio are made; nothing is animated from a still nobody reviewed.
	p := f.await(v.ID, 12)
	if got := countSteps(p.Production.RenderJobs); got["keyframe"] != 10 || got["voice"] != 2 || len(got) != 2 {
		t.Fatalf("steps before any keyframe passed: %v", got)
	}

	// The stills wait in the QC queue like any Take, judged on the critical aspects without lip-sync.
	reviewer := f.e.joined(f.admin, f.brandID, "qc@mitra.test", "qc_reviewer")
	queue, st := reviewer.qcQueue()
	if st != http.StatusOK || len(queue) != 10 {
		t.Fatalf("queue: status %d, %d Takes, %s", st, len(queue), reviewer.body)
	}
	stills := map[int64][]qcQueueItemJSON{} // by Shot, oldest first
	for _, q := range queue {
		if q.Kind != "image" || q.Talking || !q.CanReview {
			t.Errorf("queued still %+v", q)
		}
		stills[q.ShotID] = append(stills[q.ShotID], q)
	}
	var actions, talkers []int64
	for _, s := range v.Shots {
		if len(stills[s.ID]) != 2 || stills[s.ID][0].TakeNumber != 1 || stills[s.ID][1].TakeNumber != 2 {
			t.Fatalf("Shot %d has stills %+v, want 2 numbered from 1", s.ID, stills[s.ID])
		}
		if s.Role == "hook" || s.Role == "cta" {
			talkers = append(talkers, s.ID)
		} else {
			actions = append(actions, s.ID)
		}
	}
	review := func(q qcQueueItemJSON, aspects map[string]string, want string) {
		t.Helper()
		if got, st := reviewer.reviewTake(f.brandID, q.ID, aspects); st != http.StatusCreated || got.Result != want || got.Kind != "human" {
			t.Fatalf("review of still %d: status %d, %+v, %s", q.ID, st, got, reviewer.body)
		}
	}
	failContact := passAll()
	failContact["contact"] = "FAIL"

	// A failed still starts nothing; the next still to pass is the one animated.
	a := stills[actions[0]]
	review(a[0], failContact, "FAIL")
	if all, _ := f.animated(actions[0], 0); all != 0 {
		t.Errorf("%d animation jobs after the only reviewed still failed", all)
	}
	review(a[1], passAll(), "PASS")
	if all, from := f.animated(actions[0], a[1].ID); all != 1 || from != 1 {
		t.Errorf("after a PASS: %d animation jobs, %d from the passed still", all, from)
	}

	// The first still to pass is animated; a later PASS does not start a second action job.
	b := stills[actions[1]]
	review(b[0], passAll(), "PASS")
	review(b[1], passAll(), "PASS")
	if all, from := f.animated(actions[1], b[0].ID); all != 1 || from != 1 {
		t.Errorf("after two PASSes: %d animation jobs, %d from the first", all, from)
	}

	// A Talking Shot's candidates start from its passed still and its locked audio.
	h := stills[talkers[0]]
	review(h[1], passAll(), "PASS")
	if all, from := f.animated(talkers[0], h[1].ID); all != 2 || from != 2 {
		t.Errorf("talking: %d jobs, %d from the passed still, want 2 candidates from it", all, from)
	}

	// Nothing else moved: the Shots whose stills nobody reviewed have no animation job.
	for _, s := range []int64{actions[2], talkers[1]} {
		if all, _ := f.animated(s, 0); all != 0 {
			t.Errorf("Shot %d: %d animation jobs without a passed still", s, all)
		}
	}
	// A still is not a clip: it cannot become a Selected Take.
	if st := f.other.selectTake(f.brandID, v.ID, actions[0], a[1].ID); st != http.StatusNotFound {
		t.Errorf("selecting a still: status %d, want 404", st)
	}
	f.await(v.ID, 16)
}

func TestAutomatedQCDecidesKeyframesAndProductionContinuesWithoutAnyPerson(t *testing.T) {
	f := newAutoFixture(t, true)
	f.fill(1, nil)
	var shot int64
	for _, s := range f.vs[0].Shots {
		if s.Role != "hook" && s.Role != "cta" {
			shot = s.ID
			break
		}
	}
	stillOf := func(n int) string { return fmt.Sprintf("shot-%d-keyframe-%d", shot, n) }
	// Automated QC fails the Shot's first still.
	f.fake.Failing = func(r provider.QCRequest) []string {
		if r.Subject == provider.QCTake && f.e.count(`SELECT count(*) FROM takes t JOIN render_jobs j ON j.id = t.render_job_id
			WHERE t.id = $1 AND j.operation_id = $2`, r.ID, stillOf(1)) == 1 {
			return []string{"identity"}
		}
		return nil
	}
	f.lockAll()
	f.waitFor("a PASS on the Video Version", func() bool { return f.final("automated", "PASS") == 1 })

	if n := f.e.count(`SELECT count(*) FROM takes t JOIN take_reviews r ON r.take_id = t.id
		WHERE t.brand_id = $1 AND t.kind = 'image' AND r.kind = 'automated' AND r.reviewer_id IS NULL`, f.brandID); n != 10 {
		t.Errorf("%d stills decided by Automated QC, want all 10", n)
	}
	second := int64(f.e.count(`SELECT t.id FROM takes t JOIN render_jobs j ON j.id = t.render_job_id WHERE j.operation_id = $1`, stillOf(2)))
	if all, from := f.animated(shot, second); all != 1 || from != 1 {
		t.Errorf("the Shot whose first still failed: %d animation jobs, %d from its second still", all, from)
	}
}
