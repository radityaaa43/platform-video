package qc

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
	"github.com/radityaaa43/platform-video/internal/notification"
)

// Automated QC (ADR 0011): when the Brand Mandate in force waives Approval and human QC, an Automated QC Provider judges the
// same critical gate and records the same kind of decision, kind 'automated', with no reviewer. Segregation of Duties is
// about people, so it is never applied here. The Provider is called outside any transaction (production.Runner); these
// methods only read what the call needs and record its answer inside the caller's transaction.

// ErrNotAutomated means no Automated QC decision is due: the mandate in force requires human QC, or the Take or Video
// Version is reviewed already, is not reviewable, or has been superseded.
var ErrNotAutomated = errors.New("no automated QC decision is due")

// waived reports whether the mandate in force waives Approval and human QC.
func waived(ctx context.Context, q *db.Queries, brandID int64) (mandate.Version, bool, error) {
	mv, err := mandate.InForce(ctx, q, brandID)
	return mv, err == nil && !mv.ApprovalAndQCRequired, err
}

// reasonOf is the reason Automated QC gave for an aspect, cut to the 500 characters the column holds: the answer is
// untrusted input.
func reasonOf(reasons map[string]string, aspect string) string {
	r := []rune(strings.TrimSpace(reasons[aspect]))
	return string(r[:min(len(r), 500)])
}

// heldForPerson says whether Automated QC's answer leaves the decision to a QC Reviewer: it could not verify some aspects
// (held) and nothing it saw failed. A FAIL it saw stays a FAIL. The held aspects must apply and have no result, and with
// the results they must cover the gate.
func heldForPerson(results map[string]string, held, applicable []string) (bool, error) {
	if len(held) == 0 {
		return false, nil
	}
	for _, a := range held {
		if !slices.Contains(applicable, a) || results[a] != "" {
			return false, ErrInvalidInput
		}
	}
	for _, r := range results {
		if r == "FAIL" {
			return false, nil
		}
	}
	if len(results)+len(held) != len(applicable) {
		return false, ErrInvalidInput
	}
	return true, nil
}

// hold records that Automated QC left the decision on a Take or Video Version (subject) to a QC Reviewer, and the aspects
// that person must check. Nothing else changes: the subject stays unreviewed in the QC queue.
func hold(ctx context.Context, q *db.Queries, mv mandate.Version, brandID int64, subject string, id int64, held []string) error {
	p := db.InsertAutomatedQCHoldParams{BrandID: brandID, Aspects: held, MandateVersionID: mv.ID}
	if subject == "take" {
		p.TakeID = pgtype.Int8{Int64: id, Valid: true}
	} else {
		p.VideoVersionID = pgtype.Int8{Int64: id, Valid: true}
	}
	if n, err := q.InsertAutomatedQCHold(ctx, p); err != nil || n == 0 {
		return err
	}
	return audit.Record(ctx, q, audit.Event{Action: subject + ".qc_held", Brand: brandID, SubjectType: subject, SubjectID: id,
		Metadata: map[string]string{"kind": "automated", "mandate_version": fmt.Sprint(mv.Number), "held_aspects": strings.Join(held, ",")}})
}

// AutomatedTakeAspects are the aspects Automated QC must judge for a Take, or nil when no decision is due.
func (s *Service) AutomatedTakeAspects(ctx context.Context, brandID, takeID int64) ([]string, error) {
	q := db.New(s.Pool)
	if _, ok, err := waived(ctx, q, brandID); err != nil || !ok {
		return nil, err
	}
	take, err := q.GetTakeForReview(ctx, db.GetTakeForReviewParams{ID: takeID, BrandID: pgtype.Int8{Int64: brandID, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !reviewable(take.Kind) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if _, err := q.GetTakeReviewResult(ctx, db.GetTakeReviewResultParams{TakeID: takeID, BrandID: brandID}); err == nil {
		return nil, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return aspectsOf(take.Talking), nil
}

// AutoTake is the outcome of an Automated QC decision on a Take. Retry is true when the Shot is left with no Selected Take
// and no Take still waiting for QC, or for a keyframe still with no still that passed or waits: the next attempt is due,
// within the Generation Limit.
type AutoTake struct {
	Review
	Retry bool
}

// RecordAutomatedTake stores Automated QC's decision for a Take in tx: the aspects, kind 'automated' and the Brand Mandate
// version in force. The first PASS Take of a Shot becomes its Selected Take in each locked Storyboard Version that has none
// for it, which queues assembly of a version once every Shot it lists has one; a keyframe still's PASS starts the Shot's
// animation instead. A FAIL changes nothing else: it already counts toward the Generation Limit as the attempt that made
// the Take. An answer that holds aspects for a person (heldForPerson) records only the hold.
func (s *Service) RecordAutomatedTake(ctx context.Context, tx pgx.Tx, brandID, takeID int64, aspects, reasons map[string]string, held []string) (AutoTake, error) {
	q := db.New(tx)
	take, err := q.GetTakeForReview(ctx, db.GetTakeForReviewParams{ID: takeID, BrandID: pgtype.Int8{Int64: brandID, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !reviewable(take.Kind) {
		return AutoTake{}, ErrNotAutomated
	} else if err != nil {
		return AutoTake{}, err
	}
	shotID := take.ShotID.Int64
	if _, err := q.LockShotForAttempt(ctx, db.LockShotForAttemptParams{ID: shotID, BrandID: brandID}); err != nil { // decisions on one Shot run one at a time
		return AutoTake{}, err
	}
	mv, ok, err := waived(ctx, q, brandID)
	if err != nil {
		return AutoTake{}, err
	} else if !ok {
		return AutoTake{}, ErrNotAutomated
	}
	if h, err := heldForPerson(aspects, held, aspectsOf(take.Talking)); err != nil {
		return AutoTake{}, err
	} else if h {
		if _, err := q.GetTakeReviewResult(ctx, db.GetTakeReviewResultParams{TakeID: takeID, BrandID: brandID}); err == nil {
			return AutoTake{}, ErrNotAutomated // a QC Reviewer decided meanwhile
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return AutoTake{}, err
		}
		return AutoTake{}, hold(ctx, q, mv, brandID, "take", takeID, held)
	}
	result, err := validAspects(aspects, take.Talking)
	if err != nil {
		return AutoTake{}, err
	}
	row, err := q.InsertAutomatedTakeReview(ctx, db.InsertAutomatedTakeReviewParams{TakeID: takeID, BrandID: brandID, Result: result, MandateVersionID: mv.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return AutoTake{}, ErrNotAutomated
	} else if err != nil {
		return AutoTake{}, err
	}
	failed := []string{}
	for _, a := range Aspects {
		r, ok := aspects[a]
		if !ok {
			continue
		}
		if err := q.InsertTakeReviewAspect(ctx, db.InsertTakeReviewAspectParams{ReviewID: row.ID, Aspect: a, Result: r, Reason: reasonOf(reasons, a)}); err != nil {
			return AutoTake{}, err
		}
		if r == "FAIL" {
			failed = append(failed, a)
		}
	}
	out := AutoTake{Review: Review{ID: row.ID, TakeID: takeID, Result: result, MandateVersion: mv.Number, CreatedAt: row.CreatedAt.Time}}
	if err := audit.Record(ctx, q, audit.Event{Action: "take.reviewed", Brand: brandID, SubjectType: "take", SubjectID: takeID,
		Metadata: map[string]string{"result": result, "kind": "automated", "shot_id": fmt.Sprint(shotID),
			"mandate_version": fmt.Sprint(mv.Number), "failed_aspects": strings.Join(failed, ",")}}); err != nil {
		return AutoTake{}, err
	}
	if result == "FAIL" {
		if err := notification.Tell(ctx, q, notification.Handoff{Kind: notification.TakeFailed, BrandID: brandID, TakeID: takeID}); err != nil {
			return AutoTake{}, err
		}
	}
	if take.Kind == "image" {
		if result == "PASS" {
			return out, s.queueAnimation(ctx, tx, brandID, takeID, take.Kind, result)
		}
		open, err := q.CountShotOpenKeyframes(ctx, db.CountShotOpenKeyframesParams{ShotID: take.ShotID, BrandID: pgtype.Int8{Int64: brandID, Valid: true}, ExceptID: takeID})
		out.Retry = err == nil && open == 0
		return out, err
	}
	if result == "PASS" {
		if _, err := q.LockBrandSelections(ctx, brandID); err != nil {
			return AutoTake{}, err
		}
		selected, err := q.SetAutomatedSelectedTakes(ctx, db.SetAutomatedSelectedTakesParams{ShotID: shotID, BrandID: brandID})
		if err != nil { // a Storyboard Version that has a Selected Take for a Shot keeps it
			return out, err
		}
		var versions []int64
		for _, sel := range selected {
			if err := audit.Record(ctx, q, audit.Event{Action: "take.selected", Brand: brandID, SubjectType: "take", SubjectID: sel.TakeID,
				Metadata: map[string]string{"shot_id": fmt.Sprint(sel.ShotID), "storyboard_version_id": fmt.Sprint(sel.StoryboardVersionID), "kind": "automated"}}); err != nil {
				return AutoTake{}, err
			}
			if !slices.Contains(versions, sel.StoryboardVersionID) {
				versions = append(versions, sel.StoryboardVersionID)
			}
		}
		return out, s.queueAssembly(ctx, tx, brandID, versions)
	}
	if has, err := q.ShotHasSelectedTake(ctx, db.ShotHasSelectedTakeParams{ShotID: shotID, BrandID: brandID}); err != nil {
		return AutoTake{}, err
	} else if !has {
		waiting, err := q.CountShotUnreviewedTakes(ctx, db.CountShotUnreviewedTakesParams{ShotID: take.ShotID, BrandID: pgtype.Int8{Int64: brandID, Valid: true}, ExceptID: takeID})
		out.Retry = err == nil && waiting == 0
		return out, err
	}
	return out, nil
}

// AutomatedFinalPending says whether Automated QC owes a Final Video QC decision on the Video Version.
func (s *Service) AutomatedFinalPending(ctx context.Context, brandID, videoVersionID int64) (bool, error) {
	q := db.New(s.Pool)
	if _, ok, err := waived(ctx, q, brandID); err != nil || !ok {
		return false, err
	}
	vv, err := q.GetVideoVersionForReview(ctx, db.GetVideoVersionForReviewParams{ID: videoVersionID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && vv.Superseded {
		return false, nil
	} else if err != nil {
		return false, err
	}
	done, err := q.HasVideoVersionReview(ctx, db.HasVideoVersionReviewParams{VideoVersionID: videoVersionID, BrandID: brandID})
	return !done, err
}

// AutoFinal is the outcome of an Automated QC decision on a Video Version. Packages are the draft package versions a PASS
// made; they belong to Actor, the person who locked the Storyboard Version and so caused the video.
type AutoFinal struct {
	FinalReview
	Packages []int64
	Actor    access.Actor
}

// RecordAutomatedFinal stores Automated QC's Final Video QC decision for a Video Version in tx. A PASS makes its Publication
// Packages in the same transaction, with no Brand Approver involved: whether they need Approval is the mandate's business at
// submission.
func (s *Service) RecordAutomatedFinal(ctx context.Context, tx pgx.Tx, brandID, videoVersionID int64, aspects, reasons map[string]string, held []string) (AutoFinal, error) {
	q := db.New(tx)
	vv, err := q.GetVideoVersionForReview(ctx, db.GetVideoVersionForReviewParams{ID: videoVersionID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && vv.Superseded {
		return AutoFinal{}, ErrNotAutomated
	} else if err != nil {
		return AutoFinal{}, err
	}
	mv, ok, err := waived(ctx, q, brandID)
	if err != nil {
		return AutoFinal{}, err
	} else if !ok {
		return AutoFinal{}, ErrNotAutomated
	}
	if h, err := heldForPerson(aspects, held, FinalAspects); err != nil {
		return AutoFinal{}, err
	} else if h {
		if done, err := q.HasVideoVersionReview(ctx, db.HasVideoVersionReviewParams{VideoVersionID: videoVersionID, BrandID: brandID}); err != nil || done {
			return AutoFinal{}, cmp.Or(err, ErrNotAutomated)
		}
		return AutoFinal{}, hold(ctx, q, mv, brandID, "video_version", videoVersionID, held)
	}
	result, err := judge(aspects, FinalAspects)
	if err != nil {
		return AutoFinal{}, err
	}
	row, err := q.InsertAutomatedVideoVersionReview(ctx, db.InsertAutomatedVideoVersionReviewParams{VideoVersionID: videoVersionID, BrandID: brandID, Result: result, MandateVersionID: mv.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return AutoFinal{}, ErrNotAutomated
	} else if err != nil {
		return AutoFinal{}, err
	}
	failed := []string{}
	for _, a := range FinalAspects {
		r, ok := aspects[a]
		if !ok {
			continue
		}
		if err := q.InsertVideoVersionReviewAspect(ctx, db.InsertVideoVersionReviewAspectParams{ReviewID: row.ID, Aspect: a, Result: r, Reason: reasonOf(reasons, a)}); err != nil {
			return AutoFinal{}, err
		}
		if r == "FAIL" {
			failed = append(failed, a)
		}
	}
	at, err := q.GetVersionAttribution(ctx, db.GetVersionAttributionParams{ID: vv.StoryboardVersionID, BrandID: brandID})
	if err != nil {
		return AutoFinal{}, err
	}
	out := AutoFinal{FinalReview: FinalReview{ID: row.ID, VideoVersionID: videoVersionID, Result: result, MandateVersion: mv.Number, CreatedAt: row.CreatedAt.Time},
		Actor: access.Actor{UserID: at.LockedBy.Int64}}
	if result == "PASS" && s.Packages != nil {
		if out.Packages, err = s.Packages.CreatePackages(ctx, q, out.Actor.UserID, brandID, videoVersionID); err != nil {
			return AutoFinal{}, err
		}
	}
	if result == "FAIL" {
		if err := notification.Tell(ctx, q, notification.Handoff{Kind: notification.VideoFailed, BrandID: brandID, VideoVersionID: videoVersionID}); err != nil {
			return AutoFinal{}, err
		}
	}
	return out, audit.Record(ctx, q, audit.Event{Action: "video_version.reviewed", Brand: brandID, SubjectType: "video_version", SubjectID: videoVersionID,
		Metadata: map[string]string{"result": result, "kind": "automated", "origin": vv.Origin, "mandate_version": fmt.Sprint(mv.Number),
			"failed_aspects": strings.Join(failed, ","), "packageable": fmt.Sprint(result == "PASS")}})
}

// DraftCaptions drafts the captions of the packages a committed AutoFinal made, as RecordFinal does after a human PASS.
func (s *Service) DraftCaptions(ctx context.Context, brandID int64, f AutoFinal) {
	if s.Packages != nil && len(f.Packages) > 0 {
		s.Packages.DraftCaptions(ctx, f.Actor, brandID, f.Packages)
	}
}
