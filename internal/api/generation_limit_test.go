package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
)

type regenerationJSON struct {
	Outcome         string `json:"outcome"`
	Step            string `json:"step"`
	RenderJobID     int64  `json:"renderJobId"`
	EstimatedMicros int64  `json:"estimatedMicros"`
}

type shotProductionJSON struct {
	ShotID             int64  `json:"shotId"`
	Step               string `json:"step"`
	Attempts           int    `json:"attempts"`
	Limit              int    `json:"limit"`
	AwaitingExtension  bool   `json:"awaitingExtension"`
	RegenerationMicros *int64 `json:"regenerationMicros"`
}

type notificationsJSON struct {
	Unread        int `json:"unread"`
	Notifications []struct {
		ID      int64  `json:"id"`
		Kind    string `json:"kind"`
		BrandID int64  `json:"brandId"`
		ShotID  int64  `json:"shotId"`
		Version int64  `json:"versionId"`
		Step    string `json:"step"`
		ReadAt  any    `json:"readAt"`
		// A Purge Deadline reminder points at a Video Version instead of a Shot.
		VideoVersionID int64  `json:"videoVersionId"`
		VideoVersion   int    `json:"videoVersion"`
		Stage          string `json:"stage"`
	} `json:"notifications"`
}

func (b *browser) regenerate(brandID, versionID, shotID int64, out *regenerationJSON) int {
	b.e.t.Helper()
	if out == nil {
		out = &regenerationJSON{}
	}
	*out = regenerationJSON{}
	return b.do("POST", fmt.Sprintf("%s/shots/%d/regenerations", storyboardPath(brandID, versionID), shotID), nil, out)
}

func (b *browser) extendLimit(brandID, shotID int64, step string, attempts int, out *regenerationJSON) int {
	b.e.t.Helper()
	if out == nil {
		out = &regenerationJSON{}
	}
	return b.do("POST", fmt.Sprintf("/api/v1/brands/%d/shots/%d/limit-extensions", brandID, shotID), map[string]any{"step": step, "attempts": attempts}, out)
}

func (b *browser) notifications() notificationsJSON {
	b.e.t.Helper()
	var n notificationsJSON
	if st := b.do("GET", "/api/v1/notifications", nil, &n); st != http.StatusOK {
		b.e.t.Fatalf("notifications: status %d, %s", st, b.body)
	}
	return n
}

// shotProduction reads what the Variant page shows of one Shot's Generation Limit.
func (f *productionFixture) shotProduction(versionID, shotID int64) shotProductionJSON {
	f.e.t.Helper()
	var v struct {
		Production struct {
			Shots []shotProductionJSON `json:"shots"`
		} `json:"production"`
	}
	if st := f.other.do("GET", storyboardPath(f.brandID, versionID), nil, &v); st != http.StatusOK {
		f.e.t.Fatalf("storyboard: status %d", st)
	}
	for _, s := range v.Production.Shots {
		if s.ShotID == shotID {
			return s
		}
	}
	f.e.t.Fatalf("no production entry for Shot %d: %s", shotID, f.other.body)
	return shotProductionJSON{}
}

func (f *productionFixture) takeIDs(shotID int64) []int64 {
	f.e.t.Helper()
	rows, err := f.e.pool.Query(f.e.t.Context(), `SELECT id FROM takes WHERE shot_id = $1 ORDER BY id`, shotID)
	if err != nil {
		f.e.t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			f.e.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestTheGenerationLimitStopsAShotCountingFailedAttemptsAndNotifiesTheEditor(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	reveal, demo := v.Shots[1].ID, v.Shots[2].ID
	f.act.Reject(fmt.Sprintf("shot-%d-image_to_video-2", reveal)) // the vendor refuses the first regeneration: it still counts
	f.lock(v)
	f.await(v.ID, 22)
	demoTakes, demoJobs := f.takeIDs(demo), f.e.count(`SELECT count(*) FROM render_jobs WHERE shot_id = $1`, demo)

	if s := f.shotProduction(v.ID, reveal); s.Step != "action" || s.Attempts != 1 || s.Limit != 2 || s.AwaitingExtension || s.RegenerationMicros == nil || *s.RegenerationMicros <= 0 {
		t.Fatalf("before any regeneration: %+v", s)
	}
	var r regenerationJSON
	if st := f.other.regenerate(f.brandID, v.ID, reveal, &r); st != http.StatusOK || r.Outcome != "started" || r.Step != "action" || r.RenderJobID == 0 || r.EstimatedMicros <= 0 {
		t.Fatalf("regenerate: status %d, %s", st, f.other.body)
	}
	p := f.await(v.ID, 23)
	if last := lastJob(p, reveal); last.Status != "failed" || last.Step != "image_to_video" {
		t.Fatalf("the refused attempt: %+v", last)
	}

	// Two attempts are made, one of them failed: the limit of 2 is reached, so nothing more is queued.
	for i := 0; i < 2; i++ { // asking again must not notify again
		if st := f.other.regenerate(f.brandID, v.ID, reveal, &r); st != http.StatusOK || r.Outcome != "awaiting_limit_extension" || r.RenderJobID != 0 {
			t.Fatalf("at the limit: status %d, %s", st, f.other.body)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE shot_id = $1`, reveal); n != 5 {
		t.Errorf("%d Render Jobs for the Shot, want 5 (2 stills, its voice, 2 videos)", n)
	}
	if s := f.shotProduction(v.ID, reveal); !s.AwaitingExtension || s.Attempts != 2 || s.Limit != 2 {
		t.Errorf("the stopped Shot: %+v", s)
	}
	if n := f.other.notifications(); n.Unread != 1 || len(n.Notifications) != 1 || n.Notifications[0].Kind != "generation_limit_reached" ||
		n.Notifications[0].ShotID != reveal || n.Notifications[0].Version != v.ID || n.Notifications[0].BrandID != f.brandID || n.Notifications[0].Step != "action" {
		t.Errorf("the Editor's notifications: %+v", n)
	}
	if n := f.manager.notifications(); n.Unread != 0 {
		t.Errorf("an Account Manager is told too: %+v", n)
	}
	// A notification is read only by the person it was made for.
	id := f.other.notifications().Notifications[0].ID
	if st := f.manager.do("POST", fmt.Sprintf("/api/v1/notifications/%d/read", id), nil, nil); st != http.StatusNotFound {
		t.Errorf("another person marks it read: status %d", st)
	}
	if st := f.other.do("POST", fmt.Sprintf("/api/v1/notifications/%d/read", id), nil, nil); st != http.StatusNoContent || f.other.notifications().Unread != 0 {
		t.Errorf("mark read: status %d", st)
	}
	// Nothing else moved.
	if !slices.Equal(f.takeIDs(demo), demoTakes) || f.e.count(`SELECT count(*) FROM render_jobs WHERE shot_id = $1`, demo) != demoJobs {
		t.Error("another Shot changed")
	}
}

func TestAnEditorExtendsTheLimitWithAnAuditedActionAndTheShotResumes(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	reveal := v.Shots[1].ID
	f.lock(v)
	f.await(v.ID, 22)
	var r regenerationJSON
	f.other.regenerate(f.brandID, v.ID, reveal, &r) // attempt 2
	f.await(v.ID, 23)
	if f.other.regenerate(f.brandID, v.ID, reveal, &r); r.Outcome != "awaiting_limit_extension" {
		t.Fatalf("expected the limit to stop the Shot: %s", f.other.body)
	}

	if st := f.other.extendLimit(f.brandID, reveal, "action", 1, nil); st != http.StatusOK {
		t.Fatalf("extend: status %d, %s", st, f.other.body)
	}
	p := f.await(v.ID, 24) // the extension resumes the Shot: the attempt that was waiting is queued
	if last := lastJob(p, reveal); last.Step != "image_to_video" || last.Status != "succeeded" || last.ID == 0 {
		t.Errorf("the resumed attempt: %+v", last)
	}
	if s := f.shotProduction(v.ID, reveal); s.AwaitingExtension || s.Limit != 3 || s.Attempts != 3 {
		t.Errorf("after the extension: %+v", s)
	}
	if a := f.e.auditActions(f.brandID, "shot.limit_extended"); len(a) != 1 {
		t.Errorf("the extension is audited once: %v", a)
	}
	if n := f.other.notifications(); n.Unread != 0 {
		t.Errorf("the notification is resolved: %+v", n)
	}

	for name, c := range map[string]struct {
		who      *browser
		step     string
		attempts int
		want     int
	}{
		"the Shot is not waiting":    {f.other, "action", 1, http.StatusConflict},
		"a Client Viewer":            {f.viewer, "action", 1, http.StatusForbidden},
		"an Account Manager":         {f.manager, "action", 1, http.StatusForbidden},
		"no attempts":                {f.other, "action", 0, http.StatusBadRequest},
		"more than the limit allows": {f.other, "action", 11, http.StatusBadRequest},
		"a step that has no limit":   {f.other, "voice", 1, http.StatusBadRequest},
	} {
		if st := c.who.extendLimit(f.brandID, reveal, c.step, c.attempts, nil); st != c.want {
			t.Errorf("%s: status %d, want %d, %s", name, st, c.want, c.who.body)
		}
	}
	if st := f.other.extendLimit(f.brandID, 999999, "action", 1, nil); st != http.StatusNotFound {
		t.Errorf("an unknown Shot: status %d", st)
	}
}

func TestSelectiveRegenerationAddsATakeToOneShotAndNeverBlocksOnCost(t *testing.T) {
	f := newProductionFixture(t, nil)
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), map[string]string{"demonstration": "real_footage"})[0]
	hook, reveal, demo := v.Shots[0].ID, v.Shots[1].ID, v.Shots[2].ID
	f.lock(v)
	f.await(v.ID, 18)
	all := map[int64][]int64{}
	for _, sh := range v.Shots {
		all[sh.ID] = f.takeIDs(sh.ID)
	}
	est := f.shotProduction(v.ID, reveal).RegenerationMicros // shown as information before anything is asked

	var r regenerationJSON
	if st := f.other.regenerate(f.brandID, v.ID, reveal, &r); st != http.StatusOK || r.Outcome != "started" || est == nil || r.EstimatedMicros != *est {
		t.Fatalf("regenerate: status %d, %s (shown estimate %v)", st, f.other.body, est)
	}
	f.await(v.ID, 19)
	if got := f.takeIDs(reveal); len(got) != len(all[reveal])+1 || !slices.Equal(got[:len(all[reveal])], all[reveal]) {
		t.Errorf("the Shot's Takes: %v, before %v", got, all[reveal])
	}
	for _, sh := range v.Shots {
		if sh.ID != reveal && !slices.Equal(f.takeIDs(sh.ID), all[sh.ID]) {
			t.Errorf("Shot %s changed its Takes", sh.Role)
		}
	}
	// A Talking Shot already has its two talking candidates, so the limit stops it; one more attempt makes a third from the same audio.
	// A Real Footage Shot is replaced by importing a clip.
	if st := f.other.regenerate(f.brandID, v.ID, hook, &r); st != http.StatusOK || r.Outcome != "awaiting_limit_extension" || r.Step != "talking" {
		t.Errorf("the hook: status %d, %s", st, f.other.body)
	}
	hookTakes := f.takeIDs(hook)
	if st := f.other.extendLimit(f.brandID, hook, "talking", 1, nil); st != http.StatusOK {
		t.Fatalf("extend the hook: status %d, %s", st, f.other.body)
	}
	f.await(v.ID, 20)
	if got := f.takeIDs(hook); len(got) != len(hookTakes)+1 {
		t.Errorf("the hook's Takes: %v, before %v", got, hookTakes)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs WHERE shot_id = $1 AND step = 'talking_video' AND operation_id = $2`, hook, fmt.Sprintf("shot-%d-talking-3", hook)); n != 1 {
		t.Errorf("%d third talking jobs", n)
	}
	for who, c := range map[string]struct {
		b    *browser
		shot int64
		want int
	}{
		"a Real Footage Shot": {f.other, demo, http.StatusConflict},
		"a Client Viewer":     {f.viewer, reveal, http.StatusForbidden},
		"an unknown Shot":     {f.other, 999999, http.StatusNotFound},
	} {
		if st := c.b.regenerate(f.brandID, v.ID, c.shot, nil); st != c.want {
			t.Errorf("%s: status %d, want %d, %s", who, st, c.want, c.b.body)
		}
	}
}

func TestRegenerationWaitsForTheAttemptInFlight(t *testing.T) {
	f := newIdleProductionFixture(t, nil) // the jobs stay queued
	v := f.shotsForProduction(f.ad(f.other, "Pesan", 1), nil)[0]
	f.lock(v)
	if st := f.other.regenerate(f.brandID, v.ID, v.Shots[0].ID, nil); st != http.StatusConflict {
		t.Errorf("status %d, want 409 while a still is queued: %s", st, f.other.body)
	}
	if n := f.e.count(`SELECT count(*) FROM render_jobs`); n != 15 {
		t.Errorf("%d jobs", n)
	}
}

// lastJob is the newest Render Job of a Shot in a production view (the view lists jobs by Shot, then by creation).
func lastJob(p productionView, shotID int64) renderJobJSON {
	var last renderJobJSON
	for _, j := range p.Production.RenderJobs {
		if j.ShotID == shotID {
			last = j
		}
	}
	return last
}
