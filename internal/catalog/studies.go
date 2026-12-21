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

// StudyRequest is one master-portrait Study to generate.
type StudyRequest struct {
	Operation          string
	Owner              Owner // the Brand its Cost Entry is attributed to; the Agency's is Agency Overhead
	CharacterVersionID int64
	Candidate          int
	RequestedBy        int64
	Prompt             prompt.Prompt
	Reference          *StudyReference // the master portrait an Option 3 or 4 Study starts from; nil from the description
}

// StudyReference is the image a Study is sent, with the Storage key the Provider reads it from.
type StudyReference struct {
	ID     int64
	SHA256 string
	Key    string
}

// Study is one master-portrait Character Study: an immutable record of what its Render Job was asked and produced.
type Study struct {
	ID              int64
	Source          string // description, option3, option4, or traits for a Step 02 trait extraction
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
	Chosen          bool   // its image is the draft's master portrait
	CreatedBy       string
	CreatedAt       time.Time
}

// Studies are a Character Version's Studies, newest first, and the estimate of one more. Estimate is nil when no queue is set.
type Studies struct {
	EstimateMicros *int64
	Studies        []Study
}

// studyTemplates are the Prompt Templates a master-portrait Study may start from an existing image with; "description"
// has none.
var studyTemplates = map[string]string{"option3": "step01.option3", "option4": "step01.option4"}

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
		st := Study{ID: r.ID, Source: "description", Status: "pending", TemplateID: r.TemplateID, TemplateVersion: int(r.TemplateVersion), Model: r.Model,
			Settings: r.Settings, Prompt: r.Prompt, EstimatedMicros: r.EstimatedCostMicros, SHA256: r.Sha256, Description: r.Description, Chosen: r.Chosen,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt.Time}
		for source, id := range studyTemplates {
			if id == r.TemplateID {
				st.Source = source
			}
		}
		if r.TemplateID == traitsTemplate {
			st.Source = "traits"
		}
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

// GenerateStudies queues count (1 to 4) master-portrait Studies of a draft Character Version: from its physical
// description (text-to-image), or from its master portrait with the Step 01 Option 3 or Option 4 Prompt Template. Each
// is a Render Job of the Character Version with its Cost Entry, made by the worker; the version's row lock orders them.
func (s *Service) GenerateStudies(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, source string, count int) (Studies, error) {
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
		var p prompt.Prompt
		var ref *StudyReference
		switch id, fromImage := studyTemplates[source]; {
		case count < 1 || count > MaxStudies:
			return ErrInvalidInput
		case source == "description" && strings.TrimSpace(in.PhysicalDescription) != "":
			p = prompt.Portrait(in.PhysicalDescription)
		case fromImage && in.MasterID != 0 && in.Subject != "":
			if p, err = prompt.Render(id, prompt.Inputs{Subject: in.Subject, Pronouns: in.Pronouns}); err != nil {
				return ErrInvalidInput // no pronouns yet
			}
			ref = &StudyReference{ID: in.MasterID, SHA256: in.MasterSha256, Key: in.MasterKey}
		default:
			return ErrInvalidInput // an unknown source, or one this draft cannot fill yet
		}
		made, err := q.CountCharacterStudies(ctx, versionID)
		if err != nil {
			return err
		}
		for i := 1; i <= count; i++ {
			n := int(made) + i
			jobID, err := s.Studies.QueueStudy(ctx, tx, StudyRequest{Operation: fmt.Sprintf("character-version-%d-study-%d", versionID, n), Owner: owner,
				CharacterVersionID: versionID, Candidate: n, RequestedBy: actor.UserID, Prompt: p, Reference: ref})
			if err != nil {
				return err
			}
			if err := q.InsertCharacterStudy(ctx, db.InsertCharacterStudyParams{BrandID: owner.column(), CharacterVersionID: versionID, RenderJobID: jobID, CreatedBy: actor.UserID}); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "character.studies_requested", Brand: owner.auditBrand(), SubjectType: "character_version",
			SubjectID: versionID, Metadata: map[string]string{"source": source, "count": strconv.Itoa(count)}}); err != nil {
			return err
		}
		out, err = s.studies(ctx, q, owner, characterID, version)
		return err
	})
	return out, err
}

// ChooseStudy makes a Study's image the master portrait of the draft Character Version, as an uploaded portrait would be.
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
		filename := fmt.Sprintf("study-%d.%s", st.ID, strings.TrimPrefix(st.ContentType.String, "image/"))
		_, err = q.InsertCharacterImage(ctx, db.InsertCharacterImageParams{BrandID: owner.column(), CharacterVersionID: versionID, Kind: "master", ObjectKey: st.ObjectKey.String,
			OriginalFilename: filename, ContentType: st.ContentType.String, SizeBytes: st.SizeBytes.Int64, Sha256: st.Sha256.String, Width: st.Width.Int32, Height: st.Height.Int32, CreatedBy: actor.UserID})
		return audit.Event{Action: "character.study_chosen", Metadata: map[string]string{"study_id": strconv.FormatInt(st.ID, 10)}}, err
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
