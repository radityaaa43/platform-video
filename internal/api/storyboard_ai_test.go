package api_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// stubPlanner is the Fake Provider with its answer edited, to play a planner that drafts something it should not.
type stubPlanner struct {
	*provider.Fake
	edit func(*provider.Script)
}

func (p stubPlanner) PlanScript(ctx context.Context, r provider.ScriptRequest) (provider.Script, error) {
	s, err := p.Fake.PlanScript(ctx, r)
	if err == nil && p.edit != nil {
		p.edit(&s)
	}
	return s, err
}

func withPlanner(p *provider.Fake, edit func(*provider.Script)) func(*api.Config) {
	return func(c *api.Config) { c.Planner = stubPlanner{p, edit} }
}

func (b *browser) createAIAd(brandID, campaignID int64, message string, variants int) (adDetailJSON, int) {
	b.e.t.Helper()
	var ad adDetailJSON
	st := b.do("POST", adsPath(brandID, campaignID), map[string]any{"coreMessage": message, "mode": "ai", "variants": variants}, &ad)
	return ad, st
}

func (f *storyboardFixture) claim(text string, scope scopeJSON) int64 {
	f.e.t.Helper()
	c, st := f.manager.createClaim(f.brandID, claimBody(text, scope))
	if st != http.StatusCreated {
		f.e.t.Fatalf("claim: status %d, %s", st, f.manager.body)
	}
	return c.ID
}

func (f *storyboardFixture) leftBehind() int {
	return f.e.count(`SELECT count(*) FROM ads`) + f.e.count(`SELECT count(*) FROM variants`) + f.e.count(`SELECT count(*) FROM shots`) +
		f.e.count(`SELECT count(*) FROM shot_claims`)
}

func TestAIDraftHasTheSameStructureAsManualAndIsMarkedAsDraftedByAI(t *testing.T) {
	fake := &provider.Fake{}
	f := newStoryboardFixture(t, withPlanner(fake, nil))
	claimID := f.claim("Kulit terasa lembap 24 jam", wholeBrand)

	ad, st := f.other.createAIAd(f.brandID, f.campaignID, "Serum Rose bikin kulit lembap seharian", 3)
	if st != http.StatusCreated || len(ad.Ad.Variants) != 3 || fake.Calls() != 1 {
		t.Fatalf("draft: status %d, %s, %d planner calls", st, f.other.body, fake.Calls())
	}
	versions := f.versions(f.other, ad)
	want := []string{"hook", "product_reveal", "demonstration", "result_detail", "cta"}
	hooks, ctas := map[string]bool{}, map[string]bool{}
	for i, v := range versions {
		if !slices.Equal(v.roles(), want) || !v.DraftedByAI {
			t.Fatalf("variant %d: roles %v, draftedByAi %v", i+1, v.roles(), v.DraftedByAI)
		}
		for j, s := range v.Shots {
			shared := s.Role != "hook" && s.Role != "cta"
			if shared != (s.VariantID == nil) || (shared && (s.ID != versions[0].Shots[j].ID || s.UsedBy != 3)) || (!shared && s.UsedBy != 1) {
				t.Errorf("variant %d %s: owner %v, id %d, used by %d", i+1, s.Role, s.VariantID, s.ID, s.UsedBy)
			}
			if s.Action == "" || s.Dialogue == "" || s.Framing == "" || s.SKU == nil || s.Scene == nil {
				t.Errorf("variant %d %s is not written out: %+v", i+1, s.Role, s)
			}
		}
		hooks[v.Shots[0].Dialogue], ctas[v.Shots[4].Dialogue] = true, true
	}
	if len(hooks) != 3 || len(ctas) != 3 {
		t.Errorf("hooks %v and CTAs %v are not distinct per Variant", hooks, ctas)
	}
	// The drafted dialogue cites the Approved Claim, and the citation is kept.
	if d := versions[0].Shots[3].Dialogue; d != "Kulit terasa lembap 24 jam" {
		t.Errorf("result detail dialogue: %q", d)
	}
	if n := f.e.count(`SELECT count(*) FROM shot_claims WHERE claim_id = $1`, claimID); n != 1 {
		t.Errorf("%d citations of the Claim, want one on the shared Shot", n)
	}
	// A manual storyboard is not marked.
	manual := f.ad(f.other, "Pesan manual", 1)
	if v := f.versions(f.other, manual)[0]; v.DraftedByAI || v.Draft != nil {
		t.Errorf("manual version: %+v", v)
	}
}

func TestAIDraftRecordsItsOperationAndCostForStaffOnly(t *testing.T) {
	f := newStoryboardFixture(t, withPlanner(&provider.Fake{}, nil))
	ad := f.ad(f.other, "Pesan manual", 1) // a manual Ad has no operation
	if n := f.e.count(`SELECT count(*) FROM storyboard_drafts`); n != 0 {
		t.Fatalf("%d operations after a manual storyboard", n)
	}
	ai, st := f.other.createAIAd(f.brandID, f.campaignID, "Pesan AI", 2)
	if st != http.StatusCreated {
		t.Fatalf("draft: status %d", st)
	}
	// 2 Variants: US$0.02 plus US$0.01 each, estimated and then reported by the Fake.
	if n := f.e.count(`SELECT count(*) FROM storyboard_drafts WHERE ad_id = $1 AND status = 'succeeded' AND provider = 'fake'
		AND estimated_cost_micros = 40000 AND actual_cost_micros = 40000 AND cost_source = 'provider' AND failure_code IS NULL`, ai.Ad.ID); n != 1 {
		t.Errorf("operation row: %d matches", n)
	}
	_ = ad
	for who, b := range map[string]*browser{"Editor": f.other, "Account Manager": f.manager} {
		v, _ := b.storyboard(f.brandID, ai.Ad.Variants[0].StoryboardVersionID)
		if v.Draft == nil || v.Draft.EstimatedMicros != 40000 || v.Draft.ActualMicros != 40000 {
			t.Errorf("%s sees no draft cost: %s", who, b.body)
		}
	}
	// A Client Viewer sees that the version is a draft, never what it cost.
	v, st := f.viewer.storyboard(f.brandID, ai.Ad.Variants[0].StoryboardVersionID)
	if st != http.StatusOK || !v.DraftedByAI || strings.Contains(f.viewer.body, `"draft":`) || strings.Contains(f.viewer.body, "Micros") {
		t.Errorf("Client Viewer: status %d, %s", st, f.viewer.body)
	}
}

func TestAIDraftOnlyCitesApprovedClaimsValidForTheSKUs(t *testing.T) {
	cases := map[string]func(f *storyboardFixture) int64{
		"an unknown Claim": func(*storyboardFixture) int64 { return 987654 },
		"a revoked Claim": func(f *storyboardFixture) int64 {
			id := f.claim("Diklaim dulu", wholeBrand)
			f.manager.revokeClaim(f.brandID, id)
			return id
		},
		"a Claim for another SKU": func(f *storyboardFixture) int64 {
			p, _ := f.other.createProduct(f.brandID, "Toner")
			other, st := f.other.createSKU(f.brandID, p.ID, "Toner 100 ml")
			if st != http.StatusCreated {
				f.e.t.Fatalf("sku: status %d", st)
			}
			return f.claim("Hanya SKU lain", scopeJSON{Kind: "skus", ProductIDs: []int64{}, SkuIDs: []int64{other.ID}})
		},
	}
	for name, claim := range cases {
		t.Run(name, func(t *testing.T) {
			var id int64
			fake := &provider.Fake{}
			f := newStoryboardFixture(t, withPlanner(fake, func(s *provider.Script) { s.Shared[2].ClaimIDs = []int64{id} }))
			f.claim("Klaim sah", wholeBrand)
			id = claim(f)
			_, st := f.other.createAIAd(f.brandID, f.campaignID, "Pesan", 2)
			if st != http.StatusUnprocessableEntity || !strings.Contains(f.other.body, `"claim_not_approved"`) || !strings.Contains(f.other.body, `"claimIds":[`) {
				t.Fatalf("status %d, %s", st, f.other.body)
			}
			if n := f.leftBehind(); n != 0 {
				t.Errorf("%d rows left behind by a refused draft", n)
			}
			// The Provider was paid for the answer, so the failed operation and its cost are on record.
			if n := f.e.count(`SELECT count(*) FROM storyboard_drafts WHERE status = 'failed' AND failure_code = 'claims' AND ad_id IS NULL AND actual_cost_micros = 40000`); n != 1 {
				t.Errorf("failed operation rows: %d", n)
			}
		})
	}
}

func TestAIDraftProviderFailureLeavesNoAdAndIsNeverRetriedAutomatically(t *testing.T) {
	for name, c := range map[string]struct {
		mode provider.FakeMode
		code string
	}{
		"rejected":        {provider.FakeReject, "draft_provider_failed"},
		"outcome unknown": {provider.FakeAmbiguous, "draft_outcome_unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &provider.Fake{Mode: c.mode}
			f := newStoryboardFixture(t, withPlanner(fake, nil))
			before := f.leftBehind()
			if _, st := f.other.createAIAd(f.brandID, f.campaignID, "Pesan", 2); st != http.StatusBadGateway || !strings.Contains(f.other.body, c.code) {
				t.Fatalf("status %d, %s", st, f.other.body)
			}
			if f.leftBehind() != before || fake.Calls() > 1 {
				t.Errorf("rows left behind or the paid call repeated: %d calls", fake.Calls())
			}
			if n := f.e.count(`SELECT count(*) FROM storyboard_drafts WHERE status = 'failed' AND ad_id IS NULL AND failure_code = $1`, strings.TrimPrefix(c.code, "draft_")); n != 1 {
				t.Errorf("failed operation rows: %d", n)
			}
			// The Editor retries by hand once the Provider works.
			fake.Mode = provider.FakeOK
			if ad, st := f.other.createAIAd(f.brandID, f.campaignID, "Pesan", 2); st != http.StatusCreated || len(ad.Ad.Variants) != 2 {
				t.Errorf("retry: status %d, %s", st, f.other.body)
			}
		})
	}
}

func TestAIDraftThatBreaksAShotRuleIsRefused(t *testing.T) {
	f := newStoryboardFixture(t, withPlanner(&provider.Fake{}, func(s *provider.Script) { s.Variants[1].Hook = s.Variants[0].Hook }))
	if _, st := f.other.createAIAd(f.brandID, f.campaignID, "Pesan", 2); st != http.StatusBadGateway || !strings.Contains(f.other.body, "draft_invalid_plan") {
		t.Fatalf("same hook in two Variants: status %d, %s", st, f.other.body)
	}
	if n := f.leftBehind(); n != 0 {
		t.Errorf("%d rows left behind", n)
	}
}

func TestAIDraftNeedsAPlannerAnEditorRoleAndValidInput(t *testing.T) {
	fake := &provider.Fake{}
	f := newStoryboardFixture(t, withPlanner(fake, nil))
	if _, st := f.viewer.createAIAd(f.brandID, f.campaignID, "Pesan", 2); st != http.StatusForbidden {
		t.Errorf("Client Viewer: status %d", st)
	}
	for _, c := range []struct {
		message  string
		variants int
	}{{"  ", 2}, {"Pesan", 0}, {"Pesan", 11}} {
		if _, st := f.other.createAIAd(f.brandID, f.campaignID, c.message, c.variants); st != http.StatusBadRequest {
			t.Errorf("%q x%d: status %d", c.message, c.variants, st)
		}
	}
	if fake.Calls() != 0 {
		t.Errorf("a paid call was made for a request that should have been refused: %d", fake.Calls())
	}

	none := newStoryboardFixture(t, func(c *api.Config) { c.Planner = nil })
	if _, st := none.other.createAIAd(none.brandID, none.campaignID, "Pesan", 2); st != http.StatusServiceUnavailable || none.leftBehind() != 0 {
		t.Errorf("no planner: status %d, %s", st, none.other.body)
	}
}

func TestAIDraftCostStaysOnRecordWhenSavingTheAdFails(t *testing.T) {
	fake := &provider.Fake{}
	f := newStoryboardFixture(t, withPlanner(fake, nil))
	ctx := context.Background()
	// Every Ad insert fails from here on, as a database error after the paid call would.
	for _, q := range []string{
		"CREATE FUNCTION refuse_ad() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'ad refused'; END $$",
		"CREATE TRIGGER refuse_ad BEFORE INSERT ON ads FOR EACH ROW EXECUTE FUNCTION refuse_ad()",
	} {
		if _, err := f.e.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		f.e.pool.Exec(ctx, "DROP TRIGGER refuse_ad ON ads")
		f.e.pool.Exec(ctx, "DROP FUNCTION refuse_ad")
	})

	if _, st := f.other.createAIAd(f.brandID, f.campaignID, "Pesan", 2); st != http.StatusInternalServerError {
		t.Fatalf("status %d, %s", st, f.other.body)
	}
	if n := f.leftBehind(); n != 0 || fake.Calls() != 1 {
		t.Errorf("%d rows left behind, %d planner calls", n, fake.Calls())
	}
	if n := f.e.count(`SELECT count(*) FROM storyboard_drafts WHERE status = 'failed' AND failure_code = 'save_failed' AND ad_id IS NULL
		AND estimated_cost_micros = 40000 AND actual_cost_micros = 40000 AND cost_source = 'provider'`); n != 1 {
		t.Errorf("the paid call has no cost row: %d matches", n)
	}
}
