package qc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
	"github.com/radityaaa43/platform-video/internal/notification"
)

// FinalAspects are the critical aspects of Final Video QC, in the order a reviewer works through them. They judge the whole
// video as the file shows it, for an assembled Video Version and an External Finish alike.
var FinalAspects = []string{"continuity", "audio", "subtitles", "cta", "ai_disclosure", "claims", "export_spec"}

// FinalQueueItem is a Video Version waiting for Final Video QC. CanReview is false when Segregation of Duties forbids this
// reviewer: they uploaded the External Finish. An assembled version was made by no person, so nobody is its creator.
type FinalQueueItem struct {
	db.ListFinalQCQueueRow
	CanReview bool
	SKUs      []db.ListPinnedSKUReferencesRow // the SKU reference files its Shots pinned
}

// Packager makes the Publication Packages of a Video Version that passed Final Video QC, in the transaction that records the
// PASS, and drafts their captions once it has committed.
type Packager interface {
	CreatePackages(ctx context.Context, q *db.Queries, actorID, brandID, videoVersionID int64) ([]int64, error)
	DraftCaptions(ctx context.Context, actor access.Actor, brandID int64, versionIDs []int64)
}

// FinalReview is one recorded Final Video QC decision; only a PASS Video Version can be packaged.
type FinalReview struct {
	ID             int64
	VideoVersionID int64
	Result         string // PASS only when every aspect passed
	MandateVersion int
	CreatedAt      time.Time
}

// FinalQueue lists the Video Versions waiting for Final Video QC in the Brands where the actor is a QC Reviewer, and no
// others. more is true when versions beyond the first queueLimit wait.
func (s *Service) FinalQueue(ctx context.Context, actor access.Actor) (items []FinalQueueItem, more bool, err error) {
	q := db.New(s.Pool)
	rows, err := q.ListFinalQCQueue(ctx, db.ListFinalQCQueueParams{UserID: actor.UserID, Roles: access.RolesFor(access.ReviewTakes)})
	if err != nil {
		return nil, false, err
	}
	if more = len(rows) > queueLimit; more {
		rows = rows[:queueLimit]
	}
	versionIDs := make([]int64, len(rows))
	for i, r := range rows {
		versionIDs[i] = r.StoryboardVersionID
	}
	refs, err := q.ListPinnedSKUReferences(ctx, versionIDs) // of versions the queue query already scoped to the actor's Brands
	if err != nil {
		return nil, false, err
	}
	skus := map[int64][]db.ListPinnedSKUReferencesRow{}
	for _, r := range refs {
		skus[r.StoryboardVersionID] = append(skus[r.StoryboardVersionID], r)
	}
	items = make([]FinalQueueItem, len(rows))
	for i, r := range rows {
		items[i] = FinalQueueItem{r, !r.SegregationOfDuties || r.CreatorID != actor.UserID, skus[r.StoryboardVersionID]}
	}
	return items, more, nil
}

// RecordFinal stores the actor's Final Video QC decision for a Video Version: the aspects, the reviewer, kind 'human' and the
// Brand Mandate version in force. One FAIL fails the Video Version, which then cannot be packaged, and needs notes that
// tell the Editor why. With Segregation of
// Duties on, whoever uploaded an External Finish may not review it. A Video Version is reviewed once, and no review
// carries over to another one: an External Finish is judged on its own file, never on its base manifest.
func (s *Service) RecordFinal(ctx context.Context, actor access.Actor, brandID, videoVersionID int64, aspects map[string]string, notes string) (FinalReview, error) {
	if err := authorize(ctx, db.New(s.Pool), actor, brandID, access.ReviewTakes); err != nil {
		return FinalReview{}, err
	}
	notes = strings.TrimSpace(notes)
	if len(notes) > 1000 {
		return FinalReview{}, ErrInvalidInput
	}
	var out FinalReview
	var packages []int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		vv, err := q.GetVideoVersionForReview(ctx, db.GetVideoVersionForReviewParams{ID: videoVersionID, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		if vv.Superseded {
			return ErrSuperseded
		}
		mv, err := mandate.InForce(ctx, q, brandID)
		if err != nil {
			return err
		}
		if mv.SegregationOfDuties && vv.CreatorID == actor.UserID {
			return access.ErrForbidden
		}
		result, err := judge(aspects, FinalAspects)
		if err != nil {
			return err
		}
		if result == "FAIL" && notes == "" {
			return ErrReasonRequired
		}
		row, err := q.InsertVideoVersionReview(ctx, db.InsertVideoVersionReviewParams{VideoVersionID: videoVersionID, BrandID: brandID, Result: result,
			ReviewerID: pgtype.Int8{Int64: actor.UserID, Valid: true}, MandateVersionID: mv.ID, Notes: notes})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAlreadyReviewed
		} else if err != nil {
			return err
		}
		failed := []string{}
		for _, a := range FinalAspects {
			r, ok := aspects[a]
			if !ok {
				continue
			}
			if err := q.InsertVideoVersionReviewAspect(ctx, db.InsertVideoVersionReviewAspectParams{ReviewID: row.ID, Aspect: a, Result: r}); err != nil {
				return err
			}
			if r == "FAIL" {
				failed = append(failed, a)
			}
		}
		out = FinalReview{ID: row.ID, VideoVersionID: videoVersionID, Result: result, MandateVersion: mv.Number, CreatedAt: row.CreatedAt.Time}
		if result == "PASS" && s.Packages != nil {
			if packages, err = s.Packages.CreatePackages(ctx, q, actor.UserID, brandID, videoVersionID); err != nil {
				return err
			}
		}
		if result == "FAIL" {
			if err := notification.Tell(ctx, q, notification.Handoff{Kind: notification.VideoFailed, BrandID: brandID, ActorID: actor.UserID, VideoVersionID: videoVersionID}); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "video_version.reviewed", Brand: brandID, SubjectType: "video_version", SubjectID: videoVersionID,
			Metadata: map[string]string{"result": result, "kind": "human", "origin": vv.Origin, "mandate_version": fmt.Sprint(mv.Number),
				"failed_aspects": strings.Join(failed, ","), "packageable": fmt.Sprint(result == "PASS")}})
	})
	if err == nil && len(packages) > 0 {
		s.Packages.DraftCaptions(ctx, actor, brandID, packages)
	}
	return out, err
}
