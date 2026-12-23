package publication

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

// Metrics are the readings a Post has, in the order a page lists them.
var Metrics = []string{"views", "likes", "comments", "shares", "saves", "completion_rate"}

// InvalidError lists the fields of a metric entry that failed validation, by their JSON names (a metric, or measuredAt).
type InvalidError struct{ Fields []string }

func (e *InvalidError) Error() string { return "invalid metrics: " + strings.Join(e.Fields, ", ") }

var (
	// A count is a whole number; a completion rate is 0 to 100 with at most one decimal. Anything else, a sign, an exponent or text
	// included, does not match.
	countPattern = regexp.MustCompile(`^\d{1,12}$`)
	ratePattern  = regexp.MustCompile(`^(?:\d{1,2}(?:\.\d)?|100(?:\.0)?)$`)
)

// MetricsInput is one manual entry: when the numbers were measured (RFC 3339) and a value per metric. A metric with the JSON value
// null is recorded as not yet available; a metric left out is not recorded at all.
type MetricsInput struct {
	MeasuredAt string
	Metrics    map[string]json.RawMessage
}

// Reading is the latest reading of one metric of a Post. A nil Value is "not yet available".
type Reading struct {
	Value      *float64
	Source     string // "manual" or "api"
	MeasuredAt time.Time
	RecordedAt time.Time
	EnteredBy  string // the email of the person who entered a manual reading
	Adapter    string // the adapter that read an api reading
}

// MetricReading is a metric and its latest reading, nil when no reading was ever submitted.
type MetricReading struct {
	Metric  string
	Reading *Reading
}

// Post is a live Publication Intent with the latest reading of each metric.
type Post struct {
	Brand           db.GetBrandAccessRow
	CanEnterMetrics bool
	Intent          Intent
	Metrics         []MetricReading
}

// parse checks the entry and returns the measured time and the text of each submitted value, "" for NULL, in Metrics order.
func (in MetricsInput) parse(now time.Time) (time.Time, map[string]string, error) {
	var bad []string
	measured, err := time.Parse(time.RFC3339, in.MeasuredAt)
	if err != nil || measured.After(now.Add(5*time.Minute)) { // a little slack for clocks that differ
		bad = append(bad, "measuredAt")
	}
	values := map[string]string{}
	for _, m := range Metrics {
		raw, ok := in.Metrics[m]
		if !ok {
			continue
		}
		text := strings.TrimSpace(string(raw))
		pattern := countPattern
		if m == "completion_rate" {
			pattern = ratePattern
		}
		switch {
		case text == "null":
			values[m] = ""
		case pattern.MatchString(text):
			values[m] = text
		default:
			bad = append(bad, m)
		}
	}
	unknown := []string{}
	for m := range in.Metrics {
		if !slices.Contains(Metrics, m) {
			unknown = append(unknown, m)
		}
	}
	slices.Sort(unknown)
	bad = append(bad, unknown...)
	if len(in.Metrics) == 0 {
		bad = append(bad, "metrics")
	}
	if len(bad) > 0 {
		return time.Time{}, nil, &InvalidError{Fields: bad}
	}
	return measured, values, nil
}

// livePost returns the intent of the Brand if it is a Post: published, with its post ID. Anything else is as missing as an unknown ID.
func livePost(ctx context.Context, q *db.Queries, brandID, intentID int64) error {
	rows, err := q.ListIntents(ctx, db.ListIntentsParams{BrandID: brandID, IntentID: pgtype.Int8{Int64: intentID, Valid: true}})
	if err != nil {
		return err
	}
	if len(rows) == 0 || rows[0].Status != "published" || !rows[0].ExternalPostID.Valid {
		return access.ErrNotVisible
	}
	return nil
}

// GetPost reads a Post with the latest reading of each metric, for anyone who may see the Brand's Publication Intents.
func (s *Service) GetPost(ctx context.Context, actor access.Actor, brandID, intentID int64) (Post, error) {
	q := db.New(s.Pool)
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return Post{}, err
	}
	if err := access.AuthorizeBrand(brand.HeldRoles, access.ReadPublication); err != nil {
		return Post{}, err
	}
	if err := livePost(ctx, q, brandID, intentID); err != nil {
		return Post{}, err
	}
	intent, err := s.oneIntent(ctx, brandID, intentID)
	if err != nil {
		return Post{}, err
	}
	rows, err := q.LatestMetricSnapshots(ctx, db.LatestMetricSnapshotsParams{IntentID: intentID, BrandID: brandID})
	if err != nil {
		return Post{}, err
	}
	staff := access.AuthorizeBrand(brand.HeldRoles, access.ReadProductionNotes) == nil // who entered a reading is for Agency staff
	post := Post{Brand: brand, CanEnterMetrics: access.AuthorizeBrand(brand.HeldRoles, access.EnterMetrics) == nil, Intent: intent}
	for _, m := range Metrics {
		mr := MetricReading{Metric: m}
		for _, r := range rows {
			if r.Metric != m {
				continue
			}
			rd := &Reading{Source: r.Source, MeasuredAt: r.MeasuredAt.Time.UTC(), RecordedAt: r.RecordedAt.Time.UTC(), EnteredBy: r.EnteredBy.String, Adapter: r.Adapter.String}
			if !staff {
				rd.EnteredBy = ""
			}
			if r.Value.Valid {
				f, err := r.Value.Float64Value()
				if err != nil {
					return Post{}, err
				}
				rd.Value = &f.Float64
			}
			mr.Reading = rd
		}
		post.Metrics = append(post.Metrics, mr)
	}
	return post, nil
}

// RecordMetrics appends one Metric Snapshot per submitted metric of a Post, in one transaction: an invalid value, or a failure, writes
// none. Earlier snapshots are never changed; a correction is a new row.
func (s *Service) RecordMetrics(ctx context.Context, actor access.Actor, brandID, intentID int64, in MetricsInput) (Post, error) {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorize(ctx, q, actor, brandID, access.EnterMetrics); err != nil {
			return err
		}
		if err := livePost(ctx, q, brandID, intentID); err != nil {
			return err
		}
		measured, values, err := in.parse(s.now())
		if err != nil {
			return err
		}
		recorded := s.now()
		saved := []string{}
		for _, m := range Metrics {
			v, ok := values[m]
			if !ok {
				continue
			}
			if err := q.InsertManualMetricSnapshot(ctx, db.InsertManualMetricSnapshotParams{
				BrandID: brandID, IntentID: intentID, Metric: m, Value: text(v), MeasuredAt: timestamptz(measured), RecordedAt: timestamptz(recorded), EnteredBy: pgtype.Int8{Int64: actor.UserID, Valid: true},
			}); err != nil {
				return err
			}
			saved = append(saved, m)
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "metric_snapshots.recorded", Brand: brandID, SubjectType: "publication_intent", SubjectID: intentID,
			Metadata: map[string]string{"metrics": strings.Join(saved, ","), "measured_at": measured.UTC().Format(time.RFC3339), "source": "manual"}})
	})
	if err != nil {
		return Post{}, err
	}
	return s.GetPost(ctx, actor, brandID, intentID)
}
