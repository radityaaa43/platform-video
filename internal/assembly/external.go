package assembly

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/db"
)

const (
	maxAssets       = 20
	maxClaims       = 10
	maxAssetLabel   = 200
	maxAssetLicense = 500
)

// ErrVersionNotLocked: an External Finish references a locked Storyboard Version, and this one is still a draft.
var ErrVersionNotLocked = errors.New("storyboard version is not locked")

// ClaimsError lists the declared Approved Claims that are unknown to the Brand or not valid for every SKU of the version.
type ClaimsError struct{ ClaimIDs []int64 }

func (e *ClaimsError) Error() string { return fmt.Sprintf("claims not approved: %v", e.ClaimIDs) }

// DeclaredAsset is an extra asset an External Finish uses beyond the Storyboard Version's own: music, a font, a stock clip.
type DeclaredAsset struct {
	Label   string `json:"label"`
	License string `json:"license"`
}

// DeclaredClaim is a declared Approved Claim, with the text in force when it was declared.
type DeclaredClaim struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

// ExternalFinish is what an External Finish says of itself: what the Editor declared and what the uploaded file measured.
// It is the whole manifest of such a Video Version: nothing is copied from the base Storyboard Version, whose manifest
// does not describe this file.
type ExternalFinish struct {
	Assets []DeclaredAsset `json:"assets"`
	Claims []DeclaredClaim `json:"claims"`
	Width  int32           `json:"width"`
	Height int32           `json:"height"`
}

// FinalQC is the Final Video QC decision of a Video Version.
type FinalQC struct {
	ID             int64
	Kind, Result   string
	Reviewer       string // the QC Reviewer's email; empty for Automated QC
	MandateVersion int32
	Notes          string
	Aspects        map[string]string
	Reasons        map[string]string // Automated QC's reason by aspect; nil for a person
	CreatedAt      time.Time
}

// Packageable: a Video Version may go into a Publication Package only after a Final Video QC PASS. No review yet, or one
// FAIL, blocks it.
func (v VideoVersion) Packageable() bool { return v.QC != nil && v.QC.Result == "PASS" }

// UploadExternalFinish stores a video finished outside the platform as a new Video Version of a locked Storyboard Version.
// The file is checked like every upload, every declared Approved Claim must be valid today for every SKU of the version, and
// the result is audited. Editor and Account Manager only; the actor is authorized before a byte is read. The Video
// Version records what was declared and what the file measures, never the base manifest, so it needs its own Final Video QC.
func (s *Service) UploadExternalFinish(ctx context.Context, actor access.Actor, brandID, versionID int64, filename string, assets []DeclaredAsset, claimIDs []int64, file io.Reader) (VideoVersion, error) {
	q := db.New(s.Pool)
	held, err := authorize(ctx, q, actor, brandID)
	if err != nil {
		return VideoVersion{}, err
	}
	if err := access.AuthorizeBrand(held, access.ManageStoryboards); err != nil {
		return VideoVersion{}, err
	}
	if err := validDeclarations(assets, claimIDs); err != nil {
		return VideoVersion{}, err
	}
	locked, err := q.GetVersionLock(ctx, db.GetVersionLockParams{ID: versionID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return VideoVersion{}, access.ErrNotVisible
	} else if err != nil {
		return VideoVersion{}, err
	} else if !locked {
		return VideoVersion{}, ErrVersionNotLocked
	}
	clip, err := s.Catalog.StageClip(ctx, brandID, "video-versions", file)
	if err != nil {
		return VideoVersion{}, err
	}
	var out VideoVersion
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		qt := db.New(tx)
		// The assignment may have been revoked while the file uploaded.
		held, err := authorize(ctx, qt, actor, brandID)
		if err != nil {
			return err
		}
		if err := access.AuthorizeBrand(held, access.ManageStoryboards); err != nil {
			return err
		}
		if _, err := qt.LockVersionForAssembly(ctx, db.LockVersionForAssemblyParams{ID: versionID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		// Inside the transaction, after the lock: a Claim revoked while the file uploaded is not stored as valid.
		// shortcut: a refused Claim leaves the staged file in storage (content-addressed, private to the Brand); sweep orphans with the other staged uploads.
		declared, err := s.declaredClaims(ctx, qt, actor, brandID, versionID, claimIDs)
		if err != nil {
			return err
		}
		ext := ExternalFinish{Assets: assets, Claims: declared, Width: clip.Width, Height: clip.Height}
		raw, err := json.Marshal(ext)
		if err != nil {
			return err
		}
		vv, err := qt.InsertExternalFinish(ctx, db.InsertExternalFinishParams{BrandID: brandID, VersionID: versionID, Uri: clip.Key, Checksum: clip.SHA256,
			SizeBytes: clip.SizeBytes, DurationMs: clip.DurationMs, Manifest: raw, CreatedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}, PosterUri: clip.Poster})
		if err != nil {
			return err
		}
		if s.FinalQC != nil {
			if err := s.FinalQC.QueueFinalQC(ctx, tx, brandID, vv.ID); err != nil {
				return err
			}
		}
		out = VideoVersion{ID: vv.ID, Version: vv.Version, Origin: "external", Checksum: clip.SHA256, SizeBytes: clip.SizeBytes, DurationMs: clip.DurationMs,
			External: &ext, CreatedAt: vv.CreatedAt.Time, HasPoster: clip.Poster != "", PurgeState: "available"}
		return audit.Record(ctx, qt, audit.Event{Actor: actor.UserID, Action: "video_version.external_finish_uploaded", Brand: brandID, SubjectType: "video_version", SubjectID: vv.ID,
			Metadata: map[string]string{"storyboard_version_id": fmt.Sprint(versionID), "version": fmt.Sprint(vv.Version), "checksum": clip.SHA256, "filename": cleanName(filename),
				"assets": fmt.Sprint(len(assets)), "claims": fmt.Sprint(len(declared))}})
	})
	return out, err
}

// validDeclarations bounds what a person may declare: the text goes on the Reviewer's screen and into the manifest.
func validDeclarations(assets []DeclaredAsset, claimIDs []int64) error {
	if len(assets) > maxAssets || len(claimIDs) > maxClaims {
		return catalog.ErrInvalidInput
	}
	for i, a := range assets {
		a.Label, a.License = strings.TrimSpace(a.Label), strings.TrimSpace(a.License)
		if a.Label == "" || a.License == "" || utf8.RuneCountInString(a.Label) > maxAssetLabel || utf8.RuneCountInString(a.License) > maxAssetLicense {
			return catalog.ErrInvalidInput
		}
		assets[i] = a
	}
	if slices.ContainsFunc(claimIDs, func(id int64) bool { return id <= 0 }) {
		return catalog.ErrInvalidInput
	}
	return nil
}

// declaredClaims checks every declared Claim exists in the Brand and is valid today for every SKU the version's Shots
// are about (Approved Claims are per SKU: one cleared for another SKU does not pass), and returns them with their text.
// An unknown Claim, or another Brand's, is as not approved as an expired one. Shots about no SKU approve no Claim.
func (s *Service) declaredClaims(ctx context.Context, q *db.Queries, actor access.Actor, brandID, versionID int64, claimIDs []int64) ([]DeclaredClaim, error) {
	skus, err := q.ListVersionSKUIDs(ctx, db.ListVersionSKUIDsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	now := s.Rights.Clock()
	out := []DeclaredClaim{}
	var bad []int64
	for _, id := range slices.Compact(slices.Sorted(slices.Values(claimIDs))) {
		ok := len(skus) > 0
		for _, sku := range skus {
			v, err := s.Rights.ClaimValidityIn(ctx, q, actor, brandID, id, sku.Int64, now)
			if errors.Is(err, access.ErrNotVisible) {
				ok = false
				break
			} else if err != nil {
				return nil, err
			}
			if ok = v.Valid; !ok {
				break
			}
		}
		if !ok {
			bad = append(bad, id)
			continue
		}
		c, err := s.Rights.GetClaim(ctx, actor, brandID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, DeclaredClaim{ID: id, Text: c.InForce(now).Text})
	}
	if len(bad) > 0 {
		return nil, &ClaimsError{ClaimIDs: bad}
	}
	return out, nil
}

// cleanName keeps a client-supplied file name short and printable for the audit trail.
func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if utf8.RuneCountInString(name) > 200 {
		return string([]rune(name)[:200])
	}
	return name
}

// finalReviews returns the Final Video QC decision of each reviewed Video Version of a Storyboard Version, by Video Version ID.
func finalReviews(ctx context.Context, q *db.Queries, brandID, versionID int64) (map[int64]*FinalQC, error) {
	rows, err := q.ListVersionVideoReviews(ctx, db.ListVersionVideoReviewsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	byReview := map[int64]*FinalQC{}
	out := make(map[int64]*FinalQC, len(rows))
	for _, r := range rows {
		c := &FinalQC{ID: r.ID, Kind: r.Kind, Result: r.Result, Reviewer: r.Reviewer, MandateVersion: r.MandateVersion, Notes: r.Notes, Aspects: map[string]string{}, CreatedAt: r.CreatedAt.Time}
		byReview[r.ID], out[r.VideoVersionID] = c, c
	}
	aspects, err := q.ListVersionVideoReviewAspects(ctx, db.ListVersionVideoReviewAspectsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	for _, a := range aspects {
		c := byReview[a.ReviewID]
		c.Aspects[a.Aspect] = a.Result
		if a.Reason != "" {
			if c.Reasons == nil {
				c.Reasons = map[string]string{}
			}
			c.Reasons[a.Aspect] = a.Reason
		}
	}
	return out, nil
}
