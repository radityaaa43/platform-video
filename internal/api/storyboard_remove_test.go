package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func (b *browser) removeShot(brandID, versionID, shotID int64) int {
	b.e.t.Helper()
	return b.do("DELETE", fmt.Sprintf("%s/shots/%d", storyboardPath(brandID, versionID), shotID), nil, nil)
}

func TestRemovingAShotClosesTheGapInThisDraftAlone(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.versions(f.other, f.ad(f.other, "Pesan", 2))
	a, b := vs[0], vs[1]
	shared := a.Shots[2]

	if st := f.other.removeShot(f.brandID, a.ID, shared.ID); st != http.StatusNoContent {
		t.Fatalf("remove: status %d, %s", st, f.other.body)
	}
	after, _ := f.other.storyboard(f.brandID, a.ID)
	if want := []string{"hook", "product_reveal", "result_detail", "cta"}; !slices.Equal(after.roles(), want) || after.TotalSeconds != 14 {
		t.Errorf("the draft lists %v, %d seconds; want %v, 14", after.roles(), after.TotalSeconds, want)
	}
	for i, s := range after.Shots {
		if s.Position != i+1 {
			t.Errorf("Shot %d sits at position %d", i+1, s.Position)
		}
	}
	other, _ := f.other.storyboard(f.brandID, b.ID)
	if !slices.Equal(other.shotIDs(), b.shotIDs()) || other.Shots[2].UsedBy != 1 {
		t.Errorf("the other Variant: %v, want %v with the Shot used by it alone", other.shotIDs(), b.shotIDs())
	}

	// What was based on the old list is stale; the draft goes on from the new one.
	if _, st := f.manager.reorderFrom(f.brandID, a.ID, a.OrderVersion, a.shotIDs()); st != http.StatusConflict || !strings.Contains(f.manager.body, `"storyboard_changed"`) {
		t.Errorf("order from before the removal: status %d, %s", st, f.manager.body)
	}
	if _, st := f.manager.reorder(f.brandID, a.ID, after.shotIDs()); st != http.StatusOK {
		t.Errorf("order of the remaining Shots: status %d, %s", st, f.manager.body)
	}
	if _, st := f.other.duplicateShot(f.brandID, a.ID, after.Shots[3].ID); st != http.StatusCreated {
		t.Errorf("duplicate after the removal: status %d, %s", st, f.other.body)
	}
	if st := f.other.removeShot(f.brandID, a.ID, shared.ID); st != http.StatusNotFound {
		t.Errorf("remove it again: status %d, want 404", st)
	}
	if got := f.e.auditActions(f.brandID, "shot."); !slices.Equal(got, []string{"shot.removed", "shot.duplicated"}) {
		t.Errorf("audit actions %v", got)
	}
}

func TestTheLastShotOfADraftIsNotRemoved(t *testing.T) {
	f := newStoryboardFixture(t)
	v := f.versions(f.other, f.ad(f.other, "Pesan", 1))[0]
	for _, s := range v.Shots[1:] {
		if st := f.other.removeShot(f.brandID, v.ID, s.ID); st != http.StatusNoContent {
			t.Fatalf("remove %s: status %d, %s", s.Role, st, f.other.body)
		}
	}
	if st := f.other.removeShot(f.brandID, v.ID, v.Shots[0].ID); st != http.StatusConflict || !strings.Contains(f.other.body, `"last_shot"`) {
		t.Errorf("remove the last Shot: status %d, %s", st, f.other.body)
	}
	if after, _ := f.other.storyboard(f.brandID, v.ID); !slices.Equal(after.shotIDs(), v.shotIDs()[:1]) {
		t.Errorf("the draft lists %v", after.shotIDs())
	}
}

// inTurn holds the version's row, lets first and then second queue for it, and releases it: both requests are under way at the
// same time and first gets the row first.
func (f *storyboardFixture) inTurn(versionID int64, first, second func() int) (int, int) {
	t := f.e.t
	t.Helper()
	tx, err := f.e.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	if _, err := tx.Exec(t.Context(), `SELECT 1 FROM storyboard_versions WHERE id = $1 FOR UPDATE`, versionID); err != nil {
		t.Fatal(err)
	}
	var out [2]chan int
	for i, request := range []func() int{first, second} {
		out[i] = make(chan int, 1)
		go func() { out[i] <- request() }()
		for deadline := time.Now().Add(10 * time.Second); f.e.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) != i+1; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("request %d never waited for the version", i+1)
			}
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return <-out[0], <-out[1]
}

func TestALockAndARemovalAtTheSameTimeNeverChangeALockedVersion(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))
	lock := func(v versionJSON) func() int {
		return func() int { return statusOf(f.manager.lockStoryboard(f.brandID, v.ID)) }
	}
	remove := func(v versionJSON) func() int {
		return func() int { return f.other.removeShot(f.brandID, v.ID, v.Shots[0].ID) }
	}

	// The lock comes first: the removal, already under way, is refused.
	if locked, removed := f.inTurn(vs[0].ID, lock(vs[0]), remove(vs[0])); locked != http.StatusOK || removed != http.StatusConflict || !strings.Contains(f.other.body, `"version_locked"`) {
		t.Errorf("lock then removal: %d and %d, %s", locked, removed, f.other.body)
	}
	if after, _ := f.other.storyboard(f.brandID, vs[0].ID); after.LockedAt == nil || !slices.Equal(after.shotIDs(), vs[0].shotIDs()) {
		t.Errorf("the locked version lists %v, want %v", after.shotIDs(), vs[0].shotIDs())
	}
	// The removal comes first: the lock judges the draft without the Shot, now 6 of 30 seconds short.
	if removed, locked := f.inTurn(vs[1].ID, remove(vs[1]), lock(vs[1])); removed != http.StatusNoContent || locked != http.StatusConflict || !slices.Equal(f.manager.refusal().checks(), []string{"timeline"}) {
		t.Errorf("removal then lock: %d and %d, %s", removed, locked, f.manager.body)
	}
}

func TestTwoRemovalsAtTheSameTimeLeaveOneShot(t *testing.T) {
	f := newStoryboardFixture(t)
	v := f.versions(f.other, f.ad(f.other, "Pesan", 1))[0]
	for _, s := range v.Shots[2:] {
		f.other.removeShot(f.brandID, v.ID, s.ID)
	}
	first, second := f.inTurn(v.ID,
		func() int { return f.other.removeShot(f.brandID, v.ID, v.Shots[0].ID) },
		func() int { return f.manager.removeShot(f.brandID, v.ID, v.Shots[1].ID) })
	if first != http.StatusNoContent || second != http.StatusConflict || !strings.Contains(f.manager.body, `"last_shot"`) {
		t.Errorf("statuses %d and %d, %s", first, second, f.manager.body)
	}
	if after, _ := f.other.storyboard(f.brandID, v.ID); !slices.Equal(after.shotIDs(), v.shotIDs()[1:2]) || after.Shots[0].Position != 1 {
		t.Errorf("the draft lists %+v", after.Shots)
	}
}

// The draft of Variant 2 lists Shots that Variant 1's lock put into production. Taking them off the draft touches nothing of Variant 1.
func TestAShotALockedVersionUsesKeepsItsProductionTakesCostsAndSelectedTake(t *testing.T) {
	f := newIdleProductionFixture(t, nil)
	f.adminOpensCampaigns()
	vs := f.shotsForProduction(f.ad(f.other, "Pesan", 2), nil)
	locked, draft := vs[0], vs[1]
	f.lock(locked)

	// Its Render Jobs are still queued: they run on for the locked version, all 22 of them.
	if st := f.other.removeShot(f.brandID, draft.ID, draft.Shots[1].ID); st != http.StatusNoContent {
		t.Fatalf("remove a Shot with queued jobs: status %d, %s", st, f.other.body)
	}
	f.work()
	p := f.await(locked.ID, 22)

	shot := draft.Shots[2].ID
	i := slices.IndexFunc(p.Production.Takes, func(tk takeJSON) bool { return tk.ShotID == shot && tk.Kind == "video" })
	take := p.Production.Takes[i].ID
	if _, st := f.keyframeQC.reviewTake(f.brandID, take, passAll()); st != http.StatusCreated {
		t.Fatalf("review: status %d, %s", st, f.keyframeQC.body)
	}
	if st := f.other.selectTake(f.brandID, locked.ID, shot, take); st != http.StatusOK {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	production := func() (out struct {
		Production map[string]any `json:"production"`
	}) {
		f.other.storyboard(f.brandID, locked.ID)
		if err := json.Unmarshal([]byte(f.other.body), &out); err != nil || !strings.Contains(f.other.body, `"selected":true`) {
			t.Fatalf("no Selected Take in %s (%v)", f.other.body, err)
		}
		return out
	}
	costs := func() (out struct {
		Ads []struct {
			Cost     *sharedTotalsJSON `json:"cost"`
			Variants []struct {
				Cost *totalsJSON `json:"cost"`
			} `json:"variants"`
		} `json:"ads"`
	}) {
		if st := f.admin.do("GET", adsPath(f.brandID, f.campaignID), nil, &out); st != http.StatusOK || out.Ads[0].Cost.SharedShots.ActualMicros == 0 {
			t.Fatalf("costs: status %d, %s", st, f.admin.body)
		}
		return out
	}
	wasProduced, wasCharged := production(), costs()
	if st := f.other.removeShot(f.brandID, draft.ID, shot); st != http.StatusNoContent {
		t.Fatalf("remove a produced Shot: status %d, %s", st, f.other.body)
	}
	if now := production(); !reflect.DeepEqual(now, wasProduced) {
		t.Errorf("the locked version's production changed:\n%+v\nwas\n%+v", now, wasProduced)
	}
	if now := costs(); !reflect.DeepEqual(now, wasCharged) {
		t.Errorf("a cost total changed: %s", f.admin.body)
	}
	if now, _ := f.other.storyboard(f.brandID, locked.ID); !slices.Equal(now.shotIDs(), locked.shotIDs()) {
		t.Errorf("the locked version lists %v, want %v", now.shotIDs(), locked.shotIDs())
	}
}
