package publication

import (
	"context"
	"time"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// reportZone is the calendar a report's dates are read in. Indonesia keeps no daylight saving, so a fixed offset is exact.
// shortcut: one zone for every reader (Jakarta); take the zone from the request when a Brand reports for another country.
var reportZone = time.FixedZone("WIB", 7*60*60)

// ReportPost is a Post in a Performance Report with the latest reading of each metric measured in the period. It names no person
// and holds no cost.
type ReportPost struct {
	ID             int64
	Channel        string
	Handle         string
	ExternalPostID string
	PublishedAt    time.Time
	// LastSyncedAt is when the Post was last read successfully from the channel's Insights; nil when it never was.
	LastSyncedAt *time.Time
	Metrics      []MetricReading
}

// ReportChannel is the Posts of one Variant on one channel. Its values are never added to another channel's.
type ReportChannel struct {
	Channel string
	Posts   []ReportPost
}

// ReportVariant is a Deliverable: one Variant with its Posts by channel, however many Posts it has.
type ReportVariant struct {
	ID           int64
	Position     int
	AdID         int64
	CoreMessage  string
	CampaignID   int64
	CampaignName string
	Channels     []ReportChannel
}

// Report is the Performance Report of a Brand for a period of whole days, From and To included (YYYY-MM-DD).
type Report struct {
	Brand    db.GetBrandAccessRow
	From, To string
	Posts    int
	Variants []ReportVariant
}

// period reads two dates as the half-open span [start, end) of whole days, or an InvalidError naming the date that is wrong.
func period(from, to string) (time.Time, time.Time, error) {
	var bad []string
	start, err := time.ParseInLocation(time.DateOnly, from, reportZone)
	if err != nil {
		bad = append(bad, "from")
	}
	end, err := time.ParseInLocation(time.DateOnly, to, reportZone)
	if err != nil || len(bad) == 0 && end.Before(start) {
		bad = append(bad, "to")
	}
	if len(bad) > 0 {
		return time.Time{}, time.Time{}, &InvalidError{Fields: bad}
	}
	return start, end.AddDate(0, 0, 1), nil
}

// Report reads the Performance Report of a Brand: the Posts published in the period or holding a reading measured in it, by Variant
// and channel, each metric as its latest reading measured in the period.
func (s *Service) Report(ctx context.Context, actor access.Actor, brandID int64, from, to string) (Report, error) {
	q := db.New(s.Pool)
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return Report{}, err
	}
	if err := access.AuthorizeReport(actor, brand.HeldRoles); err != nil {
		return Report{}, err
	}
	start, end, err := period(from, to)
	if err != nil {
		return Report{}, err
	}
	postRows, err := q.ListReportPosts(ctx, db.ListReportPostsParams{BrandID: brandID, PeriodStart: timestamptz(start), PeriodEnd: timestamptz(end)})
	if err != nil {
		return Report{}, err
	}
	readingRows, err := q.ListReportReadings(ctx, db.ListReportReadingsParams{BrandID: brandID, PeriodStart: timestamptz(start), PeriodEnd: timestamptz(end)})
	if err != nil {
		return Report{}, err
	}
	syncRows, err := q.ListReportSyncs(ctx, brandID)
	if err != nil {
		return Report{}, err
	}
	synced := map[int64]time.Time{}
	for _, r := range syncRows {
		synced[r.IntentID] = r.LastSyncedAt.Time.UTC()
	}
	type key struct {
		intent int64
		metric string
	}
	readings := map[key]*Reading{}
	for _, r := range readingRows {
		rd := &Reading{Source: r.Source, MeasuredAt: r.MeasuredAt.Time.UTC()}
		if r.Value.Valid {
			f, err := r.Value.Float64Value()
			if err != nil {
				return Report{}, err
			}
			rd.Value = &f.Float64
		}
		readings[key{r.IntentID, r.Metric}] = rd
	}

	out := Report{Brand: brand, From: from, To: to, Posts: len(postRows)}
	for _, r := range postRows { // ordered by Variant, then channel, so each group is a run
		if n := len(out.Variants); n == 0 || out.Variants[n-1].ID != r.VariantID {
			out.Variants = append(out.Variants, ReportVariant{ID: r.VariantID, Position: int(r.VariantPosition), AdID: r.AdID, CoreMessage: r.CoreMessage, CampaignID: r.CampaignID, CampaignName: r.CampaignName})
		}
		v := &out.Variants[len(out.Variants)-1]
		if n := len(v.Channels); n == 0 || v.Channels[n-1].Channel != r.Channel {
			v.Channels = append(v.Channels, ReportChannel{Channel: r.Channel})
		}
		c := &v.Channels[len(v.Channels)-1]
		post := ReportPost{ID: r.ID, Channel: r.Channel, Handle: r.Handle, ExternalPostID: r.ExternalPostID.String, PublishedAt: r.PublishedAt.Time.UTC()}
		if t, ok := synced[r.ID]; ok {
			post.LastSyncedAt = &t
		}
		for _, m := range Metrics {
			post.Metrics = append(post.Metrics, MetricReading{Metric: m, Reading: readings[key{r.ID, m}]})
		}
		c.Posts = append(c.Posts, post)
	}
	return out, nil
}
