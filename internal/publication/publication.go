// Package publication owns Brand accounts and Publication Packages (ADR 0004): one package per Video Version and account,
// created when Final Video QC passes, with a caption drafted from Approved Claims only and AI Disclosure always on. A draft
// package is edited in place; a submitted one never changes, and a change after submission is the next version.
package publication

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
	"github.com/radityaaa43/platform-video/internal/notification"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/purge"
	"github.com/radityaaa43/platform-video/internal/rights"
)

const (
	maxHandle  = 100
	maxCaption = 2200 // Instagram's limit; TikTok allows more, and one limit keeps a package valid on either
	maxClaims  = 10
	maxComment = 1000
)

var (
	ErrInvalidInput = errors.New("invalid input")
	// ErrAccountExists: the Brand has recorded this channel and handle already.
	ErrAccountExists = errors.New("account already recorded")
	// ErrNotDraft: the newest version of the package is submitted, so it cannot be changed, only followed by a new version.
	ErrNotDraft = refuse("package_not_draft", "publication package is not a draft")
	// ErrCaptionEmpty: a package without a caption is not submitted.
	ErrCaptionEmpty = refuse("caption_required", "publication package has no caption")
	// ErrDraftInFlight means a caption draft of the same version is still running, so a second paid call is not made.
	ErrDraftInFlight = errors.New("a caption draft of this version is in flight")
	// ErrCaptionerUnavailable means no caption writer is configured, so "Draf caption dengan AI" cannot run.
	ErrCaptionerUnavailable = errors.New("no caption writer is configured")
	// ErrNotSubmitted: the newest version of the package is a draft, which no Brand Approver decides on.
	ErrNotSubmitted = refuse("package_not_submitted", "publication package is not submitted")
	// ErrApprovalNotRequired: the mandate the version was submitted under waives Approval.
	ErrApprovalNotRequired = refuse("approval_not_required", "the mandate waives approval")
	// ErrCommentRequired: a Revision Request says what to change, so it carries a comment.
	ErrCommentRequired = errors.New("a revision request needs a comment")
	// ErrAlreadyDecided: this Brand Approver has decided on this version already; a decision is never changed.
	ErrAlreadyDecided = refuse("already_decided", "already decided")
	// ErrRevisionRequested: a Revision Request blocks the version, so nobody approves it.
	ErrRevisionRequested = refuse("package_revision_requested", "a revision was requested")
	// ErrChanged: the package is no longer what the person read, so nothing is recorded on it.
	ErrChanged = refuse("package_changed", "the package changed since it was read")
)

// Refusal says why the state of one package does not allow what was asked. Code is what the API answers with.
type Refusal struct{ Code, reason string }

func (r *Refusal) Error() string { return r.reason }

func refuse(code, reason string) error { return &Refusal{Code: code, reason: reason} }

// CaptionError means a caption was not saved. Code is "claims" (it cites Approved Claims that are not approved and valid
// for every SKU of the video; ClaimIDs lists them), "provider_failed" (the Provider refused), "outcome_unknown" (it may
// have run: check before trying again), "invalid_caption" (the Provider answered nothing usable) or "not_draft" (the package
// was submitted, or changed to a newer version, while the Provider worked).
type CaptionError struct {
	Code     string
	ClaimIDs []int64
	Err      error
}

func (e *CaptionError) Error() string { return "caption " + e.Code }
func (e *CaptionError) Unwrap() error { return e.Err }

// CaptionWriter is the caption Provider. Every call is paid and is made at most once per request; nothing here retries it,
// and an ambiguous outcome is left to the Editor. Tests use provider.Fake; a live writer is reachable only through
// cmd/provider-check.
type CaptionWriter interface {
	Name() string
	EstimateCaptionMicros(provider.CaptionRequest) int64
	WriteCaption(context.Context, provider.CaptionRequest) (provider.Caption, error)
}

type Service struct {
	Pool      *pgxpool.Pool
	Rights    *rights.Service
	Captioner CaptionWriter // nil: captions are written by hand

	// Instagram, TokenKey and RedirectURI connect Instagram accounts through OAuth (connection.go); without all three that answers
	// ErrConnectionUnavailable. TokenKey encrypts the tokens at rest.
	Instagram   Instagram
	TokenKey    []byte
	RedirectURI string
	Now         func() time.Time // nil: time.Now

	queue queue // the insert-only River client that scheduling uses
}

// Account is a Brand's account on one channel.
type Account struct {
	ID        int64
	Channel   string
	Handle    string
	Mode      string
	CreatedAt time.Time
	// TokenExpiresAt is when the token of a connected (mode "api") account stops working unless renewed; nil for a manual account.
	TokenExpiresAt *time.Time
}

// Accounts is a Brand's accounts and whether the actor may record one.
type Accounts struct {
	Brand      db.GetBrandAccessRow
	CanManage  bool
	CanConnect bool
	Accounts   []Account
}

// Claim is an Approved Claim a caption cites, with the version in force when it was cited.
type Claim struct {
	ID      int64
	Version int32
	Text    string
}

// Decision is one Brand Approver's decision on a submitted version. It is never changed.
type Decision struct {
	Approver       string
	Decision       string // "approved" or "revision_requested"
	Comment        string
	MandateVersion int
	DecidedAt      time.Time
}

// Approval is where a submitted version stands. State is "not_required" (the mandate it was submitted under waives
// Approval), "pending", "approved" or "revision_requested". Policy and MandateVersion are those in force at submission.
type Approval struct {
	State          string
	Policy         string
	MandateVersion int
	CanDecide      bool // the actor is authorized now, has not decided, and no Revision Request blocks the version
	Decisions      []Decision
}

// Package is the newest version of a Publication Package. Approval is nil while it is a draft.
type Package struct {
	db.ListPublicationPackagesRow
	Claims   []Claim
	Approval *Approval
}

// Packages is a list of packages and whether the actor may change them.
type Packages struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
	// AutoPublication is whether the mandate in force publishes a package that passed QC and Approval without a Publisher.
	AutoPublication bool
	// AutoSubmit is whether the mandate in force submits a package by itself once its caption is drafted: Approval waived and Auto Publication on.
	AutoSubmit bool
	Packages   []Package
}

// EditInput is the whole of what an Editor may say about a package: its caption, the Approved Claims the caption cites, and
// the frame of the video used as cover.
type EditInput struct {
	Caption  string
	ClaimIDs []int64
	CoverMs  int
}

func brandAccess(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64) (db.GetBrandAccessRow, error) {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return brand, access.ErrNotVisible
	}
	return brand, err
}

func authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, action access.BrandAction) error {
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return err
	}
	return access.AuthorizeBrand(brand.HeldRoles, action)
}

func ts(v pgtype.Timestamptz) time.Time { return v.Time }

// ListAccounts lists the Brand's accounts to anyone who may see its packages.
func (s *Service) ListAccounts(ctx context.Context, actor access.Actor, brandID int64) (Accounts, error) {
	q := db.New(s.Pool)
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return Accounts{}, err
	}
	if err := access.AuthorizeBrand(brand.HeldRoles, access.ReadPublication); err != nil {
		return Accounts{}, err
	}
	rows, err := q.ListBrandAccounts(ctx, brandID)
	if err != nil {
		return Accounts{}, err
	}
	out := Accounts{Brand: brand, CanManage: access.AuthorizeBrand(brand.HeldRoles, access.ManageAccounts) == nil, CanConnect: access.AuthorizeBrand(brand.HeldRoles, access.ConnectAccounts) == nil, Accounts: make([]Account, len(rows))}
	for i, r := range rows {
		out.Accounts[i] = Account{ID: r.ID, Channel: r.Channel, Handle: r.Handle, Mode: r.Mode, CreatedAt: ts(r.CreatedAt)}
		if r.TokenExpiresAt.Valid {
			out.Accounts[i].TokenExpiresAt = &r.TokenExpiresAt.Time
		}
	}
	return out, nil
}

// RecordAccount records a Brand's account by hand, always in mode "manual": mode "api" comes only from connecting the account (connection.go).
func (s *Service) RecordAccount(ctx context.Context, actor access.Actor, brandID int64, channel, handle, mode string) (Account, error) {
	var out Account
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorize(ctx, q, actor, brandID, access.ManageAccounts); err != nil {
			return err
		}
		handle = strings.TrimSpace(handle)
		if !slices.Contains([]string{"instagram", "tiktok"}, channel) || mode != "manual" || handle == "" || utf8.RuneCountInString(handle) > maxHandle {
			return ErrInvalidInput
		}
		row, err := q.InsertBrandAccount(ctx, db.InsertBrandAccountParams{BrandID: brandID, Channel: channel, Handle: handle, Mode: mode, CreatedBy: actor.UserID})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrAccountExists
		} else if err != nil {
			return err
		}
		out = Account{ID: row.ID, Channel: channel, Handle: handle, Mode: mode, CreatedAt: ts(row.CreatedAt)}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "brand_account.recorded", Brand: brandID, SubjectType: "brand_account", SubjectID: row.ID,
			Metadata: map[string]string{"channel": channel, "handle": handle, "mode": mode}})
	})
	return out, err
}

// CreatePackages makes a package, with its first draft version, for every account of the Brand that has none for the Video
// Version, and returns the draft versions made. It runs in the transaction that records a Final Video QC PASS, so the
// packages exist exactly when the decision does. A package belongs to whoever caused it: actorID.
func (s *Service) CreatePackages(ctx context.Context, q *db.Queries, actorID, brandID, videoVersionID int64) ([]int64, error) {
	rows, err := q.CreatePackagesForVideoVersion(ctx, db.CreatePackagesForVideoVersionParams{VideoVersionID: videoVersionID, BrandID: brandID, CreatedBy: actorID})
	if err != nil {
		return nil, err
	}
	versions := make([]int64, len(rows))
	for i, r := range rows {
		versions[i] = r.VersionID
		if err := audit.Record(ctx, q, audit.Event{Actor: actorID, Action: "publication_package.created", Brand: brandID, SubjectType: "publication_package", SubjectID: r.PackageID,
			Metadata: map[string]string{"video_version_id": itoa(videoVersionID), "account_id": itoa(r.AccountID), "version": "1"}}); err != nil {
			return nil, err
		}
	}
	return versions, nil
}

// load reads the newest version of the Brand's packages, narrowed to one Storyboard Version or one package, with the
// Claims each cites.
func load(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, storyboardVersionID, packageID int64) ([]Package, error) {
	rows, err := q.ListPublicationPackages(ctx, db.ListPublicationPackagesParams{BrandID: brandID,
		StoryboardVersionID: pgtype.Int8{Int64: storyboardVersionID, Valid: storyboardVersionID != 0}, PackageID: pgtype.Int8{Int64: packageID, Valid: packageID != 0}})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.VersionID
	}
	cited, err := q.ListPackageClaims(ctx, db.ListPackageClaimsParams{BrandID: brandID, VersionIds: ids})
	if err != nil {
		return nil, err
	}
	decisions, err := q.ListPackageDecisions(ctx, db.ListPackageDecisionsParams{BrandID: brandID, VersionIds: ids})
	if err != nil {
		return nil, err
	}
	deciding, err := q.ListDecidingApprovers(ctx, brandID)
	if err != nil {
		return nil, err
	}
	out := make([]Package, len(rows))
	for i, r := range rows {
		out[i] = Package{ListPublicationPackagesRow: r, Claims: []Claim{}}
		for _, c := range cited {
			if c.PackageVersionID == r.VersionID {
				out[i].Claims = append(out[i].Claims, Claim{ID: c.ClaimID, Version: c.ClaimVersion, Text: c.Text})
			}
		}
		if r.Status == "submitted" {
			out[i].Approval = approvalOf(r, decisions, actor.UserID, slices.Contains(deciding, actor.UserID))
		}
	}
	return out, nil
}

// approvalOf reads where a submitted version stands from the decisions on it. The outcome is read from the decision that
// completed the policy, never recomputed against a mandate that has moved on.
func approvalOf(r db.ListPublicationPackagesRow, all []db.ListPackageDecisionsRow, actorID int64, authorized bool) *Approval {
	a := &Approval{Policy: r.ApprovalPolicy.String, MandateVersion: int(r.MandateVersion.Int32), Decisions: []Decision{}}
	approved, revised, decided := false, false, false
	for _, d := range all {
		if d.PackageVersionID != r.VersionID {
			continue
		}
		a.Decisions = append(a.Decisions, Decision{Approver: d.Approver, Decision: d.Decision, Comment: d.Comment, MandateVersion: int(d.MandateVersion), DecidedAt: d.DecidedAt.Time})
		approved = approved || d.Completes
		revised = revised || d.Decision == "revision_requested"
		decided = decided || d.ApproverID == actorID
	}
	switch {
	case !r.ApprovalAndQcRequired.Bool:
		a.State = "not_required"
	case revised:
		a.State = "revision_requested"
	case approved:
		a.State = "approved"
	default:
		a.State = "pending"
	}
	a.CanDecide = authorized && !decided && (a.State == "pending" || a.State == "approved")
	return a
}

// List lists the newest version of the Brand's packages, narrowed to the packages of one Storyboard Version (a Variant's)
// when storyboardVersionID is not 0.
func (s *Service) List(ctx context.Context, actor access.Actor, brandID, storyboardVersionID int64) (Packages, error) {
	q := db.New(s.Pool)
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return Packages{}, err
	}
	if err := access.AuthorizeBrand(brand.HeldRoles, access.ReadPublication); err != nil {
		return Packages{}, err
	}
	list, err := load(ctx, q, actor, brandID, storyboardVersionID, 0)
	if err != nil {
		return Packages{}, err
	}
	in, err := mandate.InForce(ctx, q, brandID)
	return Packages{Brand: brand, CanManage: access.AuthorizeBrand(brand.HeldRoles, access.ManagePackages) == nil, AutoPublication: in.AutoPublication, AutoSubmit: !in.ApprovalAndQCRequired && in.AutoPublication, Packages: list}, err
}

// valid is the Approved Claims that may be cited for the SKUs of a video: valid today for every one of them. A video whose
// Shots are about no SKU approves no Claim.
func (s *Service) valid(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, skus []pgtype.Int8) (map[int64]Claim, error) {
	out := map[int64]Claim{}
	if len(skus) == 0 {
		return out, nil
	}
	all, err := s.Rights.ListClaims(ctx, actor, brandID)
	if err != nil {
		return nil, err
	}
	now := s.Rights.Clock()
	for _, c := range all.Claims {
		ok := true
		for _, sku := range skus {
			v, err := s.Rights.ClaimValidityIn(ctx, q, actor, brandID, c.ID, sku.Int64, now)
			if err != nil {
				return nil, err
			}
			if ok = v.Valid; !ok {
				break
			}
		}
		if ok {
			in := c.InForce(now)
			out[c.ID] = Claim{ID: c.ID, Version: in.Version, Text: in.Text}
		}
	}
	return out, nil
}

// cite returns the Claims behind ids, or a CaptionError listing those that are not approved and valid for the video.
func cite(valid map[int64]Claim, ids []int64) ([]Claim, error) {
	var out []Claim
	var bad []int64
	for _, id := range slices.Compact(slices.Sorted(slices.Values(ids))) {
		if c, ok := valid[id]; ok {
			out = append(out, c)
		} else {
			bad = append(bad, id)
		}
	}
	if len(bad) > 0 {
		return nil, &CaptionError{Code: "claims", ClaimIDs: bad}
	}
	return out, nil
}

func (s *Service) validFor(ctx context.Context, q *db.Queries, actor access.Actor, brandID, storyboardVersionID int64) (map[int64]Claim, error) {
	skus, err := q.ListVersionSKUIDs(ctx, db.ListVersionSKUIDsParams{VersionID: storyboardVersionID, BrandID: brandID})
	if err != nil {
		return nil, err
	}
	return s.valid(ctx, q, actor, brandID, skus)
}

// saveDraft writes a caption and its citations on the draft version and replaces what it cited before.
func saveDraft(ctx context.Context, q *db.Queries, brandID, versionID int64, caption, source string, coverMs int, cited []Claim) error {
	if caption == "" {
		source = "none"
	}
	n, err := q.UpdateDraftPackageVersion(ctx, db.UpdateDraftPackageVersionParams{ID: versionID, BrandID: brandID, Caption: caption, CaptionSource: source, CoverMs: int32(coverMs)})
	if err != nil {
		return err
	} else if n != 1 {
		return ErrNotDraft
	}
	if err := q.DeletePackageClaims(ctx, db.DeletePackageClaimsParams{VersionID: versionID, BrandID: brandID}); err != nil {
		return err
	}
	return insertClaims(ctx, q, brandID, versionID, cited)
}

func insertClaims(ctx context.Context, q *db.Queries, brandID, versionID int64, cited []Claim) error {
	for _, c := range cited {
		if err := q.InsertPackageClaim(ctx, db.InsertPackageClaimParams{PackageVersionID: versionID, BrandID: brandID, ClaimID: c.ID, ClaimVersion: c.Version}); err != nil {
			return err
		}
	}
	return nil
}

// Edit sets the caption, the Claims it cites and the cover of a package. A draft changes in place; once the newest version is
// submitted, the change is the next version, a new draft, and created is true. A caption may cite only Approved Claims that
// are valid today for every SKU of the video.
func (s *Service) Edit(ctx context.Context, actor access.Actor, brandID, packageID int64, in EditInput) (pkg Package, created bool, err error) {
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorize(ctx, q, actor, brandID, access.ManagePackages); err != nil {
			return err
		}
		locked, err := q.LockPackage(ctx, db.LockPackageParams{ID: packageID, BrandID: brandID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		} else if err != nil {
			return err
		}
		if utf8.RuneCountInString(in.Caption) > maxCaption || in.CoverMs < 0 || int64(in.CoverMs) > locked.DurationMs || len(in.ClaimIDs) > maxClaims {
			return ErrInvalidInput
		}
		valid, err := s.validFor(ctx, q, actor, brandID, locked.StoryboardVersionID)
		if err != nil {
			return err
		}
		cited, err := cite(valid, in.ClaimIDs)
		if err != nil {
			return err
		}
		newest, err := q.GetNewestPackageVersion(ctx, db.GetNewestPackageVersionParams{PackageID: packageID, BrandID: brandID})
		if err != nil {
			return err
		}
		source := newest.CaptionSource
		if in.Caption != newest.Caption {
			source = "editor"
		}
		action, version := "publication_package.edited", newest.Version
		if newest.Status == "draft" {
			err = saveDraft(ctx, q, brandID, newest.ID, in.Caption, source, in.CoverMs, cited)
		} else {
			if in.Caption == "" {
				source = "none"
			}
			var next db.InsertNextPackageVersionRow
			if next, err = q.InsertNextPackageVersion(ctx, db.InsertNextPackageVersionParams{BrandID: brandID, PackageID: packageID, Caption: in.Caption, CaptionSource: source, CoverMs: int32(in.CoverMs), CreatedBy: actor.UserID}); err == nil {
				err = insertClaims(ctx, q, brandID, next.ID, cited)
			}
			action, version, created = "publication_package.versioned", next.Version, true
		}
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: action, Brand: brandID, SubjectType: "publication_package", SubjectID: packageID,
			Metadata: map[string]string{"version": itoa(int64(version))}}); err != nil {
			return err
		}
		pkg, err = one(ctx, q, actor, brandID, packageID)
		return err
	})
	return pkg, created, err
}

func one(ctx context.Context, q *db.Queries, actor access.Actor, brandID, packageID int64) (Package, error) {
	list, err := load(ctx, q, actor, brandID, 0, packageID)
	if err != nil {
		return Package{}, err
	}
	if len(list) == 0 {
		return Package{}, access.ErrNotVisible
	}
	return list[0], nil
}

// Submit freezes the newest version of a package. From then on a change to it is the next version.
func (s *Service) Submit(ctx context.Context, actor access.Actor, brandID, packageID int64) (Package, error) {
	var out Package
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorize(ctx, q, actor, brandID, access.ManagePackages); err != nil {
			return err
		}
		if err := s.submit(ctx, tx, q, actor.UserID, brandID, packageID, 0, nil); err != nil {
			return err
		}
		var err error
		out, err = one(ctx, q, actor, brandID, packageID)
		return err
	})
	return out, err
}

// errNotAutomatic: the mandate in force does not submit packages by itself.
var errNotAutomatic = errors.New("the mandate does not submit packages automatically")

// autoSubmit submits the newest version of each package that holds the given draft version, for the actor who caused them,
// when the mandate in force waives Approval and has Auto Publication on: nobody acts after the Storyboard lock, and the submit
// triggers the automatic Publication Intent. A version that is no longer a draft, or has no caption yet, is left to the Editor.
func (s *Service) autoSubmit(ctx context.Context, actor access.Actor, brandID, versionID int64) {
	q := db.New(s.Pool)
	cc, err := q.GetPackageCaptionContext(ctx, db.GetPackageCaptionContextParams{ID: versionID, BrandID: brandID})
	if err == nil {
		err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
			return s.submit(ctx, tx, db.New(tx), actor.UserID, brandID, cc.PackageID, versionID, nil)
		})
	}
	if err != nil && !errors.Is(err, errNotAutomatic) && !errors.Is(err, ErrNotDraft) && !errors.Is(err, ErrCaptionEmpty) {
		slog.WarnContext(ctx, "package not submitted automatically", "version", versionID, "error", err)
	}
}

// submit is Submit's transaction body. A person's submit (autoVersionID 0) is authorized by the caller. The platform's own submit
// names the one draft version it may submit, needs the mandate to waive Approval and turn Auto Publication on, is attributed to
// the actor who caused the package, and says in its audit event that it was automatic. The draft check under the package lock
// makes it happen at most once. With seen, only the draft the person read is submitted.
func (s *Service) submit(ctx context.Context, tx pgx.Tx, q *db.Queries, actorID, brandID, packageID, autoVersionID int64, seen *Seen) error {
	automatic := autoVersionID != 0
	if _, err := q.LockBrandForMandate(ctx, brandID); err != nil { // before the package lock, as in Decide
		return err
	}
	if _, err := q.LockPackage(ctx, db.LockPackageParams{ID: packageID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	newest, err := q.GetNewestPackageVersion(ctx, db.GetNewestPackageVersionParams{PackageID: packageID, BrandID: brandID})
	if err != nil {
		return err
	}
	if seen != nil {
		cited, err := q.ListPackageClaims(ctx, db.ListPackageClaimsParams{BrandID: brandID, VersionIds: []int64{newest.ID}})
		if err != nil {
			return err
		}
		same := slices.EqualFunc(cited, slices.Sorted(slices.Values(seen.ClaimIDs)), func(c db.ListPackageClaimsRow, id int64) bool { return c.ClaimID == id })
		if newest.Version != seen.Version || newest.Caption != seen.Caption || int(newest.CoverMs) != seen.CoverMs || !same {
			return ErrChanged
		}
		if newest.Status == "submitted" {
			return errAlreadyRecorded
		}
	}
	if newest.Status != "draft" || automatic && newest.ID != autoVersionID { // an Editor's newer draft is theirs to submit
		return ErrNotDraft
	}
	if newest.Caption == "" {
		return ErrCaptionEmpty
	}
	inForce, err := mandate.InForce(ctx, q, brandID)
	if err != nil {
		return err
	}
	if automatic && (inForce.ApprovalAndQCRequired || !inForce.AutoPublication) {
		return errNotAutomatic
	}
	if n, err := q.SubmitPackageVersion(ctx, db.SubmitPackageVersionParams{ID: newest.ID, BrandID: brandID, SubmittedBy: pgtype.Int8{Int64: actorID, Valid: true}, MandateID: pgtype.Int8{Int64: inForce.ID, Valid: true}}); err != nil {
		return err
	} else if n != 1 {
		return ErrNotDraft
	}
	meta := map[string]string{"version": itoa(int64(newest.Version)), "mandateVersion": itoa(int64(inForce.Number))}
	if automatic {
		meta["automatic"] = "true"
	}
	if err := audit.Record(ctx, q, audit.Event{Actor: actorID, Action: "publication_package.submitted", Brand: brandID, SubjectType: "publication_package", SubjectID: packageID, Metadata: meta}); err != nil {
		return err
	}
	if !inForce.ApprovalAndQCRequired { // submitting is the final passed state when Approval is waived
		return s.autoSchedule(ctx, tx, q, actorID, brandID, packageID, newest.ID)
	}
	return notification.Tell(ctx, q, notification.Handoff{Kind: notification.PackageToDecide, BrandID: brandID, ActorID: actorID, PackageVersionID: newest.ID})
}

// DraftCaption asks the caption writer for the newest version of a package, which must be a draft. The call is paid: it is
// made once, never retried here, and its cost is recorded whether or not the caption is kept.
func (s *Service) DraftCaption(ctx context.Context, actor access.Actor, brandID, packageID int64) (Package, error) {
	q := db.New(s.Pool)
	if err := authorize(ctx, q, actor, brandID, access.ManagePackages); err != nil {
		return Package{}, err
	}
	list, err := load(ctx, q, actor, brandID, 0, packageID)
	if err != nil {
		return Package{}, err
	}
	if len(list) == 0 {
		return Package{}, access.ErrNotVisible
	}
	if list[0].Status != "draft" {
		return Package{}, ErrNotDraft
	}
	if err := s.draft(ctx, actor, brandID, list[0].VersionID, false); err != nil {
		return Package{}, err
	}
	return one(ctx, q, actor, brandID, packageID)
}

// DraftCaptions drafts the caption of each given draft version for the actor who caused them: the automatic step after
// Final Video QC passes. With no caption writer nothing is drafted and the Editor writes the caption by hand. A failure is
// already on record (the draft row and the audit trail) and never undoes the decision that made the packages. Each drafted
// package is then submitted by itself when the mandate waives Approval and has Auto Publication on.
func (s *Service) DraftCaptions(ctx context.Context, actor access.Actor, brandID int64, versionIDs []int64) {
	if s.Captioner == nil {
		return
	}
	for _, id := range versionIDs {
		if err := s.draft(ctx, actor, brandID, id, true); err != nil {
			slog.WarnContext(ctx, "automatic caption not drafted", "version", id, "error", err)
			continue
		}
		s.autoSubmit(ctx, actor, brandID, id)
	}
}

// draft is the paid step. The operation and its estimate are committed before the call, so no later failure can hide the
// call; the actual cost is committed as soon as the Provider answers, whatever happens to the caption.
func (s *Service) draft(ctx context.Context, actor access.Actor, brandID, versionID int64, automatic bool) error {
	if s.Captioner == nil {
		return ErrCaptionerUnavailable
	}
	q := db.New(s.Pool)
	cc, err := q.GetPackageCaptionContext(ctx, db.GetPackageCaptionContextParams{ID: versionID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	if cc.Status != "draft" {
		return ErrNotDraft
	}
	valid, err := s.validFor(ctx, q, actor, brandID, cc.StoryboardVersionID)
	if err != nil {
		return err
	}
	skus, err := q.ListCampaignSKUNames(ctx, db.ListCampaignSKUNamesParams{CampaignID: cc.CampaignID, BrandID: brandID})
	if err != nil {
		return err
	}
	req := provider.CaptionRequest{Channel: cc.Channel, Language: cc.Language, Tone: cc.Tone, CTA: cc.Cta, CoreMessage: cc.CoreMessage}
	for _, k := range skus {
		req.SKUs = append(req.SKUs, k.ProductName+" - "+k.Name)
	}
	for _, id := range slices.Sorted(maps.Keys(valid)) {
		req.Claims = append(req.Claims, provider.CaptionClaim{ID: id, Text: valid[id].Text})
	}

	// The package lock makes "is one in flight?" and the insert one step, so two requests cannot both pay.
	var draftID int64
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.LockPackage(ctx, db.LockPackageParams{ID: cc.PackageID, BrandID: brandID}); err != nil {
			return err
		}
		id, err := q.InsertCaptionDraft(ctx, db.InsertCaptionDraftParams{BrandID: brandID, PackageVersionID: versionID, Provider: s.Captioner.Name(),
			EstimatedCostMicros: s.Captioner.EstimateCaptionMicros(req), CreatedBy: actor.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrDraftInFlight
		}
		draftID = id
		return err
	})
	if err != nil {
		return err
	}
	out, err := s.Captioner.WriteCaption(ctx, req)
	if err != nil {
		code := "provider_failed"
		if errors.Is(err, provider.ErrAmbiguous) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			code = "outcome_unknown"
		}
		return s.failCaption(ctx, actor, brandID, versionID, draftID, &CaptionError{Code: code, Err: err})
	}
	source := out.CostSource
	if source != "provider" {
		source = "estimate"
	}
	// From here on the Provider has charged: nothing below may depend on the client still waiting.
	ctx = context.WithoutCancel(ctx)
	if err := q.CompleteCaptionDraft(ctx, db.CompleteCaptionDraftParams{ID: draftID, BrandID: brandID, Model: out.Model,
		ActualCostMicros: pgtype.Int8{Int64: out.CostMicros, Valid: out.CostMicros >= 0}, CostSource: pgtype.Text{String: source, Valid: out.CostMicros >= 0}}); err != nil {
		return s.failCaption(ctx, actor, brandID, versionID, draftID, &CaptionError{Code: "outcome_unknown", Err: err}) // the cost could not be recorded
	}
	text := strings.TrimSpace(out.Text)
	if text == "" || utf8.RuneCountInString(text) > maxCaption || out.CostMicros < 0 {
		return s.failCaption(ctx, actor, brandID, versionID, draftID, &CaptionError{Code: "invalid_caption"})
	}
	cited, err := cite(valid, out.ClaimIDs)
	if err != nil {
		var captionErr *CaptionError
		errors.As(err, &captionErr)
		return s.failCaption(ctx, actor, brandID, versionID, draftID, captionErr)
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.LockPackage(ctx, db.LockPackageParams{ID: cc.PackageID, BrandID: brandID}); err != nil {
			return err
		}
		newest, err := q.GetNewestPackageVersion(ctx, db.GetNewestPackageVersionParams{PackageID: cc.PackageID, BrandID: brandID})
		if err != nil {
			return err
		}
		if newest.ID != versionID || newest.Status != "draft" { // submitted, or followed by a newer version, while the Provider worked
			return ErrNotDraft
		}
		if err := saveDraft(ctx, q, brandID, versionID, text, "ai", int(newest.CoverMs), cited); err != nil {
			return err
		}
		if err := q.SucceedCaptionDraft(ctx, db.SucceedCaptionDraftParams{ID: draftID, BrandID: brandID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "publication_package.caption_drafted", Brand: brandID, SubjectType: "publication_package", SubjectID: cc.PackageID,
			Metadata: map[string]string{"version": itoa(int64(newest.Version)), "provider": s.Captioner.Name(), "automatic": strconv.FormatBool(automatic)}})
	})
	if errors.Is(err, ErrNotDraft) { // the paid answer is not kept, and the operation says why
		_ = s.failCaption(ctx, actor, brandID, versionID, draftID, &CaptionError{Code: "not_draft"})
	}
	return err
}

// failCaption closes the operation as failed, with its audit entry, then returns err. The actual cost, if the Provider
// answered, is already on the row.
func (s *Service) failCaption(ctx context.Context, actor access.Actor, brandID, versionID, draftID int64, err *CaptionError) error {
	ctx = context.WithoutCancel(ctx) // the record must survive a client that gave up
	rec := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.FailCaptionDraft(ctx, db.FailCaptionDraftParams{ID: draftID, BrandID: brandID, FailureCode: pgtype.Text{String: err.Code, Valid: true}}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: "publication_package.caption_failed", Brand: brandID, SubjectType: "publication_package_version", SubjectID: versionID,
			Metadata: map[string]string{"code": err.Code}})
	})
	if rec != nil {
		return rec
	}
	return err
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Decide records a Brand Approver's decision on the newest version of a package: "approved", or "revision_requested" with
// the comment that says what to change. Only a person the mandate in force authorizes, who still holds the Brand Approver
// assignment, decides, once per version. A Revision Request blocks the version whatever the policy; an approval completes
// it by the policy of the mandate version the package was submitted under (ANY: the first; ALL: every authorized Brand
// Approver). The decision stores that mandate version.
func (s *Service) Decide(ctx context.Context, actor access.Actor, brandID, packageID int64, decision, comment string) (Package, error) {
	var out Package
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := authorize(ctx, q, actor, brandID, access.DecidePackages); err != nil {
			return err
		}
		if err := s.decide(ctx, tx, q, actor, brandID, Seen{PackageID: packageID}, decision, comment); err != nil {
			return err
		}
		var err error
		out, err = one(ctx, q, actor, brandID, packageID)
		return err
	})
	return out, err
}

// decide is Decide's transaction body; the caller has authorized the actor for the Brand. With a version in seen, only that
// version is decided on.
func (s *Service) decide(ctx context.Context, tx pgx.Tx, q *db.Queries, actor access.Actor, brandID int64, seen Seen, decision, comment string) error {
	// Brand first, then package, the order Submit takes them: a decision and a mandate change never read each other half done.
	if _, err := q.LockBrandForMandate(ctx, brandID); err != nil {
		return err
	}
	deciding, err := q.ListDecidingApprovers(ctx, brandID)
	if err != nil {
		return err
	}
	if !slices.Contains(deciding, actor.UserID) {
		return access.ErrForbidden
	}
	comment = strings.TrimSpace(comment)
	switch {
	case decision != "approved" && decision != "revision_requested", utf8.RuneCountInString(comment) > maxComment:
		return ErrInvalidInput
	case decision == "revision_requested" && comment == "":
		return ErrCommentRequired
	}
	if _, err := q.LockPackage(ctx, db.LockPackageParams{ID: seen.PackageID, BrandID: brandID}); errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	newest, err := q.GetNewestVersionApproval(ctx, db.GetNewestVersionApprovalParams{PackageID: seen.PackageID, BrandID: brandID})
	if err != nil {
		return err
	}
	switch {
	case seen.Version != 0 && newest.Version != seen.Version:
		return ErrChanged
	case newest.Status != "submitted":
		return ErrNotSubmitted
	case !newest.ApprovalAndQcRequired.Bool:
		return ErrApprovalNotRequired
	}
	prior, err := q.ListPackageDecisions(ctx, db.ListPackageDecisionsParams{BrandID: brandID, VersionIds: []int64{newest.ID}})
	if err != nil {
		return err
	}
	approvedBy, completed, revised := map[int64]bool{}, false, false
	for _, d := range prior {
		switch {
		case d.ApproverID == actor.UserID && seen.Version != 0 && d.Decision == decision && d.Comment == comment:
			return errAlreadyRecorded
		case d.ApproverID == actor.UserID:
			return ErrAlreadyDecided
		case d.Decision == "revision_requested":
			revised = true
		default:
			approvedBy[d.ApproverID] = true
		}
		completed = completed || d.Completes
	}
	if revised && decision == "approved" {
		return ErrRevisionRequested
	}
	completes := false
	if decision == "approved" && !completed {
		approvedBy[actor.UserID] = true
		completes = newest.ApprovalPolicy.String == "any" || slices.IndexFunc(deciding, func(id int64) bool { return !approvedBy[id] }) < 0
	}
	_, err = q.InsertPackageApproval(ctx, db.InsertPackageApprovalParams{BrandID: brandID, PackageVersionID: newest.ID, ApproverID: actor.UserID,
		MandateID: newest.MandateID.Int64, Decision: decision, Comment: comment, Completes: completes})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrAlreadyDecided
	} else if err != nil {
		return err
	}
	action, next := "publication_package.approved", notification.Handoff{BrandID: brandID, ActorID: actor.UserID, PackageVersionID: newest.ID}
	if decision == "revision_requested" {
		action, next.Kind = "publication_package.revision_requested", notification.RevisionRequested
	}
	if err := audit.Record(ctx, q, audit.Event{Actor: actor.UserID, Action: action, Brand: brandID, SubjectType: "publication_package", SubjectID: seen.PackageID,
		Metadata: map[string]string{"version": itoa(int64(newest.Version)), "mandateVersion": itoa(int64(newest.MandateVersion.Int32)), "policy": newest.ApprovalPolicy.String, "completes": strconv.FormatBool(completes)}}); err != nil {
		return err
	}
	if completes {
		if err := s.autoSchedule(ctx, tx, q, actor.UserID, brandID, seen.PackageID, newest.ID); err != nil {
			return err
		}
		next.Kind = notification.PackageToSchedule // after autoSchedule: a version it scheduled waits for nobody
	}
	if next.Kind == "" {
		return nil
	}
	return notification.Tell(ctx, q, next)
}

// ScriptLine is what one Shot of the video says.
type ScriptLine struct {
	Position int
	Role     string
	Text     string
}

// Detail is one package with the script of its video, for the people who read a package before they decide on it.
type Detail struct {
	Package
	Brand  db.GetBrandAccessRow
	Script []ScriptLine
}

// Get returns one package with its script to anyone who may see the Brand's packages.
func (s *Service) Get(ctx context.Context, actor access.Actor, brandID, packageID int64) (Detail, error) {
	q := db.New(s.Pool)
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return Detail{}, err
	}
	if err := access.AuthorizeBrand(brand.HeldRoles, access.ReadPublication); err != nil {
		return Detail{}, err
	}
	p, err := one(ctx, q, actor, brandID, packageID)
	if err != nil {
		return Detail{}, err
	}
	lines, err := q.ListScriptLines(ctx, db.ListScriptLinesParams{VersionID: p.StoryboardVersionID, BrandID: brandID})
	if err != nil {
		return Detail{}, err
	}
	out := Detail{Package: p, Brand: brand, Script: make([]ScriptLine, len(lines))}
	for i, l := range lines {
		out.Script[i] = ScriptLine{Position: int(l.Position), Role: l.Role, Text: l.Dialogue}
	}
	return out, nil
}

// Video says where the video of a package is stored, to anyone who may see the package: a Brand Approver reads the video
// inside the package without any right to the Video Versions behind it.
func (s *Service) Video(ctx context.Context, actor access.Actor, brandID, packageID int64) (db.GetPackageVideoRow, error) {
	q := db.New(s.Pool)
	if err := authorize(ctx, q, actor, brandID, access.ReadPublication); err != nil {
		return db.GetPackageVideoRow{}, err
	}
	v, err := q.GetPackageVideo(ctx, db.GetPackageVideoParams{ID: packageID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return v, access.ErrNotVisible
	}
	if err == nil && v.PurgeState != "available" {
		return v, purge.ErrPurged
	}
	return v, err
}
