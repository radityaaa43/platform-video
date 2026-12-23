package identity

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	auditlog "github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/mandate"
)

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrAlreadyAssigned   = errors.New("user already holds this role on the Brand")
	ErrCannotDisableSelf = errors.New("an Agency Admin cannot disable themself")
)

// GrantAssignment gives the existing account email one more role on the Brand, under the same authority rules as
// an Invitation. Only an Agency Admin may name their own email: that self-assignment is audited as such. With
// selectInMandate the person is also selected in the Brand Mandate, as a new version in the same transaction.
func (s *Service) GrantAssignment(ctx context.Context, actor access.Actor, brandID int64, email, role string, selectInMandate bool) error {
	email = normalizeEmail(email)
	if !validEmail(email) || !slices.Contains(access.BrandRoles, role) || selectInMandate && !slices.Contains(access.MandateRoles, role) {
		return ErrInvalidInput
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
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
		target, err := q.GetUserByEmail(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUserNotFound
		}
		if err != nil {
			return err
		}
		if err := access.AuthorizeGrant(actor, brand.HeldRoles, role, target.ID); err != nil {
			return err
		}
		if !access.CanHoldAssignment(target.AgencyRole.String, role) {
			return ErrAssignmentNotAllowed
		}
		if agencyRole := access.AgencyRoleFor(role); agencyRole != "" {
			if err := grantAgencyRole(ctx, q, actor.UserID, brandID, target.ID, agencyRole); err != nil {
				return err
			}
		}
		if n, err := q.GrantBrandAssignment(ctx, db.GrantBrandAssignmentParams{UserID: target.ID, BrandID: brandID, Role: role}); err != nil || n != 1 {
			if err == nil {
				err = ErrAlreadyAssigned
			}
			return err
		}
		action := "brand_assignment.granted"
		if target.ID == actor.UserID {
			action = "brand_assignment.self_assigned"
		}
		if err := auditlog.Record(ctx, q, auditlog.Event{Actor: actor.UserID, Action: action, Brand: brandID, SubjectType: "brand", SubjectID: brandID,
			Metadata: map[string]string{"userId": strconv.FormatInt(target.ID, 10), "role": role}}); err != nil || !selectInMandate {
			return err
		}
		return mandate.Select(ctx, q, actor.UserID, brandID, target.ID, role)
	})
}

// RevokeAssignment takes one role on the Brand away from userID, under the same authority rules as an Invitation.
// Authorization reads assignments on every request, so the user's next request on the Brand is refused.
func (s *Service) RevokeAssignment(ctx context.Context, actor access.Actor, brandID, userID int64, role string) error {
	if !slices.Contains(access.BrandRoles, role) {
		return ErrInvalidInput
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		brand, err := brandAccess(ctx, q, actor, brandID)
		if err != nil {
			return err
		}
		if err := access.AuthorizeInvitation(actor, brand.HeldRoles, role); err != nil {
			return err
		}
		if n, err := q.RevokeBrandAssignment(ctx, db.RevokeBrandAssignmentParams{UserID: userID, BrandID: brandID, Role: role}); err != nil || n != 1 {
			if err == nil {
				err = access.ErrNotVisible
			}
			return err
		}
		return auditlog.Record(ctx, q, auditlog.Event{Actor: actor.UserID, Action: "brand_assignment.revoked", Brand: brandID, SubjectType: "brand", SubjectID: brandID,
			Metadata: map[string]string{"userId": strconv.FormatInt(userID, 10), "role": role}})
	})
}

// ListUsers returns every account, for the Agency Admin's administration view.
// shortcut: unpaged, fine for an Agency-sized team; page it when accounts reach the thousands.
func (s *Service) ListUsers(ctx context.Context, actor access.Actor) ([]db.ListUsersRow, error) {
	if err := access.Authorize(actor, access.ManageUsers); err != nil {
		return nil, err
	}
	return db.New(s.Pool).ListUsers(ctx)
}

// ListUserBrandRoles returns every Brand Assignment with its Brand's name, for the same view.
func (s *Service) ListUserBrandRoles(ctx context.Context, actor access.Actor) ([]db.ListUserBrandRolesRow, error) {
	if err := access.Authorize(actor, access.ManageUsers); err != nil {
		return nil, err
	}
	return db.New(s.Pool).ListUserBrandRoles(ctx)
}

// DisableUser disables the account and deletes all its sessions in one transaction, so its next request is 401.
func (s *Service) DisableUser(ctx context.Context, actor access.Actor, userID int64) error {
	if err := access.Authorize(actor, access.ManageUsers); err != nil {
		return err
	}
	if userID == actor.UserID {
		return ErrCannotDisableSelf
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		u, err := q.LockUser(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUserNotFound
		}
		if err != nil {
			return err
		}
		if u.DisabledAt.Valid { // already disabled: no sessions can exist, and it is audited once
			return nil
		}
		if err := q.DisableUser(ctx, db.DisableUserParams{ID: userID, DisabledAt: ts(s.now())}); err != nil {
			return err
		}
		if err := q.DeleteUserSessions(ctx, userID); err != nil {
			return err
		}
		return auditlog.Record(ctx, q, auditlog.Event{Actor: actor.UserID, Action: "user.disabled", SubjectType: "user", SubjectID: userID})
	})
}

// grantAgencyRole gives userID the Agency-level role unless they already have one, and audits it when it changed.
func grantAgencyRole(ctx context.Context, q *db.Queries, actorID, brandID, userID int64, agencyRole string) error {
	n, err := q.GrantAgencyRoleIfNone(ctx, db.GrantAgencyRoleIfNoneParams{ID: userID, AgencyRole: text(agencyRole)})
	if err != nil || n != 1 {
		return err
	}
	return auditlog.Record(ctx, q, auditlog.Event{Actor: actorID, Action: "user.agency_role_granted", Brand: brandID, SubjectType: "user", SubjectID: userID,
		Metadata: map[string]string{"agencyRole": agencyRole}})
}
