package catalog

import (
	"context"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

// MusicTrack is one licensed music file of a Brand Kit, with the licence note and the period [ValidFrom, ValidUntil) it
// covers. A track is only ever added: a changed licence is another track.
type MusicTrack struct {
	ID          int64
	Filename    string
	ContentType string
	Size        int64
	SHA256      string
	LicenseNote string
	ValidFrom   time.Time
	ValidUntil  time.Time
	CreatedBy   string
	CreatedAt   time.Time
	PurgeState  string
}

// MusicLibrary is a Brand Kit's music, newest first, and whether the actor may add to it.
type MusicLibrary struct {
	CanManage bool
	Tracks    []MusicTrack
}

// maxLicenseNote is in characters, the limit the database holds; 4 bytes a character still fit an upload's text field.
const maxLicenseNote = 1000

// ListMusic returns the Brand Kit's music tracks, newest first.
func (s *Service) ListMusic(ctx context.Context, actor access.Actor, brandID int64) (MusicLibrary, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadCatalog)
	if err != nil {
		return MusicLibrary{}, err
	}
	rows, err := q.ListMusicTracks(ctx, brandID)
	if err != nil {
		return MusicLibrary{}, err
	}
	staff := access.AuthorizeBrand(brand.HeldRoles, access.ReadProductionNotes) == nil // who did what is for Agency staff
	out := MusicLibrary{CanManage: access.AuthorizeBrand(brand.HeldRoles, access.ManageBrandKit) == nil, Tracks: []MusicTrack{}}
	for _, r := range rows {
		out.Tracks = append(out.Tracks, MusicTrack{ID: r.ID, Filename: r.OriginalFilename, ContentType: r.ContentType, Size: r.SizeBytes, SHA256: r.Sha256,
			LicenseNote: r.LicenseNote, ValidFrom: r.ValidFrom.Time, ValidUntil: r.ValidUntil.Time, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt.Time, PurgeState: r.PurgeState})
		if !staff {
			out.Tracks[len(out.Tracks)-1].CreatedBy = ""
		}
	}
	return out, nil
}

// AddMusic saves file, a WAV or MP3, as a music track of the Brand Kit. It needs a licence note and a period with its end
// after its start, and the file is checked like every upload.
func (s *Service) AddMusic(ctx context.Context, actor access.Actor, brandID int64, licenseNote string, validFrom, validUntil time.Time, filename string, file io.Reader) (MusicTrack, error) {
	if _, err := authorize(ctx, db.New(s.Pool), actor, brandID, access.ManageBrandKit); err != nil {
		return MusicTrack{}, err // before a byte is read: an unauthorized upload is never stored
	}
	licenseNote = strings.TrimSpace(licenseNote)
	if licenseNote == "" || utf8.RuneCountInString(licenseNote) > maxLicenseNote || validFrom.IsZero() || validUntil.IsZero() || !validFrom.Before(validUntil) {
		return MusicTrack{}, ErrInvalidInput
	}
	up, err := s.stageUpload(ctx, brandID, "music", file, "audio")
	if err != nil {
		return MusicTrack{}, err
	}
	out := MusicTrack{Filename: cleanFilename(filename), ContentType: up.contentType, Size: up.size, SHA256: up.sha256, LicenseNote: licenseNote,
		ValidFrom: validFrom, ValidUntil: validUntil, PurgeState: "available"}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageBrandKit); err != nil {
			return err
		}
		ins, err := q.InsertMusicTrack(ctx, db.InsertMusicTrackParams{BrandID: brandID, ObjectKey: up.objectKey, OriginalFilename: out.Filename,
			ContentType: up.contentType, SizeBytes: up.size, Sha256: up.sha256, LicenseNote: licenseNote,
			ValidFrom: pgtype.Timestamptz{Time: validFrom, Valid: true}, ValidUntil: pgtype.Timestamptz{Time: validUntil, Valid: true}, CreatedBy: actor.UserID})
		if err != nil {
			return err
		}
		out.ID, out.CreatedAt, out.CreatedBy = ins.ID, ins.CreatedAt.Time, ins.CreatedByEmail
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "brand_music.added", Brand: brandID, SubjectType: "brand_music_track", SubjectID: ins.ID,
			Metadata: map[string]string{"sha256": up.sha256, "valid_from": validFrom.UTC().Format(time.RFC3339), "valid_until": validUntil.UTC().Format(time.RFC3339)}})
	})
	return out, err
}
