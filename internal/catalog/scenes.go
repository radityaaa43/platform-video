package catalog

import (
	"context"
	"errors"
	"io"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/purge"
)

// SceneVersion is one immutable image of a Scene.
type SceneVersion struct {
	db.GetSceneVersionRow
	// UsageCount is how many Shots use this version. shortcut: Shots do not exist yet, so it is always 0; count
	// them here when they do.
	UsageCount int32
}

// Scene is a named place in a Brand's library, with its versions newest first.
type Scene struct {
	ID        int64
	Name      string
	CreatedAt pgtype.Timestamptz
	Versions  []SceneVersion
}

// SceneLibrary is a Brand's Scenes, and whether the actor may add to them.
type SceneLibrary struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
	Scenes    []Scene
}

// ListScenes returns the Brand's Scenes by name, each with every version.
func (s *Service) ListScenes(ctx context.Context, actor access.Actor, brandID int64) (SceneLibrary, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadCatalog)
	if err != nil {
		return SceneLibrary{}, err
	}
	rows, err := q.ListBrandSceneVersions(ctx, brandID)
	if err != nil {
		return SceneLibrary{}, err
	}
	staff := access.AuthorizeBrand(brand.HeldRoles, access.ReadProductionNotes) == nil // who did what is for Agency staff
	out := SceneLibrary{Brand: brand, CanManage: access.AuthorizeBrand(brand.HeldRoles, access.ManageCatalog) == nil, Scenes: []Scene{}}
	for _, r := range rows {
		if n := len(out.Scenes); n == 0 || out.Scenes[n-1].ID != r.SceneID {
			out.Scenes = append(out.Scenes, Scene{ID: r.SceneID, Name: r.Name, CreatedAt: r.SceneCreatedAt})
		}
		last := &out.Scenes[len(out.Scenes)-1]
		last.Versions = append(last.Versions, SceneVersion{GetSceneVersionRow: db.GetSceneVersionRow{
			Version: r.Version, ObjectKey: r.ObjectKey, OriginalFilename: r.OriginalFilename, ContentType: r.ContentType, SizeBytes: r.SizeBytes,
			Sha256: r.Sha256, Width: r.Width, Height: r.Height, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, PurgeState: r.PurgeState}})
		if !staff {
			last.Versions[len(last.Versions)-1].CreatedBy = ""
		}
	}
	return out, nil
}

// CreateScene creates a Scene named name whose version 1 is file, which must pass the same checks as a reference image.
func (s *Service) CreateScene(ctx context.Context, actor access.Actor, brandID int64, name, filename string, file io.Reader) (Scene, error) {
	if _, err := authorize(ctx, db.New(s.Pool), actor, brandID, access.ManageCatalog); err != nil {
		return Scene{}, err // before a byte is read: an unauthorized upload is never stored
	}
	name, err := cleanName(name)
	if err != nil {
		return Scene{}, err
	}
	up, err := s.stageUpload(ctx, brandID, "scenes", file, "image") // only images are Scene images
	if err != nil {
		return Scene{}, err
	}

	var out Scene
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// The assignment may have been revoked while the file uploaded.
		if _, err := authorize(ctx, q, actor, brandID, access.ManageCatalog); err != nil {
			return err
		}
		sc, err := q.CreateScene(ctx, db.CreateSceneParams{BrandID: brandID, Name: name})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		v, _, err := insertSceneVersion(ctx, q, actor, brandID, sc.ID, filename, up)
		if err != nil {
			return err
		}
		out = Scene{ID: sc.ID, Name: name, CreatedAt: sc.CreatedAt, Versions: []SceneVersion{v}}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "scene.created", Brand: brandID, SubjectType: "scene", SubjectID: sc.ID,
			Metadata: map[string]string{"name": name, "filename": v.OriginalFilename}})
	})
	return out, err
}

// AddSceneVersion stores file as the Scene's next version. Earlier versions are never changed.
func (s *Service) AddSceneVersion(ctx context.Context, actor access.Actor, brandID, sceneID int64, filename string, file io.Reader) (SceneVersion, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ManageCatalog); err != nil {
		return SceneVersion{}, err // before a byte is read: an unauthorized upload is never stored
	}
	// Another Brand's Scene is as missing as an unknown one.
	if _, err := q.GetScene(ctx, db.GetSceneParams{ID: sceneID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
		return SceneVersion{}, access.ErrNotVisible
	} else if err != nil {
		return SceneVersion{}, err
	}
	up, err := s.stageUpload(ctx, brandID, "scenes", file, "image") // only images are Scene images
	if err != nil {
		return SceneVersion{}, err
	}

	var out SceneVersion
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageCatalog); err != nil {
			return err
		}
		if _, err := q.LockScene(ctx, db.LockSceneParams{ID: sceneID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		v, id, err := insertSceneVersion(ctx, q, actor, brandID, sceneID, filename, up)
		if err != nil {
			return err
		}
		out = v
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "scene.version_created", Brand: brandID, SubjectType: "scene_version", SubjectID: id,
			Metadata: map[string]string{"scene_id": strconv.FormatInt(sceneID, 10), "version": strconv.Itoa(int(v.Version)), "filename": v.OriginalFilename}})
	})
	return out, err
}

// insertSceneVersion adds the Scene's next version and returns it with its row id, for the audit trail.
func insertSceneVersion(ctx context.Context, q *db.Queries, actor access.Actor, brandID, sceneID int64, filename string, up stagedUpload) (SceneVersion, int64, error) {
	ins, err := q.InsertSceneVersion(ctx, db.InsertSceneVersionParams{
		BrandID: brandID, SceneID: sceneID, ObjectKey: up.objectKey, OriginalFilename: cleanFilename(filename), ContentType: up.contentType,
		SizeBytes: up.size, Sha256: up.sha256, Width: up.width, Height: up.height, CreatedBy: actor.UserID,
	})
	if err != nil {
		return SceneVersion{}, 0, err
	}
	row, err := q.GetSceneVersion(ctx, db.GetSceneVersionParams{SceneID: sceneID, BrandID: brandID, Version: ins.Version})
	return SceneVersion{GetSceneVersionRow: row}, ins.ID, err
}

// OpenSceneVersion runs the policy and opens the image for streaming; the caller closes it. The policy runs on
// every call, so a revoked assignment fails the next request.
func (s *Service) OpenSceneVersion(ctx context.Context, actor access.Actor, brandID, sceneID int64, version int32) (SceneVersion, io.ReadSeekCloser, error) {
	q := db.New(s.Pool)
	if _, err := authorize(ctx, q, actor, brandID, access.ReadCatalog); err != nil {
		return SceneVersion{}, nil, err
	}
	row, err := q.GetSceneVersion(ctx, db.GetSceneVersionParams{SceneID: sceneID, BrandID: brandID, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return SceneVersion{}, nil, access.ErrNotVisible
	}
	if err != nil {
		return SceneVersion{}, nil, err
	}
	if row.PurgeState != "available" {
		return SceneVersion{}, nil, purge.ErrPurged
	}
	return SceneVersion{GetSceneVersionRow: row}, &objectReader{ctx: ctx, store: s.Storage, key: row.ObjectKey, size: row.SizeBytes}, nil
}
