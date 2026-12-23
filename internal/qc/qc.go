// Package qc owns Take QC and the Selected Take (ADR 0011): a QC Reviewer records PASS or FAIL per critical aspect of a
// Take, and an Editor picks a Shot's Selected Take among the Takes that passed. QC and approval stay separate.
package qc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
	"github.com/radityaaa43/platform-video/internal/notification"
	"github.com/radityaaa43/platform-video/internal/purge"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// Aspects are the critical aspects of the gate (Workflow V2 Step 12), in the order a reviewer works through them.
var Aspects = []string{"identity", "anatomy", "contact", "sku_colour_logo", "claims", "rights", "lip_sync"}

// queueLimit is how many Takes the queue shows; Queue reads one more to know whether others wait.
const queueLimit = 100

// aspectsOf are the aspects that apply to a Take: lip-sync only to a Take of a Talking Shot. The others are not
// applicable, so they are neither asked for nor stored.
func aspectsOf(talking bool) []string {
	if talking {
		return Aspects
	}
	return slices.DeleteFunc(slices.Clone(Aspects), func(a string) bool { return a == "lip_sync" })
}

var (
	// ErrCreatorUnknown: Segregation of Duties is on and nothing records who caused the Take, so nobody can show they are not its creator.
	ErrCreatorUnknown = errors.New("take creator unknown")
	ErrInvalidInput   = errors.New("invalid input")
	// ErrReasonRequired: a FAIL without a note leaves the Editor guessing what to fix.
	ErrReasonRequired  = errors.New("a failing review needs a reason")
	ErrAlreadyReviewed = errors.New("take already reviewed")
	ErrNotReviewable   = errors.New("only a video Take or a keyframe still is reviewed")
	ErrNotPass         = errors.New("only a Take with QC PASS may be selected")
	// ErrSuperseded: a newer assembled Video Version replaced this one, so it is no longer reviewed.
	ErrSuperseded = errors.New("video version superseded")
)

type Service struct {
	Pool    *pgxpool.Pool
	Storage storage.Storage
	// Assembly queues the assembly of a Video Version in the transaction that sets a Selected Take; nil queues none.
	Assembly AssemblyQueue
	// Packages makes a Publication Package per Brand account when a Video Version passes Final Video QC; nil makes none.
	Packages Packager
	// Animation starts a Shot's action job or talking candidates in the transaction that passes its keyframe still; nil
	// starts none.
	Animation AnimationQueue
}

// AnimationQueue is the render side of a keyframe still's PASS: it queues the jobs that animate it in tx, so they exist
// exactly when the PASS does.
type AnimationQueue interface {
	QueueAnimation(ctx context.Context, tx pgx.Tx, brandID, takeID int64) error
}

// reviewable says whether Take QC judges a Take of this kind: a video Take, or a keyframe still before it is animated.
func reviewable(kind string) bool { return kind == "video" || kind == "image" }

// queueAnimation starts the Shot's animation when the decision is a keyframe still's PASS; any other decision starts nothing.
func (s *Service) queueAnimation(ctx context.Context, tx pgx.Tx, brandID, takeID int64, kind, result string) error {
	if s.Animation == nil || kind != "image" || result != "PASS" {
		return nil
	}
	return s.Animation.QueueAnimation(ctx, tx, brandID, takeID)
}

// AssemblyQueue is the render side of assembly: it inserts the job in tx, so the job exists exactly when the Selected Take does.
type AssemblyQueue interface {
	QueueAssembly(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error
}

// QueueItem is a Take waiting for QC. CanReview is false when Segregation of Duties forbids this reviewer: they created
// the Take, or nothing records who did.
type QueueItem struct {
	db.ListTakeQCQueueRow
	CanReview bool
}

// Review is one recorded Take QC decision.
type Review struct {
	ID             int64
	TakeID         int64
	Result         string // PASS only when every aspect passed
	MandateVersion int
	CreatedAt      time.Time
}

func authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, action access.BrandAction) error {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	return access.AuthorizeBrand(brand.HeldRoles, action)
}

// Queue lists the video Takes waiting for QC in the Brands where the actor is a QC Reviewer, and no others.
// more is true when Takes beyond the first queueLimit wait.
func (s *Service) Queue(ctx context.Context, actor access.Actor) (items []QueueItem, more bool, err error) {
	rows, err := db.New(s.Pool).ListTakeQCQueue(ctx, db.ListTakeQCQueueParams{UserID: actor.UserID, Roles: access.RolesFor(access.ReviewTakes)})
	if err != nil {
		return nil, false, err
	}
	if more = len(rows) > queueLimit; more {
		rows = rows[:queueLimit]
	}
	items = make([]QueueItem, len(rows))
	for i, r := range rows {
		items[i] = QueueItem{r, !r.SegregationOfDuties || r.CreatorID != 0 && r.CreatorID != actor.UserID}
	}
	return items, more, nil
}

// Open runs the policy and opens a video Take's MP4, or a keyframe still's PNG, for streaming with its content type; the
// caller closes it. Whoever may see Video Versions
// may see Takes (Agency staff roles), so a Client Viewer gets access.ErrForbidden and another Brand's Take is not found.
func (s *Service) Open(ctx context.Context, actor access.Actor, brandID, id int64) (io.ReadSeekCloser, string, error) {
	q := db.New(s.Pool)
	if err := authorize(ctx, q, actor, brandID, access.ReadVideo); err != nil {
		return nil, "", err
	}
	m, err := q.GetTakeMedia(ctx, db.GetTakeMediaParams{ID: id, BrandID: pgtype.Int8{Int64: brandID, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", access.ErrNotVisible
	} else if err != nil {
		return nil, "", err
	}
	if err := purge.EnsureAvailable(ctx, s.Pool, purge.Take, m.ID); err != nil {
		return nil, "", err
	}
	if m.SizeBytes == 0 { // shortcut: a Take stored before its size was kept is measured on each request; drop this once none is left
		r, err := s.Storage.Open(ctx, m.Uri, 0, -1)
		if err != nil {
			return nil, "", err
		}
		defer r.Close()
		if m.SizeBytes, err = io.Copy(io.Discard, r); err != nil {
			return nil, "", err
		}
	}
	mime := "video/mp4"
	if m.Kind == "image" {
		mime = "image/png"
	}
	return catalog.NewObjectReader(ctx, s.Storage, m.Uri, m.SizeBytes), mime, nil
}

// OpenPoster opens a video Take's poster under the policy of Open. A Take without one (made before posters, or whose
// extraction failed) is not found, as is another Brand's.
func (s *Service) OpenPoster(ctx context.Context, actor access.Actor, brandID, id int64) (io.ReadSeekCloser, error) {
	q := db.New(s.Pool)
	if err := authorize(ctx, q, actor, brandID, access.ReadVideo); err != nil {
		return nil, err
	}
	m, err := q.GetTakeMedia(ctx, db.GetTakeMediaParams{ID: id, BrandID: pgtype.Int8{Int64: brandID, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && m.PosterUri == "" {
		return nil, access.ErrNotVisible
	} else if err != nil {
		return nil, err
	}
	if err := purge.EnsureAvailable(ctx, s.Pool, purge.Take, m.ID); err != nil {
		return nil, err
	}
	return catalog.OpenPoster(ctx, s.Storage, m.PosterUri)
}

// validAspects checks the reviewer's answers and returns the review result: one FAIL fails the Take, and a PASS needs
// every aspect that applies to the Take to have been judged.
func validAspects(aspects map[string]string, talking bool) (string, error) {
	return judge(aspects, aspectsOf(talking))
}

// judge is validAspects for any gate: applicable are the aspects the gate asks for.
func judge(aspects map[string]string, applicable []string) (string, error) {
	result := "PASS"
	for a, r := range aspects {
		if !slices.Contains(applicable, a) || r != "PASS" && r != "FAIL" {
			return "", ErrInvalidInput
		}
		if r == "FAIL" {
			result = "FAIL"
		}
	}
	if result == "PASS" && len(aspects) != len(applicable) {
		return "", ErrInvalidInput
	}
	return result, nil
}

// Record stores the actor's QC decision for a Take: the aspects, the reviewer, kind 'human' and the Brand Mandate version
// in force. A FAIL needs notes that say why. With Segregation of Duties on, the creator of the Take may not review it. A
// Take is reviewed once.
func (s *Service) Record(ctx context.Context, actor access.Actor, brandID, takeID int64, aspects map[string]string, notes string) (Review, error) {
	if err := authorize(ctx, db.New(s.Pool), actor, brandID, access.ReviewTakes); err != nil {
		return Review{}, err
	}
	notes = strings.TrimSpace(notes)
	if len(notes) > 1000 {
		return Review{}, ErrInvalidInput
	}
	var out Review
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		take, err := q.GetTakeForReview(ctx, db.GetTakeForReviewParams{ID: takeID, BrandID: pgtype.Int8{Int64: brandID, Valid: true}})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		mv, err := mandate.InForce(ctx, q, brandID)
		if err != nil {
			return err
		}
		if mv.SegregationOfDuties && take.CreatorID == 0 { // fail closed: no recorded creator is not "someone else"
			return ErrCreatorUnknown
		}
		if mv.SegregationOfDuties && take.CreatorID == actor.UserID {
			return access.ErrForbidden
		}
		if !reviewable(take.Kind) {
			return ErrNotReviewable
		}
		result, err := validAspects(aspects, take.Talking)
		if err != nil {
			return err
		}
		if result == "FAIL" && notes == "" {
			return ErrReasonRequired
		}
		// Lock the Shot before writing the review, the order Automated QC uses; the animation a PASS starts locks it too.
		if _, err := q.LockShotForAttempt(ctx, db.LockShotForAttemptParams{ID: take.ShotID.Int64, BrandID: brandID}); err != nil {
			return err
		}
		row, err := q.InsertTakeReview(ctx, db.InsertTakeReviewParams{TakeID: takeID, BrandID: brandID, Result: result,
			ReviewerID: pgtype.Int8{Int64: actor.UserID, Valid: true}, MandateVersionID: mv.ID, Notes: notes})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAlreadyReviewed
		} else if err != nil {
			return err
		}
		failed := []string{}
		for _, a := range Aspects {
			r, ok := aspects[a]
			if !ok {
				continue
			}
			if err := q.InsertTakeReviewAspect(ctx, db.InsertTakeReviewAspectParams{ReviewID: row.ID, Aspect: a, Result: r}); err != nil {
				return err
			}
			if r == "FAIL" {
				failed = append(failed, a)
			}
		}
		out = Review{ID: row.ID, TakeID: takeID, Result: result, MandateVersion: mv.Number, CreatedAt: row.CreatedAt.Time}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "take.reviewed", Brand: brandID, SubjectType: "take", SubjectID: takeID,
			Metadata: map[string]string{"result": result, "kind": "human", "shot_id": fmt.Sprint(take.ShotID.Int64),
				"mandate_version": fmt.Sprint(mv.Number), "failed_aspects": strings.Join(failed, ",")}}); err != nil {
			return err
		}
		if result == "FAIL" {
			if err := notification.Tell(ctx, q, notification.Handoff{Kind: notification.TakeFailed, BrandID: brandID, ActorID: actor.UserID, TakeID: takeID}); err != nil {
				return err
			}
		}
		return s.queueAnimation(ctx, tx, brandID, takeID, take.Kind, result)
	})
	return out, err
}

// Select makes takeID the Selected Take of a Shot in each of versionIDs, locked Storyboard Versions that list the Shot
// (ADR-0016). Only a video Take of that Shot with QC PASS qualifies; a FAIL or an unreviewed Take is refused, and a
// keyframe still is no Take of the Shot to select. Every other Storyboard Version keeps its own selection, and only the
// versions whose selection changed are re-assembled.
func (s *Service) Select(ctx context.Context, actor access.Actor, brandID, shotID, takeID int64, versionIDs []int64) error {
	if err := authorize(ctx, db.New(s.Pool), actor, brandID, access.ManageStoryboards); err != nil {
		return err
	}
	versionIDs = slices.Compact(slices.Sorted(slices.Values(versionIDs)))
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		take, err := q.GetTakeForReview(ctx, db.GetTakeForReviewParams{ID: takeID, BrandID: pgtype.Int8{Int64: brandID, Valid: true}})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && (take.ShotID.Int64 != shotID || take.Kind != "video") {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		listing, err := q.ListLockedVersionsListingShot(ctx, db.ListLockedVersionsListingShotParams{ShotID: shotID, VersionIds: versionIDs, BrandID: brandID})
		if err != nil {
			return err
		}
		if len(listing) != len(versionIDs) {
			return access.ErrNotVisible
		}
		result, err := q.GetTakeReviewResult(ctx, db.GetTakeReviewResultParams{TakeID: takeID, BrandID: brandID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if result != "PASS" { // unreviewed (no row) or FAIL
			return ErrNotPass
		}
		var changed []int64
		for _, v := range versionIDs {
			prev, err := q.GetSelectedTakeID(ctx, db.GetSelectedTakeIDParams{VersionID: v, ShotID: shotID, BrandID: brandID})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if prev == takeID {
				continue // already the Selected Take there: nothing changes, nothing to audit
			}
			if _, err = q.SetSelectedTake(ctx, db.SetSelectedTakeParams{VersionID: v, ShotID: shotID, BrandID: brandID, TakeID: takeID, SelectedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}}); err != nil {
				var pg *pgconn.PgError
				if errors.As(err, &pg) && pg.Code == "23503" { // the foreign key to the PASS review is the last word
					return ErrNotPass
				}
				return err
			}
			if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "take.selected", Brand: brandID, SubjectType: "take", SubjectID: takeID,
				Metadata: map[string]string{"shot_id": fmt.Sprint(shotID), "storyboard_version_id": fmt.Sprint(v), "previous_take_id": fmt.Sprint(prev)}}); err != nil {
				return err
			}
			changed = append(changed, v)
		}
		return s.queueAssembly(ctx, tx, brandID, changed)
	})
}

// queueAssembly starts assembly of those of versionIDs that now have a Selected Take for each of their Shots: the last one
// set, or a changed one, which makes the next Video Version. No person has to ask.
func (s *Service) queueAssembly(ctx context.Context, tx pgx.Tx, brandID int64, versionIDs []int64) error {
	if s.Assembly == nil || len(versionIDs) == 0 {
		return nil
	}
	versions, err := db.New(tx).ListCompleteVersions(ctx, db.ListCompleteVersionsParams{VersionIds: versionIDs, BrandID: brandID})
	if err != nil {
		return err
	}
	for _, v := range versions {
		if err := s.Assembly.QueueAssembly(ctx, tx, brandID, v); err != nil {
			return err
		}
	}
	return nil
}
