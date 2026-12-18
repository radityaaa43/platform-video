package api_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Ticket #148 (spec #145): the Performance Report of a Brand. The Agency Admin reads any Brand without an assignment; everyone else, a
// Client Viewer and a Brand Approver included, reads only assigned Brands. It lists the Posts of a period grouped by Variant and then
// channel with the latest Metric Snapshot of each metric in the period, never sums across channels and never holds cost. Everything is
// driven through the HTTP API against real PostgreSQL.

type reportReadingJSON struct {
	Metric  string `json:"metric"`
	Reading *struct {
		Value      *float64 `json:"value"`
		Source     string   `json:"source"`
		MeasuredAt string   `json:"measuredAt"`
	} `json:"reading"`
}

type reportPostJSON struct {
	ID             int64               `json:"id"`
	Channel        string              `json:"channel"`
	Handle         string              `json:"handle"`
	PublishedAt    string              `json:"publishedAt"`
	ExternalPostID string              `json:"externalPostId"`
	LastSyncedAt   *string             `json:"lastSyncedAt"`
	Metrics        []reportReadingJSON `json:"metrics"`
}

func (p reportPostJSON) metric(name string) reportReadingJSON {
	for _, m := range p.Metrics {
		if m.Metric == name {
			return m
		}
	}
	return reportReadingJSON{}
}

type reportJSON struct {
	Brand  brandJSON `json:"brand"`
	Period struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"period"`
	DeliverableCount int `json:"deliverableCount"`
	PostCount        int `json:"postCount"`
	Variants         []struct {
		Variant struct {
			ID           int64  `json:"id"`
			Position     int    `json:"position"`
			CoreMessage  string `json:"coreMessage"`
			CampaignName string `json:"campaignName"`
		} `json:"variant"`
		Channels []struct {
			Channel string           `json:"channel"`
			Posts   []reportPostJSON `json:"posts"`
		} `json:"channels"`
	} `json:"variants"`
}

// post finds a Post by its channel; the report lists it under its Variant.
func (r reportJSON) post(channel string) (reportPostJSON, bool) {
	for _, v := range r.Variants {
		for _, c := range v.Channels {
			if c.Channel == channel && len(c.Posts) > 0 {
				return c.Posts[0], true
			}
		}
	}
	return reportPostJSON{}, false
}

func (b *browser) report(brandID int64, from, to string) (reportJSON, int) {
	b.e.t.Helper()
	var r reportJSON
	q := url.Values{"from": {from}, "to": {to}}.Encode()
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/performance-report?%s", brandID, q), nil, &r)
	return r, st
}

// bothLive publishes the first Variant on Instagram (through the worker) and on TikTok (through a manual proof): one Variant, two Posts.
func (f *publishFixture) bothLive() (ig, tt intentJSON) {
	f.e.t.Helper()
	v := f.vs[0]
	ig = f.scheduled(v)
	p := f.tiktokSubmitted(v)
	if _, st := f.approvers[0].decide(f.brandID, p.ID, "approved", ""); st != http.StatusCreated {
		f.e.t.Fatalf("approve: status %d, %s", st, f.approvers[0].body)
	}
	tt, st := f.publisher.schedule(f.brandID, p.ID, "2026-12-14T17:00", "Asia/Jakarta")
	if st != http.StatusCreated {
		f.e.t.Fatalf("schedule: status %d, %s", st, f.publisher.body)
	}
	f.clock.set(sendTime)
	f.startWorker()
	ig = f.waitFor(ig.ID, "published")
	f.waitFor(tt.ID, "upload_ready")
	if _, st := f.publisher.recordProof(f.brandID, tt.ID, tiktokLink, postedAt); st != http.StatusCreated {
		f.e.t.Fatalf("proof: status %d, %s", st, f.publisher.body)
	}
	return ig, tt
}

const (
	day  = "2026-12-14" // the Posts' day, a Jakarta calendar day
	next = "2026-12-15"
)

func TestOnlyAnAgencyAdminOrAnAssignedUserReadsTheReportOfABrand(t *testing.T) {
	f := newPublishFixture(t)
	f.bothLive()

	// Every role on the Brand reads it, a Client Viewer and a Brand Approver included; so does the Agency Admin with no assignment.
	for name, who := range map[string]*browser{
		"Agency Admin without assignment": f.admin, "Account Manager": f.manager, "Editor": f.other, "QC Reviewer": f.qc,
		"Publisher": f.publisher, "Brand Approver": f.approvers[0], "Client Viewer": f.viewer,
	} {
		if r, st := who.report(f.brandID, day, day); st != http.StatusOK || r.PostCount != 2 {
			t.Errorf("%s reads the report: status %d, %d Posts, %s", name, st, r.PostCount, who.body)
		}
	}

	// Anyone else, staff or Client, gets 404 as if the Brand did not exist; so does a Brand that does not exist, for the Agency Admin too.
	elsewhere := f.admin.createBrand(f.admin.createClient("Klien Lain").ID, "Brand Lain")
	stranger := f.e.joined(f.admin, elsewhere.ID, "stranger@mitra.test", "client_viewer")
	staff := f.e.joined(f.admin, elsewhere.ID, "staff@mitra.test", "account_manager")
	for name, who := range map[string]*browser{"Client Viewer of another Brand": stranger, "Account Manager of another Brand": staff} {
		if _, st := who.report(f.brandID, day, day); st != http.StatusNotFound {
			t.Errorf("%s reads the report: status %d, want 404", name, st)
		}
	}
	if _, st := f.admin.report(f.brandID+1000, day, day); st != http.StatusNotFound {
		t.Errorf("a Brand that does not exist: status %d, want 404", st)
	}
	if r, st := f.admin.report(elsewhere.ID, day, day); st != http.StatusOK || r.PostCount != 0 || len(r.Variants) != 0 {
		t.Errorf("the Agency Admin reads a Brand with no Posts: status %d, %+v", st, r)
	}

	// A Client Viewer sees Posts here but the publication routes stay closed to them.
	if _, _, st := f.viewer.intents(f.brandID); st != http.StatusForbidden {
		t.Errorf("Client Viewer lists Publication Intents: status %d, want 403", st)
	}
	if _, st := f.viewer.post(f.brandID, 1); st != http.StatusForbidden {
		t.Errorf("Client Viewer reads a Post through the publication route: status %d, want 403", st)
	}
}

func TestRevokingAnAssignmentRefusesTheNextReportRequest(t *testing.T) {
	f := newPublishFixture(t)
	f.bothLive()
	second := f.e.joined(f.admin, f.brandID, "viewer2@mitra.test", "client_viewer")
	if _, st := second.report(f.brandID, day, day); st != http.StatusOK {
		t.Fatalf("while assigned: status %d, %s", st, second.body)
	}
	if st := f.admin.unassign(f.brandID, f.e.userID("viewer2@mitra.test"), "client_viewer"); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	if _, st := second.report(f.brandID, day, day); st != http.StatusNotFound {
		t.Errorf("after the revocation: status %d, want 404", st)
	}
}

func TestTheReportListsPostsByVariantThenChannelWithTheLatestReadingInThePeriod(t *testing.T) {
	f := newPublishFixture(t)
	ig, tt := f.bothLive()
	save := func(who *browser, intent int64, at string, m map[string]any) {
		t.Helper()
		if _, st := who.enterMetrics(f.brandID, intent, at, m); st != http.StatusCreated {
			t.Fatalf("save: status %d, %s", st, who.body)
		}
	}
	// Instagram: an earlier reading before the period, two inside it (the later wins), one inside with a NULL and one with a 0.
	save(f.publisher, ig.ID, "2026-12-10T07:00:00Z", map[string]any{"views": 90})
	save(f.publisher, ig.ID, measured1, map[string]any{"views": 100, "likes": 5, "comments": 7})
	save(f.manager, ig.ID, measured2, map[string]any{"views": 150, "likes": 0, "comments": nil})
	// TikTok has its own numbers for the same metrics: they are reported beside Instagram's, never added to them.
	save(f.publisher, tt.ID, measured1, map[string]any{"views": 300, "completion_rate": 45.5})
	// A later reading outside the period, as a sync would write it.
	f.e.exec(`INSERT INTO metric_snapshots (brand_id, intent_id, metric, value, source, measured_at, adapter) VALUES ($1, $2, 'views', 999, 'api', '2026-12-20T05:00:00Z', 'fake')`, f.brandID, ig.ID)

	r, st := f.viewer.report(f.brandID, day, day)
	if st != http.StatusOK {
		t.Fatalf("report: status %d, %s", st, f.viewer.body)
	}
	if r.Brand.ID != f.brandID || r.Period.From != day || r.Period.To != day {
		t.Errorf("brand and period: %+v", r)
	}
	// One Variant with two Posts is one Deliverable and two Posts, under one Variant and two channels.
	if r.DeliverableCount != 1 || r.PostCount != 2 || len(r.Variants) != 1 || len(r.Variants[0].Channels) != 2 {
		t.Fatalf("counts: %d Deliverable, %d Posts, %d Variants: %s", r.DeliverableCount, r.PostCount, len(r.Variants), f.viewer.body)
	}
	if v := r.Variants[0].Variant; v.ID != f.vs[0].VariantID || v.CoreMessage == "" || v.CampaignName == "" {
		t.Errorf("variant: %+v, want id %d", v, f.vs[0].VariantID)
	}
	if got := []string{r.Variants[0].Channels[0].Channel, r.Variants[0].Channels[1].Channel}; got[0] != "instagram" || got[1] != "tiktok" {
		t.Errorf("channels: %v", got)
	}

	igPost, _ := r.post("instagram")
	ttPost, _ := r.post("tiktok")
	if igPost.ID != ig.ID || igPost.Handle != f.account.Handle || igPost.PublishedAt == "" || len(igPost.Metrics) != 6 {
		t.Errorf("Instagram Post: %+v", igPost)
	}
	if ttPost.ID != tt.ID || ttPost.ExternalPostID != tiktokLink {
		t.Errorf("TikTok Post: %+v, want link %s", ttPost, tiktokLink)
	}
	value := func(p reportPostJSON, name string) string {
		m := p.metric(name)
		switch {
		case m.Reading == nil:
			return "no reading"
		case m.Reading.Value == nil:
			return "not available"
		}
		return fmt.Sprint(*m.Reading.Value)
	}
	for _, c := range []struct {
		post         reportPostJSON
		metric, want string
	}{
		{igPost, "views", "150"},              // the latest in the period: not 90 before it, not 100 earlier, not 999 after it
		{igPost, "likes", "0"},                // a measured 0 reads 0
		{igPost, "comments", "not available"}, // a later NULL wins and reads as not yet available
		{igPost, "shares", "no reading"},      // never submitted
		{igPost, "completion_rate", "no reading"},
		{ttPost, "views", "300"},
		{ttPost, "completion_rate", "45.5"},
		{ttPost, "likes", "no reading"},
	} {
		if got := value(c.post, c.metric); got != c.want {
			t.Errorf("%s of Post %d reads %s, want %s", c.metric, c.post.ID, got, c.want)
		}
	}
	if m := igPost.metric("views").Reading; m.Source != "manual" || m.MeasuredAt != measured2 {
		t.Errorf("source and measured time of the latest views: %+v", m)
	}

	// No cost anywhere, for any role including the Agency Admin, and nobody is named: a Client sees no staff email.
	for name, who := range map[string]*browser{"Client Viewer": f.viewer, "Agency Admin": f.admin, "Account Manager": f.manager} {
		if _, st := who.report(f.brandID, day, day); st != http.StatusOK || strings.Contains(strings.ToLower(who.body), "cost") {
			t.Errorf("%s: status %d, the report must hold no cost: %s", name, st, who.body)
		}
		if strings.Contains(who.body, "@mitra.test") {
			t.Errorf("%s: the report names a person: %s", name, who.body)
		}
	}

	// A period that holds only the later reading still lists the Post, published before it, with that reading and nothing else.
	r, _ = f.viewer.report(f.brandID, next, "2026-12-31")
	igPost, ok := r.post("instagram")
	if !ok || r.PostCount != 1 || value(igPost, "views") != "999" || igPost.metric("views").Reading.Source != "api" || value(igPost, "likes") != "no reading" {
		t.Errorf("later period: %+v, %s", igPost, f.viewer.body)
	}
	if _, ok := r.post("tiktok"); ok {
		t.Errorf("a Post published before the period with no reading in it is not in the report: %s", f.viewer.body)
	}

	// A period before the Posts, or after every reading, is empty.
	for _, p := range [][2]string{{"2026-11-01", "2026-11-30"}, {"2027-01-01", "2027-01-31"}} {
		if r, st := f.viewer.report(f.brandID, p[0], p[1]); st != http.StatusOK || r.PostCount != 0 || r.DeliverableCount != 0 || len(r.Variants) != 0 {
			t.Errorf("period %v: status %d, %s", p, st, f.viewer.body)
		}
	}
}

func TestAPeriodIsTwoDatesInOrder(t *testing.T) {
	f := newPublishFixture(t)
	for name, c := range map[string]struct{ from, to, field string }{
		"no from":          {"", day, "from"},
		"no to":            {day, "", "to"},
		"not a date":       {"kemarin", day, "from"},
		"a time, not date": {day, "2026-12-14T00:00:00Z", "to"},
		"from after to":    {next, day, "to"},
	} {
		if _, st := f.manager.report(f.brandID, c.from, c.to); st != http.StatusBadRequest || !strings.Contains(f.manager.body, `"fields":["`+c.field+`"]`) {
			t.Errorf("%s: status %d, %s, want 400 naming %s", name, st, f.manager.body, c.field)
		}
	}
	if _, st := f.manager.report(f.brandID, day, day); st != http.StatusOK {
		t.Errorf("one day is a period: status %d", st)
	}
}
