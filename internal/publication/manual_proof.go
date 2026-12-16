package publication

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

// ManualProof is the evidence a person gives that they posted an upload-ready package by hand: where it is and when it was posted.
type ManualProof struct {
	PostLink   string
	PostedAt   time.Time
	RecordedAt time.Time
}

// UploadPackage is what a Publisher uploads by hand: the video of the package, its caption and its cover frame.
type UploadPackage struct {
	Video   db.GetPackageVideoRow
	Caption string
	CoverMs int
}

// UploadPackage reads the upload-ready package of an intent for the Publisher. Rights, claims, Approval and QC are revalidated
// each time, so material that lost them is not handed over.
func (s *Service) UploadPackage(ctx context.Context, actor access.Actor, brandID, intentID int64) (UploadPackage, error) {
	q := db.New(s.Pool)
	if err := authorize(ctx, q, actor, brandID, access.SchedulePublication); err != nil {
		return UploadPackage{}, err
	}
	in, err := q.GetIntent(ctx, intentID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && in.BrandID != brandID {
		return UploadPackage{}, access.ErrNotVisible
	} else if err != nil {
		return UploadPackage{}, err
	}
	if in.Status != "upload_ready" {
		return UploadPackage{}, ErrNotUploadReady
	}
	reasons, c, err := s.revalidate(ctx, q, brandID, in.PackageVersionID, s.now(), false)
	if err != nil {
		return UploadPackage{}, err
	} else if len(reasons) > 0 {
		return UploadPackage{}, ErrRevalidationFailed
	}
	v, err := q.GetPackageVideo(ctx, db.GetPackageVideoParams{ID: in.PackageID, BrandID: brandID})
	if err != nil {
		return UploadPackage{}, err
	}
	return UploadPackage{Video: v, Caption: c.Caption, CoverMs: int(c.CoverMs)}, nil
}

// maxPostLink bounds the proof's link to what the table allows.
const maxPostLink = 2048

// parseProof reads a proof's TikTok link and the time it was posted (RFC 3339, not in the future), or ErrInvalidInput.
func parseProof(link, postedAt string, now time.Time) (string, time.Time, error) {
	link = strings.TrimSpace(link)
	u, err := url.Parse(link)
	if err != nil || len(link) > maxPostLink || u.Scheme != "https" || u.User != nil || u.Hostname() != "tiktok.com" && !strings.HasSuffix(u.Hostname(), ".tiktok.com") {
		return "", time.Time{}, ErrInvalidInput
	}
	at, err := time.Parse(time.RFC3339, postedAt)
	if err != nil || at.After(now.Add(5*time.Minute)) { // a little slack for clocks that differ
		return "", time.Time{}, ErrInvalidInput
	}
	return link, at, nil
}

// RecordUploadProof records the post link and time of an upload-ready package and publishes its intent. This is the only way a
// manual package becomes published, and the proof is a record of its own: a post made through an API never has one.
func (s *Service) RecordUploadProof(ctx context.Context, actor access.Actor, brandID, intentID int64, postLink, postedAt string) (Intent, error) {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorize(ctx, q, actor, brandID, access.SchedulePublication); err != nil {
			return err
		}
		link, at, err := parseProof(postLink, postedAt, s.now())
		if err != nil {
			return err
		}
		in, err := q.LockIntent(ctx, db.LockIntentParams{ID: intentID, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		if in.Status != "upload_ready" {
			return ErrNotUploadReady
		}
		if err := q.InsertManualProof(ctx, db.InsertManualProofParams{BrandID: brandID, IntentID: intentID, PostLink: link, PostedAt: timestamptz(at), RecordedBy: actor.UserID}); err != nil {
			return err
		}
		if n, err := q.PublishIntentWithProof(ctx, db.PublishIntentWithProofParams{ID: intentID, BrandID: brandID, PostLink: text(link), PostedAt: timestamptz(at), Now: timestamptz(s.now())}); err != nil {
			return err
		} else if n == 0 {
			return ErrStaleTransition
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "manual_upload_proof.recorded", Brand: brandID, SubjectType: "publication_intent", SubjectID: intentID,
			Metadata: map[string]string{"post_link": link, "posted_at": at.UTC().Format(time.RFC3339)}})
	})
	if err != nil {
		return Intent{}, err
	}
	return s.oneIntent(ctx, brandID, intentID)
}
