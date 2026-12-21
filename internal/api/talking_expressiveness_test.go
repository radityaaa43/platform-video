package api_test

import (
	"fmt"
	"net/http"
	"testing"
)

// The SOP's Step 10 motion prompt, word for word.
const step10MotionPrompt = "Natural handheld smartphone UGC framing, relaxed eye contact, subtle head movement, natural blinking and " +
	"conversational expression. Preserve identity, hairstyle, wardrobe, background and skin texture. Avoid exaggerated " +
	"gestures and artificial facial smoothing."

// Ticket #190: a talking Render Job asks HeyGen Avatar IV for the SOP's Expressive setting (`expressiveness: high`) with
// the Step 10 motion prompt and records both in its input; Regenerate may ask for the calmer `low` (the SOP's Stable).
func TestTalkingShotsAreExpressiveAndRegenerateMayAskForTheCalmerSetting(t *testing.T) {
	f := newProductionFixture(t, nil)
	cur, st := f.manager.mandate(f.brandID)
	if st != http.StatusOK {
		t.Fatalf("mandate: status %d", st)
	}
	m := defaultMandate(cur.Version.Version)
	m.GenerationLimit.TalkingTakes = 3 // room for one regeneration after the two talking candidates
	if _, st := f.manager.putMandate(f.brandID, m); st != http.StatusOK {
		t.Fatalf("change mandate: status %d, %s", st, f.manager.body)
	}
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), map[string]string{"demonstration": "real_footage"})[0]
	hook := v.Shots[0].ID
	f.lock(v)
	f.await(v.ID, 18)

	sent := func(n int, want string) {
		t.Helper()
		op := fmt.Sprintf("shot-%d-talking-%d", hook, n)
		if c := f.e.count(`SELECT count(*) FROM render_jobs WHERE operation_id = $1 AND input->>'expressiveness' = $2 AND input->>'motion_prompt' = $3`,
			op, want, step10MotionPrompt); c != 1 {
			t.Errorf("%s: the Render Job input does not record expressiveness %q and the Step 10 motion prompt", op, want)
		}
		if got := f.talking.Sent(op); got.Expressiveness != want || got.MotionPrompt != step10MotionPrompt {
			t.Errorf("%s: the Provider got expressiveness %q, motion prompt %q", op, got.Expressiveness, got.MotionPrompt)
		}
	}
	sent(1, "high")
	sent(2, "high")

	var r regenerationJSON
	for _, bad := range []string{"medium", "stable"} {
		if st := f.other.do("POST", fmt.Sprintf("%s/shots/%d/regenerations", storyboardPath(f.brandID, v.ID), hook), map[string]any{"expressiveness": bad}, &r); st != http.StatusBadRequest {
			t.Errorf("expressiveness %q: status %d, want 400", bad, st)
		}
	}
	if st := f.other.do("POST", fmt.Sprintf("%s/shots/%d/regenerations", storyboardPath(f.brandID, v.ID), hook), map[string]any{"expressiveness": "low"}, &r); st != http.StatusOK || r.Outcome != "started" || r.Step != "talking" {
		t.Fatalf("regenerate calmer: status %d, %s", st, f.other.body)
	}
	f.await(v.ID, 19)
	sent(3, "low")

	// At the limit the Shot waits for an extension, which carries the calmer setting into the attempt it resumes.
	if st := f.other.regenerate(f.brandID, v.ID, hook, &r); st != http.StatusOK || r.Outcome != "awaiting_limit_extension" {
		t.Fatalf("regenerate at the limit: status %d, %s", st, f.other.body)
	}
	if st := f.other.do("POST", fmt.Sprintf("/api/v1/brands/%d/shots/%d/limit-extensions", f.brandID, hook),
		map[string]any{"step": "talking", "attempts": 1, "expressiveness": "low"}, &r); st != http.StatusOK {
		t.Fatalf("extend calmer: status %d, %s", st, f.other.body)
	}
	f.await(v.ID, 20)
	sent(4, "low")
}
