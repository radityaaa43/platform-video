package catalog

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/purge"
)

// VoiceVersion is one locked, immutable snapshot of a Voice: its language and preview audio.
type VoiceVersion struct {
	ID          int64
	Version     int32
	Language    string
	Filename    string
	ContentType string
	Size        int64
	SHA256      string
	CreatedBy   string
	CreatedAt   time.Time
	PurgeState  string // available, purge_pending or purged: anything but available has no file
	// Provider and ProviderVoiceID name the vendor voice that speaks this version; both are empty on a version saved
	// before they were asked for, which cannot make new speech.
	Provider        string
	ProviderVoiceID string
}

// Voice is a named synthetic voice with its versions, newest first.
type Voice struct {
	ID        int64
	Name      string
	CreatedAt time.Time
	Versions  []VoiceVersion
}

// VoiceLibrary is an owner's Voices, and whether the actor may add to them. Brand is zero for the Agency.
type VoiceLibrary struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
	Voices    []Voice
}

// language is a BCP 47 tag such as id-ID, the same shape the database accepts.
var language = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// vendorVoiceID is an ElevenLabs voice ID, the same shape the database accepts; it goes into the vendor's URL path.
var vendorVoiceID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// minTypedVoiceID refuses a name typed as the ID ("Sekar"), which would be locked for good.
// shortcut: ElevenLabs documents no length, its IDs have about 20 characters; look the ID up at the vendor if a wrong one still gets through.
const minTypedVoiceID = 16

// ListVoices returns the owner's Voices by name, each with every version.
func (s *Service) ListVoices(ctx context.Context, actor access.Actor, owner Owner) (VoiceLibrary, error) {
	q := db.New(s.Pool)
	acc, err := authorizeOwner(ctx, q, actor, owner, access.ReadCatalog)
	if err != nil {
		return VoiceLibrary{}, err
	}
	rows, err := q.ListOwnerVoices(ctx, owner.column())
	if err != nil {
		return VoiceLibrary{}, err
	}
	staff := owner.Agency || access.AuthorizeBrand(acc.Brand.HeldRoles, access.ReadProductionNotes) == nil // who did what is for Agency staff
	out := VoiceLibrary{Brand: acc.Brand, CanManage: acc.CanManage, Voices: []Voice{}}
	for _, r := range rows {
		if n := len(out.Voices); n == 0 || out.Voices[n-1].ID != r.VoiceID {
			out.Voices = append(out.Voices, Voice{ID: r.VoiceID, Name: r.Name, CreatedAt: r.VoiceCreatedAt.Time, Versions: []VoiceVersion{}})
		}
		last := &out.Voices[len(out.Voices)-1]
		if r.VersionID.Valid {
			last.Versions = append(last.Versions, VoiceVersion{ID: r.VersionID.Int64, Version: r.Version.Int32, Language: r.Language.String,
				Filename: r.OriginalFilename.String, ContentType: r.ContentType.String, Size: r.SizeBytes.Int64, SHA256: r.Sha256.String,
				CreatedBy: r.CreatedBy.String, CreatedAt: r.CreatedAt.Time, PurgeState: r.PurgeState, Provider: r.Provider.String,
				ProviderVoiceID: r.ProviderVoiceID.String})
			if !staff {
				last.Versions[len(last.Versions)-1].CreatedBy = ""
			}
		}
	}
	return out, nil
}

// CreateVoice creates a Voice with no version yet.
func (s *Service) CreateVoice(ctx context.Context, actor access.Actor, owner Owner, name string) (Voice, error) {
	if _, err := authorizeOwner(ctx, db.New(s.Pool), actor, owner, access.ManageCatalog); err != nil {
		return Voice{}, err
	}
	name, err := cleanName(name)
	if err != nil {
		return Voice{}, err
	}
	var out Voice
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorizeOwner(ctx, q, actor, owner, access.ManageCatalog); err != nil {
			return err
		}
		v, err := q.CreateVoice(ctx, db.CreateVoiceParams{BrandID: owner.column(), Name: name, CreatedBy: actor.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		out = Voice{ID: v.ID, Name: name, CreatedAt: v.CreatedAt.Time, Versions: []VoiceVersion{}}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "voice.created", Brand: owner.auditBrand(), SubjectType: "voice", SubjectID: v.ID,
			Metadata: map[string]string{"name": name}})
	})
	return out, err
}

// LockVoiceVersion saves file, a WAV or MP3 preview, as the Voice's next version, spoken by the ElevenLabs voice
// providerVoiceID. A saved version is locked from the start: no operation changes it, and a change is another version.
func (s *Service) LockVoiceVersion(ctx context.Context, actor access.Actor, owner Owner, voiceID int64, lang, providerVoiceID, filename string, file io.Reader) (VoiceVersion, error) {
	q := db.New(s.Pool)
	if _, err := authorizeOwner(ctx, q, actor, owner, access.ManageCatalog); err != nil {
		return VoiceVersion{}, err // before a byte is read: an unauthorized upload is never stored
	}
	lang = strings.TrimSpace(lang)
	providerVoiceID = strings.TrimSpace(providerVoiceID)
	if !language.MatchString(lang) || !vendorVoiceID.MatchString(providerVoiceID) || len(providerVoiceID) < minTypedVoiceID {
		return VoiceVersion{}, ErrInvalidInput
	}
	// Another owner's Voice is as missing as an unknown one. The lock is released at once: this only checks.
	if _, err := q.LockVoice(ctx, db.LockVoiceParams{ID: voiceID, BrandID: owner.column()}); errors.Is(err, pgx.ErrNoRows) {
		return VoiceVersion{}, access.ErrNotVisible
	} else if err != nil {
		return VoiceVersion{}, err
	}
	up, err := s.stageUpload(ctx, owner.auditBrand(), "voices", file, "audio")
	if err != nil {
		return VoiceVersion{}, err
	}

	var out VoiceVersion
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorizeOwner(ctx, q, actor, owner, access.ManageCatalog); err != nil {
			return err
		}
		if _, err := q.LockVoice(ctx, db.LockVoiceParams{ID: voiceID, BrandID: owner.column()}); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		ins, err := q.InsertVoiceVersion(ctx, db.InsertVoiceVersionParams{BrandID: owner.column(), VoiceID: voiceID, Language: lang, ObjectKey: up.objectKey,
			OriginalFilename: cleanFilename(filename), ContentType: up.contentType, SizeBytes: up.size, Sha256: up.sha256, CreatedBy: actor.UserID,
			Provider: "elevenlabs", ProviderVoiceID: providerVoiceID})
		if err != nil {
			return err
		}
		row, err := q.GetVoiceVersion(ctx, ins.ID)
		if err != nil {
			return err
		}
		out = VoiceVersion{ID: row.ID, Version: row.Version, Language: row.Language, Filename: row.OriginalFilename, ContentType: row.ContentType,
			Size: row.SizeBytes, SHA256: row.Sha256, CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt.Time, PurgeState: "available",
			Provider: row.Provider.String, ProviderVoiceID: row.ProviderVoiceID.String}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "voice.version_locked", Brand: owner.auditBrand(), SubjectType: "voice_version", SubjectID: ins.ID,
			Metadata: map[string]string{"voice_id": strconv.FormatInt(voiceID, 10), "version": strconv.Itoa(int(ins.Version)), "language": lang,
				"provider_voice_id": providerVoiceID}})
	})
	return out, err
}

// OpenVoiceVersion runs the policy and opens the preview audio for streaming; the caller closes it.
func (s *Service) OpenVoiceVersion(ctx context.Context, actor access.Actor, owner Owner, voiceID int64, version int32) (string, io.ReadSeekCloser, error) {
	q := db.New(s.Pool)
	if _, err := authorizeOwner(ctx, q, actor, owner, access.ReadCatalog); err != nil {
		return "", nil, err
	}
	row, err := q.GetVoiceVersionAudio(ctx, db.GetVoiceVersionAudioParams{VoiceID: voiceID, Version: version, BrandID: owner.column()})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, access.ErrNotVisible
	}
	if err != nil {
		return "", nil, err
	}
	if row.PurgeState != "available" {
		return "", nil, purge.ErrPurged
	}
	return row.ContentType, &objectReader{ctx: ctx, store: s.Storage, key: row.ObjectKey, size: row.SizeBytes}, nil
}
