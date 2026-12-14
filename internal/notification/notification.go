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

// Item names the Shot a limit notification is about, so the page can say where to go.
type Item struct {
	ID                                                      int64
	Kind, Step, BrandName, CampaignName                     string
	BrandID, CampaignID, AdID, VariantID, ShotID, VersionID int64
	VariantPosition, ShotPosition                           int32
	CreatedAt                                               time.Time
	ReadAt                                                  *time.Time
}

// Inbox is a person's newest notifications and how many of all of theirs are unread.
type Inbox struct {
	Unread int
	Items  []Item
}

func (s *Service) List(ctx context.Context, actor access.Actor) (Inbox, error) {
	q := db.New(s.Pool)
	rows, err := q.ListNotifications(ctx, actor.UserID)
	if err != nil {
		return Inbox{}, err
	}
	unread, err := q.CountUnreadNotifications(ctx, actor.UserID)
	if err != nil {
		return Inbox{}, err
	}
	out := Inbox{Unread: int(unread), Items: make([]Item, len(rows))}
	for i, r := range rows {
		out.Items[i] = Item{ID: r.ID, Kind: r.Kind, Step: r.Step, BrandName: r.BrandName, CampaignName: r.CampaignName, BrandID: r.BrandID, CampaignID: r.CampaignID, AdID: r.AdID, VariantID: r.VariantID, ShotID: r.ShotID,
			VersionID: r.VersionID, VariantPosition: int32(r.VariantPosition), ShotPosition: int32(r.ShotPosition), CreatedAt: r.CreatedAt.Time}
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
