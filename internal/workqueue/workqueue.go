// Package workqueue answers "what do I do now": the work waiting for a person, per role, each item with the page that
// holds it. It owns no data; it reads what QC, storyboards, publication and notifications already keep, and only in the Brands where the
// person holds a Brand Assignment whose role may act on it.
package workqueue

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/notification"
	"github.com/radityaaa43/platform-video/internal/qc"
)

// The kinds of item. The page tells each kind how to word itself and where it links.
const (
	TakeQC          = "take_qc"           // Takes waiting for QC, one item per Brand
	FinalVideoQC    = "final_video_qc"    // Video Versions waiting for Final Video QC, one item per Brand
	StoryboardDraft = "storyboard_draft"  // a draft Storyboard Version to lock, one item per Variant
	ShotWithoutPass = "shot_without_pass" // Shots of a locked Variant without a PASS Take, one item per Variant
	UnreadNotice    = "notification"      // an unread generation-limit notification, one item per notification
	PurgeOverdue    = "purge_overdue"     // a Video Version past its Purge Deadline and not Purged, one item per Video Version, for an Agency Admin

	// The handoffs between roles (db/queries/work_queue.sql says when each one waits). One item per package or Publication Intent unless said otherwise.
	TakedownTask              = "takedown_task"               // an open Takedown Task, for who may publish
	PackageToDecide           = "package_to_decide"           // a submitted package waiting for this Brand Approver
	PublicationHold           = "publication_hold"            // a held Publication Intent nobody scheduled again, for who may publish
	ManualUpload              = "manual_upload"               // an upload-ready TikTok package to post and record, for who may publish
	PackageToSchedule         = "package_to_schedule"         // an approved package, for who may publish
	RevisionRequested         = "revision_requested"          // a Revision Request to answer with a new version
	PackageToSubmit           = "package_to_submit"           // a draft package
	TakeToSelect              = "take_to_select"              // Shots of a locked Variant with a PASS Take but no Selected Take, one item per Variant
	CampaignWithoutStoryboard = "campaign_without_storyboard" // one item per Campaign
)

// Item is one thing to do. The Campaign, Ad, Variant and Shot fields are zero for a kind that does not point at one.
type Item struct {
	Kind                                         string
	Count                                        int
	BrandID, CampaignID, AdID, VariantID, ShotID int64
	BrandName, CampaignName                      string
	VariantPosition, ShotPosition                int32
	More                                         bool // QC kinds only: more wait than the QC queue lists, so Count is a lower bound
	VideoVersionID                               int64
	VideoVersion                                 int32 // PurgeOverdue only: the Video Version's number
	PackageID, IntentID                          int64 // the package kinds; IntentID only where the item is a Publication Intent
	CoreMessage, Channel, AccountHandle          string
}

type Service struct {
	Pool  *pgxpool.Pool
	QC    *qc.Service
	Notes *notification.Service
}

// Queue lists the actor's work: the Takes and Video Versions they may review, the drafts and Shots an Editor or Account Manager works on,
// every handoff from one role to the next that waits for them, and their unread notifications. A role that may do none of it gets an empty list.
func (s *Service) Queue(ctx context.Context, actor access.Actor) ([]Item, error) {
	out := []Item{}
	q := db.New(s.Pool)

	takes, more, err := s.QC.Queue(ctx, actor)
	if err != nil {
		return nil, err
	}
	index := map[string]int{} // kind and Brand to the item's position in out
	count := func(kind string, brandID int64, brandName string, more bool) {
		key := fmt.Sprint(kind, brandID)
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, Item{Kind: kind, BrandID: brandID, BrandName: brandName, More: more})
		}
		out[i].Count++
	}
	for _, t := range takes {
		if t.CanReview { // Segregation of Duties: a Take the person made is someone else's to review
			count(TakeQC, t.BrandID.Int64, t.BrandName, more)
		}
	}
	videos, more, err := s.QC.FinalQueue(ctx, actor)
	if err != nil {
		return nil, err
	}
	for _, v := range videos {
		if v.CanReview { // likewise an External Finish the person uploaded
			count(FinalVideoQC, v.BrandID, v.BrandName, more)
		}
	}

	roles := access.RolesFor(access.ManageStoryboards)
	drafts, err := q.ListDraftStoryboardVersions(ctx, db.ListDraftStoryboardVersionsParams{UserID: actor.UserID, Roles: roles})
	if err != nil {
		return nil, err
	}
	for _, d := range drafts {
		out = append(out, Item{Kind: StoryboardDraft, Count: 1, BrandID: d.BrandID, BrandName: d.BrandName, CampaignID: d.CampaignID, CampaignName: d.CampaignName,
			AdID: d.AdID, VariantID: d.VariantID, VariantPosition: int32(d.VariantPosition)})
	}
	stuck, err := q.ListVariantsWithShotsWithoutPassTake(ctx, db.ListVariantsWithShotsWithoutPassTakeParams{UserID: actor.UserID, Roles: roles})
	if err != nil {
		return nil, err
	}
	for _, v := range stuck {
		out = append(out, Item{Kind: ShotWithoutPass, Count: int(v.Shots), BrandID: v.BrandID, BrandName: v.BrandName, CampaignID: v.CampaignID, CampaignName: v.CampaignName,
			AdID: v.AdID, VariantID: v.VariantID, VariantPosition: int32(v.VariantPosition)})
	}

	handoffs, err := q.ListHandoffs(ctx, db.ListHandoffsParams{UserID: actor.UserID, StoryboardRoles: roles, PackageRoles: access.RolesFor(access.ManagePackages),
		PublishRoles: access.RolesFor(access.SchedulePublication), DecideRoles: access.RolesFor(access.DecidePackages)})
	if err != nil {
		return nil, err
	}
	for _, h := range handoffs {
		out = append(out, Item{Kind: h.Kind, Count: int(h.Amount), BrandID: h.BrandID, BrandName: h.BrandName, CampaignID: h.CampaignID, CampaignName: h.CampaignName,
			AdID: h.AdID, VariantID: h.VariantID, VariantPosition: h.VariantPosition, PackageID: h.PackageID, IntentID: h.IntentID,
			CoreMessage: h.CoreMessage, Channel: h.Channel, AccountHandle: h.AccountHandle})
	}

	inbox, err := s.Notes.List(ctx, actor)
	if err != nil {
		return nil, err
	}
	for _, n := range inbox.Items {
		if n.ReadAt == nil && n.Kind == notification.GenerationLimitReached {
			out = append(out, Item{Kind: UnreadNotice, Count: 1, BrandID: n.BrandID, BrandName: n.BrandName, CampaignID: n.CampaignID, CampaignName: n.CampaignName,
				AdID: n.AdID, VariantID: n.VariantID, VariantPosition: n.VariantPosition, ShotID: n.ShotID, ShotPosition: n.ShotPosition})
		}
	}
	if access.SeesEveryBrand(actor) { // the overdue reminder is only ever sent to Agency Admins; one who lost the role keeps none of the work
		overdue, err := q.ListOverduePurges(ctx, actor.UserID)
		if err != nil {
			return nil, err
		}
		for _, o := range overdue {
			out = append(out, Item{Kind: PurgeOverdue, Count: 1, BrandID: o.BrandID, BrandName: o.BrandName, CampaignID: o.CampaignID, CampaignName: o.CampaignName, AdID: o.AdID,
				VariantID: o.VariantID, VariantPosition: int32(o.VariantPosition), VideoVersionID: o.VideoVersionID, VideoVersion: o.Version})
		}
	}
	return out, nil
}
