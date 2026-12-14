// Package workqueue answers "what do I do now": the work waiting for a person, per role, each item with the page that
// holds it. It owns no data; it reads what QC, storyboards and notifications already keep, and only in the Brands where the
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
	UnreadNotice    = "notification"      // an unread notification, one item per notification
)

// Item is one thing to do. The Campaign, Ad, Variant and Shot fields are zero for a kind that does not point at one.
type Item struct {
	Kind                                         string
	Count                                        int
	BrandID, CampaignID, AdID, VariantID, ShotID int64
	BrandName, CampaignName                      string
	VariantPosition, ShotPosition                int32
	More                                         bool // QC kinds only: more wait than the QC queue lists, so Count is a lower bound
}

type Service struct {
	Pool  *pgxpool.Pool
	QC    *qc.Service
	Notes *notification.Service
}

// Queue lists the actor's work: the Takes and Video Versions they may review, the drafts and Shots an Editor or Account Manager works on, and
// their unread notifications. A role that may do none of it gets an empty list.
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

	inbox, err := s.Notes.List(ctx, actor)
	if err != nil {
		return nil, err
	}
	for _, n := range inbox.Items {
		if n.ReadAt == nil {
			out = append(out, Item{Kind: UnreadNotice, Count: 1, BrandID: n.BrandID, BrandName: n.BrandName, CampaignID: n.CampaignID, CampaignName: n.CampaignName,
				AdID: n.AdID, VariantID: n.VariantID, VariantPosition: n.VariantPosition, ShotID: n.ShotID, ShotPosition: n.ShotPosition})
		}
	}
	return out, nil
}
