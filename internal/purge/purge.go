// Package purge deletes the media files of Studio (ADR-0007, amended 19 December 2026) and keeps every row. A Purge is a Plan of media
// rows and the object keys behind them, carried out in three steps so a failure never leaves a row Purged while its file remains:
// one transaction marks the rows Purge Pending, places Publication Holds and audits; each object is then deleted through Storage;
// a second transaction marks the rows Purged. Running a Purge again on rows left Pending finishes it. A scope (one Video Version
// or a whole Brand) only has to make a Plan; begin and finish are shared.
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
	"github.com/radityaaa43/platform-video/internal/notification"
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

// Kind is a table of media rows. Each has a purge_state, purged_at and purged_by. A Video Version Purge plans only VideoVersion rows; the
// other kinds are for the Brand Purge and for EnsureAvailable.
type Kind string

const (
	VideoVersion   Kind = "video_version"
	Take           Kind = "take"
	ReferenceFile  Kind = "reference_file"
	SceneVersion   Kind = "scene_version"
	VoiceVersion   Kind = "voice_version"
	CharacterImage Kind = "character_image"
	CharacterCheck Kind = "character_check" // the evidence file of a Gate check
	CharacterStudy Kind = "character_study" // a Study's files, with its reference photo and speech (character_study_keys)
	MusicTrack     Kind = "music_track"
)

// kinds is the order in which a Purge touches the tables, the same for every Purge so two of them never lock rows crosswise.
var kinds = []Kind{VideoVersion, Take, ReferenceFile, SceneVersion, VoiceVersion, CharacterImage, CharacterCheck, CharacterStudy, MusicTrack}

// tables are fixed names, never input: they are put into SQL by concatenation because a table name cannot be a parameter.
var tables = map[Kind]string{VideoVersion: "video_versions", Take: "takes", ReferenceFile: "reference_files", SceneVersion: "scene_versions",
	VoiceVersion: "voice_versions", CharacterImage: "character_images", CharacterCheck: "character_checks",
	CharacterStudy: "character_studies", MusicTrack: "brand_music_tracks"}

// keyExprs are the object keys a row of each table owns, for the Brand Purge's Plan. Fixed SQL, never input.
var keyExprs = map[Kind]string{VideoVersion: "array_remove(ARRAY[uri, subtitles_uri, poster_uri, srt_uri], '')", Take: "array_remove(ARRAY[uri, poster_uri], '')",
	ReferenceFile: "ARRAY[object_key]", SceneVersion: "ARRAY[object_key]", VoiceVersion: "ARRAY[object_key]", CharacterImage: "ARRAY[object_key]",
	CharacterCheck: "ARRAY[object_key]", CharacterStudy: "character_study_keys(id)", MusicTrack: "ARRAY[object_key]"}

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

func (s *Service) authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64) (db.GetBrandAccessRow, error) {
	b, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return b, access.ErrNotVisible
	} else if err != nil {
		return b, err
	}
	return b, access.AuthorizePurge(actor, b.HeldRoles)
}

// Preview is what the Purge of a Video Version would delete.
type Preview struct {
	Name          string
	State         string
	Objects       []Count
	UnsentIntents int
	LivePosts     []db.ListLivePostsOfVideoVersionRow // never blocks the Purge: the Agency Admin may open a Takedown Task for any of them
}

// PreviewVideoVersion says what a Purge of the Video Version would delete, to an Agency Admin. It changes nothing.
func (s *Service) PreviewVideoVersion(ctx context.Context, actor access.Actor, brandID, id int64) (Preview, error) {
	q := db.New(s.Pool)
	if _, err := s.authorize(ctx, q, actor, brandID); err != nil {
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
	posts, err := q.ListLivePostsOfVideoVersion(ctx, db.ListLivePostsOfVideoVersionParams{BrandID: brandID, VideoVersionID: id})
	if err != nil {
		return Preview{}, err
	}
	return Preview{Name: Name(vv.Version), State: vv.PurgeState, Objects: plan.Counts(), UnsentIntents: len(intents), LivePosts: posts}, nil
}

// Result is what a finished Purge removed.
type Result struct {
	Objects        []Count
	ObjectsRemoved int
}

// PurgeVideoVersion Purges a Video Version after the exact name is typed: its own media file, never its Takes or assets. Running it
// again on a Video Version left Purge Pending finishes the job.
func (s *Service) PurgeVideoVersion(ctx context.Context, actor access.Actor, brandID, id int64, typedName string) (Result, error) {
	var plan Plan
	var keys []string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := s.authorize(ctx, q, actor, brandID); err != nil {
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
// key is its content, so two rows of a Brand with the same file share it (two assemblies with identical output, say).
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
			if err := notification.Tell(ctx, q, notification.Handoff{Kind: notification.PublicationHold, BrandID: brandID, ActorID: actor.UserID, IntentID: id}); err != nil {
				return nil, err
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
		EXISTS (SELECT 1 FROM video_versions WHERE brand_id = $2 AND purge_state = 'available' AND k IN (uri, subtitles_uri, poster_uri, srt_uri))
		OR EXISTS (SELECT 1 FROM takes WHERE brand_id = $2 AND purge_state = 'available' AND k IN (uri, poster_uri))
		OR EXISTS (SELECT 1 FROM reference_files WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM scene_versions WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM voice_versions WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM character_images WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM character_checks WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k)
		OR EXISTS (SELECT 1 FROM character_studies WHERE brand_id = $2 AND purge_state = 'available' AND k = ANY(character_study_keys(id)))
		OR EXISTS (SELECT 1 FROM brand_music_tracks WHERE brand_id = $2 AND purge_state = 'available' AND object_key = k))`, keys, brandID)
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

// planVideoVersion is the Video Version's own media file, and nothing else (ADR-0007, amended 19 December 2026): its Takes and the
// Brand-owned asset versions stay Available, because the Video Version can be reassembled from them and the next Campaign may use them.
func planVideoVersion(ctx context.Context, d db.DBTX, brandID, id int64) (Plan, error) {
	var it Item
	it.Kind, it.ID = VideoVersion, id
	err := d.QueryRow(ctx, `SELECT array_remove(ARRAY[uri, subtitles_uri, poster_uri, srt_uri], '') FROM video_versions WHERE id = $1 AND brand_id = $2`, id, brandID).Scan(&it.Keys)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Items: []Item{it}}, nil
}

// PreviewBrand says what a Purge of the whole Brand would delete, to an Agency Admin. It changes nothing.
func (s *Service) PreviewBrand(ctx context.Context, actor access.Actor, brandID int64) (Preview, error) {
	b, err := s.authorize(ctx, db.New(s.Pool), actor, brandID)
	if err != nil {
		return Preview{}, err
	}
	plan, pending, err := planBrand(ctx, s.Pool, brandID)
	if err != nil {
		return Preview{}, err
	}
	if len(plan.Items) == 0 {
		return Preview{}, ErrAlreadyPurged
	}
	intents, err := db.New(s.Pool).ListUnsentIntentsOfVideoVersions(ctx, db.ListUnsentIntentsOfVideoVersionsParams{BrandID: brandID, VideoVersionIds: plan.ids(VideoVersion)})
	if err != nil {
		return Preview{}, err
	}
	state := "available"
	if pending {
		state = "purge_pending"
	}
	return Preview{Name: b.Name, State: state, Objects: plan.Counts(), UnsentIntents: len(intents)}, nil
}

// PurgeBrand Purges every media file of the Brand after its exact name is typed: Video Versions, Takes, the Brand's own asset versions,
// Character Studies and music.
// Agency-owned Characters and Voices belong to no Brand and are never planned. Running it again on a Brand left Purge Pending finishes the job.
func (s *Service) PurgeBrand(ctx context.Context, actor access.Actor, brandID int64, typedName string) (Result, error) {
	var plan Plan
	var keys []string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		b, err := s.authorize(ctx, db.New(tx), actor, brandID)
		if err != nil {
			return err
		}
		// NO KEY UPDATE: two Purges of one Brand run one after the other, while rows that point at the Brand can still be inserted.
		if _, err := tx.Exec(ctx, "SELECT 1 FROM brands WHERE id = $1 FOR NO KEY UPDATE", brandID); err != nil {
			return err
		}
		if typedName != b.Name {
			return ErrNameMismatch
		}
		if plan, _, err = planBrand(ctx, tx, brandID); err != nil {
			return err
		}
		if len(plan.Items) == 0 {
			return ErrAlreadyPurged
		}
		keys, err = begin(ctx, tx, actor, brandID, "brand", brandID, plan, s.now())
		return err
	})
	if err != nil {
		return Result{}, err
	}
	return s.finish(ctx, actor, brandID, "brand", brandID, plan, keys)
}

// planBrand is every media row of the Brand not Purged yet, and whether an earlier Purge left some of them Pending. Rows with no brand_id
// (the Agency's Characters and Voices) never match.
func planBrand(ctx context.Context, d db.DBTX, brandID int64) (plan Plan, pending bool, err error) {
	for _, kind := range kinds {
		where := ""
		if kind == CharacterCheck {
			where = " AND object_key IS NOT NULL" // the voice_version check keeps no file
		} else if kind == CharacterStudy {
			// A Study without a file yet stays Available, so a later Purge finds what its job makes, as with a late Take.
			where = " AND cardinality(character_study_keys(id)) > 0"
		}
		rows, err := d.Query(ctx, "SELECT id, "+keyExprs[kind]+", purge_state = 'purge_pending' FROM "+tables[kind]+" WHERE brand_id = $1 AND purge_state <> 'purged'"+where+" ORDER BY id", brandID)
		if err != nil {
			return Plan{}, false, err
		}
		for rows.Next() {
			it, p := Item{Kind: kind}, false
			if err := rows.Scan(&it.ID, &it.Keys, &p); err != nil {
				rows.Close()
				return Plan{}, false, err
			}
			plan.Items, pending = append(plan.Items, it), pending || p
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return Plan{}, false, err
		}
	}
	return plan, pending, nil
}
