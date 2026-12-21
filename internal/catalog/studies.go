package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/prompt"
)

// MaxStudies is how many Character Studies one action may ask for (ADR-0014).
const MaxStudies = 4

// ErrStudyNotReady means the Study has no image to choose: it is still being made, or it was refused or failed (HTTP 409).
var ErrStudyNotReady = errors.New("character study has no image")

// StudyQueue queues the Render Job of one Character Study, with its Cost Entry, in the caller's transaction; the
// insert-only production Runner does. Its estimate is the rate card's, information and never a gate (ADR-0013).
type StudyQueue interface {
	StudyEstimateMicros() int64
	QueueStudy(ctx context.Context, tx pgx.Tx, s StudyRequest) (renderJobID int64, err error)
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
	Reference          *StudyReference // the master portrait sent as image 1; nil for a Study from the description
	Scene              *StudyReference // the Scene version a placement Study is sent as image 2; nil for every other Study
}

// StudyReference is the image a Study is sent, with the Storage key the Provider reads it from.
type StudyReference struct {
	ID     int64
	SHA256 string
	Key    string
}

// Study is one Character Study: an immutable record of what its Render Job was asked and produced.
type Study struct {
	ID              int64
	Source          string // one of studySources, or traits for a Step 02 trait extraction
	Status          string // pending, succeeded or failed
	FailureReason   string // Indonesian, shown as is; empty unless failed
	TemplateID      string // empty for a Study from the description, whose prompt is the description itself
	TemplateVersion int
	Model           string
	Settings        string
	Prompt          string
	EstimatedMicros int64
	ActualMicros    *int64
	SHA256          string // of its image; empty without one
	Description     string // the physical description a trait extraction wrote; empty otherwise
	Chosen          bool   // the draft holds its image: as its master portrait or an angle, or as gate evidence
	CreatedBy       string
	CreatedAt       time.Time
}

// Studies are a Character Version's Studies, newest first, and the estimate of one more. Estimate is nil when no queue is set.
type Studies struct {
	EstimateMicros *int64
	Studies        []Study
}

// studySource is how a Study is generated and what choosing it makes of it: a master portrait, an angle reference with
// the reference-angle evidence, or the Scene test in its Scene; a cross-scene Study ("") is only compared.
type studySource struct {
	template, angle, becomes string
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
	"cafe":          {template: "step01.cafe"},
	"beach":         {template: "step01.beach"},
	"recreate":      {template: "step03.recreate", becomes: "scene"},
	"place":         {template: "step03.place", becomes: "scene", setting: true},
	"street":        {template: "step03.street", becomes: "scene", setting: true},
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

// studyFailures say in Indonesian why a Study has no image, so the Editor knows whether to change the input or retry later.
var studyFailures = map[string]string{
	"rejected":             "Provider menolak permintaan ini. Ubah deskripsi fisik atau potret, lalu buat ulang.",
	"assignment_revoked":   "Dibatalkan karena akses yang memintanya sudah tidak berlaku.",
	"needs_reconciliation": "Hasil dari Provider belum pasti. Operator mencocokkannya dulu agar tidak dibayar dua kali; jangan buat ulang sekarang.",
	"":                     "Provider gagal membuat Study ini. Coba buat ulang nanti.",
}

// ListStudies returns the Studies of a Character Version. They are internal production notes: Client roles get 403.
func (s *Service) ListStudies(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32) (Studies, error) {
	q := db.New(s.Pool)
	if _, err := authorizeOwner(ctx, q, actor, owner, access.ReadProductionNotes); err != nil {
		return Studies{}, err
	}
	if _, err := q.LockCharacterVersion(ctx, db.LockCharacterVersionParams{CharacterID: characterID, Version: version, BrandID: owner.column()}); errors.Is(err, pgx.ErrNoRows) {
		return Studies{}, access.ErrNotVisible
	} else if err != nil {
		return Studies{}, err
	}
	return s.studies(ctx, q, owner, characterID, version)
}

func (s *Service) studies(ctx context.Context, q *db.Queries, owner Owner, characterID int64, version int32) (Studies, error) {
	rows, err := q.ListCharacterStudies(ctx, db.ListCharacterStudiesParams{CharacterID: characterID, Version: version, BrandID: owner.column()})
	if err != nil {
		return Studies{}, err
	}
	out := Studies{Studies: []Study{}}
	if s.Studies != nil {
		e := s.Studies.StudyEstimateMicros()
		out.EstimateMicros = &e
	}
	for _, r := range rows {
		st := Study{ID: r.ID, Source: sourceOf(r.Source, r.TemplateID), Status: "pending", TemplateID: r.TemplateID, TemplateVersion: int(r.TemplateVersion), Model: r.Model,
			Settings: r.Settings, Prompt: r.Prompt, EstimatedMicros: r.EstimatedCostMicros, SHA256: r.Sha256, Description: r.Description, Chosen: r.Chosen,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt.Time}
		if r.ActualCostMicros.Valid {
			st.ActualMicros = &r.ActualCostMicros.Int64
		}
		switch r.Status {
		case "succeeded":
			st.Status = "succeeded"
		case "needs_reconciliation":
			st.Status, st.FailureReason = "failed", studyFailures["needs_reconciliation"]
		case "failed", "cancelled":
			reason, ok := studyFailures[r.FailureCode]
			if !ok {
				reason = studyFailures[""]
			}
			st.Status, st.FailureReason = "failed", reason
		}
		out.Studies = append(out.Studies, st)
	}
	return out, nil
}

// GenerateStudies queues count (1 to 4) Studies of a draft Character Version from source: master portraits from its
// physical description (text-to-image) or with Step 01 Option 3 or 4, the reference angles and the cross-scene test from
// its master portrait, or a Step 03 placement into the Brand Scene sceneID, set in setting for place and street. Each is
// a Render Job of the Character Version with its Cost Entry, made by the worker; the version's row lock orders them.
func (s *Service) GenerateStudies(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, source string, count int, sceneID int64, setting string) (Studies, error) {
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
			// shortcut: as for the Scene test, only a Scene of the same Brand, so an Agency-owned Character has none yet.
			if owner.Agency {
				return access.ErrNotVisible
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
		switch {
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
				CharacterVersionID: versionID, Candidate: n, RequestedBy: actor.UserID, Prompt: p, Reference: ref, Scene: scene})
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
		out, err = s.studies(ctx, q, owner, characterID, version)
		return err
	})
	return out, err
}

// ChooseStudy puts a Study's image into the draft Character Version as an upload of it would be: a master-portrait Study
// as the master portrait, an angle Study as an angle reference and the reference-angle evidence, a placement Study as the
// Scene test in its Scene. A cross-scene Study is only compared (ErrInvalidInput).
func (s *Service) ChooseStudy(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, studyID int64) (CharacterVersion, error) {
	return s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
		st, err := q.GetCharacterStudy(ctx, db.GetCharacterStudyParams{ID: studyID, CharacterID: characterID, Version: version, BrandID: owner.column()})
		if errors.Is(err, pgx.ErrNoRows) {
			return audit.Event{}, access.ErrNotVisible
		} else if err != nil {
			return audit.Event{}, err
		}
		if !st.ObjectKey.Valid {
			return audit.Event{}, ErrStudyNotReady
		}
		becomes := studySources[sourceOf(st.Source, st.TemplateID)].becomes
		filename := fmt.Sprintf("study-%d.%s", st.ID, strings.TrimPrefix(st.ContentType.String, "image/"))
		event := audit.Event{Action: "character.study_chosen", Metadata: map[string]string{"study_id": strconv.FormatInt(st.ID, 10), "as": becomes}}
		switch becomes {
		case "master", "angle":
			_, err = q.InsertCharacterImage(ctx, db.InsertCharacterImageParams{BrandID: owner.column(), CharacterVersionID: versionID, Kind: becomes, ObjectKey: st.ObjectKey.String,
				OriginalFilename: filename, ContentType: st.ContentType.String, SizeBytes: st.SizeBytes.Int64, Sha256: st.Sha256.String, Width: st.Width.Int32, Height: st.Height.Int32, CreatedBy: actor.UserID})
			if err != nil || becomes != "angle" {
				return event, err
			}
			_, err = q.UpsertCharacterCheck(ctx, db.UpsertCharacterCheckParams{BrandID: owner.column(), CharacterVersionID: versionID, CheckKey: "reference_angles",
				ObjectKey: st.ObjectKey, OriginalFilename: pgText(filename), ContentType: st.ContentType, SizeBytes: st.SizeBytes, Sha256: st.Sha256, RecordedBy: actor.UserID})
		case "scene":
			_, err = q.UpsertCharacterSceneCheck(ctx, db.UpsertCharacterSceneCheckParams{BrandID: owner.column(), CharacterVersionID: versionID, SceneID: pgInt8(st.SceneID),
				ObjectKey: st.ObjectKey, OriginalFilename: pgText(filename), ContentType: st.ContentType, SizeBytes: st.SizeBytes, Sha256: st.Sha256, RecordedBy: actor.UserID})
		default:
			return audit.Event{}, ErrInvalidInput
		}
		return event, err
	})
}

// OpenStudyImage runs the policy and opens a Study's image for streaming; the caller closes it. Client roles get 403.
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
	return st.ContentType.String, &objectReader{ctx: ctx, store: s.Storage, key: st.ObjectKey.String, size: st.SizeBytes.Int64}, nil
}
