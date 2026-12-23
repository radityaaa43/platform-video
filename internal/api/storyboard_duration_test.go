package api_test

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// retarget changes the Campaign's target duration.
func (f *storyboardFixture) retarget(seconds int) {
	f.e.t.Helper()
	body := f.body("Kampanye")
	body["targetDurationSeconds"] = seconds
	if _, st := f.manager.editCampaign(f.brandID, f.campaignID, body); st != http.StatusOK {
		f.e.t.Fatalf("retarget: status %d, %s", st, f.manager.body)
	}
}

func TestSpreadBringsADraftToTheTargetAndKeepsTheRestOfEachShot(t *testing.T) {
	f := newStoryboardFixture(t)
	v := f.versions(f.other, f.ad(f.other, "Pesan", 1))[0]
	asset := v.Options.SKUs[0].Assets[0].ID
	body := shotBody(f.skuID, asset)
	body["durationSeconds"], body["productionRoute"], body["productState"] = 4, "hybrid", "open"
	body["sourceAssetIds"], body["claimIds"] = []int64{asset}, []int64{f.claim("Kulit terasa lembap 24 jam", wholeBrand)}
	if _, st := f.other.editShot(f.brandID, v.ID, v.Shots[1].ID, body); st != http.StatusOK {
		t.Fatalf("edit: status %d, %s", st, f.other.body)
	}
	before, _ := f.other.storyboard(f.brandID, v.ID)

	got, st := f.other.spread(f.brandID, v.ID) // 3, 4, 6, 4, 3 against 30
	if st != http.StatusOK || got.TotalSeconds != 30 || !slices.Equal(got.seconds(), []int{5, 6, 8, 6, 5}) {
		t.Fatalf("spread: status %d, %v, %s", st, got.seconds(), f.other.body)
	}
	if !slices.Equal(got.shotIDs(), v.shotIDs()) {
		t.Errorf("Shots replaced: %v, want %v", got.shotIDs(), v.shotIDs())
	}
	was, now := before.Shots[1], got.Shots[1]
	if now.Action != was.Action || now.Dialogue != was.Dialogue || now.ProductionRoute != "hybrid" || !now.RouteChosen || now.ProductState == nil || *now.ProductState != "open" ||
		len(now.SourceAssets) != 1 || len(now.Claims) != 1 || now.SKUAsset == nil {
		t.Errorf("the spread changed more than the duration:\n%+v\n%+v", was, now)
	}

	// Shortening works the same way, and a draft on target is left alone.
	f.retarget(13)
	if got, _ = f.other.spread(f.brandID, v.ID); got.TotalSeconds != 13 {
		t.Errorf("shortened to %v", got.seconds())
	}
	writes := len(f.e.auditActions(f.brandID, "shot."))
	if again, st := f.other.spread(f.brandID, v.ID); st != http.StatusOK || !slices.Equal(again.seconds(), got.seconds()) || len(f.e.auditActions(f.brandID, "shot.")) != writes {
		t.Errorf("a draft on target was changed: status %d, %v", st, again.seconds())
	}
}

// Shots other Variants list too are left alone while this Variant's own can take the difference, so bringing one Variant
// to the target never moves another off it.
func TestSpreadLeavesTheOtherVariantsTotalAlone(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.versions(f.other, f.ad(f.other, "Pesan", 2))
	if got, st := f.other.spread(f.brandID, vs[0].ID); st != http.StatusOK || !slices.Equal(got.seconds(), []int{8, 4, 6, 4, 8}) {
		t.Fatalf("first Variant: status %d, %v", st, got.seconds())
	}
	if second, _ := f.other.storyboard(f.brandID, vs[1].ID); second.TotalSeconds != 20 {
		t.Errorf("the second Variant moved to %d", second.TotalSeconds)
	}
	if got, _ := f.other.spread(f.brandID, vs[1].ID); got.TotalSeconds != 30 {
		t.Errorf("second Variant: %v", got.seconds())
	}
	if first, _ := f.other.storyboard(f.brandID, vs[0].ID); first.TotalSeconds != 30 {
		t.Errorf("the first Variant moved to %d", first.TotalSeconds)
	}
}

func TestADurationChangeToAUsedShotForksItFromTheTimelineAndFromASpread(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.lockable(f.ad(f.other, "Pesan", 2))
	locked, draft := vs[0], vs[1]
	if _, st := f.other.lockStoryboard(f.brandID, locked.ID); st != http.StatusOK {
		t.Fatalf("lock: status %d", st)
	}
	used := draft.Shots[1]
	body := shotBody(f.skuID, draft.Options.SKUs[0].Assets[0].ID)
	body["durationSeconds"], body["action"], body["dialogue"] = 7, used.Action, used.Dialogue // the seconds are all that differ
	fork, st := f.other.editShot(f.brandID, draft.ID, used.ID, body)
	if st != http.StatusCreated || fork.ParentShotID == nil || *fork.ParentShotID != used.ID || fork.DurationSeconds != 7 {
		t.Fatalf("timeline edit: status %d, %+v", st, fork)
	}

	// 31 seconds down to 10: the hook, the CTA and the fork reach 1 second each, so the two used Shots must give too.
	f.retarget(10)
	before, _ := f.other.storyboard(f.brandID, draft.ID)
	got, st := f.other.spread(f.brandID, draft.ID)
	if st != http.StatusOK || got.TotalSeconds != 10 {
		t.Fatalf("spread: status %d, %v, %s", st, got.seconds(), f.other.body)
	}
	for i, forked := range []bool{false, false, true, true, false} {
		was := draft.Shots[i].ID
		if i == 1 {
			was = fork.ID
		}
		if s := got.Shots[i]; forked != (s.ID != was) || forked && (s.ParentShotID == nil || *s.ParentShotID != was) {
			t.Errorf("shot %d: id %d, parent %v, was %d, want a fork: %v", i+1, s.ID, s.ParentShotID, was, forked)
		}
		if b, s := before.Shots[i], got.Shots[i]; s.ID == b.ID && s.Version == b.Version {
			t.Errorf("shot %d went from %d to %d seconds and kept version %d", i+1, b.DurationSeconds, s.DurationSeconds, s.Version)
		}
	}
	if got.OrderVersion == before.OrderVersion {
		t.Error("the forks left the order version as it was")
	}
	if now, _ := f.other.storyboard(f.brandID, locked.ID); !slices.Equal(now.shotIDs(), locked.shotIDs()) || !slices.Equal(now.seconds(), locked.seconds()) {
		t.Errorf("the locked version moved: %v %v", now.shotIDs(), now.seconds())
	}
}

func TestSpreadRefusesATargetTheShotsCannotReachAndChangesNothing(t *testing.T) {
	f := newStoryboardFixture(t)
	v := f.versions(f.other, f.ad(f.other, "Pesan", 1))[0]
	f.other.duplicateShot(f.brandID, v.ID, v.Shots[2].ID)
	f.retarget(5) // six Shots last 6 seconds at the least
	if _, st := f.other.spread(f.brandID, v.ID); st != http.StatusConflict || !strings.Contains(f.other.body, "duration_unreachable") {
		t.Fatalf("status %d, %s", st, f.other.body)
	}
	if now, _ := f.other.storyboard(f.brandID, v.ID); !slices.Equal(now.seconds(), []int{3, 4, 6, 6, 4, 3}) {
		t.Errorf("a refused spread changed the draft: %v", now.seconds())
	}
}

// Two people have the same draft open; what one changes, the other's timeline must not overwrite.
func TestAStaleTimelineEditOrSpreadIsRefusedAndChangesNothing(t *testing.T) {
	f := newStoryboardFixture(t)
	vs := f.versions(f.other, f.ad(f.other, "Pesan", 2))
	draft, twin := vs[0].ID, vs[1].ID
	seconds := func(n int, base int) map[string]any {
		body := shotBody(f.skuID, 0)
		body["durationSeconds"], body["baseVersion"] = n, base
		return body
	}
	refused := func(name string, write func() int) {
		t.Helper()
		before, _ := f.other.storyboard(f.brandID, draft)
		if st := write(); st != http.StatusConflict || !strings.Contains(f.other.body, `"storyboard_changed"`) {
			t.Errorf("%s: status %d, %s", name, st, f.other.body)
		}
		if after, _ := f.other.storyboard(f.brandID, draft); !reflect.DeepEqual(after.Shots, before.Shots) || after.OrderVersion != before.OrderVersion {
			t.Errorf("%s changed the draft: %v, was %v", name, after.seconds(), before.seconds())
		}
	}
	manager := func(what string, st int) {
		t.Helper()
		if st >= 300 {
			t.Fatalf("%s: status %d, %s", what, st, f.manager.body)
		}
	}

	seen, _ := f.other.storyboard(f.brandID, draft)
	shared := seen.Shots[2]
	manager("edit through the other Variant", statusOf(f.manager.editShot(f.brandID, twin, shared.ID, seconds(9, shared.Version))))
	refused("a timeline edit of the Shot", func() int { return statusOf(f.other.editShot(f.brandID, draft, shared.ID, seconds(5, shared.Version))) })
	refused("a spread after a changed duration", func() int { return statusOf(f.other.spreadFrom(f.brandID, draft, seen.Shots)) })

	seen, _ = f.other.storyboard(f.brandID, draft)
	manager("reorder", statusOf(f.manager.reorder(f.brandID, draft, []int64{seen.Shots[1].ID, seen.Shots[0].ID, seen.Shots[2].ID, seen.Shots[3].ID, seen.Shots[4].ID})))
	refused("a spread after a reorder", func() int { return statusOf(f.other.spreadFrom(f.brandID, draft, seen.Shots)) })

	seen, _ = f.other.storyboard(f.brandID, draft)
	manager("duplicate", statusOf(f.manager.duplicateShot(f.brandID, draft, seen.Shots[0].ID)))
	refused("a spread after a duplicate", func() int { return statusOf(f.other.spreadFrom(f.brandID, draft, seen.Shots)) })

	seen, _ = f.other.storyboard(f.brandID, draft)
	spread, st := f.manager.spread(f.brandID, draft)
	manager("spread", st)
	i := slices.IndexFunc(spread.Shots, func(s shotJSON) bool { return s.UsedBy == 1 })
	refused("a timeline edit after a spread", func() int {
		return statusOf(f.other.editShot(f.brandID, draft, seen.Shots[i].ID, seconds(5, seen.Shots[i].Version)))
	})
	refused("a second spread from the same draft", func() int { return statusOf(f.other.spreadFrom(f.brandID, draft, seen.Shots)) })

	if _, st := f.other.spreadFrom(f.brandID, draft, nil); st != http.StatusBadRequest || !strings.Contains(f.other.body, `"shots"`) {
		t.Errorf("a spread without its base: status %d, %s", st, f.other.body)
	}
}
