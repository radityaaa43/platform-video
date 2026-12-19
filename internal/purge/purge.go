// Package purge deletes the media files of Studio (ADR-0007, amended 19 December 2026) and keeps every row. A Purge is a Plan of media
// rows and the object keys behind them, carried out in three steps so a failure never leaves a row Purged while its file remains:
// one transaction marks the rows Purge Pending, places Publication Holds and audits; each object is then deleted through Storage;
// a second transaction marks the rows Purged. Running a Purge again on rows left Pending finishes it. A scope (one Video Version
// now, a whole Brand later) only has to make a Plan; begin and finish are shared.
package purge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/storage"
)

var (
	// ErrPurged: the media was Purged (or a Purge of it is under way), so there is no file to play or download. HTTP 410.
	ErrPurged = errors.New("media has been purged")
	// ErrNameMismatch: the typed name is not the exact name of the item. HTTP 422.
	ErrNameMismatch = errors.New("typed name does not match")
	// ErrAlreadyPurged: the Video Version was Purged already, so there is nothing to preview or run. HTTP 409.
	ErrAlreadyPurged = errors.New("already purged")
)

// ReasonPurged is the Publication Hold placed on an intent whose file is gone.
const ReasonPurged = "media_purged"

// Kind is a table of media rows. Each has a purge_state, purged_at and purged_by.
type Kind string

const (
	VideoVersion   Kind = "video_version"
	Take           Kind = "take"
	ReferenceFile  Kind = "reference_file"
	SceneVersion   Kind = "scene_version"
	VoiceVersion   Kind = "voice_version"
	CharacterImage Kind = "character_image"
)

// kinds is the order in which a Purge touches the tables, the same for every Purge so two of them never lock rows crosswise.
var kinds = []Kind{VideoVersion, Take, ReferenceFile, SceneVersion, VoiceVersion, CharacterImage}

// tables are fixed names, never input: they are put into SQL by concatenation because a table name cannot be a parameter.
var tables = map[Kind]string{VideoVersion: "video_versions", Take: "takes", ReferenceFile: "reference_files", SceneVersion: "scene_versions",
	VoiceVersion: "voice_versions", CharacterImage: "character_images"}

// Item is one media row of a Plan and the object keys it owns.
type Item struct {
	Kind Kind
	ID   int64
	Keys []string
}

// Plan is what a Purge deletes: the rows it marks and the keys behind them.
type Plan struct{ Items []Item }

// Count is how many rows of one kind a Plan holds.
type Count struct {
	Kind  Kind
	Count int
}

// Counts lists the kinds a Plan holds, in a fixed order.
func (p Plan) Counts() []Count {
	var out []Count
	for _, k := range kinds {
		if n := p.count(k); n > 0 {
			out = append(out, Count{k, n})
		}
	}
	return out
}

func (p Plan) count(k Kind) (n int) {
	for _, it := range p.Items {
		if it.Kind == k {
			n++
		}
	}
	return n
}

func (p Plan) ids(k Kind) []int64 {
	var ids []int64
	for _, it := range p.Items {
		if it.Kind == k {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

// Service plans and runs Purges.
type Service struct {
	Pool    *pgxpool.Pool
	Storage storage.Storage
	Now     func() time.Time // nil: time.Now
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Name is the name an Agency Admin types to confirm the Purge of a Video Version.
func Name(version int32) string { return fmt.Sprintf("Video Version %d", version) }

// EnsureAvailable answers ErrPurged for a media row that is Purged or being Purged, for the code that serves its file.
func EnsureAvailable(ctx context.Context, d db.DBTX, kind Kind, id int64) error {
	var state string
	if err := d.QueryRow(ctx, "SELECT purge_state FROM "+tables[kind]+" WHERE id = $1", id).Scan(&state); err != nil {
		return err
	}
	if state != "available" {
		return ErrPurged
	}
	return nil
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func (s *Service) authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64) error {
	b, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	return access.AuthorizePurge(actor, b.HeldRoles)
}

// Preview is what the Purge of a Video Version would delete.
type Preview struct {
	Name          string
	State         string
	Objects       []Count
	UnsentIntents int
}

// PreviewVideoVersion says what a Purge of the Video Version would delete, to an Agency Admin. It changes nothing.
func (s *Service) PreviewVideoVersion(ctx context.Context, actor access.Actor, brandID, id int64) (Preview, error) {
	q := db.New(s.Pool)
	if err := s.authorize(ctx, q, actor, brandID); err != nil {
		return Preview{}, err
	}
	vv, err := q.GetVideoVersionPurge(ctx, db.GetVideoVersionPurgeParams{ID: id, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Preview{}, access.ErrNotVisible
	} else if err != nil {
		return Preview{}, err
	}
	if vv.PurgeState == "purged" {
		return Preview{}, ErrAlreadyPurged
	}
	plan, err := planVideoVersion(ctx, s.Pool, brandID, id)
	if err != nil {
		return Preview{}, err
	}
	intents, err := q.ListUnsentIntentsOfVideoVersions(ctx, db.ListUnsentIntentsOfVideoVersionsParams{BrandID: brandID, VideoVersionIds: []int64{id}})
	if err != nil {
		return Preview{}, err
	}
	return Preview{Name: Name(vv.Version), State: vv.PurgeState, Objects: plan.Counts(), UnsentIntents: len(intents)}, nil
}

// Result is what a finished Purge removed.
type Result struct {
	Objects        []Count
	ObjectsRemoved int
}

// PurgeVideoVersion Purges a Video Version after the exact name is typed: its file, and every Take and Brand-owned asset version no
// other Video Version that is not Purged still uses. Running it again on a Video Version left Purge Pending finishes the job.
func (s *Service) PurgeVideoVersion(ctx context.Context, actor access.Actor, brandID, id int64, typedName string) (Result, error) {
	var plan Plan
	var keys []string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := s.authorize(ctx, q, actor, brandID); err != nil {
			return err
		}
		vv, err := q.LockVideoVersionPurge(ctx, db.LockVideoVersionPurgeParams{ID: id, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		switch {
		case vv.PurgeState == "purged":
			return ErrAlreadyPurged
		case typedName != Name(vv.Version):
			return ErrNameMismatch
		}
		if plan, err = planVideoVersion(ctx, tx, brandID, id); err != nil {
			return err
		}
		keys, err = begin(ctx, tx, actor, brandID, "video_version", id, plan, s.now())
		return err
	})
	if err != nil {
		return Result{}, err
	}
	return s.finish(ctx, actor, brandID, "video_version", id, plan, keys)
}

// begin is step one: it marks the Plan's rows Purge Pending, holds the intents of the Video Versions it names that are not sent yet and
// audits. It returns the keys step two deletes: those of the Plan no other media row that is not Purged still owns, because an object's
// key is its content, so two rows of a Brand with the same file share it.
func begin(ctx context.Context, tx pgx.Tx, actor access.Actor, brandID int64, scope string, targetID int64, plan Plan, now time.Time) ([]string, error) {
	for _, kind := range kinds {
		if ids := plan.ids(kind); len(ids) > 0 {
			if _, err := tx.Exec(ctx, "UPDATE "+tables[kind]+" SET purge_state = 'purge_pending' WHERE id = ANY($1) AND brand_id = $2 AND purge_state = 'available'", ids, brandID); err != nil {
				return nil, err
			}
		}
	}
	q := db.New(tx)
	if vvs := plan.ids(VideoVersion); len(vvs) > 0 {
		intents, err := q.ListUnsentIntentsOfVideoVersions(ctx, db.ListUnsentIntentsOfVideoVersionsParams{BrandID: brandID, VideoVersionIds: vvs})
		if err != nil {
			return nil, err
		}
		for _, id := range intents {
			if err := q.InsertHold(ctx, db.InsertHoldParams{BrandID: brandID, IntentID: id, Reason: ReasonPurged}); err != nil {
				return nil, err
			}
			if n, err := q.TransitionIntent(ctx, db.TransitionIntentParams{ID: id, BrandID: brandID, ToStatus: "held", FromStatuses: []string{"scheduled", "upload_ready"}, Now: ts(now)}); err != nil {
				return nil, err
			} else if n == 0 {
				return nil, errors.New("purge: a locked intent changed status")
			}
			if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "publication_intent.held", Brand: brandID, SubjectType: "publication_intent", SubjectID: id,
				Metadata: map[string]string{"reasons": ReasonPurged}}); err != nil {
				return nil, err
			}
		}
	}
	var all []string
	for _, it := range plan.Items {
		all = append(all, it.Keys...)
	}
	slices.Sort(all)
	keys, err := unshared(ctx, tx, brandID, slices.Compact(all))
	if err != nil {
		return nil, err
	}
	return keys, audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "purge.started", Brand: brandID, SubjectType: scope, SubjectID: targetID,
		Metadata: map[string]string{"scope": scope, "objects": fmt.Sprint(len(keys)), "outcome": "pending"}})
}

// unshared is the keys no media row of the Brand that is not Purged or Pending still owns.
func unshared(ctx context.Context, tx pgx.Tx, brandID int64, keys []string) ([]string, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT k FROM unnest($1::text[]) k WHERE NOT (
		EXISTS (SELECT 1 FROM video_versions WHERE brand_id = $2 AND purge_state = 'available' AND k IN (uri, subtitles_uri, poster_uri))
		OR EXISTS (SELECT 1 FROM takes WHERE brand_id = $2 AND purge_state = 'available' AND k IN (uri, poster_uri))
		OR EXISTS (SELECT 1 FROM reference_files WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM scene_versions WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM voice_versions WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM character_images WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM character_checks WHERE brand_id = $2 AND object_key = k))`, keys, brandID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// finish is steps two and three. It runs without the request's cancellation, so a closed connection does not leave a Purge half done.
func (s *Service) finish(ctx context.Context, actor access.Actor, brandID int64, scope string, targetID int64, plan Plan, keys []string) (Result, error) {
	ctx = context.WithoutCancel(ctx)
	for _, key := range keys {
		if err := s.Storage.Delete(ctx, key); err != nil {
			return Result{}, fmt.Errorf("purge: deleting an object: %w", err) // the rows stay Pending: running the Purge again finishes it
		}
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		now := s.now()
		for _, kind := range kinds {
			if ids := plan.ids(kind); len(ids) > 0 {
				if _, err := tx.Exec(ctx, "UPDATE "+tables[kind]+" SET purge_state = 'purged', purged_at = $3, purged_by = $4 WHERE id = ANY($1) AND brand_id = $2 AND purge_state = 'purge_pending'",
					ids, brandID, now, actor.UserID); err != nil {
					return err
				}
			}
		}
		return audit.Record(ctx, db.New(tx), audit.Event{Actor: actor.UserID, Action: "purge.completed", Brand: brandID, SubjectType: scope, SubjectID: targetID,
			Metadata: map[string]string{"scope": scope, "objects": fmt.Sprint(len(keys)), "outcome": "purged"}})
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Objects: plan.Counts(), ObjectsRemoved: len(keys)}, nil
}

// planVideoVersion is the Video Version, and the Takes and Brand-owned asset versions it uses that no other Video Version still
// available uses. What an assembled Video Version uses: the Takes its manifest names, and the reference files, Scene versions and
// Character images and Voice versions of its Storyboard Version's Shots and Ad. An External Finish uses only its own file.
func planVideoVersion(ctx context.Context, d db.DBTX, brandID, id int64) (Plan, error) {
	rows, err := d.Query(ctx, `
WITH uses (vv_id, kind, id) AS (
    SELECT v.id, 'take', t.id
    FROM video_versions v
    CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(v.manifest->'shots') = 'array' THEN v.manifest->'shots' ELSE '[]'::jsonb END) s
    CROSS JOIN LATERAL (VALUES ((s->>'selectedTakeId')::bigint), ((s->'audio'->>'takeId')::bigint)) t (id)
    WHERE v.brand_id = $1 AND v.origin = 'assembled' AND t.id IS NOT NULL
  UNION ALL
    SELECT v.id, 'reference_file', r.id
    FROM video_versions v
    JOIN storyboard_shots ss ON ss.storyboard_version_id = v.storyboard_version_id AND ss.brand_id = v.brand_id
    JOIN shots sh ON sh.id = ss.shot_id AND sh.brand_id = ss.brand_id
    CROSS JOIN LATERAL (SELECT sh.sku_asset_id AS id UNION SELECT a.reference_file_id FROM shot_source_assets a WHERE a.shot_id = sh.id AND a.brand_id = sh.brand_id) r
    WHERE v.brand_id = $1 AND v.origin = 'assembled' AND r.id IS NOT NULL
  UNION ALL
    SELECT v.id, 'scene_version', sh.scene_version_id
    FROM video_versions v
    JOIN storyboard_shots ss ON ss.storyboard_version_id = v.storyboard_version_id AND ss.brand_id = v.brand_id
    JOIN shots sh ON sh.id = ss.shot_id AND sh.brand_id = ss.brand_id
    WHERE v.brand_id = $1 AND v.origin = 'assembled' AND sh.scene_version_id IS NOT NULL
  UNION ALL
    SELECT v.id, 'character_image', ci.id
    FROM video_versions v
    JOIN storyboard_versions sv ON sv.id = v.storyboard_version_id AND sv.brand_id = v.brand_id
    JOIN variants va ON va.id = sv.variant_id AND va.brand_id = sv.brand_id
    JOIN ads ad ON ad.id = va.ad_id AND ad.brand_id = va.brand_id
    JOIN character_images ci ON ci.character_version_id = ad.character_version_id AND ci.brand_id = v.brand_id
    WHERE v.brand_id = $1 AND v.origin = 'assembled'
  UNION ALL
    SELECT v.id, 'voice_version', vo.id
    FROM video_versions v
    JOIN storyboard_versions sv ON sv.id = v.storyboard_version_id AND sv.brand_id = v.brand_id
    JOIN variants va ON va.id = sv.variant_id AND va.brand_id = sv.brand_id
    JOIN ads ad ON ad.id = va.ad_id AND ad.brand_id = va.brand_id
    JOIN character_checks cc ON cc.character_version_id = ad.character_version_id AND cc.voice_version_id IS NOT NULL
    JOIN voice_versions vo ON vo.id = cc.voice_version_id AND vo.brand_id = v.brand_id
    WHERE v.brand_id = $1 AND v.origin = 'assembled'
), free AS (
    SELECT DISTINCT m.kind, m.id FROM uses m
    WHERE m.vv_id = $2 AND NOT EXISTS (
        SELECT 1 FROM uses u JOIN video_versions w ON w.id = u.vv_id
        WHERE u.vv_id <> $2 AND w.purge_state = 'available' AND u.kind = m.kind AND u.id = m.id)
)
SELECT 'video_version', v.id, array_remove(ARRAY[v.uri, v.subtitles_uri, v.poster_uri], '')
  FROM video_versions v WHERE v.id = $2 AND v.brand_id = $1
UNION ALL SELECT 'take', t.id, array_remove(ARRAY[t.uri, t.poster_uri], '')
  FROM takes t JOIN free f ON f.kind = 'take' AND f.id = t.id WHERE t.brand_id = $1 AND t.purge_state <> 'purged'
UNION ALL SELECT 'reference_file', r.id, ARRAY[r.object_key]
  FROM reference_files r JOIN free f ON f.kind = 'reference_file' AND f.id = r.id WHERE r.brand_id = $1 AND r.purge_state <> 'purged'
UNION ALL SELECT 'scene_version', s.id, ARRAY[s.object_key]
  FROM scene_versions s JOIN free f ON f.kind = 'scene_version' AND f.id = s.id WHERE s.brand_id = $1 AND s.purge_state <> 'purged'
UNION ALL SELECT 'voice_version', o.id, ARRAY[o.object_key]
  FROM voice_versions o JOIN free f ON f.kind = 'voice_version' AND f.id = o.id WHERE o.brand_id = $1 AND o.purge_state <> 'purged'
UNION ALL SELECT 'character_image', c.id, ARRAY[c.object_key]
  FROM character_images c JOIN free f ON f.kind = 'character_image' AND f.id = c.id WHERE c.brand_id = $1 AND c.purge_state <> 'purged'
ORDER BY 1, 2`, brandID, id)
	if err != nil {
		return Plan{}, err
	}
	defer rows.Close()
	var plan Plan
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Kind, &it.ID, &it.Keys); err != nil {
			return Plan{}, err
		}
		plan.Items = append(plan.Items, it)
	}
	return plan, rows.Err()
}
