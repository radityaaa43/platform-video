package catalog

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/prompt"
	"github.com/radityaaa43/platform-video/internal/purge"
)

const maxPersona = 2000

// ErrVersionLocked means the Character Version is locked, so nothing about it may change (HTTP 409).
var ErrVersionLocked = errors.New("character version is locked")

// GateGap is one acceptance gate check that is not satisfied yet, with a line for the person who must fix it.
type GateGap struct {
	Check   string
	Message string // Indonesian, shown as is
}

// GateError is the refusal to lock a Character Version while checks are missing (HTTP 409).
type GateError struct{ Missing []GateGap }

func (*GateError) Error() string { return "character version gate not passed" }

type gateCheck struct {
	check, message string
	need           int64
}

// gate is the Character acceptance gate, Workflow V2 Steps 01 to 05, in order. need is how many recorded rows
// satisfy a check: the Scene test needs two, one per distinct Scene, or per distinct setting for an Agency-owned Character.
var gate = []gateCheck{
	{"skin_texture", "Tekstur kulit realistis belum dicatat.", 1},
	{"reference_angles", "Sudut referensi belum dicatat.", 1},
	{"scene_test", "Uji di sedikitnya dua Scene berbeda belum dicatat.", 2},
	{"voice_version", "Voice Version yang tersimpan belum dicatat.", 1},
	{"lip_sync", "Uji lip-sync belum dicatat.", 1},
}

// pronounSets are the pronouns a Character Version may use; an empty string means not chosen yet.
var pronounSets = []string{"she_her", "he_him", "they_them"}

const (
	maxSubject             = 100
	maxPhysicalDescription = 4000
	maxSetting             = 100
)

// missingIdentity lists what the Prompt Templates need from a Character Version before it may lock.
func missingIdentity(subject, pronouns string) []GateGap {
	gaps := []GateGap{}
	if subject == "" {
		gaps = append(gaps, GateGap{Check: "subject", Message: "Subjek belum diisi."})
	}
	if pronouns == "" {
		gaps = append(gaps, GateGap{Check: "pronouns", Message: "Kata ganti belum dipilih."})
	}
	return gaps
}

// missingPortrait lists the master portrait a Character Version locks, unless it has one whose file is available.
func missingPortrait(has bool) []GateGap {
	if has {
		return nil
	}
	return []GateGap{{Check: "master_portrait", Message: "Potret master belum ada."}}
}

// missingChecks lists the gate checks that recorded (rows per check key) does not satisfy, in gate order.
func missingChecks(owner Owner, recorded map[string]int64) []GateGap {
	gaps := []GateGap{}
	for _, g := range gate {
		if owner.Agency && g.check == "scene_test" {
			g.message = "Uji di sedikitnya dua latar berbeda belum dicatat."
		}
		if recorded[g.check] < g.need {
			gaps = append(gaps, GateGap{Check: g.check, Message: g.message})
		}
	}
	return gaps
}

// CharacterImage is the master portrait or an angle reference of a Character Version.
type CharacterImage struct {
	ID          int64
	Kind        string // "master" or "angle"
	Filename    string
	ContentType string
	Size        int64
	SHA256      string
	Width       int32
	Height      int32
	CreatedBy   string
	CreatedAt   time.Time
	PurgeState  string // available, purge_pending or purged: anything but available has no file

	ShowsRealPerson *bool  // nil when no answer was recorded
	LicenseNote     string // only with a real person; empty when the actor may not read it (Client roles)
}

// PortraitConsent is what the uploader of a master portrait records (ADR-0014): RealPerson is "yes" or "no", with no
// default, and a yes needs a licence or consent note. The zero value records nothing, for angle references.
type PortraitConsent struct{ RealPerson, LicenseNote string }

func (p PortraitConsent) checked() (PortraitConsent, error) {
	p.LicenseNote = strings.TrimSpace(p.LicenseNote)
	switch {
	case p.RealPerson == "no":
		p.LicenseNote = ""
	case p.RealPerson != "yes" || p.LicenseNote == "" || utf8.RuneCountInString(p.LicenseNote) > maxLicenseNote:
		return p, ErrInvalidInput
	}
	return p, nil
}

// audit adds the answer to an event's metadata.
func (p PortraitConsent) audit(meta map[string]string) map[string]string {
	if p.RealPerson != "" {
		meta["shows_real_person"] = p.RealPerson
	}
	if p.LicenseNote != "" {
		meta["license_note"] = p.LicenseNote
	}
	return meta
}

// CharacterCheck is one recorded gate check: who recorded it and its evidence, a file or a saved Voice Version.
type CharacterCheck struct {
	ID             int64
	Check          string
	SceneID        int64 // the Scene tested, for the Scene test of a Brand's Character
	SceneName      string
	Setting        string // the setting tested, in words, for the Scene test of an Agency-owned Character
	VoiceVersionID int64  // the saved Voice Version, for the Voice Version check
	VoiceName      string
	VoiceVersion   int32
	Filename       string // the evidence file; empty for the Voice Version check
	ContentType    string
	Size           int64
	RecordedBy     string
	RecordedAt     time.Time
	PurgeState     string // of the evidence file
}

// CharacterVersion is a draft until it is locked; a locked one never changes again.
type CharacterVersion struct {
	ID        int64
	Version   int32
	Locked    bool
	LockedAt  time.Time
	LockedBy  string
	CreatedBy string
	CreatedAt time.Time
	Master    *CharacterImage
	Angles    []CharacterImage
	Checks    []CharacterCheck
	Missing   []GateGap // empty once the gate passes and for a locked version

	Subject             string  // the noun the Prompt Templates use, such as "woman"; empty until set
	Pronouns            string  // she_her, he_him or they_them; empty until set
	PhysicalDescription *string // nil when the actor may not read it (Client roles)

	Prompts []prompt.Prompt // the filled Step 01 to 05 Prompt Templates; nil for Client roles, empty until subject and pronouns are set
}

// Character is a synthetic presenter. Its persona is only this description.
type Character struct {
	ID        int64
	Name      string
	Persona   string
	CreatedBy string
	CreatedAt time.Time
	Versions  []CharacterVersion // newest first
}

// CharacterLibrary is an owner's Characters, and whether the actor may change them. Brand is zero for the Agency.
type CharacterLibrary struct {
	Brand      db.GetBrandAccessRow
	CanManage  bool
	Characters []Character
}

// loadCharacters assembles every Character of the owner with its versions, images and checks.
func loadCharacters(ctx context.Context, q *db.Queries, owner Owner) ([]Character, error) {
	chars, err := q.ListOwnerCharacters(ctx, owner.column())
	if err != nil {
		return nil, err
	}
	versions, err := q.ListOwnerCharacterVersions(ctx, owner.column())
	if err != nil {
		return nil, err
	}
	images, err := q.ListOwnerCharacterImages(ctx, owner.column())
	if err != nil {
		return nil, err
	}
	checks, err := q.ListOwnerCharacterChecks(ctx, owner.column())
	if err != nil {
		return nil, err
	}
	byVersion := map[int64]*CharacterVersion{}
	byCharacter := map[int64][]CharacterVersion{}
	for _, v := range versions {
		cv := CharacterVersion{ID: v.ID, Version: v.Version, Locked: v.LockedAt.Valid, LockedAt: v.LockedAt.Time, LockedBy: v.LockedBy.String,
			CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt.Time, Angles: []CharacterImage{}, Checks: []CharacterCheck{},
			Subject: v.Subject, Pronouns: v.Pronouns, PhysicalDescription: &v.PhysicalDescription}
		byCharacter[v.CharacterID] = append(byCharacter[v.CharacterID], cv)
	}
	for id := range byCharacter {
		for i := range byCharacter[id] {
			byVersion[byCharacter[id][i].ID] = &byCharacter[id][i]
		}
	}
	for _, i := range images {
		v := byVersion[i.CharacterVersionID]
		img := CharacterImage{ID: i.ID, Kind: i.Kind, Filename: i.OriginalFilename, ContentType: i.ContentType, Size: i.SizeBytes, SHA256: i.Sha256,
			Width: i.Width, Height: i.Height, CreatedBy: i.CreatedBy, CreatedAt: i.CreatedAt.Time, PurgeState: i.PurgeState,
			LicenseNote: i.LicenseNote.String}
		if i.ShowsRealPerson.Valid {
			img.ShowsRealPerson = &i.ShowsRealPerson.Bool
		}
		if i.Kind == "master" {
			v.Master = &img
		} else {
			v.Angles = append(v.Angles, img)
		}
	}
	recorded := map[int64]map[string]int64{}
	for _, k := range checks {
		v := byVersion[k.CharacterVersionID]
		v.Checks = append(v.Checks, CharacterCheck{ID: k.ID, Check: k.CheckKey, SceneID: k.SceneID.Int64, SceneName: k.SceneName.String, Setting: k.Setting.String,
			VoiceVersionID: k.VoiceVersionID.Int64, VoiceName: k.VoiceName.String, VoiceVersion: k.VoiceVersion.Int32, Filename: k.OriginalFilename.String,
			ContentType: k.ContentType.String, Size: k.SizeBytes.Int64, RecordedBy: k.RecordedBy, RecordedAt: k.RecordedAt.Time, PurgeState: k.PurgeState})
		if recorded[v.ID] == nil {
			recorded[v.ID] = map[string]int64{}
		}
		recorded[v.ID][k.CheckKey]++
	}
	out := []Character{}
	for _, c := range chars {
		vs := byCharacter[c.ID]
		for i := range vs {
			vs[i].Missing = []GateGap{}
			if vs[i].Prompts, err = prompt.Character(vs[i].Subject, vs[i].Pronouns); err != nil {
				return nil, err
			}
			if !vs[i].Locked {
				vs[i].Missing = slices.Concat(missingIdentity(vs[i].Subject, vs[i].Pronouns),
					missingPortrait(vs[i].Master != nil && vs[i].Master.PurgeState == "available"), missingChecks(owner, recorded[vs[i].ID]))
			}
		}
		out = append(out, Character{ID: c.ID, Name: c.Name, Persona: c.Persona, CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt.Time, Versions: vs})
	}
	return out, nil
}

// reloadVersion returns the Character Version as it stands now.
func reloadVersion(ctx context.Context, q *db.Queries, owner Owner, characterID int64, version int32) (CharacterVersion, error) {
	chars, err := loadCharacters(ctx, q, owner)
	if err != nil {
		return CharacterVersion{}, err
	}
	for _, c := range chars {
		if c.ID != characterID {
			continue
		}
		for _, v := range c.Versions {
			if v.Version == version {
				return v, nil
			}
		}
	}
	return CharacterVersion{}, access.ErrNotVisible
}

// ListCharacters returns the owner's Characters by name, each with its versions. A Client role gets them without what Agency
// staff keep to themselves: the physical description, the prompts, the gate and who did what.
func (s *Service) ListCharacters(ctx context.Context, actor access.Actor, owner Owner) (CharacterLibrary, error) {
	q := db.New(s.Pool)
	acc, err := authorizeOwner(ctx, q, actor, owner, access.ReadCatalog)
	if err != nil {
		return CharacterLibrary{}, err
	}
	chars, err := loadCharacters(ctx, q, owner)
	if !owner.Agency && access.AuthorizeBrand(acc.Brand.HeldRoles, access.ReadProductionNotes) != nil {
		for n, c := range chars {
			chars[n].CreatedBy = ""
			for i := range c.Versions {
				v := &c.Versions[i]
				v.PhysicalDescription, v.Prompts = nil, nil
				v.Checks, v.Missing = []CharacterCheck{}, []GateGap{}
				v.CreatedBy, v.LockedBy = "", ""
				if v.Master != nil {
					v.Master.CreatedBy, v.Master.LicenseNote = "", ""
				}
				for j := range v.Angles {
					v.Angles[j].CreatedBy = ""
				}
			}
		}
	}
	return CharacterLibrary{Brand: acc.Brand, CanManage: acc.CanManage, Characters: chars}, err
}

// CreateCharacter creates a Character with its persona description, which starts its draft Character Version 1. file is
// its master portrait, or nil for a draft that gets one later; consent is recorded with a portrait and ignored without.
func (s *Service) CreateCharacter(ctx context.Context, actor access.Actor, owner Owner, name, persona string, consent PortraitConsent, filename string, file io.Reader) (Character, error) {
	if _, err := authorizeOwner(ctx, db.New(s.Pool), actor, owner, access.ManageCatalog); err != nil {
		return Character{}, err // before a byte is read: an unauthorized upload is never stored
	}
	name, err := cleanName(name)
	if err != nil {
		return Character{}, err
	}
	if persona = strings.TrimSpace(persona); utf8.RuneCountInString(persona) > maxPersona {
		return Character{}, ErrInvalidInput
	}
	var up stagedUpload
	if file == nil {
		consent = PortraitConsent{}
	} else {
		if consent, err = consent.checked(); err != nil {
			return Character{}, err
		}
		if up, err = s.stageUpload(ctx, owner.auditBrand(), "characters", file, "image"); err != nil { // only images are portraits
			return Character{}, err
		}
	}

	var out Character
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorizeOwner(ctx, q, actor, owner, access.ManageCatalog); err != nil {
			return err
		}
		c, err := q.CreateCharacter(ctx, db.CreateCharacterParams{BrandID: owner.column(), Name: name, Persona: persona, CreatedBy: actor.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		versionID, err := q.CreateCharacterDraft(ctx, db.CreateCharacterDraftParams{BrandID: owner.column(), CharacterID: c.ID, CreatedBy: actor.UserID})
		if err != nil {
			return err
		}
		if file != nil {
			if err := insertCharacterImage(ctx, q, actor, owner, versionID, "master", consent, filename, up); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "character.created", Brand: owner.auditBrand(), SubjectType: "character", SubjectID: c.ID,
			Metadata: consent.audit(map[string]string{"name": name})}); err != nil {
			return err
		}
		chars, err := loadCharacters(ctx, q, owner)
		if err != nil {
			return err
		}
		for _, ch := range chars {
			if ch.ID == c.ID {
				out = ch
			}
		}
		return nil
	})
	return out, err
}

func insertCharacterImage(ctx context.Context, q *db.Queries, actor access.Actor, owner Owner, versionID int64, kind string, consent PortraitConsent, filename string, up stagedUpload) error {
	_, err := q.InsertCharacterImage(ctx, db.InsertCharacterImageParams{BrandID: owner.column(), CharacterVersionID: versionID, Kind: kind, ObjectKey: up.objectKey,
		OriginalFilename: cleanFilename(filename), ContentType: up.contentType, SizeBytes: up.size, Sha256: up.sha256, Width: up.width, Height: up.height, CreatedBy: actor.UserID,
		ShowsRealPerson: pgtype.Bool{Bool: consent.RealPerson == "yes", Valid: consent.RealPerson != ""},
		LicenseNote:     pgtype.Text{String: consent.LicenseNote, Valid: consent.LicenseNote != ""}})
	return err
}

// lockVersion takes the version's row lock, so a lock and a change never interleave, and refuses a locked one.
// Another owner's Character is as missing as an unknown one.
func lockVersion(ctx context.Context, q *db.Queries, owner Owner, characterID int64, version int32) (int64, error) {
	row, err := q.LockCharacterVersion(ctx, db.LockCharacterVersionParams{CharacterID: characterID, Version: version, BrandID: owner.column()})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, access.ErrNotVisible
	}
	if err != nil {
		return 0, err
	}
	if row.LockedAt.Valid {
		return 0, ErrVersionLocked
	}
	return row.ID, nil
}

// changeDraft runs change on a draft Character Version in one transaction, after the file (if any) is staged, and
// returns the version as it stands afterwards. The actor's role is checked again inside it, and so is the lock.
func (s *Service) changeDraft(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, change func(q *db.Queries, versionID int64) (audit.Event, error)) (CharacterVersion, error) {
	var out CharacterVersion
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorizeOwner(ctx, q, actor, owner, access.ManageCatalog); err != nil {
			return err
		}
		versionID, err := lockVersion(ctx, q, owner, characterID, version)
		if err != nil {
			return err
		}
		ev, err := change(q, versionID)
		if err != nil {
			return err
		}
		ev.Actor, ev.Brand, ev.SubjectType, ev.SubjectID = actor.UserID, owner.auditBrand(), "character_version", versionID
		if err := audit.Record(ctx, q, ev); err != nil {
			return err
		}
		out, err = reloadVersion(ctx, q, owner, characterID, version)
		return err
	})
	return out, err
}

// precheck refuses, before any upload is read, a request that would fail anyway: no role, no such draft, or a locked one.
func (s *Service) precheck(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32) error {
	q := db.New(s.Pool)
	if _, err := authorizeOwner(ctx, q, actor, owner, access.ManageCatalog); err != nil {
		return err
	}
	row, err := q.LockCharacterVersion(ctx, db.LockCharacterVersionParams{CharacterID: characterID, Version: version, BrandID: owner.column()})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	}
	if err != nil {
		return err
	}
	if row.LockedAt.Valid {
		return ErrVersionLocked
	}
	return nil
}

// AddCharacterImage adds an angle reference to a draft Character Version, or replaces its master portrait.
func (s *Service) AddCharacterImage(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, kind string, consent PortraitConsent, filename string, file io.Reader) (CharacterVersion, error) {
	if _, err := authorizeOwner(ctx, db.New(s.Pool), actor, owner, access.ManageCatalog); err != nil {
		return CharacterVersion{}, err
	}
	var err error
	switch kind {
	case "master":
		consent, err = consent.checked()
	case "angle":
		consent = PortraitConsent{} // only a master portrait is asked
	default:
		err = ErrInvalidInput
	}
	if err != nil {
		return CharacterVersion{}, err
	}
	if err := s.precheck(ctx, actor, owner, characterID, version); err != nil {
		return CharacterVersion{}, err
	}
	up, err := s.stageUpload(ctx, owner.auditBrand(), "characters", file, "image")
	if err != nil {
		return CharacterVersion{}, err
	}
	return s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
		err := insertCharacterImage(ctx, q, actor, owner, versionID, kind, consent, filename, up)
		return audit.Event{Action: "character.image_added", Metadata: consent.audit(map[string]string{"kind": kind, "filename": cleanFilename(filename)})}, err
	})
}

// RecordFileCheck records a gate check whose evidence is an image or video file. For scene_test, sceneID is the Brand's
// Scene tested; an Agency-owned Character names a setting in words instead (ADR-0008).
func (s *Service) RecordFileCheck(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, check string, sceneID int64, setting, filename string, file io.Reader) (CharacterVersion, error) {
	if _, err := authorizeOwner(ctx, db.New(s.Pool), actor, owner, access.ManageCatalog); err != nil {
		return CharacterVersion{}, err
	}
	if !slices.ContainsFunc(gate, func(g gateCheck) bool { return g.check == check }) {
		return CharacterVersion{}, access.ErrNotVisible // not one of the five checks, so it names nothing
	}
	wantScene, wantSetting := check == "scene_test" && !owner.Agency, check == "scene_test" && owner.Agency
	setting = strings.Join(strings.Fields(setting), " ")
	if check == "voice_version" || wantScene != (sceneID != 0) || wantSetting != (setting != "") || utf8.RuneCountInString(setting) > maxSetting {
		return CharacterVersion{}, ErrInvalidInput // a Voice Version is cited, not uploaded; a Scene test names its Scene or setting
	}
	if err := s.precheck(ctx, actor, owner, characterID, version); err != nil {
		return CharacterVersion{}, err
	}
	if sceneID != 0 {
		scene, err := db.New(s.Pool).GetSceneBrand(ctx, sceneID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && scene.BrandID != owner.BrandID) {
			return CharacterVersion{}, access.ErrNotVisible
		} else if err != nil {
			return CharacterVersion{}, err
		}
	}
	up, err := s.stageUpload(ctx, owner.auditBrand(), "characters", file, "image", "video")
	if err != nil {
		return CharacterVersion{}, err
	}
	meta := map[string]string{"check": check, "filename": cleanFilename(filename)}
	return s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
		if setting != "" {
			meta["setting"] = setting
			_, err := q.UpsertCharacterSettingCheck(ctx, db.UpsertCharacterSettingCheckParams{CharacterVersionID: versionID, Setting: pgText(setting),
				ObjectKey: pgText(up.objectKey), OriginalFilename: pgText(cleanFilename(filename)), ContentType: pgText(up.contentType),
				SizeBytes: pgInt8(up.size), Sha256: pgText(up.sha256), RecordedBy: actor.UserID})
			return audit.Event{Action: "character.check_recorded", Metadata: meta}, err
		}
		if sceneID != 0 {
			meta["scene_id"] = strconv.FormatInt(sceneID, 10)
			_, err := q.UpsertCharacterSceneCheck(ctx, db.UpsertCharacterSceneCheckParams{BrandID: owner.column(), CharacterVersionID: versionID,
				SceneID: pgInt8(sceneID), ObjectKey: pgText(up.objectKey), OriginalFilename: pgText(cleanFilename(filename)), ContentType: pgText(up.contentType),
				SizeBytes: pgInt8(up.size), Sha256: pgText(up.sha256), RecordedBy: actor.UserID})
			return audit.Event{Action: "character.check_recorded", Metadata: meta}, err
		}
		_, err := q.UpsertCharacterCheck(ctx, db.UpsertCharacterCheckParams{BrandID: owner.column(), CharacterVersionID: versionID, CheckKey: check,
			ObjectKey: pgText(up.objectKey), OriginalFilename: pgText(cleanFilename(filename)), ContentType: pgText(up.contentType),
			SizeBytes: pgInt8(up.size), Sha256: pgText(up.sha256), RecordedBy: actor.UserID})
		return audit.Event{Action: "character.check_recorded", Metadata: meta}, err
	})
}

// RecordVoiceCheck records the Voice Version check: a saved Voice Version of the same owner is its own evidence.
func (s *Service) RecordVoiceCheck(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, voiceVersionID int64) (CharacterVersion, error) {
	if err := s.precheck(ctx, actor, owner, characterID, version); err != nil {
		return CharacterVersion{}, err
	}
	vv, err := db.New(s.Pool).GetVoiceVersionOwner(ctx, voiceVersionID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && vv.BrandID != owner.column()) {
		return CharacterVersion{}, access.ErrNotVisible
	} else if err != nil {
		return CharacterVersion{}, err
	}
	return s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
		_, err := q.UpsertCharacterCheck(ctx, db.UpsertCharacterCheckParams{BrandID: owner.column(), CharacterVersionID: versionID, CheckKey: "voice_version",
			VoiceVersionID: pgInt8(voiceVersionID), RecordedBy: actor.UserID})
		return audit.Event{Action: "character.check_recorded", Metadata: map[string]string{"check": "voice_version", "voice_version_id": strconv.FormatInt(voiceVersionID, 10)}}, err
	})
}

// SetCharacterIdentity sets a draft Character Version's subject, pronouns and physical description. Subject and
// pronouns may stay empty on a draft; the lock asks for them.
func (s *Service) SetCharacterIdentity(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, subject, pronouns, description string) (CharacterVersion, error) {
	subject, description = strings.TrimSpace(subject), strings.TrimSpace(description)
	return s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
		if utf8.RuneCountInString(subject) > maxSubject || utf8.RuneCountInString(description) > maxPhysicalDescription ||
			(pronouns != "" && !slices.Contains(pronounSets, pronouns)) {
			return audit.Event{}, ErrInvalidInput // checked after the role, so a Client role learns nothing from it
		}
		err := q.SetCharacterVersionIdentity(ctx, db.SetCharacterVersionIdentityParams{ID: versionID, Subject: subject, Pronouns: pronouns, PhysicalDescription: description})
		return audit.Event{Action: "character.version_updated", Metadata: map[string]string{"subject": subject, "pronouns": pronouns}}, err
	})
}

// LockCharacterVersion locks a draft once its subject, pronouns and master portrait are set and all five gate checks are recorded;
// otherwise it returns a *GateError listing what is missing. The check and the lock are one transaction on the
// locked row, so a check cannot be added or changed between them.
func (s *Service) LockCharacterVersion(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32) (CharacterVersion, error) {
	return s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
		identity, err := q.GetCharacterVersionIdentity(ctx, versionID)
		if err != nil {
			return audit.Event{}, err
		}
		counts, err := q.CountCharacterChecks(ctx, versionID)
		if err != nil {
			return audit.Event{}, err
		}
		recorded := map[string]int64{}
		for _, c := range counts {
			recorded[c.CheckKey] = c.Recorded
		}
		inputs, err := q.GetStudyInputs(ctx, versionID) // MasterID is 0 without an available master portrait
		if err != nil {
			return audit.Event{}, err
		}
		if missing := slices.Concat(missingIdentity(identity.Subject, identity.Pronouns), missingPortrait(inputs.MasterID != 0), missingChecks(owner, recorded)); len(missing) > 0 {
			return audit.Event{}, &GateError{Missing: missing}
		}
		err = q.SetCharacterVersionLocked(ctx, db.SetCharacterVersionLockedParams{ID: versionID, LockedBy: pgInt8(actor.UserID)})
		return audit.Event{Action: "character.version_locked", Metadata: map[string]string{"version": strconv.Itoa(int(version)), "character_id": strconv.FormatInt(characterID, 10)}}, err
	})
}

// OpenCharacterImage runs the policy and opens a portrait or angle for streaming; the caller closes it.
func (s *Service) OpenCharacterImage(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, imageID int64) (string, io.ReadSeekCloser, error) {
	q := db.New(s.Pool)
	if _, err := authorizeOwner(ctx, q, actor, owner, access.ReadCatalog); err != nil {
		return "", nil, err
	}
	row, err := q.GetCharacterImage(ctx, db.GetCharacterImageParams{ID: imageID, CharacterID: characterID, Version: version, BrandID: owner.column()})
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

// OpenCharacterEvidence runs the policy and opens the evidence file of a recorded check for streaming, to Agency staff only.
func (s *Service) OpenCharacterEvidence(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, checkID int64) (string, io.ReadSeekCloser, error) {
	q := db.New(s.Pool)
	if _, err := authorizeOwner(ctx, q, actor, owner, access.ReadProductionNotes); err != nil {
		return "", nil, err
	}
	row, err := q.GetCharacterEvidence(ctx, db.GetCharacterEvidenceParams{ID: checkID, CharacterID: characterID, Version: version, BrandID: owner.column()})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, access.ErrNotVisible
	}
	if err != nil {
		return "", nil, err
	}
	if row.PurgeState != "available" {
		return "", nil, purge.ErrPurged
	}
	return row.ContentType.String, &objectReader{ctx: ctx, store: s.Storage, key: row.ObjectKey.String, size: row.SizeBytes.Int64}, nil
}

func pgText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
func pgInt8(n int64) pgtype.Int8  { return pgtype.Int8{Int64: n, Valid: true} }
