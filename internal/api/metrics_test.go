package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Ticket #146 (spec #145): a Publisher or Account Manager enters Metric Snapshots by hand on the Post page. Each save appends one
// snapshot per submitted metric in one transaction and never changes an earlier one; an empty field is NULL (not yet available), which
// is not a measured 0. Everything is driven through the HTTP API against real PostgreSQL.

type metricReadingJSON struct {
	Metric  string `json:"metric"`
	Reading *struct {
		Value      *float64 `json:"value"`
		Source     string   `json:"source"`
		MeasuredAt string   `json:"measuredAt"`
		RecordedAt string   `json:"recordedAt"`
		EnteredBy  string   `json:"enteredBy"`
	} `json:"reading"`
}

type postJSON struct {
	Brand           brandJSON           `json:"brand"`
	CanEnterMetrics bool                `json:"canEnterMetrics"`
	Post            intentJSON          `json:"post"`
	Metrics         []metricReadingJSON `json:"metrics"`
}

func (p postJSON) metric(name string) metricReadingJSON {
	for _, m := range p.Metrics {
		if m.Metric == name {
			return m
		}
	}
	return metricReadingJSON{}
}

func (b *browser) post(brandID, intentID int64) (postJSON, int) {
	b.e.t.Helper()
	var p postJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/posts/%d", brandID, intentID), nil, &p)
	return p, st
}

// enterMetrics saves metrics (name to a number, nil for an empty field) measured at measuredAt.
func (b *browser) enterMetrics(brandID, intentID int64, measuredAt string, metrics map[string]any) (postJSON, int) {
	b.e.t.Helper()
	var p postJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/posts/%d/metric-snapshots", brandID, intentID), map[string]any{"measuredAt": measuredAt, "metrics": metrics}, &p)
	return p, st
}

// snapshotValues lists the stored values of a metric of a Post, oldest first; a NULL reads as -1.
func (f *publishFixture) snapshotValues(intentID int64, metric string) []float64 {
	f.e.t.Helper()
	rows, err := f.e.pool.Query(f.e.t.Context(), `SELECT COALESCE(value, -1)::float8 FROM metric_snapshots WHERE intent_id = $1 AND metric = $2 ORDER BY id`, intentID, metric)
	if err != nil {
		f.e.t.Fatal(err)
	}
	defer rows.Close()
	var out []float64
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			f.e.t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func (f *publishFixture) snapshotCount(intentID int64) int {
	f.e.t.Helper()
	var n int
	if err := f.e.pool.QueryRow(f.e.t.Context(), `SELECT count(*) FROM metric_snapshots WHERE intent_id = $1`, intentID).Scan(&n); err != nil {
		f.e.t.Fatal(err)
	}
	return n
}

// livePost schedules the first Variant's package and lets the worker publish it, so there is a Post (a live intent with a post ID).
func (f *publishFixture) livePost() intentJSON {
	f.e.t.Helper()
	i := f.scheduled(f.vs[0])
	f.clock.set(sendTime)
	f.startWorker()
	return f.waitFor(i.ID, "published")
}

const (
	measured1 = "2026-12-14T07:00:00Z"
	measured2 = "2026-12-14T08:00:00Z"
	measured0 = "2026-12-14T06:00:00Z"
)

func TestOneSaveWritesOneSnapshotPerSubmittedMetricAndEmptyIsNotZero(t *testing.T) {
	f := newPublishFixture(t)
	post := f.livePost()

	got, st := f.publisher.enterMetrics(f.brandID, post.ID, measured1, map[string]any{"views": 1200, "likes": 0, "comments": nil, "completion_rate": 45.5})
	if st != http.StatusCreated {
		t.Fatalf("save: status %d, %s", st, f.publisher.body)
	}
	if n := f.snapshotCount(post.ID); n != 4 {
		t.Errorf("one row per submitted metric: %d rows, want 4", n)
	}
	for name, want := range map[string]float64{"views": 1200, "likes": 0, "completion_rate": 45.5} {
		m := got.metric(name)
		if m.Reading == nil || m.Reading.Value == nil || *m.Reading.Value != want {
			t.Errorf("%s reads %+v, want %v", name, m.Reading, want)
		}
	}
	if m := got.metric("comments"); m.Reading == nil || m.Reading.Value != nil {
		t.Errorf("an empty field reads as recorded but not yet available: %+v", m.Reading)
	}
	for _, name := range []string{"shares", "saves"} {
		if m := got.metric(name); m.Reading != nil {
			t.Errorf("%s was not submitted, so it has no reading: %+v", name, m.Reading)
		}
	}
	if len(got.Metrics) != 6 {
		t.Errorf("every metric is listed, read or not: %d", len(got.Metrics))
	}
	if r := got.metric("views").Reading; r.Source != "manual" || r.MeasuredAt != measured1 || r.EnteredBy != "publisher@mitra.test" || r.RecordedAt == "" {
		t.Errorf("views reading: %+v", r)
	}
	if n := f.e.auditActions(f.brandID, "metric_snapshots."); len(n) != 1 || n[0] != "metric_snapshots.recorded" {
		t.Errorf("a save is audited once: %v", n)
	}

	// The Post page reads the same latest values.
	read, st := f.manager.post(f.brandID, post.ID)
	if st != http.StatusOK || read.Post.ID != post.ID || read.Post.Account.Channel != "instagram" || read.metric("views").Reading == nil || !read.CanEnterMetrics {
		t.Errorf("Account Manager reads the Post: status %d, %+v", st, read)
	}
}

func TestAnInvalidValueInTheSetWritesNothing(t *testing.T) {
	f := newPublishFixture(t)
	post := f.livePost()
	for name, c := range map[string]struct {
		metrics map[string]any
		at      string
		field   string
	}{
		"a negative count":                  {map[string]any{"views": 10, "likes": -1}, measured1, "likes"},
		"a fractional count":                {map[string]any{"views": 10, "shares": 2.5}, measured1, "shares"},
		"a count as text":                   {map[string]any{"views": "10"}, measured1, "views"},
		"completion rate above 100":         {map[string]any{"views": 10, "completion_rate": 100.1}, measured1, "completion_rate"},
		"completion rate below 0":           {map[string]any{"views": 10, "completion_rate": -0.1}, measured1, "completion_rate"},
		"completion rate with two decimals": {map[string]any{"views": 10, "completion_rate": 12.34}, measured1, "completion_rate"},
		"an unknown metric":                 {map[string]any{"views": 10, "conversions": 3}, measured1, "conversions"},
		"nothing to save":                   {map[string]any{}, measured1, "metrics"},
		"no measured time":                  {map[string]any{"views": 10}, "", "measuredAt"},
		"a measured time in the future":     {map[string]any{"views": 10}, "2026-12-14T10:00:00Z", "measuredAt"},
	} {
		if _, st := f.publisher.enterMetrics(f.brandID, post.ID, c.at, c.metrics); st != http.StatusBadRequest || !strings.Contains(f.publisher.body, `"fields":["`+c.field+`"]`) {
			t.Errorf("%s: status %d, %s, want 400 naming %s", name, st, f.publisher.body, c.field)
		}
	}
	if n := f.snapshotCount(post.ID); n != 0 {
		t.Errorf("refused saves wrote %d rows, want none", n)
	}

	// The edges are valid: 0 and 100 for the rate, one decimal, and a count of zero.
	if _, st := f.publisher.enterMetrics(f.brandID, post.ID, measured1, map[string]any{"views": 0, "completion_rate": 100}); st != http.StatusCreated {
		t.Errorf("0 views and 100%% completion: status %d, %s", st, f.publisher.body)
	}
	if _, st := f.publisher.enterMetrics(f.brandID, post.ID, measured1, map[string]any{"completion_rate": 0.1}); st != http.StatusCreated {
		t.Errorf("0.1%% completion: status %d, %s", st, f.publisher.body)
	}
}

func TestACorrectionAddsRowsAndLeavesEarlierSnapshotsUnchanged(t *testing.T) {
	f := newPublishFixture(t)
	post := f.livePost()
	if _, st := f.publisher.enterMetrics(f.brandID, post.ID, measured1, map[string]any{"views": 100, "likes": 5}); st != http.StatusCreated {
		t.Fatalf("first save: status %d, %s", st, f.publisher.body)
	}
	got, st := f.manager.enterMetrics(f.brandID, post.ID, measured2, map[string]any{"views": 150})
	if st != http.StatusCreated {
		t.Fatalf("correction: status %d, %s", st, f.manager.body)
	}
	if v := got.metric("views").Reading; v == nil || *v.Value != 150 || v.EnteredBy != "manager@mitra.test" {
		t.Errorf("the later measurement is the latest reading: %+v", v)
	}
	if l := got.metric("likes").Reading; l == nil || *l.Value != 5 {
		t.Errorf("a metric left out of the correction keeps its reading: %+v", l)
	}
	if v := f.snapshotValues(post.ID, "views"); len(v) != 2 || v[0] != 100 || v[1] != 150 {
		t.Errorf("views rows: %v, want the first row kept and a second added", v)
	}

	// A late entry of an earlier measurement is kept but does not replace the later reading.
	got, st = f.publisher.enterMetrics(f.brandID, post.ID, measured0, map[string]any{"views": 90})
	if st != http.StatusCreated || *got.metric("views").Reading.Value != 150 {
		t.Errorf("late entry: status %d, views %+v", st, got.metric("views").Reading)
	}
	if v := f.snapshotValues(post.ID, "views"); len(v) != 3 {
		t.Errorf("views rows: %v", v)
	}

	// A value corrected to "not available" is a new NULL row, which then reads as not yet available.
	got, _ = f.publisher.enterMetrics(f.brandID, post.ID, "2026-12-14T08:30:00Z", map[string]any{"views": nil})
	if r := got.metric("views").Reading; r == nil || r.Value != nil {
		t.Errorf("a later empty reading wins: %+v", r)
	}
	if v := f.snapshotValues(post.ID, "views"); len(v) != 4 || v[3] != -1 {
		t.Errorf("views rows: %v", v)
	}
}

func TestOnlyAssignedPublishersAndAccountManagersEnterMetrics(t *testing.T) {
	f := newPublishFixture(t)
	i := f.scheduled(f.vs[0]) // scheduled but not live: not yet a Post
	body := map[string]any{"views": 1}
	if _, st := f.publisher.enterMetrics(f.brandID, i.ID, measured1, body); st != http.StatusNotFound {
		t.Errorf("metrics for an intent that is not live: status %d, want 404", st)
	}
	if _, st := f.publisher.post(f.brandID, i.ID); st != http.StatusNotFound {
		t.Errorf("reading an intent that is not live: status %d, want 404", st)
	}
	f.clock.set(sendTime)
	f.startWorker()
	post := f.waitFor(i.ID, "published")

	for name, who := range map[string]*browser{"Editor": f.other, "QC Reviewer": f.qc, "Brand Approver": f.approvers[0], "Client Viewer": f.viewer} {
		if _, st := who.enterMetrics(f.brandID, post.ID, measured1, body); st != http.StatusForbidden {
			t.Errorf("%s saves metrics: status %d, want 403", name, st)
		}
	}
	// Reading the Post follows the publication rules: every role but Client Viewer; only the two enter metrics.
	for name, who := range map[string]*browser{"Editor": f.other, "QC Reviewer": f.qc, "Brand Approver": f.approvers[0]} {
		if p, st := who.post(f.brandID, post.ID); st != http.StatusOK || p.CanEnterMetrics {
			t.Errorf("%s reads the Post: status %d, canEnterMetrics %v", name, st, p.CanEnterMetrics)
		}
	}
	if _, st := f.viewer.post(f.brandID, post.ID); st != http.StatusForbidden {
		t.Errorf("Client Viewer reads the Post through the publication route: status %d, want 403", st)
	}

	// Someone with no assignment to the Brand, an Agency Admin included, and an assignment on another Brand only.
	elsewhere := f.admin.createBrand(f.admin.createClient("Klien Lain").ID, "Brand Lain")
	stranger := f.e.joined(f.admin, elsewhere.ID, "stranger@mitra.test", "publisher")
	for name, who := range map[string]*browser{"Agency Admin without assignment": f.admin, "Publisher of another Brand": stranger} {
		if _, st := who.enterMetrics(f.brandID, post.ID, measured1, body); st != http.StatusNotFound {
			t.Errorf("%s saves metrics: status %d, want 404", name, st)
		}
		if _, st := who.post(f.brandID, post.ID); st != http.StatusNotFound {
			t.Errorf("%s reads the Post: status %d, want 404", name, st)
		}
	}
	// A Post of this Brand asked for through another Brand is as missing as an unknown one.
	if _, st := stranger.enterMetrics(elsewhere.ID, post.ID, measured1, body); st != http.StatusNotFound {
		t.Errorf("another Brand's Post through the stranger's own Brand: status %d, want 404", st)
	}
	if n := f.snapshotCount(post.ID); n != 0 {
		t.Errorf("refused saves wrote %d rows", n)
	}

	for name, who := range map[string]*browser{"Publisher": f.publisher, "Account Manager": f.manager} {
		if _, st := who.enterMetrics(f.brandID, post.ID, measured1, body); st != http.StatusCreated {
			t.Errorf("%s saves metrics: status %d, %s", name, st, who.body)
		}
	}
}

func TestARevokedPublisherIsRefusedOnTheNextMetricSave(t *testing.T) {
	f := newPublishFixture(t)
	post := f.livePost()
	second := f.e.joined(f.admin, f.brandID, "publisher2@mitra.test", "publisher")
	if _, st := second.enterMetrics(f.brandID, post.ID, measured1, map[string]any{"views": 1}); st != http.StatusCreated {
		t.Fatalf("save while assigned: status %d, %s", st, second.body)
	}
	if st := f.admin.unassign(f.brandID, f.e.userID("publisher2@mitra.test"), "publisher"); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	if _, st := second.enterMetrics(f.brandID, post.ID, measured2, map[string]any{"views": 2}); st != http.StatusNotFound {
		t.Errorf("save after the revocation: status %d, want 404", st)
	}
	if _, st := second.post(f.brandID, post.ID); st != http.StatusNotFound {
		t.Errorf("read after the revocation: status %d, want 404", st)
	}
	if v := f.snapshotValues(post.ID, "views"); len(v) != 1 {
		t.Errorf("views rows: %v", v)
	}
}
