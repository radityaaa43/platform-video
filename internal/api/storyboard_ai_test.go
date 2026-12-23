package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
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

// The planner never has to do the sum: whatever seconds it returns, every Variant's draft totals the Campaign target and
// each Shot stays within 1 to 60 seconds, from the one paid call.
func TestAIDraftTotalsTheCampaignTargetWhateverThePlannerReturns(t *testing.T) {
	all := func(sec int) func(*provider.Script) {
		return func(s *provider.Script) {
			for i := range s.Shared {
				s.Shared[i].Seconds = sec
			}
			for i := range s.Variants {
				s.Variants[i].Hook.Seconds, s.Variants[i].CTA.Seconds = sec, sec
			}
		}
	}
	for name, c := range map[string]struct {
		target int
		edit   func(*provider.Script)
	}{
		"too short":                        {30, nil}, // the Fake drafts 20 seconds
		"exact":                            {20, nil},
		"too long":                         {30, all(20)},
		"seconds out of range":             {30, all(0)},
		"absurd seconds":                   {30, all(100_000)},
		"shortest Campaign":                {5, nil},
		"longest Campaign":                 {180, nil},
		"Variants of different lengths":    {30, func(s *provider.Script) { s.Variants[1].Hook.Seconds, s.Variants[2].CTA.Seconds = 12, 1 }},
		"one Variant's own Shots fill all": {30, func(s *provider.Script) { s.Variants[0].Hook.Seconds, s.Variants[0].CTA.Seconds = 60, 60 }},
		"shared Shots over the target":     {30, func(s *provider.Script) { s.Shared[1].Seconds = 60 }},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &provider.Fake{}
			f := newStoryboardFixture(t, withPlanner(fake, c.edit))
			body := f.body("Kampanye durasi")
			body["targetDurationSeconds"] = c.target
			campaign, st := f.manager.createCampaign(f.brandID, body)
			if st != http.StatusCreated {
				t.Fatalf("campaign: status %d", st)
			}
			ad, st := f.other.createAIAd(f.brandID, campaign.ID, "Pesan", 3)
			if st != http.StatusCreated || fake.Calls() != 1 {
				t.Fatalf("draft: status %d, %s, %d planner calls", st, f.other.body, fake.Calls())
			}
			for i, v := range f.versions(f.other, ad) {
				if v.TotalSeconds != c.target {
					t.Errorf("variant %d totals %d of %d: %v", i+1, v.TotalSeconds, c.target, v.seconds())
				}
				if slices.Min(v.seconds()) < 1 || slices.Max(v.seconds()) > 60 {
					t.Errorf("variant %d has a Shot out of range: %v", i+1, v.seconds())
				}
			}
		})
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

// claudeServer plays the Anthropic Messages API: it passes on the prompt it was sent and answers with a two-Variant
// draft whose result detail cites the Claim in cite, for 1,000 input and 500 output tokens.
func claudeServer(t *testing.T, prompts chan<- string, cite *atomic.Int64) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) != 1 {
			t.Errorf("request: %v %+v", err, body)
			return
		}
		prompts <- body.Messages[0].Content
		shot := func(role, audio, dialogue string, claims ...int64) map[string]any {
			return map[string]any{"role": role, "seconds": 4, "framing": "medium", "action": "Presenter dan produk", "dialogue": dialogue,
				"audio_mode": audio, "scene_version_id": 0, "claim_ids": append([]int64{}, claims...)}
		}
		plan, _ := json.Marshal(map[string]any{
			"shared": []any{shot("product_reveal", "voice_over", "Kenalan dengan produknya."), shot("demonstration", "silent", ""),
				shot("result_detail", "voice_over", "Kulit terasa lembap 24 jam", cite.Load())},
			"variants": []any{
				map[string]any{"hook": shot("hook", "talking", "Hook satu"), "cta": shot("cta", "talking", "CTA satu")},
				map[string]any{"hook": shot("hook", "talking", "Hook dua"), "cta": shot("cta", "talking", "CTA dua")},
			},
		})
		answer, _ := json.Marshal(map[string]any{"type": "message", "role": "assistant", "model": "claude-opus-5-5", "stop_reason": "end_turn",
			"content": []map[string]any{{"type": "text", "text": string(plan)}}, "usage": map[string]any{"input_tokens": 1000, "output_tokens": 500}})
		w.Write(answer)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// With live Providers, drafting calls Claude with the Step 06 Prompt Template filled from the brief and followed by the
// Character, the SKUs, the Scenes and the Approved Claims by ID. The answer becomes the same storyboard a draft makes
// today, each Shot marked talking, voice-over or silent footage, with the cost from Claude's reported usage. A Claude
// draft that cites a Claim that is not approved is refused, as before.
func TestAIDraftOnClaudeUsesTheStep06PromptAndKeepsTheDraftShape(t *testing.T) {
	var cite atomic.Int64
	prompts := make(chan string, 1)
	srv := claudeServer(t, prompts, &cite)
	f := newStoryboardFixture(t, func(c *api.Config) {
		c.Planner = &provider.Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client()}
	})
	cite.Store(f.claim("Kulit terasa lembap 24 jam", wholeBrand))

	ad, st := f.other.createAIAd(f.brandID, f.campaignID, "Serum Rose bikin kulit lembap seharian", 2)
	if st != http.StatusCreated || len(ad.Ad.Variants) != 2 {
		t.Fatalf("draft: status %d, %s", st, f.other.body)
	}
	p := <-prompts
	for _, want := range []string{
		"Create a 30-second vertical Indonesian Seed product demo. Return a shot list", "Use natural spoken Indonesian and short sentences.",
		"Serum Rose bikin kulit lembap seharian", "Nadia, a woman", "Presenter ramah.", "- Seed - Seed", ": Dapur",
		fmt.Sprintf("- %d: Kulit terasa lembap 24 jam", cite.Load()),
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	for i, v := range f.versions(f.other, ad) {
		var audio []string
		for _, s := range v.Shots {
			audio = append(audio, s.AudioMode)
		}
		if !slices.Equal(v.roles(), []string{"hook", "product_reveal", "demonstration", "result_detail", "cta"}) || !v.DraftedByAI ||
			!slices.Equal(audio, []string{"talking", "voice_over", "silent", "voice_over", "talking"}) || v.Shots[2].ProductionRoute == "" {
			t.Errorf("variant %d: roles %v, audio %v, draftedByAi %v, %+v", i+1, v.roles(), audio, v.DraftedByAI, v.Shots[2])
		}
	}
	if n := f.e.count(`SELECT count(*) FROM shot_claims WHERE claim_id = $1`, cite.Load()); n != 1 {
		t.Errorf("%d citations of the Claim, want one", n)
	}
	// 1,000 input tokens at US$4 and 500 output tokens at US$20 per million.
	if n := f.e.count(`SELECT count(*) FROM storyboard_drafts WHERE ad_id = $1 AND status = 'succeeded' AND provider = 'claude'
		AND model = 'claude-opus-5-5' AND actual_cost_micros = 14000 AND cost_source = 'provider'`, ad.Ad.ID); n != 1 {
		t.Errorf("operation row: %d matches", n)
	}

	cite.Store(987654)
	if _, st := f.other.createAIAd(f.brandID, f.campaignID, "Pesan lain", 2); st != http.StatusUnprocessableEntity || !strings.Contains(f.other.body, `"claim_not_approved"`) {
		t.Fatalf("unknown Claim: status %d, %s", st, f.other.body)
	}
	<-prompts
	if n := f.e.count(`SELECT count(*) FROM storyboard_drafts WHERE status = 'failed' AND failure_code = 'claims' AND ad_id IS NULL AND actual_cost_micros = 14000`); n != 1 {
		t.Errorf("failed operation rows: %d", n)
	}
}
