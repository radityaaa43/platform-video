package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/purge"
)

// MaxStudies is how many Character Studies one action may ask for (ADR-0014).
const MaxStudies = 4

// ErrStudyNotReady means the Study has no image to choose: it is still being made, or it was refused or failed (HTTP 409).
var ErrStudyNotReady = errors.New("character study has no image")

// ErrStudySaved means the voice preview is already saved as a Voice Version, so no second vendor voice is made (HTTP 409).
var ErrStudySaved = errors.New("character study already saved")

// StudyQueue queues the Render Job of one Character Study, with its Cost Entry, in the caller's transaction; the
// insert-only production Runner does. Its estimate is the rate card's, information and never a gate (ADR-0013).
// CreateVoice makes a voice-design Study's preview a voice of the vendor account and returns its voice ID.
type StudyQueue interface {
	StudyEstimateMicros() int64
	LipSyncEstimateMicros() int64 // one lip-sync Study: its speech and its talking video
	// VoiceStudyEstimates are one voice description, and a voice design per 1,000 characters of preview text; nil for a
	// Study the set Providers cannot make.
	VoiceStudyEstimates() (description, designPerKChar *int64)
	QueueStudy(ctx context.Context, tx pgx.Tx, s StudyRequest) (renderJobID int64, err error)
	CreateVoice(ctx context.Context, name, description, generatedVoiceID string) (voiceID string, err error)
}

// StudyRequest is one Character Study to generate.
type StudyRequest struct {
	Operation          string
	Source             string // one of studySources
	Owner              Owner  // the Brand its Cost Entry is attributed to; the Agency's is Agency Overhead
	CharacterVersionID int64
	Candidate          int
	RequestedBy        int64
	Prompt             prompt.Prompt
	Reference          *StudyReference // the master portrait sent as image 1; nil for a Study from the description or a voice design
	Scene              *StudyReference // the Scene version a placement Study is sent as image 2; nil for every other Study
	PreviewText        string          // a voice design's, in Language
	Language           string
	Voice              *StudyVoice // the Voice Version that speaks a lip-sync Study's test line, over the still in Reference
}

// StudyVoice is the saved Voice Version a lip-sync Study speaks with: its ElevenLabs voice and language.
type StudyVoice struct {
	VoiceVersionID  int64
	ProviderVoiceID string
	Language        string
}

// LipSyncInput is what a lip-sync action needs beyond its count: the owner's saved Voice Version that speaks the test
// line, and the Scene test whose image it animates (0 for the master portrait).
type LipSyncInput struct {
	VoiceVersionID int64
	SceneCheckID   int64
}

// VoiceDesignInput is what a voice-design action needs beyond its count: the voice-description Study it designs from,
// and the preview text (100 to 1000 characters) with its language.
type VoiceDesignInput struct {
	StudyID     int64
	Language    string
	PreviewText string
}

// StudyReference is the image a Study is sent, with the Storage key the Provider reads it from.
type StudyReference struct {
	Kind   string // character_check for a lip-sync Study's Scene test image; empty for a master portrait or a Scene version
	ID     int64
	SHA256 string
	Key    string
}

// Study is one Character Study: an immutable record of what its Render Job was asked and produced.
type Study struct {
	ID              int64
	Source          string // one of studySources, or traits for a Step 02 trait extraction
	Status          string // pending, succeeded or failed
	FailureCode     string // provider.PublicFailureCode; empty unless failed or uncertain
	TemplateID      string // empty for a Study from the description, whose prompt is the description itself
	TemplateVersion int
	Model           string
	Settings        string
	Prompt          string
	EstimatedMicros int64
	ActualMicros    *int64
	SHA256          string // of its file; empty without one
	ContentType     string // of its file: an image, a voice preview's audio, or a lip-sync clip
	Description     string // what a trait extraction or voice-description Study wrote; empty otherwise
	Chosen          bool   // the draft holds its image (master portrait, angle or gate evidence but skin texture), or its voice preview is a saved Voice Version
	SkinEvidence    bool   // the skin-texture check cites its image
	PurgeState      string // "available", "purge_pending" or "purged": a Purged Study's file is neither served nor chosen
	CreatedBy       string
	CreatedAt       time.Time
}

// Studies are a Character Version's Studies, newest first, and the estimates of one more image, lip-sync, voice
// description and (per 1,000 preview characters) voice design Study, and of one more trait extraction. The Study
// estimates are nil when no queue is set; the trait one without an extractor, or when the draft's identity cannot fill
// Step 02.
type Studies struct {
	EstimateMicros        *int64
	LipSyncEstimateMicros *int64
	TraitsEstimateMicros  *int64
	Studies               []Study

	VoiceDescriptionEstimateMicros    *int64
	VoiceDesignEstimateMicrosPerKChar *int64
}

// studySource is how a Study is generated and what choosing it makes of it: a master portrait, an angle reference with
// the reference-angle evidence, or the Scene test in its Scene. A cross-scene Study ("") is only compared for a Brand's
// Character; for an Agency-owned one it is the Scene test in agencySetting.
type studySource struct {
	template, angle, becomes string
	agencySetting            string
	setting                  bool // the Editor names the {space} or {place} it is set in
}

// studySources are the Studies an Editor may generate (ADR-0014). Every one but "description", whose prompt is the
// physical description itself, is sent the master portrait as image 1; a Step 03 placement, a Brand Scene as image 2.
var studySources = map[string]studySource{
	"description":   {becomes: "master"},
	"option4":       {template: "step01.option4", becomes: "master"},
	"option3":       {template: "step01.option3", becomes: "master"},
	"side_profile":  {template: "step01.angle", angle: "side profile", becomes: "angle"},
	"genuine_smile": {template: "step01.angle", angle: "genuine smile", becomes: "angle"},
	"waist_up":      {template: "step01.angle", angle: "waist-up shot", becomes: "angle"},
	"cafe":          {template: "step01.cafe", agencySetting: "kafe"},
	"beach":         {template: "step01.beach", agencySetting: "pantai"},
	"recreate":      {template: "step03.recreate", becomes: "scene"},
	"place":         {template: "step03.place", becomes: "scene", setting: true},
	"street":        {template: "step03.street", becomes: "scene", setting: true},
	// Step 04: a voice description is written from the master portrait; a voice design is a preview of one.
	"voice_description": {template: "step04.voice"},
	"voice_design":      {},
	// Step 05: a Voice Version speaks the test line over a Scene test image or the master portrait; the clip is evidence.
	"lip_sync": {template: "step05.pilot", becomes: "lip_sync"},
}

// sourceOf is a Study's source. A trait extraction, and a Study queued before its source was recorded, are told by
// their template.
func sourceOf(source, templateID string) string {
	switch {
	case source != "":
		return source
	case templateID == traitsTemplate:
		return "traits"
	case templateID == "":
		return "description"
	}
	return strings.TrimPrefix(templateID, "step01.")
}

// ListStudies returns the Studies of a Character Version. They are internal production notes: Client roles get 403.
func (s *Service) ListStudies(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32) (Studies, error) {
	q := db.New(s.Pool)
	if _, err := authorizeOwner(ctx, q, actor, owner, access.ReadProductionNotes); err != nil {
		return Studies{}, err
	}
	v, err := q.LockCharacterVersion(ctx, db.LockCharacterVersionParams{CharacterID: characterID, Version: version, BrandID: owner.column()})
	if errors.Is(err, pgx.ErrNoRows) {
		return Studies{}, access.ErrNotVisible
	} else if err != nil {
		return Studies{}, err
	}
	return s.studies(ctx, q, owner, characterID, version, v.ID)
}

func (s *Service) studies(ctx context.Context, q *db.Queries, owner Owner, characterID int64, version int32, versionID int64) (Studies, error) {
	rows, err := q.ListCharacterStudies(ctx, db.ListCharacterStudiesParams{CharacterID: characterID, Version: version, BrandID: owner.column()})
	if err != nil {
		return Studies{}, err
	}
	out := Studies{Studies: []Study{}}
	if s.Studies != nil {
		e, l := s.Studies.StudyEstimateMicros(), s.Studies.LipSyncEstimateMicros()
		out.EstimateMicros, out.LipSyncEstimateMicros = &e, &l
		out.VoiceDescriptionEstimateMicros, out.VoiceDesignEstimateMicrosPerKChar = s.Studies.VoiceStudyEstimates()
	}
	if s.Traits != nil {
		switch p, err := traitsPrompt(ctx, q, versionID); {
		case err == nil:
			e := s.Traits.EstimateTraitsMicros(provider.TraitRequest{Prompt: p.Text})
			out.TraitsEstimateMicros = &e
		case !errors.Is(err, ErrInvalidInput):
			return Studies{}, err
		}
	}
	for _, r := range rows {
		st := Study{ID: r.ID, Source: sourceOf(r.Source, r.TemplateID), Status: "pending", TemplateID: r.TemplateID, TemplateVersion: int(r.TemplateVersion), Model: r.Model,
			Settings: r.Settings, Prompt: r.Prompt, EstimatedMicros: r.EstimatedCostMicros + r.VoiceEstimatedMicros, SHA256: r.Sha256, ContentType: r.ContentType, Description: r.Description,
			Chosen: r.Chosen, SkinEvidence: r.SkinEvidence, PurgeState: r.PurgeState, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt.Time}
		if r.ActualCostMicros.Valid {
			actual := r.ActualCostMicros.Int64 + r.VoiceActualMicros
			st.ActualMicros = &actual
		}
		if r.VoiceStatus == "needs_reconciliation" {
			r.Status, r.Step = r.VoiceStatus, "voice" // a lip-sync clip waits for its uncertain audio, which only an operator settles
		}
		switch r.Status {
		case "succeeded":
			st.Status = "succeeded"
		case "needs_reconciliation", "failed", "cancelled":
			st.Status, st.FailureCode = "failed", provider.PublicFailureCode(r.Status, r.FailureCode, r.Step, r.Provider)
		}
		if st.FailureCode == "audio_failed" { // a key, rate limit or ceiling refusal of the voice job says more than that
			switch r.VoiceFailureCode {
			case "rate_limited", "configuration", "cost_ceiling":
				st.FailureCode = r.VoiceFailureCode
			}
		}
		out.Studies = append(out.Studies, st)
	}
	return out, nil
}

// GenerateStudies queues count (1 to 4) Studies of a draft Character Version from source: master portraits from its
// physical description (text-to-image) or with Step 01 Option 3 or 4, the reference angles and the cross-scene test from
// its master portrait, or a Step 03 placement into the Brand Scene sceneID, set in setting for place and street. A Step 04
// voice description is written from its master portrait, and a voice design is a preview of one, as design asks. A Step 05
// lip-sync Study speaks the test line with the Voice Version lipSync names and animates its still. Each is a Render Job of
// the Character Version with its Cost Entry (a lip-sync Study two: its speech and its clip), made by the worker; the
// version's row lock orders them.
func (s *Service) GenerateStudies(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, source string, count int, sceneID int64, setting string, design VoiceDesignInput, lipSync LipSyncInput) (Studies, error) {
	var out Studies
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorizeOwner(ctx, q, actor, owner, access.ManageCatalog); err != nil {
			return err
		}
		versionID, err := lockVersion(ctx, q, owner, characterID, version)
		if err != nil {
			return err
		}
		in, err := q.GetStudyInputs(ctx, versionID)
		if err != nil {
			return err
		}
		src, known := studySources[source]
		setting = strings.TrimSpace(setting)
		if !known || count < 1 || count > MaxStudies || (src.becomes == "scene") != (sceneID != 0) || src.setting != (setting != "") || len(setting) > maxSubject {
			return ErrInvalidInput
		}
		var scene *StudyReference
		if sceneID != 0 {
			if owner.Agency {
				return access.ErrNotVisible // the Agency owns no Scene, and a Brand's is Client material (ADR-0008)
			}
			sv, err := q.GetStudyScene(ctx, db.GetStudySceneParams{SceneID: sceneID, BrandID: owner.BrandID})
			if errors.Is(err, pgx.ErrNoRows) {
				return access.ErrNotVisible
			} else if err != nil {
				return err
			}
			scene = &StudyReference{ID: sv.ID, SHA256: sv.Sha256, Key: sv.ObjectKey}
		}
		var p prompt.Prompt
		var ref *StudyReference
		var preview, lang string
		var voice *StudyVoice
		switch {
		case source == "lip_sync":
			if p, ref, voice, err = lipSyncInputs(ctx, q, owner, versionID, in, lipSync); err != nil {
				return err
			}
		case source == "voice_design":
			description, err := voiceDescription(ctx, q, owner, characterID, version, design)
			if err != nil {
				return err
			}
			p, preview, lang = prompt.VoiceDesign(description), strings.TrimSpace(design.PreviewText), design.Language
		case source == "description":
			if strings.TrimSpace(in.PhysicalDescription) == "" {
				return ErrInvalidInput
			}
			p = prompt.Portrait(in.PhysicalDescription)
		case in.MasterID == 0, src.becomes == "master" && in.Subject == "":
			return ErrInvalidInput // a source this draft cannot fill yet
		default:
			if p, err = prompt.Render(src.template, prompt.Inputs{Subject: in.Subject, Pronouns: in.Pronouns, Angle: src.angle, Space: setting, Place: setting}); err != nil {
				return ErrInvalidInput // no pronouns yet
			}
			ref = &StudyReference{ID: in.MasterID, SHA256: in.MasterSha256, Key: in.MasterKey}
		}
		made, err := q.CountCharacterStudies(ctx, versionID)
		if err != nil {
			return err
		}
		for i := 1; i <= count; i++ {
			n := int(made) + i
			jobID, err := s.Studies.QueueStudy(ctx, tx, StudyRequest{Operation: fmt.Sprintf("character-version-%d-study-%d", versionID, n), Source: source, Owner: owner,
				CharacterVersionID: versionID, Candidate: n, RequestedBy: actor.UserID, Prompt: p, Reference: ref, Scene: scene, PreviewText: preview, Language: lang, Voice: voice})
			if err != nil {
				return err
			}
			if err := q.InsertCharacterStudy(ctx, db.InsertCharacterStudyParams{BrandID: owner.column(), CharacterVersionID: versionID, RenderJobID: jobID, CreatedBy: actor.UserID}); err != nil {
				return err
			}
		}
		meta := map[string]string{"source": source, "count": strconv.Itoa(count)}
		if sceneID != 0 {
			meta["scene_id"] = strconv.FormatInt(sceneID, 10)
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "character.studies_requested", Brand: owner.auditBrand(), SubjectType: "character_version",
			SubjectID: versionID, Metadata: meta}); err != nil {
			return err
		}
		out, err = s.studies(ctx, q, owner, characterID, version, versionID)
		return err
	})
	return out, err
}

// voiceDescription is what a voice design is made from: the description a succeeded voice-description Study of the same
// draft wrote, checked with the preview text and language the design asks for.
func voiceDescription(ctx context.Context, q *db.Queries, owner Owner, characterID int64, version int32, d VoiceDesignInput) (string, error) {
	if n := utf8.RuneCountInString(strings.TrimSpace(d.PreviewText)); n < 100 || n > 1000 || !language.MatchString(d.Language) {
		return "", ErrInvalidInput
	}
	st, err := q.GetCharacterStudy(ctx, db.GetCharacterStudyParams{ID: d.StudyID, CharacterID: characterID, Version: version, BrandID: owner.column()})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (st.Source != "voice_description" || !st.Description.Valid) {
		return "", ErrInvalidInput
	}
	return st.Description.String, err
}

// lipSyncInputs are what a lip-sync Study is made from: the Step 05 test line in the Voice Version's language, the still
// (the Scene test image, or the master portrait) and the Voice Version, which must be the owner's and carry its
// ElevenLabs voice ID. A still or Voice Version the owner cannot use names nothing (404).
func lipSyncInputs(ctx context.Context, q *db.Queries, owner Owner, versionID int64, in db.GetStudyInputsRow, l LipSyncInput) (prompt.Prompt, *StudyReference, *StudyVoice, error) {
	if l.VoiceVersionID == 0 {
		return prompt.Prompt{}, nil, nil, ErrInvalidInput
	}
	vv, err := q.GetVoiceVersionOwner(ctx, l.VoiceVersionID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (vv.BrandID != owner.column() || vv.PurgeState != "available") {
		return prompt.Prompt{}, nil, nil, access.ErrNotVisible
	} else if err != nil {
		return prompt.Prompt{}, nil, nil, err
	}
	ref := &StudyReference{ID: in.MasterID, SHA256: in.MasterSha256, Key: in.MasterKey}
	if l.SceneCheckID != 0 {
		still, err := q.GetLipSyncStill(ctx, db.GetLipSyncStillParams{ID: l.SceneCheckID, CharacterVersionID: versionID})
		if errors.Is(err, pgx.ErrNoRows) {
			return prompt.Prompt{}, nil, nil, access.ErrNotVisible
		} else if err != nil {
			return prompt.Prompt{}, nil, nil, err
		}
		ref = &StudyReference{Kind: "character_check", ID: still.ID, SHA256: still.Sha256, Key: still.ObjectKey}
	}
	if ref.ID == 0 || !vv.ProviderVoiceID.Valid {
		return prompt.Prompt{}, nil, nil, ErrInvalidInput // no still yet, or a Voice Version saved before voice IDs were asked for
	}
	lang, _, _ := strings.Cut(vv.Language, "-") // the BCP 47 tag's language, as the template and ElevenLabs name it: id-ID is id
	p, err := prompt.Render("step05.pilot", prompt.Inputs{Language: lang})
	if err != nil {
		return prompt.Prompt{}, nil, nil, ErrInvalidInput // the SOP has a test line in English and Indonesian only
	}
	return p, ref, &StudyVoice{VoiceVersionID: vv.ID, ProviderVoiceID: vv.ProviderVoiceID.String, Language: lang}, nil
}

// SaveStudyVoice saves a voice-design Study's preview as a new Voice of the owner named name: the vendor voice is created
// from the preview's generated voice ID, and the preview becomes the Voice's first Voice Version, spoken by that voice ID.
// The draft's Voice Version check then cites it, as RecordVoiceCheck does.
func (s *Service) SaveStudyVoice(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, studyID int64, name string) (CharacterVersion, error) {
	if err := s.precheck(ctx, actor, owner, characterID, version); err != nil {
		return CharacterVersion{}, err
	}
	name, err := cleanName(name)
	if err != nil {
		return CharacterVersion{}, err
	}
	st, err := db.New(s.Pool).GetCharacterStudy(ctx, db.GetCharacterStudyParams{ID: studyID, CharacterID: characterID, Version: version, BrandID: owner.column()})
	if errors.Is(err, pgx.ErrNoRows) {
		return CharacterVersion{}, access.ErrNotVisible
	} else if err != nil {
		return CharacterVersion{}, err
	}
	if !st.GeneratedVoiceID.Valid {
		return CharacterVersion{}, ErrStudyNotReady
	}
	if st.PurgeState != "available" {
		return CharacterVersion{}, purge.ErrPurged
	}
	if st.VoiceSaved {
		return CharacterVersion{}, ErrStudySaved
	}
	// shortcut: the vendor voice is created before the transaction, so a name already taken leaves an unused vendor voice
	// (free, deletable at ElevenLabs); check the name first if that ever matters.
	voiceID, err := s.Studies.CreateVoice(ctx, name, st.Prompt, st.GeneratedVoiceID.String)
	if errors.Is(err, provider.ErrRejected) {
		return CharacterVersion{}, Rejection("voice_rejected")
	} else if err != nil {
		return CharacterVersion{}, err
	}
	if !vendorVoiceID.MatchString(voiceID) {
		return CharacterVersion{}, fmt.Errorf("the vendor answered with an unusable voice ID %q", voiceID)
	}
	return s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
		v, err := q.CreateVoice(ctx, db.CreateVoiceParams{BrandID: owner.column(), Name: name, CreatedBy: actor.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return audit.Event{}, ErrNameTaken
		} else if err != nil {
			return audit.Event{}, err
		}
		ext := map[string]string{"audio/mpeg": "mp3", "audio/wave": "wav"}[st.ContentType.String]
		vv, err := q.InsertVoiceVersion(ctx, db.InsertVoiceVersionParams{BrandID: owner.column(), VoiceID: v.ID, Language: st.Language, ObjectKey: st.ObjectKey.String,
			OriginalFilename: fmt.Sprintf("study-%d.%s", st.ID, ext), ContentType: st.ContentType.String, SizeBytes: st.SizeBytes.Int64, Sha256: st.Sha256.String,
			CreatedBy: actor.UserID, Provider: "elevenlabs", ProviderVoiceID: voiceID})
		if err != nil {
			return audit.Event{}, err
		}
		_, err = q.UpsertCharacterCheck(ctx, db.UpsertCharacterCheckParams{BrandID: owner.column(), CharacterVersionID: versionID, CheckKey: "voice_version",
			VoiceVersionID: pgInt8(vv.ID), RecordedBy: actor.UserID})
		return audit.Event{Action: "character.study_voice_saved", Metadata: map[string]string{"study_id": strconv.FormatInt(st.ID, 10),
			"voice_id": strconv.FormatInt(v.ID, 10), "voice_version_id": strconv.FormatInt(vv.ID, 10), "provider_voice_id": voiceID}}, err
	})
}

// ChooseStudy puts a Study's image into the draft Character Version as an upload of it would be: a master-portrait Study
// as the master portrait, an angle Study as an angle reference and the reference-angle evidence, a placement Study as the
// Scene test in its Scene, a lip-sync Study's clip as the lip-sync evidence. A cross-scene Study is the Scene test of an
// Agency-owned Character in the cafe or on the beach; a Brand's is only compared (ErrInvalidInput).
// as is empty for that, or "skin_texture" to record a master-portrait or angle Study as the evidence of that check
// instead; it is never recorded by choosing the Study for anything else.
func (s *Service) ChooseStudy(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, studyID int64, as string) (CharacterVersion, error) {
	return s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
		st, err := q.GetCharacterStudy(ctx, db.GetCharacterStudyParams{ID: studyID, CharacterID: characterID, Version: version, BrandID: owner.column()})
		if errors.Is(err, pgx.ErrNoRows) {
			return audit.Event{}, access.ErrNotVisible
		} else if err != nil {
			return audit.Event{}, err
		}
		if st.PurgeState != "available" {
			return audit.Event{}, purge.ErrPurged
		}
		if !st.ObjectKey.Valid {
			return audit.Event{}, ErrStudyNotReady
		}
		src := studySources[sourceOf(st.Source, st.TemplateID)]
		becomes := src.becomes
		if owner.Agency && src.agencySetting != "" {
			becomes = "setting"
		}
		switch {
		case as == "skin_texture" && (becomes == "master" || becomes == "angle"):
			becomes = as
		case as != "":
			return audit.Event{}, ErrInvalidInput
		}
		filename := fmt.Sprintf("study-%d.%s", st.ID, strings.TrimPrefix(strings.TrimPrefix(st.ContentType.String, "image/"), "video/"))
		event := audit.Event{Action: "character.study_chosen", Metadata: map[string]string{"study_id": strconv.FormatInt(st.ID, 10), "as": becomes}}
		switch becomes {
		case "master", "angle":
			// A master made from the description alone shows no real person. One made from a portrait shows whoever that
			// portrait did, so it keeps the portrait's answer and note. Nothing is asked.
			realPerson, note := st.ShowsRealPerson, st.LicenseNote
			if src.template == "" {
				realPerson = pgtype.Bool{Valid: true}
			}
			if becomes == "angle" {
				realPerson, note = pgtype.Bool{}, pgtype.Text{}
			}
			_, err = q.InsertCharacterImage(ctx, db.InsertCharacterImageParams{ShowsRealPerson: realPerson, LicenseNote: note,
				BrandID: owner.column(), CharacterVersionID: versionID, Kind: becomes, ObjectKey: st.ObjectKey.String,
				OriginalFilename: filename, ContentType: st.ContentType.String, SizeBytes: st.SizeBytes.Int64, Sha256: st.Sha256.String, Width: st.Width.Int32, Height: st.Height.Int32, CreatedBy: actor.UserID})
			if err != nil || becomes != "angle" {
				return event, err
			}
			_, err = q.UpsertCharacterCheck(ctx, db.UpsertCharacterCheckParams{BrandID: owner.column(), CharacterVersionID: versionID, CheckKey: "reference_angles",
				ObjectKey: st.ObjectKey, OriginalFilename: pgText(filename), ContentType: st.ContentType, SizeBytes: st.SizeBytes, Sha256: st.Sha256, RecordedBy: actor.UserID})
		case "lip_sync", "skin_texture":
			_, err = q.UpsertCharacterCheck(ctx, db.UpsertCharacterCheckParams{BrandID: owner.column(), CharacterVersionID: versionID, CheckKey: becomes,
				ObjectKey: st.ObjectKey, OriginalFilename: pgText(filename), ContentType: st.ContentType, SizeBytes: st.SizeBytes, Sha256: st.Sha256, RecordedBy: actor.UserID})
		case "scene":
			_, err = q.UpsertCharacterSceneCheck(ctx, db.UpsertCharacterSceneCheckParams{BrandID: owner.column(), CharacterVersionID: versionID, SceneID: pgInt8(st.SceneID),
				ObjectKey: st.ObjectKey, OriginalFilename: pgText(filename), ContentType: st.ContentType, SizeBytes: st.SizeBytes, Sha256: st.Sha256, RecordedBy: actor.UserID})
		case "setting":
			event.Metadata["setting"] = src.agencySetting
			_, err = q.UpsertCharacterSettingCheck(ctx, db.UpsertCharacterSettingCheckParams{CharacterVersionID: versionID, Setting: pgText(src.agencySetting),
				ObjectKey: st.ObjectKey, OriginalFilename: pgText(filename), ContentType: st.ContentType, SizeBytes: st.SizeBytes, Sha256: st.Sha256, RecordedBy: actor.UserID})
		default:
			return audit.Event{}, ErrInvalidInput
		}
		return event, err
	})
}

// OpenStudyImage runs the policy and opens a Study's image, voice preview or clip for streaming; the caller closes it. Client roles get 403.
func (s *Service) OpenStudyImage(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, studyID int64) (string, io.ReadSeekCloser, error) {
	q := db.New(s.Pool)
	if _, err := authorizeOwner(ctx, q, actor, owner, access.ReadProductionNotes); err != nil {
		return "", nil, err
	}
	st, err := q.GetCharacterStudy(ctx, db.GetCharacterStudyParams{ID: studyID, CharacterID: characterID, Version: version, BrandID: owner.column()})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !st.ObjectKey.Valid {
		return "", nil, access.ErrNotVisible
	} else if err != nil {
		return "", nil, err
	}
	if st.PurgeState != "available" {
		return "", nil, purge.ErrPurged
	}
	return st.ContentType.String, &objectReader{ctx: ctx, store: s.Storage, key: st.ObjectKey.String, size: st.SizeBytes.Int64}, nil
}
