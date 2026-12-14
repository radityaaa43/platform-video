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
	"github.com/radityaaa43/platform-video/internal/storage"
)

// Service is what the API reads of Video Versions. Every call runs the Brand policy.
type Service struct {
	Pool    *pgxpool.Pool
	Storage storage.Storage
}

// VideoVersion is one assembled video of a Storyboard Version.
type VideoVersion struct {
	ID         int64
	Version    int32
	Checksum   string
	SizeBytes  int64
	DurationMs int64
	Manifest   Manifest
	CreatedAt  time.Time
}

// View is the Video Versions of a Storyboard Version, newest first. Assembling is true while its Selected Takes are
// complete but no Video Version has been made from them yet, so the page keeps polling.
type View struct {
	Versions   []VideoVersion
	Assembling bool
}

func authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64) error {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	return access.AuthorizeBrand(brand.HeldRoles, access.ReadVideo)
}

// List returns the Video Versions of a Storyboard Version. A role that may not see video gets access.ErrForbidden.
func (s *Service) List(ctx context.Context, actor access.Actor, brandID, versionID int64) (View, error) {
	q := db.New(s.Pool)
	if err := authorize(ctx, q, actor, brandID); err != nil {
		return View{}, err
	}
	rows, err := q.ListVideoVersions(ctx, db.ListVideoVersionsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return View{}, err
	}
	out := View{Versions: make([]VideoVersion, len(rows))}
	for i, r := range rows {
		v := VideoVersion{ID: r.ID, Version: r.Version, Checksum: r.Checksum, SizeBytes: r.SizeBytes, DurationMs: r.DurationMs, CreatedAt: r.CreatedAt.Time}
		if err := json.Unmarshal(r.Manifest, &v.Manifest); err != nil {
			return View{}, err
		}
		out.Versions[i] = v
	}
	shots, err := q.ListVersionAssemblyShots(ctx, db.ListVersionAssemblyShotsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return View{}, err
	}
	if key, ready := selectionKey(shots); ready {
		current := len(rows) > 0 && rows[0].SelectionKey == key
		out.Assembling = !current
	}
	return out, nil
}

// Open runs the policy and opens the MP4 (or its WebVTT subtitles) for streaming; the caller closes it. A download of the
// video is audited before any byte is sent. The policy runs on every call, so a revoked assignment fails the next request.
func (s *Service) Open(ctx context.Context, actor access.Actor, brandID, id int64, subtitles, download bool) (io.ReadSeekCloser, int64, error) {
	q := db.New(s.Pool)
	if err := authorize(ctx, q, actor, brandID); err != nil {
		return nil, 0, err
	}
	vv, err := q.GetVideoVersion(ctx, db.GetVideoVersionParams{ID: id, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, access.ErrNotVisible
	} else if err != nil {
		return nil, 0, err
	}
	if subtitles {
		return s.reader(ctx, vv.SubtitlesUri)
	}
	if download {
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "video_version.downloaded", Brand: brandID, SubjectType: "video_version", SubjectID: vv.ID,
			Metadata: map[string]string{"version": fmt.Sprint(vv.Version)}}); err != nil {
			return nil, 0, err
		}
	}
	return catalog.NewObjectReader(ctx, s.Storage, vv.Uri, vv.SizeBytes), vv.SizeBytes, nil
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
