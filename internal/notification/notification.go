// Package notification is the in-app inbox: what people are told, on the page, about work that needs them. There is no
// email or push (M2 scope). A notification is only ever read by the person it was made for.
package notification

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
)

type Service struct {
	Pool *pgxpool.Pool
}

// The kinds of notification. The handoffs carry the names of the work queue's items (db/queries/work_queue.sql).
const (
	GenerationLimitReached = "generation_limit_reached"
	PurgeDeadline          = "purge_deadline"
	TakeFailed             = "take_failed"         // Take QC FAIL, to the Editors
	VideoFailed            = "video_failed"        // Final Video QC FAIL, to the Editors
	RevisionRequested      = "revision_requested"  // to the Editors
	PackageToDecide        = "package_to_decide"   // submitted, to the Brand Approvers the mandate selects
	PackageToSchedule      = "package_to_schedule" // approved, to whoever may schedule it, like the kinds below
	PublicationHold        = "publication_hold"
	ManualUpload           = "manual_upload" // a TikTok package is due and upload-ready
	TakedownTask           = "takedown_task"
)

// Handoff is an event that gives the next person something to do. Its Kind says which one of the subjects is set: TakeID, VideoVersionID,
// PackageVersionID or IntentID. ActorID is the person who caused it, who is not told; 0 is the platform.
type Handoff struct {
	Kind                                               string
	BrandID, ActorID                                   int64
	TakeID, VideoVersionID, PackageVersionID, IntentID int64
}

// Tell notifies the people who act next on h, by their roles and the Brand Mandate in force now. q is the transaction that records the
// event, so nobody is told of one that did not happen. Each person is told once per kind and subject, however often it is called.
func Tell(ctx context.Context, q *db.Queries, h Handoff) error {
	in, err := mandate.InForce(ctx, q, h.BrandID)
	if err != nil {
		return err
	}
	members, err := q.ListBrandMembers(ctx, h.BrandID)
	if err != nil {
		return err
	}
	var ids []int64
	for _, m := range members {
		var next bool
		switch h.Kind {
		case TakeFailed, VideoFailed, RevisionRequested:
			next = access.IsEditor(m.Roles)
		case PackageToDecide:
			next = access.AuthorizeBrand(m.Roles, access.DecidePackages) == nil && slices.ContainsFunc(in.BrandApprovers, func(p mandate.Person) bool { return p.ID == m.ID })
		default:
			next = access.AuthorizeScheduling(m.Roles, in.SelectsPublisher(m.ID)) == nil
		}
		if next && m.ID != h.ActorID {
			ids = append(ids, m.ID)
		}
	}
	id := func(n int64) pgtype.Int8 { return pgtype.Int8{Int64: n, Valid: n != 0} }
	return q.NotifyHandoff(ctx, db.NotifyHandoffParams{UserIds: ids, BrandID: h.BrandID, Kind: h.Kind, TakeID: id(h.TakeID), VideoVersionID: id(h.VideoVersionID),
		PackageVersionID: id(h.PackageVersionID), IntentID: id(h.IntentID)})
}

// Item names what a notification is about, so the page can say where to go: the Shot of a limit notification (ShotID, VersionID, Step) or of
// a failed Take (ShotID, VersionID), the Video Version of a Purge Deadline reminder (VideoVersionID, VideoVersion, Stage) or of a failed one
// (VideoVersionID, VideoVersion), or the package of the other kinds (PackageID, Channel, AccountHandle), with its Publication Intent for a
// hold, a manual upload and a Takedown Task (IntentID). The fields of the other kinds are zero.
type Item struct {
	ID                                                                      int64
	Kind, Step, Stage, BrandName, CampaignName, Channel, AccountHandle      string
	BrandID, CampaignID, AdID, VariantID, ShotID, VersionID, VideoVersionID int64
	PackageID, IntentID                                                     int64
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
	items, err := s.items(ctx, actor, false)
	if err != nil {
		return Inbox{}, err
	}
	unread, err := db.New(s.Pool).CountUnreadNotifications(ctx, db.CountUnreadNotificationsParams{UserID: actor.UserID, SeesEveryBrand: access.SeesEveryBrand(actor)})
	return Inbox{Unread: int(unread), Items: items}, err
}

// UnreadLimits lists the actor's unread generation-limit notifications, which are work until the limit is extended.
func (s *Service) UnreadLimits(ctx context.Context, actor access.Actor) ([]Item, error) {
	return s.items(ctx, actor, true)
}

func (s *Service) items(ctx context.Context, actor access.Actor, unreadLimits bool) ([]Item, error) {
	rows, err := db.New(s.Pool).ListNotifications(ctx, db.ListNotificationsParams{UserID: actor.UserID, SeesEveryBrand: access.SeesEveryBrand(actor), UnreadLimits: unreadLimits})
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(rows))
	for i, r := range rows {
		out[i] = Item{ID: r.ID, Kind: r.Kind, Step: r.Step.String, Stage: r.Stage.String, BrandName: r.BrandName, CampaignName: r.CampaignName, BrandID: r.BrandID, CampaignID: r.CampaignID, AdID: r.AdID, VariantID: r.VariantID, ShotID: r.ShotID.Int64,
			VersionID: r.VersionID.Int64, VideoVersionID: r.VideoVersionID.Int64, VariantPosition: int32(r.VariantPosition), ShotPosition: r.ShotPosition.Int32, VideoVersion: r.VideoVersion.Int32, CreatedAt: r.CreatedAt.Time,
			PackageID: r.PackageID.Int64, IntentID: r.IntentID.Int64, Channel: r.Channel.String, AccountHandle: r.AccountHandle.String}
		if r.ReadAt.Valid {
			out[i].ReadAt = &r.ReadAt.Time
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
