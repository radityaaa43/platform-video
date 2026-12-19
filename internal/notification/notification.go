// Package notification is the in-app inbox: what people are told, on the page, about work that needs them. There is no
// email or push (M2 scope). A notification is only ever read by the person it was made for.
package notification

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

type Service struct {
	Pool *pgxpool.Pool
}

// The kinds of notification.
const (
	GenerationLimitReached = "generation_limit_reached"
	PurgeDeadline          = "purge_deadline"
)

// Item names what a notification is about, so the page can say where to go: the Shot of a limit notification (ShotID, VersionID, Step), or
// the Video Version of a Purge Deadline reminder (VideoVersionID, VideoVersion, Stage); the fields of the other kind are zero.
type Item struct {
	ID                                                                      int64
	Kind, Step, Stage, BrandName, CampaignName                              string
	BrandID, CampaignID, AdID, VariantID, ShotID, VersionID, VideoVersionID int64
	VariantPosition, ShotPosition, VideoVersion                             int32
	CreatedAt                                                               time.Time
	ReadAt                                                                  *time.Time
}

// Inbox is a person's newest notifications and how many of all of theirs are unread.
type Inbox struct {
	Unread int
	Items  []Item
}

func (s *Service) List(ctx context.Context, actor access.Actor) (Inbox, error) {
	q := db.New(s.Pool)
	rows, err := q.ListNotifications(ctx, db.ListNotificationsParams{UserID: actor.UserID, SeesEveryBrand: access.SeesEveryBrand(actor)})
	if err != nil {
		return Inbox{}, err
	}
	unread, err := q.CountUnreadNotifications(ctx, db.CountUnreadNotificationsParams{UserID: actor.UserID, SeesEveryBrand: access.SeesEveryBrand(actor)})
	if err != nil {
		return Inbox{}, err
	}
	out := Inbox{Unread: int(unread), Items: make([]Item, len(rows))}
	for i, r := range rows {
		out.Items[i] = Item{ID: r.ID, Kind: r.Kind, Step: r.Step.String, Stage: r.Stage.String, BrandName: r.BrandName, CampaignName: r.CampaignName, BrandID: r.BrandID, CampaignID: r.CampaignID, AdID: r.AdID, VariantID: r.VariantID, ShotID: r.ShotID.Int64,
			VersionID: r.VersionID.Int64, VideoVersionID: r.VideoVersionID.Int64, VariantPosition: int32(r.VariantPosition), ShotPosition: r.ShotPosition.Int32, VideoVersion: r.VideoVersion.Int32, CreatedAt: r.CreatedAt.Time}
		if r.ReadAt.Valid {
			out.Items[i].ReadAt = &r.ReadAt.Time
		}
	}
	return out, nil
}

// MarkRead marks one of the person's own notifications read; another person's is as missing as an unknown one.
func (s *Service) MarkRead(ctx context.Context, actor access.Actor, id int64) error {
	n, err := db.New(s.Pool).MarkNotificationRead(ctx, db.MarkNotificationReadParams{ID: id, UserID: actor.UserID})
	if err == nil && n == 0 {
		err = access.ErrNotVisible
	}
	return err
}
