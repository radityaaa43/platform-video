package assembly

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/purge"
	"github.com/radityaaa43/platform-video/internal/rights"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// ErrNothingToRetry: the Storyboard Version has no failed assembly of its current Selected Takes.
var ErrNothingToRetry = errors.New("no failed assembly to retry")

// Queue inserts an assembly job in tx; production.Runner does.
type Queue interface {
	QueueAssembly(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error
}

// Service is what the API reads of Video Versions. Every call runs the Brand policy.
type Service struct {
	Pool    *pgxpool.Pool
	Storage storage.Storage
	Queue   Queue        // nil: Retry cannot queue; only tests leave it nil
	FinalQC FinalQCQueue // queues Automated QC of each External Finish uploaded; nil queues none
	// Catalog checks an External Finish's file; Rights judges the Approved Claims it declares.
	Catalog *catalog.Service
	Rights  *rights.Service
}

// VideoVersion is one video of a Storyboard Version: assembled from its Selected Takes (Manifest) or an External
// Finish (External). QC is its Final Video QC decision, nil until reviewed.
type VideoVersion struct {
	ID         int64
	Version    int32
	Origin     string // "assembled" or "external"
	Checksum   string
	SizeBytes  int64
	DurationMs int64
	Manifest   Manifest
	External   *ExternalFinish
	QC         *FinalQC
	QCHeld     []string // the aspects an unreviewed version waits on a QC Reviewer for: Automated QC could not verify them
	CreatedAt  time.Time
	HasPoster  bool
	HasSRT     bool
	// PurgeState is "available", "purge_pending" or "purged"; PurgedAt and PurgedBy (an email) are set once it is purged.
	PurgeState string
	PurgedAt   *time.Time
	PurgedBy   string
	// PurgeDeadline is 7 days after the first Post of the Video Version went live; nil while none is live.
	PurgeDeadline *time.Time
}

// Failure is why the assembly of the current Selected Takes gave up: a code, and the Take at fault when there is one.
type Failure struct {
	Code   string
	TakeID int64
}

// View is the Video Versions of a Storyboard Version, newest first. Assembling is true while its Selected Takes are
// complete but no Video Version has been made from them yet and nothing has failed, so the page keeps polling. Failure is
// set once the assembly ran out of attempts; an Editor or Account Manager (CanRetry) can ask for it again.
// AwaitingSpeech lists the Shots whose voice job has not produced its audio Take: nothing is assembled while one is listed.
type View struct {
	Versions   []VideoVersion
	Assembling bool
	Pending    bool // Assembling, or an Automated QC decision is queued or running on a Take or Video Version; false once nothing is due
	Failure    *Failure
	CanRetry   bool
	CanFinish  bool // the actor may upload an External Finish

	AwaitingSpeech []AwaitingSpeech
}

// AwaitingSpeech is a Shot the video waits for. Failed says its latest voice job ended without speech and needs a retry;
// Unresolved says only an operator reconciling it can tell, so nothing is due by itself.
type AwaitingSpeech struct {
	ShotID   int64 `json:"shotId"`
	Position int   `json:"position"`
	Failed   bool  `json:"failed"`

	Unresolved bool `json:"unresolved"`
}

// authorize runs the read policy and returns the roles the actor holds on the Brand.
func authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64) ([]string, error) {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, access.ErrNotVisible
	} else if err != nil {
		return nil, err
	}
	return brand.HeldRoles, access.AuthorizeBrand(brand.HeldRoles, access.ReadVideo)
}

// List returns the Video Versions of a Storyboard Version. A role that may not see video gets access.ErrForbidden.
func (s *Service) List(ctx context.Context, actor access.Actor, brandID, versionID int64) (View, error) {
	q := db.New(s.Pool)
	held, err := authorize(ctx, q, actor, brandID)
	if err != nil {
		return View{}, err
	}
	rows, err := q.ListVideoVersions(ctx, db.ListVideoVersionsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return View{}, err
	}
	reviews, err := finalReviews(ctx, q, brandID, versionID)
	if err != nil {
		return View{}, err
	}
	canManage := access.AuthorizeBrand(held, access.ManageStoryboards) == nil
	out := View{Versions: make([]VideoVersion, len(rows)), CanRetry: canManage, CanFinish: canManage}
	if out.Pending, err = s.automatedQCDue(ctx, brandID, versionID); err != nil {
		return View{}, err
	}
	latestAssembled := -1 // rows are newest first; an External Finish selects no Takes, so it does not say what was last assembled
	for i, r := range rows {
		v := VideoVersion{ID: r.ID, Version: r.Version, Origin: r.Origin, Checksum: r.Checksum, SizeBytes: r.SizeBytes, DurationMs: r.DurationMs, CreatedAt: r.CreatedAt.Time, QC: reviews[r.ID], QCHeld: r.QcHeld, HasPoster: r.PosterUri != "", HasSRT: r.SrtUri != "",
			PurgeState: r.PurgeState, PurgedBy: r.PurgedBy}
		if r.PurgedAt.Valid {
			v.PurgedAt = &r.PurgedAt.Time
		}
		if r.FirstLiveAt.Valid {
			d := purge.Deadline(r.FirstLiveAt.Time).UTC()
			v.PurgeDeadline = &d
		}
		if r.Origin == "external" {
			v.External = new(ExternalFinish)
			if err := json.Unmarshal(r.Manifest, v.External); err != nil {
				return View{}, err
			}
		} else {
			if latestAssembled < 0 {
				latestAssembled = i
			}
			if err := json.Unmarshal(r.Manifest, &v.Manifest); err != nil {
				return View{}, err
			}
		}
		out.Versions[i] = v
	}
	shots, err := q.ListVersionAssemblyShots(ctx, db.ListVersionAssemblyShotsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return View{}, err
	}
	for _, sh := range shots {
		if sh.SpeechOwed {
			out.AwaitingSpeech = append(out.AwaitingSpeech, AwaitingSpeech{ShotID: sh.ShotID, Position: int(sh.Position), Failed: sh.SpeechFailed, Unresolved: sh.SpeechUnresolved})
			out.Pending = out.Pending || !sh.SpeechFailed && !sh.SpeechUnresolved
		}
	}
	if key, ready := selectionKey(shots); ready {
		if latestAssembled >= 0 && rows[latestAssembled].SelectionKey == key {
			return out, nil
		}
		f, err := q.GetAssemblyFailure(ctx, db.GetAssemblyFailureParams{VersionID: versionID, BrandID: brandID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return View{}, err
		}
		if err == nil && f.SelectionKey == key {
			out.Failure = &Failure{Code: f.Code, TakeID: f.TakeID.Int64}
		} else {
			out.Assembling, out.Pending = true, true
		}
	}
	return out, nil
}

// automatedQCDue says whether an Automated QC job (River, kind auto_qc) is queued or running for a Take of the Storyboard
// Version or for one of its Video Versions. A job that ended, failed for good or was never needed does not count, so a Take
// that only a person can review never keeps the page polling.
func (s *Service) automatedQCDue(ctx context.Context, brandID, versionID int64) (bool, error) {
	var due bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM river_job j
		WHERE j.kind = 'auto_qc' AND j.state IN ('available', 'pending', 'retryable', 'running', 'scheduled')
		  AND (j.args->>'brand_id')::bigint = $1
		  AND ((j.args->>'video_version_id')::bigint IN (SELECT id FROM video_versions WHERE storyboard_version_id = $2 AND brand_id = $1)
		    OR (j.args->>'take_id')::bigint IN (SELECT t.id FROM takes t WHERE t.brand_id = $1
		         AND t.shot_id IN (SELECT shot_id FROM storyboard_shots WHERE storyboard_version_id = $2 AND brand_id = $1))))`,
		brandID, versionID).Scan(&due)
	return due, err
}

// Retry queues the assembly of a Storyboard Version again after it ran out of attempts. It is local FFmpeg, not a paid
// call, so an Editor or Account Manager may ask for it; the request is audited. Only a failed assembly of the current
// Selected Takes is retried (ErrNothingToRetry).
func (s *Service) Retry(ctx context.Context, actor access.Actor, brandID, versionID int64) error {
	held, err := authorize(ctx, db.New(s.Pool), actor, brandID)
	if err != nil {
		return err
	}
	if err := access.AuthorizeBrand(held, access.ManageStoryboards); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.LockVersionForAssembly(ctx, db.LockVersionForAssemblyParams{ID: versionID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		f, err := q.GetAssemblyFailure(ctx, db.GetAssemblyFailureParams{VersionID: versionID, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNothingToRetry
		} else if err != nil {
			return err
		}
		rows, err := q.ListVersionAssemblyShots(ctx, db.ListVersionAssemblyShotsParams{VersionID: versionID, BrandID: brandID})
		if err != nil {
			return err
		}
		if key, ready := selectionKey(rows); !ready || key != f.SelectionKey {
			return ErrNothingToRetry
		}
		if _, err := q.DeleteAssemblyFailure(ctx, db.DeleteAssemblyFailureParams{VersionID: versionID, BrandID: brandID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "video_version.reassembly_requested", Brand: brandID, SubjectType: "storyboard_version", SubjectID: versionID,
			Metadata: map[string]string{"code": f.Code}}); err != nil {
			return err
		}
		return s.Queue.QueueAssembly(ctx, tx, brandID, versionID)
	})
}

// Open runs the policy and opens the MP4, or the sidecar subtitles ("vtt" or "srt"), for streaming; the caller closes it. A
// download of the video is audited before any byte is sent. The policy runs on every call, so a revoked assignment fails the
// next request.
func (s *Service) Open(ctx context.Context, actor access.Actor, brandID, id int64, sidecar string, download bool) (io.ReadSeekCloser, int64, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID); err != nil {
		return nil, 0, err
	}
	vv, err := q.GetVideoVersion(ctx, db.GetVideoVersionParams{ID: id, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, access.ErrNotVisible
	} else if err != nil {
		return nil, 0, err
	}
	if err := purge.EnsureAvailable(ctx, s.Pool, purge.VideoVersion, vv.ID); err != nil {
		return nil, 0, err
	}
	if sidecar != "" {
		key := vv.SubtitlesUri
		if sidecar == "srt" {
			key = vv.SrtUri
		}
		if key == "" { // an External Finish has no sidecar file; a video without dialogue, or from before SRT, has no SRT
			return nil, 0, access.ErrNotVisible
		}
		return s.reader(ctx, key)
	}
	if download {
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "video_version.downloaded", Brand: brandID, SubjectType: "video_version", SubjectID: vv.ID,
			Metadata: map[string]string{"version": fmt.Sprint(vv.Version)}}); err != nil {
			return nil, 0, err
		}
	}
	return catalog.NewObjectReader(ctx, s.Storage, vv.Uri, vv.SizeBytes), vv.SizeBytes, nil
}

// OpenPoster opens a Video Version's poster under the policy of Open. A Video Version without one (made before posters,
// or whose extraction failed) is not found, as is another Brand's.
func (s *Service) OpenPoster(ctx context.Context, actor access.Actor, brandID, id int64) (io.ReadSeekCloser, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID); err != nil {
		return nil, err
	}
	vv, err := q.GetVideoVersion(ctx, db.GetVideoVersionParams{ID: id, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && vv.PosterUri == "" {
		return nil, access.ErrNotVisible
	} else if err != nil {
		return nil, err
	}
	if err := purge.EnsureAvailable(ctx, s.Pool, purge.VideoVersion, vv.ID); err != nil {
		return nil, err
	}
	return catalog.OpenPoster(ctx, s.Storage, vv.PosterUri)
}

// reader opens a small stored object whose size the database does not keep: the subtitles.
func (s *Service) reader(ctx context.Context, key string) (io.ReadSeekCloser, int64, error) {
	r, err := s.Storage.Open(ctx, key, 0, -1)
	if err != nil {
		return nil, 0, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return nil, 0, err
	}
	return bytesCloser{bytes.NewReader(b)}, int64(len(b)), nil
}

type bytesCloser struct{ *bytes.Reader }

func (bytesCloser) Close() error { return nil }

// OpenFile opens a stored video for a caller that has already run its own policy, such as the package a Brand Approver
// reads. The Video Version page goes through Open, which runs the video policy itself.
func (s *Service) OpenFile(ctx context.Context, uri string, size int64) io.ReadSeekCloser {
	return catalog.NewObjectReader(ctx, s.Storage, uri, size)
}

// OpenSidecar opens a stored subtitles file for a caller that has already run its own policy.
func (s *Service) OpenSidecar(ctx context.Context, key string) (io.ReadSeekCloser, int64, error) {
	return s.reader(ctx, key)
}
