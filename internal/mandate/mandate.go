// Package mandate owns a Brand's versioned mandate (ADR 0011, ADR 0012): whether Approval and human QC are required,
// the Approval Policy, Segregation of Duties, Auto Publication, the Generation Limit and the authorized Brand
// Approvers and Publishers. Every change inserts a new version; decisions record the version in force.
package mandate

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

var (
	ErrInvalidInput = errors.New("invalid input")
	// ErrChanged means the mandate moved on since the version the change was based on.
	ErrChanged = errors.New("mandate changed")
)

type Service struct {
	Pool *pgxpool.Pool
}

type Person struct {
	ID    int64
	Email string
}

// GenerationLimit is the attempts allowed per Shot for each step type; failed attempts count.
type GenerationLimit struct {
	StillsMin, StillsMax, TalkingTakes, ActionCorrectionRounds int
}

// Version is one immutable mandate version.
type Version struct {
	ID                    int64
	Number                int
	CreatedAt             time.Time
	CreatedBy             string // email; empty for the default version a new Brand starts with
	ApprovalAndQCRequired bool
	ApprovalPolicy        string // "any" or "all"
	SegregationOfDuties   bool
	AutoPublication       bool
	GenerationLimit       GenerationLimit
	BrandApprovers        []Person
	Publishers            []Person
}

// Change is a request for the next version. BaseVersion is the version the caller saw.
type Change struct {
	BaseVersion           int
	ApprovalAndQCRequired bool
	ApprovalPolicy        string
	SegregationOfDuties   bool
	AutoPublication       bool
	GenerationLimit       GenerationLimit
	BrandApproverIDs      []int64
	PublisherIDs          []int64
}

// View is the mandate in force with what the page needs around it. Candidates are only filled for someone who may change it.
type View struct {
	Brand           db.GetBrandAccessRow
	CanManage       bool
	Version         Version
	AccountManagers []string // emails of the active Account Managers of the Brand, for someone who may ask them for a change
	Candidates      struct{ BrandApprovers, Publishers []Person }
}

// InForce returns the newest mandate version of a Brand. Decisions call it inside their own transaction and store Number.
func InForce(ctx context.Context, q *db.Queries, brandID int64) (Version, error) {
	row, err := q.GetMandateInForce(ctx, brandID)
	if err != nil {
		return Version{}, err
	}
	people, err := q.ListMandateAuthorized(ctx, brandID)
	if err != nil {
		return Version{}, err
	}
	return toVersion(row, people), nil
}

// SelectsPublisher reports whether the version selects userID as Publisher.
func (v Version) SelectsPublisher(userID int64) bool {
	return slices.ContainsFunc(v.Publishers, func(p Person) bool { return p.ID == userID })
}

func toVersion(row db.GetMandateInForceRow, people []db.ListMandateAuthorizedRow) Version {
	v := Version{
		ID: row.ID, Number: int(row.Version), CreatedAt: row.CreatedAt.Time, CreatedBy: row.CreatedBy.String,
		ApprovalAndQCRequired: row.ApprovalAndQcRequired, ApprovalPolicy: row.ApprovalPolicy,
		SegregationOfDuties: row.SegregationOfDuties, AutoPublication: row.AutoPublication,
		GenerationLimit: GenerationLimit{int(row.StillsMin), int(row.StillsMax), int(row.TalkingTakesLimit), int(row.ActionCorrectionRoundsLimit)},
		BrandApprovers:  []Person{}, Publishers: []Person{},
	}
	for _, p := range people {
		if p.MandateID != row.ID {
			continue
		}
		if p.Role == "brand_approver" {
			v.BrandApprovers = append(v.BrandApprovers, Person{p.UserID, p.Email})
		} else {
			v.Publishers = append(v.Publishers, Person{p.UserID, p.Email})
		}
	}
	return v
}

// authorize loads the Brand with the actor's roles on it and asks the Access module. A Brand that does not
// exist is not visible to anyone.
func authorize(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64, action access.BrandAction) (db.GetBrandAccessRow, error) {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return brand, access.ErrNotVisible
	}
	if err != nil {
		return brand, err
	}
	return brand, access.AuthorizeBrand(brand.HeldRoles, action)
}

// forReader drops the emails of Agency staff, who changed the mandate and who publishes, for a Client role.
func (v Version) forReader(brand db.GetBrandAccessRow) Version {
	if access.AuthorizeBrand(brand.HeldRoles, access.ReadProductionNotes) != nil {
		v.CreatedBy, v.Publishers = "", []Person{}
	}
	return v
}

// Get returns the version in force. Every role assigned on the Brand may read it.
func (s *Service) Get(ctx context.Context, actor access.Actor, brandID int64) (View, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadMandate)
	if err != nil {
		return View{}, err
	}
	v := View{Brand: brand, CanManage: access.AuthorizeBrand(brand.HeldRoles, access.ManageMandate) == nil}
	if v.Version, err = InForce(ctx, q, brandID); err != nil {
		return View{}, err
	}
	// Whom to ask for a change. Client roles do not see staff emails, except a Brand Approver who cannot decide until someone selects them.
	unselected := slices.Contains(brand.HeldRoles, "brand_approver") && !slices.ContainsFunc(v.Version.BrandApprovers, func(p Person) bool { return p.ID == actor.UserID })
	if unselected || access.AuthorizeBrand(brand.HeldRoles, access.ReadProductionNotes) == nil {
		if v.AccountManagers, err = q.ListAccountManagerEmails(ctx, brandID); err != nil {
			return View{}, err
		}
	}
	v.Version = v.Version.forReader(brand)
	v.Candidates.BrandApprovers, v.Candidates.Publishers = []Person{}, []Person{}
	if !v.CanManage {
		return v, nil
	}
	cands, err := q.ListMandateCandidates(ctx, brandID)
	if err != nil {
		return View{}, err
	}
	for _, c := range cands {
		if c.Role == "brand_approver" {
			v.Candidates.BrandApprovers = append(v.Candidates.BrandApprovers, Person{c.ID, c.Email})
		} else {
			v.Candidates.Publishers = append(v.Candidates.Publishers, Person{c.ID, c.Email})
		}
	}
	return v, nil
}

// Versions returns every version, newest first.
func (s *Service) Versions(ctx context.Context, actor access.Actor, brandID int64) ([]Version, error) {
	q := db.New(s.Pool)
	brand, err := authorize(ctx, q, actor, brandID, access.ReadMandate)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListMandateVersions(ctx, brandID)
	if err != nil {
		return nil, err
	}
	people, err := q.ListMandateAuthorized(ctx, brandID)
	if err != nil {
		return nil, err
	}
	out := make([]Version, len(rows))
	for i, r := range rows {
		out[i] = toVersion(db.GetMandateInForceRow(r), people).forReader(brand)
	}
	return out, nil
}

const maxLimit = 10

func validLimit(n int) bool { return n >= 1 && n <= maxLimit }

func validate(in Change) error {
	l := in.GenerationLimit
	if (in.ApprovalPolicy != "any" && in.ApprovalPolicy != "all") ||
		!validLimit(l.StillsMin) || !validLimit(l.StillsMax) || l.StillsMin > l.StillsMax ||
		!validLimit(l.TalkingTakes) || !validLimit(l.ActionCorrectionRounds) {
		return ErrInvalidInput
	}
	return nil
}

// pick returns ids without repeats; an ID that is not a candidate holding role is invalid input.
func pick(cands []db.ListMandateCandidatesRow, role string, ids []int64) ([]int64, error) {
	var out []int64
	for _, c := range cands {
		if c.Role == role && slices.Contains(ids, c.ID) {
			out = append(out, c.ID)
		}
	}
	if len(out) != len(slices.Compact(slices.Sorted(slices.Values(ids)))) {
		return nil, ErrInvalidInput
	}
	return out, nil
}

// Change records the next version. Only an Account Manager assigned to the Brand may. It fails with ErrChanged
// when the mandate in force is not the version the caller based the change on.
func (s *Service) Change(ctx context.Context, actor access.Actor, brandID int64, in Change) (Version, error) {
	var out Version
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := authorize(ctx, q, actor, brandID, access.ManageMandate); err != nil {
			return err
		}
		if err := validate(in); err != nil {
			return err
		}
		if _, err := q.LockBrandForMandate(ctx, brandID); err != nil {
			return err
		}
		cur, err := InForce(ctx, q, brandID)
		if err != nil {
			return err
		}
		if cur.Number != in.BaseVersion {
			return ErrChanged
		}
		cands, err := q.ListMandateCandidates(ctx, brandID)
		if err != nil {
			return err
		}
		if in.BrandApproverIDs, err = pick(cands, "brand_approver", in.BrandApproverIDs); err != nil {
			return err
		}
		if in.PublisherIDs, err = pick(cands, "publisher", in.PublisherIDs); err != nil {
			return err
		}
		out, err = insert(ctx, q, actor.UserID, brandID, cur, in)
		return err
	})
	return out, err
}

// insert writes in as the version after cur, by actorID, and audits it. The caller holds the Brand's mandate lock.
func insert(ctx context.Context, q *db.Queries, actorID, brandID int64, cur Version, in Change) (Version, error) {
	l := in.GenerationLimit
	id, err := q.InsertMandateVersion(ctx, db.InsertMandateVersionParams{
		BrandID: brandID, Version: int32(cur.Number + 1),
		ApprovalAndQcRequired: in.ApprovalAndQCRequired, ApprovalPolicy: in.ApprovalPolicy,
		SegregationOfDuties: in.SegregationOfDuties, AutoPublication: in.AutoPublication,
		StillsMin: int16(l.StillsMin), StillsMax: int16(l.StillsMax),
		TalkingTakesLimit: int16(l.TalkingTakes), ActionCorrectionRoundsLimit: int16(l.ActionCorrectionRounds),
		CreatedBy: pgtype.Int8{Int64: actorID, Valid: true},
	})
	if err != nil {
		return Version{}, err
	}
	for role, userIDs := range map[string][]int64{"brand_approver": in.BrandApproverIDs, "publisher": in.PublisherIDs} {
		for _, userID := range userIDs {
			if err := q.InsertMandateAuthorized(ctx, db.InsertMandateAuthorizedParams{MandateID: id, UserID: userID, Role: role}); err != nil {
				return Version{}, err
			}
		}
	}
	out, err := InForce(ctx, q, brandID)
	if err != nil {
		return Version{}, err
	}
	return out, audit.Record(ctx, q, audit.Event{
		Actor: actorID, Action: "brand_mandate.changed", Brand: brandID, SubjectType: "brand_mandate", SubjectID: id,
		Metadata: map[string]string{"version": strconv.Itoa(out.Number), "previousVersion": strconv.Itoa(cur.Number), "changed": strings.Join(changedFields(cur, out), ",")},
	})
}

// Select adds userID in role, one of access.MandateRoles, to the mandate in force as its next version by actorID; someone
// already selected needs no version. Like Change, the new version names only active people who hold the role: anyone else
// leaves the list, so a later grant cannot quietly make them active again. It runs in the transaction that gives userID the
// role. The caller has checked that actorID may manage the mandate.
func Select(ctx context.Context, q *db.Queries, actorID, brandID, userID int64, role string) error {
	if _, err := q.LockBrandForMandate(ctx, brandID); err != nil {
		return err
	}
	cur, err := InForce(ctx, q, brandID)
	if err != nil {
		return err
	}
	cands, err := q.ListMandateCandidates(ctx, brandID)
	if err != nil {
		return err
	}
	next := Change{ApprovalAndQCRequired: cur.ApprovalAndQCRequired, ApprovalPolicy: cur.ApprovalPolicy, SegregationOfDuties: cur.SegregationOfDuties,
		AutoPublication: cur.AutoPublication, GenerationLimit: cur.GenerationLimit, BrandApproverIDs: stillHolding(cands, "brand_approver", cur.BrandApprovers), PublisherIDs: stillHolding(cands, "publisher", cur.Publishers)}
	selected := &next.PublisherIDs
	if role == "brand_approver" {
		selected = &next.BrandApproverIDs
	}
	if slices.Contains(*selected, userID) {
		return nil
	}
	*selected = append(*selected, userID)
	_, err = insert(ctx, q, actorID, brandID, cur, next)
	return err
}

// stillHolding returns the IDs of the people in ps who are candidates holding role.
func stillHolding(cands []db.ListMandateCandidatesRow, role string, ps []Person) []int64 {
	return slices.DeleteFunc(idsOf(ps), func(id int64) bool {
		return !slices.ContainsFunc(cands, func(c db.ListMandateCandidatesRow) bool { return c.ID == id && c.Role == role })
	})
}

// idsOf returns the people's IDs in ascending order.
func idsOf(ps []Person) []int64 {
	out := make([]int64, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	slices.Sort(out)
	return out
}

// changedFields names the settings that differ between two versions, in a fixed order.
func changedFields(a, b Version) []string {
	var out []string
	for _, f := range []struct {
		name string
		same bool
	}{
		{"approvalAndQcRequired", a.ApprovalAndQCRequired == b.ApprovalAndQCRequired},
		{"approvalPolicy", a.ApprovalPolicy == b.ApprovalPolicy},
		{"segregationOfDuties", a.SegregationOfDuties == b.SegregationOfDuties},
		{"autoPublication", a.AutoPublication == b.AutoPublication},
		{"stillsMin", a.GenerationLimit.StillsMin == b.GenerationLimit.StillsMin},
		{"stillsMax", a.GenerationLimit.StillsMax == b.GenerationLimit.StillsMax},
		{"talkingTakes", a.GenerationLimit.TalkingTakes == b.GenerationLimit.TalkingTakes},
		{"actionCorrectionRounds", a.GenerationLimit.ActionCorrectionRounds == b.GenerationLimit.ActionCorrectionRounds},
		{"brandApprovers", slices.Equal(idsOf(a.BrandApprovers), idsOf(b.BrandApprovers))},
		{"publishers", slices.Equal(idsOf(a.Publishers), idsOf(b.Publishers))},
	} {
		if !f.same {
			out = append(out, f.name)
		}
	}
	return out
}
