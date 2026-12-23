package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/radityaaa43/platform-video/internal/provider"
)

// Ticket #233: each live Automated QC call to Claude is charged to the Campaign and Variant it served (ADR-0013), and the
// Campaign cost views show the QC part.

// claudeCallMicros is what one stubbed answer costs: 1,200 input tokens at US$4 and 900 output tokens at US$20 per million.
const claudeCallMicros = 1200*4 + 900*20

// claudeMaxAnswerMicros is a floor of any QC estimate: the answer is priced at max_tokens, 16,000 tokens at US$20 per million.
const claudeMaxAnswerMicros = 16000 * 20

// anthropicStub is the Messages API: status 200 answers PASS for every aspect the request's schema requires, with the
// usage above; any other status is sent as is. It counts the requests.
func anthropicStub(t *testing.T, status int, sent *atomic.Int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		if status != http.StatusOK {
			http.Error(w, `{"type":"error","error":{"type":"overloaded_error"}}`, status)
			return
		}
		var body struct {
			OutputConfig struct {
				Format struct {
					Schema struct {
						Required []string `json:"required"`
					} `json:"schema"`
				} `json:"format"`
			} `json:"output_config"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		verdict := map[string]any{}
		for _, a := range body.OutputConfig.Format.Schema.Required {
			verdict[a] = map[string]string{"result": "PASS", "reason": "Sesuai."}
		}
		text, _ := json.Marshal(verdict)
		answer, _ := json.Marshal(map[string]any{"id": "msg_1", "type": "message", "role": "assistant", "model": provider.ClaudeModel,
			"content": []map[string]any{{"type": "text", "text": string(text)}}, "stop_reason": "end_turn",
			"usage": map[string]any{"input_tokens": 1200, "output_tokens": 900}})
		w.Write(answer)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newClaudeQCFixture is a waived-mandate Ad of one Variant whose worker judges with Claude vision against srv, under the
// PROVIDER_MAX_CALL_USD ceiling maxCallMicros (0 for none).
func newClaudeQCFixture(t *testing.T, srv *httptest.Server, maxCallMicros int64) *autoFixture {
	t.Helper()
	f := newAutoFixtureWith(t, true, provider.ClaudeQC{Claude: &provider.Claude{APIKey: "test-key", BaseURL: srv.URL, HTTP: srv.Client(), MaxCallMicros: maxCallMicros}})
	f.fill(1, nil)
	return f
}

// settledQC waits until production has stopped and every Take's Automated QC job has run.
func (f *autoFixture) settledQC() {
	f.e.t.Helper()
	f.waitFor("production and Automated QC to settle", func() bool {
		return f.e.count(`SELECT count(*) FROM render_jobs WHERE brand_id = $1 AND status NOT IN ('succeeded', 'failed', 'cancelled')`, f.brandID) == 0 &&
			f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'auto_qc' AND state NOT IN ('completed', 'cancelled', 'discarded')`) == 0 &&
			f.e.count(`SELECT count(*) FROM takes WHERE brand_id = $1 AND kind IN ('video', 'image')`, f.brandID) > 0
	})
}

type qcCostJSON struct {
	totalsJSON
	SharedShots totalsJSON `json:"sharedShots"`
	AutomatedQC totalsJSON `json:"automatedQC"`
}

// qcCost is the Campaign's cost as its detail view gives it to an Agency Admin; call adminOpensCampaigns first.
func (f *autoFixture) qcCost() qcCostJSON {
	f.e.t.Helper()
	var one struct {
		Campaign struct {
			Cost *qcCostJSON `json:"cost"`
		} `json:"campaign"`
	}
	if st := f.admin.do("GET", fmt.Sprintf("/api/v1/brands/%d/campaigns/%d", f.brandID, f.campaignID), nil, &one); st != http.StatusOK || one.Campaign.Cost == nil {
		f.e.t.Fatalf("Campaign detail: status %d, %s", st, f.admin.body)
	}
	return *one.Campaign.Cost
}

func TestALiveAutomatedQCCallIsChargedAtTheUsageClaudeReportsWithItsReview(t *testing.T) {
	var sent atomic.Int64
	f := newClaudeQCFixture(t, anthropicStub(t, http.StatusOK, &sent), 0)
	f.lockAll()
	f.waitFor("a PASS on the Video Version", func() bool { return f.final("automated", "PASS") == 1 })
	f.settledQC()

	reviews := f.e.count(`SELECT count(*) FROM take_reviews WHERE brand_id = $1 AND kind = 'automated'`, f.brandID) + f.final("automated", "PASS")
	if reviews < 2 || sent.Load() != int64(reviews) {
		t.Fatalf("%d calls to Claude for %d automated reviews", sent.Load(), reviews)
	}
	// Each call is priced from the usage Claude reported; the estimate, a ceiling, stays beside it.
	f.adminOpensCampaigns()
	c := f.qcCost()
	if c.AutomatedQC.ActualMicros != int64(reviews)*claudeCallMicros || c.AutomatedQC.EstimatedMicros < int64(reviews)*claudeMaxAnswerMicros {
		t.Errorf("Automated QC cost %+v for %d calls, want actual %d", c.AutomatedQC, reviews, int64(reviews)*claudeCallMicros)
	}
	if c.ActualMicros < c.AutomatedQC.ActualMicros+c.SharedShots.ActualMicros || c.EstimatedMicros <= c.AutomatedQC.EstimatedMicros {
		t.Errorf("the Campaign total %+v does not include its Automated QC %+v", c.totalsJSON, c.AutomatedQC)
	}
	// The Ad list shows the same QC part, and a Variant with its shared Shots still adds up to the Ad.
	var ads struct {
		Ads []struct {
			Cost     *qcCostJSON `json:"cost"`
			Variants []struct {
				Cost *totalsJSON `json:"cost"`
			} `json:"variants"`
		} `json:"ads"`
	}
	if st := f.admin.do("GET", fmt.Sprintf("/api/v1/brands/%d/campaigns/%d/ads", f.brandID, f.campaignID), nil, &ads); st != http.StatusOK ||
		len(ads.Ads) != 1 || ads.Ads[0].Cost == nil || len(ads.Ads[0].Variants) != 1 || ads.Ads[0].Variants[0].Cost == nil {
		t.Fatalf("Ad list: status %d, %s", st, f.admin.body)
	}
	ad := ads.Ads[0]
	if *ad.Cost != c {
		t.Errorf("Ad cost %+v, Campaign cost %+v", *ad.Cost, c)
	}
	if got := ad.Variants[0].Cost.ActualMicros + ad.Cost.SharedShots.ActualMicros; got != ad.Cost.ActualMicros {
		t.Errorf("the Variant and shared Shots add up to %d, the Ad total is %d", got, ad.Cost.ActualMicros)
	}
}

// Anthropic answering 503 may have done the work: the call is charged at its estimate, never retried.
func TestAnAmbiguousAutomatedQCCallIsChargedAtItsEstimateAndNeverRetried(t *testing.T) {
	var sent atomic.Int64
	f := newClaudeQCFixture(t, anthropicStub(t, http.StatusServiceUnavailable, &sent), 0)
	f.lockAll()
	f.settledQC()

	jobs := f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'auto_qc'`)
	if jobs == 0 || sent.Load() != int64(jobs) || f.e.count(`SELECT max(attempt) FROM river_job WHERE kind = 'auto_qc'`) != 1 {
		t.Fatalf("%d calls to Claude for %d Automated QC jobs", sent.Load(), jobs)
	}
	if n := f.e.count(`SELECT count(*) FROM take_reviews WHERE brand_id = $1`, f.brandID); n != 0 {
		t.Errorf("%d reviews from calls with no answer", n)
	}
	f.adminOpensCampaigns()
	if c := f.qcCost().AutomatedQC; c.ActualMicros != 0 || c.EstimatedMicros < int64(jobs)*claudeMaxAnswerMicros {
		t.Errorf("Automated QC cost %+v for %d unanswered calls, want each at its estimate", c, jobs)
	}
}

// A call refused over PROVIDER_MAX_CALL_USD is never sent, so nothing is charged.
func TestAnAutomatedQCCallRefusedOverTheCeilingChargesNothing(t *testing.T) {
	var sent atomic.Int64
	f := newClaudeQCFixture(t, anthropicStub(t, http.StatusOK, &sent), 1)
	f.lockAll()
	f.settledQC()

	if sent.Load() != 0 {
		t.Errorf("%d calls sent over the ceiling", sent.Load())
	}
	f.adminOpensCampaigns()
	if c := f.qcCost().AutomatedQC; c != (totalsJSON{}) {
		t.Errorf("Automated QC cost %+v, want nothing", c)
	}
}
