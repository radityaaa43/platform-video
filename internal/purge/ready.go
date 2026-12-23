package purge

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// ReasonRetentionEnded is why a Brand is on the "Siap dihapus permanen" list: its Client's Retention Policy has passed. A Video Version's reason is
// its Stage (StageDay5 or StageOverdue).
const ReasonRetentionEnded = "retention_ended"

// ReadyBrand is a Brand whose Client Retention Policy has passed and that still holds media. DueDate is the last day of retention.
type ReadyBrand struct {
	BrandID, ClientID     int64
	BrandName, ClientName string
	Reason                string
	DueDate               time.Time
}

// ReadyVideoVersion is a Video Version not Purged yet, from day 5 of its Purge Deadline.
type ReadyVideoVersion struct {
	BrandID, ID           int64
	Version               int32
	BrandName, ClientName string
	Reason                string // StageDay5 or StageOverdue
	Deadline              time.Time
}

// Ready is everything due for a Purge, computed on read.
type Ready struct {
	Brands        []ReadyBrand
	VideoVersions []ReadyVideoVersion
}

// Ready lists what is due for a Purge: Brands by Retention Policy and Video Versions by Purge Deadline. Agency Admin only. A Brand whose
// Client has either Retention Policy value empty is never listed.
func (s *Service) Ready(ctx context.Context, actor access.Actor) (Ready, error) {
	if err := access.Authorize(actor, access.ViewPurgeReady); err != nil {
		return Ready{}, err
	}
	q, now := db.New(s.Pool), s.now()
	// shortcut: "today" is the UTC date, not the Agency's, so a Brand shows up to 7 hours late (WIB); upgrade when the Agency sets a time zone.
	brands, err := q.ListRetentionEndedBrands(ctx, pgtype.Date{Time: now.UTC(), Valid: true})
	if err != nil {
		return Ready{}, err
	}
	vvs, err := q.ListVideoVersionsPastDay5(ctx, ts(now.Add(-day5After)))
	if err != nil {
		return Ready{}, err
	}
	out := Ready{Brands: []ReadyBrand{}, VideoVersions: []ReadyVideoVersion{}}
	for _, b := range brands {
		out.Brands = append(out.Brands, ReadyBrand{BrandID: b.BrandID, ClientID: b.ClientID, BrandName: b.BrandName, ClientName: b.ClientName,
			Reason: ReasonRetentionEnded, DueDate: b.DueDate.Time})
	}
	for _, v := range vvs {
		out.VideoVersions = append(out.VideoVersions, ReadyVideoVersion{BrandID: v.BrandID, ID: v.ID, Version: v.Version, BrandName: v.BrandName,
			ClientName: v.ClientName, Reason: Stage(v.FirstLiveAt.Time, now), Deadline: Deadline(v.FirstLiveAt.Time)})
	}
	return out, nil
}
