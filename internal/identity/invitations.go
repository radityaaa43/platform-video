package identity

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	auditlog "github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
)

// BrandInvitation is an Invitation as a Brand's member list shows it. Link is set only by
// CreateInvitation: the raw token is never stored, so it cannot be shown again.
type BrandInvitation struct {
	ID        int64
	Email     string
	Role      string
	Status    string // pending, accepted, expired or revoked
	ExpiresAt time.Time
	Link      string
}

// BrandMember is one person assigned to a Brand with every role they hold there.
type BrandMember struct {
	UserID int64
	Email  string
	Roles  []string
}

// BrandMembers is what an inviter sees of a Brand: its people, its Invitations and what they may grant.
type BrandMembers struct {
	Brand          db.GetBrandAccessRow
	InvitableRoles []string
	Members        []BrandMember
	Invitations    []BrandInvitation
}

// CreateInvitation invites email to the Brand with one role and returns the Invitation with its one-time link. With
// selectInMandate, accepting it also selects the person in the Brand Mandate.
func (s *Service) CreateInvitation(ctx context.Context, actor access.Actor, brandID int64, email, role string, selectInMandate bool) (BrandInvitation, error) {
	email = normalizeEmail(email)
	if !validEmail(email) || !slices.Contains(access.BrandRoles, role) || selectInMandate && !slices.Contains(access.MandateRoles, role) {
		return BrandInvitation{}, ErrInvalidInput
	}
	raw, hash := newSecret()
	out := BrandInvitation{Email: email, Role: role, Status: "pending", ExpiresAt: s.now().Add(InvitationTTL)}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		brand, err := brandAccess(ctx, q, actor, brandID)
		if err != nil {
			return err
		}
		if err := access.AuthorizeInvitation(actor, brand.HeldRoles, role); err != nil {
			return err
		}
		if selectInMandate && access.AuthorizeBrand(brand.HeldRoles, access.ManageMandate) != nil {
			return access.ErrForbidden
		}
		if out.ID, err = q.CreateInvitation(ctx, db.CreateInvitationParams{
			Email:           email,
			AgencyRole:      text(access.AgencyRoleFor(role)),
			TokenHash:       hash,
			InvitedBy:       pgtype.Int8{Int64: actor.UserID, Valid: true},
			ExpiresAt:       ts(out.ExpiresAt),
			BrandID:         pgtype.Int8{Int64: brandID, Valid: true},
			Role:            text(role),
			SelectInMandate: selectInMandate,
		}); err != nil {
			return err
		}
		return auditlog.Record(ctx, q, auditlog.Event{Actor: actor.UserID, Action: "invitation.created", Brand: brandID, SubjectType: "invitation", SubjectID: out.ID,
			Metadata: map[string]string{"email": email, "role": role}})
	})
	if err != nil {
		return BrandInvitation{}, err
	}
	out.Link = strings.TrimRight(s.PublicURL, "/") + "/invitation#" + raw
	return out, nil
}

// RevokeInvitation ends a pending Invitation, so its link stops working.
func (s *Service) RevokeInvitation(ctx context.Context, actor access.Actor, brandID, invitationID int64) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		brand, err := brandAccess(ctx, q, actor, brandID)
		if err != nil {
			return err
		}
		if err := access.AuthorizeMembers(actor, brand.HeldRoles); err != nil {
			return err
		}
		inv, err := q.LockBrandInvitation(ctx, db.LockBrandInvitationParams{ID: invitationID, BrandID: pgtype.Int8{Int64: brandID, Valid: true}})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotVisible
		}
		if err != nil {
			return err
		}
		if err := access.AuthorizeInvitation(actor, brand.HeldRoles, inv.Role.String); err != nil {
			return err
		}
		if err := s.pending(inv); err != nil {
			return err
		}
		if n, err := q.RevokeInvitation(ctx, db.RevokeInvitationParams{ID: inv.ID, RevokedAt: ts(s.now())}); err != nil || n != 1 {
			return cmp.Or(err, ErrInvitationUsed)
		}
		return auditlog.Record(ctx, q, auditlog.Event{Actor: actor.UserID, Action: "invitation.revoked", Brand: brandID, SubjectType: "invitation", SubjectID: inv.ID,
			Metadata: map[string]string{"email": inv.Email, "role": inv.Role.String}})
	})
}

// ListBrandMembers returns the Brand's people and Invitations to someone who may invite to it.
func (s *Service) ListBrandMembers(ctx context.Context, actor access.Actor, brandID int64) (BrandMembers, error) {
	q := db.New(s.Pool)
	brand, err := brandAccess(ctx, q, actor, brandID)
	if err != nil {
		return BrandMembers{}, err
	}
	if err := access.AuthorizeMembers(actor, brand.HeldRoles); err != nil {
		return BrandMembers{}, err
	}
	out := BrandMembers{Brand: brand, InvitableRoles: access.InvitableRoles(actor, brand.HeldRoles), Members: []BrandMember{}, Invitations: []BrandInvitation{}}
	people, err := q.ListBrandMembers(ctx, brandID)
	if err != nil {
		return BrandMembers{}, err
	}
	for _, p := range people {
		out.Members = append(out.Members, BrandMember{UserID: p.ID, Email: p.Email, Roles: p.Roles})
	}
	invitations, err := q.ListBrandInvitations(ctx, pgtype.Int8{Int64: brandID, Valid: true})
	if err != nil {
		return BrandMembers{}, err
	}
	for _, i := range invitations {
		out.Invitations = append(out.Invitations, BrandInvitation{ID: i.ID, Email: i.Email, Role: i.Role.String, ExpiresAt: i.ExpiresAt.Time, Status: s.status(i.AcceptedAt, i.RevokedAt, i.ExpiresAt)})
	}
	return out, nil
}

// brandAccess loads the Brand with the actor's roles on it. A missing Brand is not visible to anyone, Agency Admin included.
func brandAccess(ctx context.Context, q *db.Queries, actor access.Actor, brandID int64) (db.GetBrandAccessRow, error) {
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.GetBrandAccessRow{}, access.ErrNotVisible
	}
	return brand, err
}

func (s *Service) status(accepted, revoked, expires pgtype.Timestamptz) string {
	switch {
	case accepted.Valid:
		return "accepted"
	case revoked.Valid:
		return "revoked"
	case !s.now().Before(expires.Time):
		return "expired"
	}
	return "pending"
}
