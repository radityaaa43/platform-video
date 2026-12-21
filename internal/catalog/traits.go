package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/prompt"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// TraitExtractor runs the Step 02 Prompt Template on a licensed reference photo: Claude vision with live Providers,
// provider.Fake otherwise (ADR-0015). Every call is paid and made at most once; nothing here retries it.
type TraitExtractor interface {
	Name() string
	EstimateTraitsMicros(provider.TraitRequest) int64
	ExtractTraits(context.Context, provider.TraitRequest) (provider.Traits, error)
}

// ErrExtractorUnavailable means no trait extractor is configured, so Step 02 cannot run in Studio (HTTP 503).
var ErrExtractorUnavailable = errors.New("no trait extractor is configured")

const (
	traitsTemplate = "step02.traits"
	stepTraits     = "trait_extraction"
)

// ExtractTraits runs Step 02 on a reference photo for a draft Character Version (ADR-0014). The photo needs a licence or
// consent note; it is checked like every upload and audited with its note. The extraction is a Character Study whose
// Render Job and Cost Entry are committed before the paid call, so no failure can hide the call, and the description it
// writes fills the draft's physical description. It returns the version's Studies, newest first.
func (s *Service) ExtractTraits(ctx context.Context, actor access.Actor, owner Owner, characterID int64, version int32, licenseNote, filename string, file io.Reader) (Studies, error) {
	if err := s.precheck(ctx, actor, owner, characterID, version); err != nil {
		return Studies{}, err // before a byte is read: an unauthorized upload is never stored
	}
	licenseNote = strings.TrimSpace(licenseNote)
	if licenseNote == "" || utf8.RuneCountInString(licenseNote) > maxLicenseNote {
		return Studies{}, ErrInvalidInput
	}
	if s.Traits == nil {
		return Studies{}, ErrExtractorUnavailable
	}
	pre := db.New(s.Pool)
	row, err := pre.LockCharacterVersion(ctx, db.LockCharacterVersionParams{CharacterID: characterID, Version: version, BrandID: owner.column()})
	if err != nil {
		return Studies{}, err
	}
	if _, err := traitsPrompt(ctx, pre, row.ID); err != nil {
		return Studies{}, err // a draft Step 02 cannot fill stores no photo
	}
	up, err := s.stageUpload(ctx, owner.auditBrand(), "characters", file, "image")
	if err != nil {
		return Studies{}, err
	}
	photo, err := s.Storage.Open(ctx, up.objectKey, 0, -1)
	if err != nil {
		return Studies{}, err
	}
	defer photo.Close()
	req := provider.TraitRequest{ContentType: up.contentType}
	if req.Image, err = io.ReadAll(photo); err != nil {
		return Studies{}, err
	}

	var jobID int64
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorizeOwner(ctx, q, actor, owner, access.ManageCatalog); err != nil {
			return err
		}
		versionID, err := lockVersion(ctx, q, owner, characterID, version)
		if err != nil {
			return err
		}
		p, err := traitsPrompt(ctx, q, versionID)
		if err != nil {
			return err
		}
		req.Prompt = p.Text
		input, err := json.Marshal(map[string]any{"character_version_id": versionID, "prompt": p.Text, "template_id": p.TemplateID,
			"template_version": p.Version, "model": p.Model, "settings": p.Settings,
			"references": []map[string]string{{"kind": "reference_photo", "sha256": up.sha256, "key": up.objectKey}}})
		if err != nil {
			return err
		}
		made, err := q.CountCharacterStudies(ctx, versionID)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(input)
		est := s.Traits.EstimateTraitsMicros(req)
		if jobID, err = q.CreateCharacterRenderJob(ctx, db.CreateCharacterRenderJobParams{OperationID: fmt.Sprintf("character-version-%d-study-%d", versionID, made+1),
			Step: stepTraits, Provider: s.Traits.Name(), Input: input, InputChecksum: hex.EncodeToString(sum[:]), EstimatedMicros: est, BrandID: owner.column(),
			CharacterVersionID: pgtype.Int8{Int64: versionID, Valid: true}, RequestedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}}); err != nil {
			return err
		}
		if _, err := q.ClaimRenderJob(ctx, jobID); err != nil { // submitting: the API process sends it, no worker does
			return err
		}
		if err := q.InsertCharacterCostEntry(ctx, db.InsertCharacterCostEntryParams{RenderJobID: jobID, BrandID: owner.column(),
			CharacterVersionID: pgtype.Int8{Int64: versionID, Valid: true}, EstimatedMicros: est}); err != nil {
			return err
		}
		if err := q.InsertCharacterStudy(ctx, db.InsertCharacterStudyParams{BrandID: owner.column(), CharacterVersionID: versionID, RenderJobID: jobID, CreatedBy: actor.UserID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "character.reference_photo_uploaded", Brand: owner.auditBrand(), SubjectType: "character_version",
			SubjectID: versionID, Metadata: map[string]string{"sha256": up.sha256, "filename": cleanFilename(filename), "license_note": licenseNote}})
	})
	if err != nil {
		return Studies{}, err
	}

	traits, callErr := s.Traits.ExtractTraits(ctx, req)
	ctx = context.WithoutCancel(ctx) // the outcome must be recorded even when the client gave up
	description := traits.Description
	if callErr == nil && (description == "" || utf8.RuneCountInString(description) > maxPhysicalDescription) {
		callErr = fmt.Errorf("%w: the answer holds no usable physical description", provider.ErrRejected)
	}
	recorded, err := s.finishTraits(ctx, jobID, traits, callErr)
	if err != nil {
		return Studies{}, err
	}
	if callErr == nil && recorded {
		if _, err := s.changeDraft(ctx, actor, owner, characterID, version, func(q *db.Queries, versionID int64) (audit.Event, error) {
			id, err := q.GetCharacterVersionIdentity(ctx, versionID)
			if err != nil {
				return audit.Event{}, err
			}
			err = q.SetCharacterVersionIdentity(ctx, db.SetCharacterVersionIdentityParams{ID: versionID, Subject: id.Subject, Pronouns: id.Pronouns, PhysicalDescription: description})
			return audit.Event{Action: "character.traits_extracted", Metadata: map[string]string{"render_job_id": strconv.FormatInt(jobID, 10)}}, err
		}); err != nil {
			return Studies{}, err
		}
	}
	return s.studies(ctx, db.New(s.Pool), owner, characterID, version)
}

// traitsPrompt fills Step 02 from the draft's subject; a draft without subject or pronouns cannot run it.
func traitsPrompt(ctx context.Context, q *db.Queries, versionID int64) (prompt.Prompt, error) {
	id, err := q.GetCharacterVersionIdentity(ctx, versionID)
	if err != nil {
		return prompt.Prompt{}, err
	}
	p, err := prompt.Render(traitsTemplate, prompt.Inputs{Subject: id.Subject, Pronouns: id.Pronouns})
	if err != nil || id.Subject == "" {
		return prompt.Prompt{}, ErrInvalidInput
	}
	return p, nil
}

// finishTraits records how the call ended. A refusal ends the job with what it cost; any other error may have reached
// the Provider, so the job waits for reconciliation and is never sent again. It reports false, changing nothing, when
// the job already left submitting.
func (s *Service) finishTraits(ctx context.Context, jobID int64, traits provider.Traits, cause error) (bool, error) {
	cost := pgtype.Int8{Int64: traits.CostMicros, Valid: true}
	source := pgtype.Text{String: "provider", Valid: true}
	var n int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		var err error
		switch {
		case cause == nil:
			if n, err = q.CompleteRenderJob(ctx, db.CompleteRenderJobParams{ID: jobID, ActualCostMicros: cost, CostSource: source}); err != nil || n == 0 {
				return err
			}
			if err := q.SetCharacterStudyDescription(ctx, db.SetCharacterStudyDescriptionParams{RenderJobID: jobID, Description: pgtype.Text{String: traits.Description, Valid: true}}); err != nil {
				return err
			}
		case errors.Is(cause, provider.ErrRejected):
			if n, err = q.FailRenderJob(ctx, db.FailRenderJobParams{ID: jobID, FailureCode: pgtype.Text{String: "rejected", Valid: true},
				FailureMessage: pgtype.Text{String: cause.Error(), Valid: true}, ActualCostMicros: cost, CostSource: source}); err != nil || n == 0 {
				return err
			}
		default:
			n, err = q.TransitionRenderJob(ctx, db.TransitionRenderJobParams{ID: jobID, ToStatus: "needs_reconciliation", FromStatuses: []string{"submitting"}})
			return err
		}
		return q.SetCostEntryActual(ctx, db.SetCostEntryActualParams{RenderJobID: jobID, ActualMicros: cost, CostSource: source})
	})
	return n > 0, err
}
