package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type totalsJSON struct {
	EstimatedMicros int64 `json:"estimatedMicros"`
	ActualMicros    int64 `json:"actualMicros"`
}

type sharedTotalsJSON struct {
	totalsJSON
	SharedShots totalsJSON `json:"sharedShots"`
}

// costFixture is two Variants of one Ad that share three Shots, locked and produced, so the Cost Entries are known:
// Variant 1 paid for the shared Shots and its own, Variant 2 only for its own.
type costFixture struct {
	*productionFixture
	clientID                  int64
	shared, own1, own2, whole totalsJSON
	approver                  *browser
	variantIDs                [2]int64
}

// settled waits until the version's production has no running job and lists at least min jobs (a Variant also lists the
// shared Shots' jobs, which the other lock queued).
func (f *costFixture) settled(versionID int64, min int) productionView {
	f.e.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		passed := f.passKeyframes()
		f.other.storyboard(f.brandID, versionID)
		var p productionView
		if err := json.Unmarshal([]byte(f.other.body), &p); err != nil {
			f.e.t.Fatal(err)
		}
		if p.Production != nil && !p.Production.Pending && len(p.Production.RenderJobs) >= min && passed == 0 {
			return p
		}
	}
	f.e.t.Fatalf("production of version %d did not settle: %s", versionID, f.other.body)
	return productionView{}
}

func newCostFixture(t *testing.T) *costFixture {
	f := &costFixture{productionFixture: newProductionFixture(t, nil)}
	f.approver = f.e.joined(f.admin, f.brandID, "approver@mitra.test", "brand_approver")
	f.clientID = int64(f.e.count(`SELECT client_id FROM brands WHERE id = $1`, f.brandID))
	vs := f.shotsForProduction(f.ad(f.other, "Pesan", 2), nil)
	var queued [2]int
	for i, v := range vs {
		locked, st := f.other.lockStoryboard(f.brandID, v.ID)
		if st != http.StatusOK {
			t.Fatalf("lock: status %d, %s", st, f.other.body)
		}
		queued[i] = locked.Plan.RenderJobs
	}
	p1, p2 := f.settled(vs[0].ID, queued[0]), f.settled(vs[1].ID, queued[1])
	// The expected figures come from the Render Jobs the API lists, grouped by who owns each Shot, not from the ledger.
	owner := map[int64]*int64{}
	for _, v := range vs {
		for _, sh := range v.Shots {
			owner[sh.ID] = sh.VariantID
		}
	}
	seen := map[int64]bool{}
	for i, p := range []productionView{p1, p2} {
		f.variantIDs[i] = vs[i].VariantID
		for _, j := range p.Production.RenderJobs {
			if seen[j.ID] {
				continue
			}
			seen[j.ID] = true
			bucket := &f.shared
			switch {
			case owner[j.ShotID] == nil:
			case *owner[j.ShotID] == vs[0].VariantID:
				bucket = &f.own1
			default:
				bucket = &f.own2
			}
			bucket.EstimatedMicros += j.EstimatedMicros
			bucket.ActualMicros += *j.ActualMicros
		}
	}
	for _, b := range []totalsJSON{f.shared, f.own1, f.own2} {
		f.whole.EstimatedMicros += b.EstimatedMicros
		f.whole.ActualMicros += b.ActualMicros
	}
	if f.shared.ActualMicros == 0 || f.own1.ActualMicros == 0 || f.own2.ActualMicros == 0 || len(seen) != queued[0]+queued[1] {
		f.e.t.Fatalf("fixture: shared %+v, own %+v %+v, %d jobs of %d queued", f.shared, f.own1, f.own2, len(seen), queued[0]+queued[1])
	}
	return f
}

// adminOpensCampaigns gives the Agency Admin the least role on the Brand: the totals come from being Agency Admin, the role
// only opens the Campaign that carries them.
func (f *campaignFixture) adminOpensCampaigns() {
	f.e.t.Helper()
	if st := f.admin.grant(f.brandID, adminEmail, "client_viewer"); st != http.StatusNoContent {
		f.e.t.Fatalf("self-assignment: status %d, %s", st, f.admin.body)
	}
}

func TestCostTotalsChargeASharedShotOnceAndNeverSumItIntoAVariant(t *testing.T) {
	f := newCostFixture(t)
	f.adminOpensCampaigns()
	path := fmt.Sprintf("/api/v1/brands/%d/campaigns", f.brandID)

	var camp struct {
		Campaigns []struct {
			Cost *sharedTotalsJSON `json:"cost"`
		} `json:"campaigns"`
	}
	if st := f.admin.do("GET", path, nil, &camp); st != http.StatusOK || len(camp.Campaigns) != 1 || camp.Campaigns[0].Cost == nil {
		t.Fatalf("campaign list: status %d, %s", st, f.admin.body)
	}
	if c := camp.Campaigns[0].Cost; c.totalsJSON != f.whole || c.SharedShots != f.shared {
		t.Errorf("Campaign list total %+v, want %+v with shared Shots %+v", c, f.whole, f.shared)
	}
	var one struct {
		Campaign struct {
			Cost *sharedTotalsJSON `json:"cost"`
		} `json:"campaign"`
	}
	if st := f.admin.do("GET", fmt.Sprintf("%s/%d", path, f.campaignID), nil, &one); st != http.StatusOK || one.Campaign.Cost == nil || one.Campaign.Cost.totalsJSON != f.whole {
		t.Errorf("Campaign detail: status %d, %s", st, f.admin.body)
	}

	var ads struct {
		Ads []struct {
			Cost     *sharedTotalsJSON `json:"cost"`
			Variants []struct {
				ID   int64       `json:"id"`
				Cost *totalsJSON `json:"cost"`
			} `json:"variants"`
		} `json:"ads"`
	}
	if st := f.admin.do("GET", fmt.Sprintf("%s/%d/ads", path, f.campaignID), nil, &ads); st != http.StatusOK || len(ads.Ads) != 1 || ads.Ads[0].Cost == nil {
		t.Fatalf("Ad list: status %d, %s", st, f.admin.body)
	}
	ad := ads.Ads[0]
	if ad.Cost.totalsJSON != f.whole || ad.Cost.SharedShots != f.shared {
		t.Errorf("Ad total %+v, want %+v with shared Shots %+v", ad.Cost, f.whole, f.shared)
	}
	if len(ad.Variants) != 2 || ad.Variants[0].Cost == nil || *ad.Variants[0].Cost != f.own1 || ad.Variants[1].Cost == nil || *ad.Variants[1].Cost != f.own2 {
		t.Errorf("Variant totals %s, want only their own Shots %+v and %+v", f.admin.body, f.own1, f.own2)
	}
	if got := ad.Variants[0].Cost.ActualMicros + ad.Variants[1].Cost.ActualMicros + ad.Cost.SharedShots.ActualMicros; got != ad.Cost.ActualMicros {
		t.Errorf("Variants and shared Shots add up to %d, the Ad total is %d: something was counted twice or not at all", got, ad.Cost.ActualMicros)
	}
}

func TestCostTotalsReachClientsBrandsAndTheBrandOverviewAndAgencyOverheadStaysApart(t *testing.T) {
	f := newCostFixture(t)
	// An M1 Provider-validation Render Job names no Brand: Agency Overhead.
	if _, err := f.e.pool.Exec(t.Context(), `INSERT INTO render_jobs (operation_id, step, provider, input, input_checksum, live,
		estimated_cost_micros, max_cost_micros, actual_cost_micros, cost_source) VALUES ('m1-overhead', 'voice', 'fake', '{}', 'x', false, 700, 5000000, 650, 'provider')`); err != nil {
		t.Fatal(err)
	}
	brand := fmt.Sprintf("/api/v1/brands/%d", f.brandID)

	var clients struct {
		Clients []struct {
			ID   int64       `json:"id"`
			Cost *totalsJSON `json:"cost"`
		} `json:"clients"`
		AgencyOverhead *totalsJSON `json:"agencyOverhead"`
		Total          totalsJSON  `json:"total"`
	}
	if st := f.admin.do("GET", "/api/v1/clients", nil, &clients); st != http.StatusOK {
		t.Fatalf("clients: status %d", st)
	}
	if clients.Total != f.whole {
		t.Errorf("total of every Client %+v, want %+v without Agency Overhead", clients.Total, f.whole)
	}
	for _, c := range clients.Clients {
		if c.ID == f.clientID && (c.Cost == nil || *c.Cost != f.whole) {
			t.Errorf("Client total %+v, want %+v without Agency Overhead", c.Cost, f.whole)
		}
	}
	if clients.AgencyOverhead == nil || *clients.AgencyOverhead != (totalsJSON{700, 650}) {
		t.Errorf("Agency Admin sees Agency Overhead %+v, want {700 650}", clients.AgencyOverhead)
	}
	var detail struct {
		Cost   *totalsJSON `json:"cost"`
		Brands []struct {
			ID   int64       `json:"id"`
			Cost *totalsJSON `json:"cost"`
		} `json:"brands"`
	}
	if st := f.admin.do("GET", fmt.Sprintf("/api/v1/clients/%d", f.clientID), nil, &detail); st != http.StatusOK || detail.Cost == nil || *detail.Cost != f.whole {
		t.Fatalf("Client page: status %d, %s", st, f.admin.body)
	}
	if len(detail.Brands) != 1 || detail.Brands[0].Cost == nil || *detail.Brands[0].Cost != f.whole {
		t.Errorf("Brand cards on the Client page: %s", f.admin.body)
	}

	var overview struct {
		Cost *totalsJSON `json:"cost"`
	}
	if st := f.admin.do("GET", brand+"/members", nil, &overview); st != http.StatusOK || overview.Cost == nil || *overview.Cost != f.whole {
		t.Errorf("Brand overview: status %d, %s", st, f.admin.body)
	}
	// The totals open no production material: without a Brand role its Campaigns stay unknown.
	if st := f.admin.do("GET", brand+"/campaigns", nil, nil); st != http.StatusNotFound {
		t.Errorf("Agency Admin without a role reads the Campaigns: status %d, want 404", st)
	}

	var mine struct {
		Brands []struct {
			Cost *totalsJSON `json:"cost"`
		} `json:"brands"`
	}
	f.adminOpensCampaigns()
	if st := f.admin.do("GET", "/api/v1/brands", nil, &mine); st != http.StatusOK || len(mine.Brands) != 1 || mine.Brands[0].Cost == nil || *mine.Brands[0].Cost != f.whole {
		t.Errorf("my Brands: status %d, %s", st, f.admin.body)
	}
}

// Totals are the Agency Admin's alone (ADR 0013): for every Brand role the fields are absent, never zero. Whoever may start
// paid generation, and nobody else, still reads its estimate first.
func TestNoBrandRoleSeesACostTotalAndOnlyThoseWhoStartGenerationSeeItsEstimate(t *testing.T) {
	f := newCostFixture(t)
	brand := fmt.Sprintf("/api/v1/brands/%d", f.brandID)
	campaign := fmt.Sprintf("%s/campaigns/%d", brand, f.campaignID)
	draftAd := f.ad(f.other, "Pesan berikutnya", 1)
	draft := storyboardPath(f.brandID, draftAd.Ad.Variants[0].StoryboardVersionID)
	for role, c := range map[string]struct {
		who     *browser
		starts  bool // may create and lock a storyboard, which starts paid generation
		clients bool // may open Clients and the Brand overview
	}{
		"Account Manager": {who: f.manager, starts: true, clients: true},
		"Editor":          {who: f.other, starts: true},
		"QC Reviewer":     {who: f.keyframeQC},
		"Publisher":       {who: f.e.joined(f.admin, f.brandID, "publisher@mitra.test", "publisher")},
		"Brand Approver":  {who: f.approver},
		"Client Viewer":   {who: f.viewer},
	} {
		paths := []string{"/api/v1/brands", brand + "/campaigns", campaign, campaign + "/ads", fmt.Sprintf("%s/ads/%d", campaign, draftAd.Ad.ID)}
		if c.clients {
			paths = append(paths, "/api/v1/clients", fmt.Sprintf("/api/v1/clients/%d", f.clientID), brand+"/members")
		} else if st := c.who.do("GET", "/api/v1/clients", nil, nil); st != http.StatusForbidden {
			t.Errorf("%s GET /clients: status %d, want 403", role, st)
		}
		for _, path := range paths {
			if st := c.who.do("GET", path, nil, nil); st != http.StatusOK {
				t.Errorf("%s GET %s: status %d", role, path, st)
			}
			for _, field := range []string{`"cost"`, `"total"`, `"agencyOverhead"`, `"sharedShots"`, `"actualMicros"`} {
				if strings.Contains(c.who.body, field) {
					t.Errorf("%s GET %s carries %s: %s", role, path, field, c.who.body)
				}
			}
		}
		for _, path := range []string{campaign + "/ads", draft} {
			if st := c.who.do("GET", path, nil, nil); st != http.StatusOK || strings.Contains(c.who.body, `"estimate"`) != c.starts {
				t.Errorf("%s GET %s: status %d, estimate shown %t, want %t", role, path, st, !c.starts, c.starts)
			}
		}
	}
}
