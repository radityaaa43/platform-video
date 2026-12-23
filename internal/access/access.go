// Package access is the one policy that decides what an actor may do (ADR 0008).
// Role-to-action rules live here and nowhere else; callers never compare roles themselves.
package access

import (
	"errors"
	"slices"
)

// ErrForbidden means the actor is signed in but their role does not permit the action (HTTP 403).
var ErrForbidden = errors.New("role does not permit this action")

// Actor is the signed-in user as the policy sees them.
type Actor struct {
	UserID     int64
	AgencyRole string // "", "agency_admin" or "account_manager"
}

// Action is something an actor asks to do. These are Agency-level actions on the Client and Brand structure.
type Action int

const (
	ListClients Action = iota
	CreateClient
	RenameClient
	SetRetentionPolicy // a Client's contract end date and retention months
	CreateBrand
	ManageUsers    // list accounts and disable them
	ViewAudit      // browse the audit trail
	ViewPurgeReady // the "Siap dihapus permanen" list
	// ManageAgencyLibrary covers the Characters and Voices the Agency owns, which no Brand owns.
	ManageAgencyLibrary
)

// Authorize returns nil when actor may perform action, else ErrForbidden.
func Authorize(actor Actor, action Action) error {
	switch action {
	case ListClients, CreateClient, RenameClient, CreateBrand, ManageAgencyLibrary:
		if actor.AgencyRole == "agency_admin" || actor.AgencyRole == "account_manager" {
			return nil
		}
	case ManageUsers, ViewAudit, SetRetentionPolicy, ViewPurgeReady:
		if actor.AgencyRole == "agency_admin" {
			return nil
		}
	}
	return ErrForbidden
}

// SeesEveryBrand reports whether the actor may list all Brands for administration. Production
// material is never covered: it needs a Brand Assignment even for an Agency Admin.
func SeesEveryBrand(actor Actor) bool { return actor.AgencyRole == "agency_admin" }

// SeesCostTotals reports whether the actor may see cost totals (Agency Overhead, Client, Brand, Campaign, Ad and Variant): only an
// Agency Admin, whatever roles they or anyone else hold on the Brand (ADR 0013). It opens no production material: a Campaign's
// or Variant's total is part of that Campaign's responses, which still need a Brand Assignment.
func SeesCostTotals(actor Actor) bool { return actor.AgencyRole == "agency_admin" }

// AssignmentOnBrandCreate returns the Brand Assignment role the creator of a Brand receives, if any.
func AssignmentOnBrandCreate(actor Actor) (role string, ok bool) {
	if actor.AgencyRole == "account_manager" {
		return "account_manager", true
	}
	return "", false
}

// ErrNotVisible means the Brand is not one the actor may know about: it does not exist or the actor
// has no part in it. Callers answer it exactly like a missing resource (HTTP 404).
var ErrNotVisible = errors.New("not found")

// BrandRoles are the roles of a Brand Assignment. A user may hold several on one Brand.
var BrandRoles = []string{"account_manager", "editor", "qc_reviewer", "publisher", "brand_approver", "client_viewer"}

// MandateRoles are the Brand roles that act only when the Brand Mandate also selects the person.
var MandateRoles = []string{"brand_approver", "publisher"}

// InvitableRoles returns the Brand roles actor may invite, and revoke Invitations for, on a Brand where they
// hold the roles in held. An Agency Admin administers every Brand and is the only one who may grant
// account_manager, which also grants the Agency-level Account Manager role.
func InvitableRoles(actor Actor, held []string) []string {
	switch {
	case actor.AgencyRole == "agency_admin":
		return slices.Clone(BrandRoles)
	case actor.AgencyRole == "account_manager" && slices.Contains(held, "account_manager"):
		return slices.DeleteFunc(slices.Clone(BrandRoles), func(r string) bool { return r == "account_manager" })
	}
	return nil
}

// AuthorizeMembers checks who may see a Brand's people and Invitations: whoever may invite someone.
func AuthorizeMembers(actor Actor, held []string) error {
	return AuthorizeInvitation(actor, held, "")
}

// AuthorizeGrant checks who may give the existing account targetID a role on a Brand: the Invitation rules, and
// only an Agency Admin may name themself (self-assignment, ADR 0008). Otherwise an Account Manager could hand
// themself QC Reviewer or Brand Approver, which an Invitation to an existing account never allowed.
func AuthorizeGrant(actor Actor, held []string, role string, targetID int64) error {
	if err := AuthorizeInvitation(actor, held, role); err != nil {
		return err
	}
	if targetID == actor.UserID && actor.AgencyRole != "agency_admin" {
		return ErrForbidden
	}
	return nil
}

// AuthorizeInvitation checks who may invite someone to role on a Brand, or revoke such an Invitation. Revoking a
// Brand Assignment follows the same rules, so no path raises access further.
// An empty role asks only whether the actor may invite at all. held lists the actor's roles on the Brand.
func AuthorizeInvitation(actor Actor, held []string, role string) error {
	invitable := InvitableRoles(actor, held)
	switch {
	case len(held) == 0 && actor.AgencyRole != "agency_admin":
		return ErrNotVisible
	case len(invitable) == 0, role != "" && !slices.Contains(invitable, role):
		return ErrForbidden
	}
	return nil
}

// BrandAction is something an actor asks to do with a Brand's production material (Products, SKUs, their reference files
// and Scenes now; Campaigns, Characters and the rest later).
type BrandAction int

const (
	ReadCatalog           BrandAction = iota // see Products, SKUs and Scenes; preview and download their files
	ManageCatalog                            // create Products, SKUs and Scenes; import reference files; add Scene versions
	ReadMandate                              // see the Brand Mandate and its history
	ManageMandate                            // change the Brand Mandate: Account Manager only (ADR 0011)
	ReadCampaigns                            // see Campaigns and their briefs; no cost is part of them
	ManageCampaigns                          // create and edit Campaigns: Account Manager only
	ReadStoryboards                          // see Ads, Variants, Shots and draft Storyboard Versions; no cost is part of them
	ManageStoryboards                        // create a storyboard, edit its Shots and lock it, and see the estimate of the paid generation that starts (ADR 0013): Editor and Account Manager
	ReadProduction                           // see the Render Jobs and Takes of a locked version and what each Render Job and AI draft cost, never a total (SeesCostTotals): Agency staff roles only
	ExtendGenerationLimit                    // give a stopped Shot more attempts: Editor only, no approval (ADR 0013)
	ReviewTakes                              // list the Takes waiting for QC and record Take QC: QC Reviewer only
	ReadVideo                                // see, play and download Video Versions before they are packaged, and play Takes: Agency staff roles only
	ReadPublication                          // see the Brand's accounts and Publication Packages: every role but Client Viewer
	ManageAccounts                           // record Brand accounts: Account Manager only
	ManagePackages                           // edit, submit and AI-draft the caption of a Publication Package: Editor and Account Manager
	DecidePackages                           // approve a submitted package or request its revision: Brand Approver (the mandate must authorize the person too)
	ConnectAccounts                          // connect, renew and revoke a Brand's Instagram account through OAuth: Account Manager and Publisher
	SchedulePublication                      // schedule a package, retry an uncertain publish and close a Takedown Task: Account Manager and Publisher (the mandate must select the Publisher too: AuthorizeScheduling)
	EnterMetrics                             // enter Metric Snapshots by hand on a Post: Account Manager and Publisher
	ReadProductionNotes                      // see internal production notes, such as a Character's physical description and gate evidence, and who on the staff did what: Agency staff roles only
	ManageBrandKit                           // add licensed music to the Brand Kit: Account Manager only
)

// AuthorizeBrand checks action on a Brand where the actor holds the roles in held. Production material needs a
// Brand Assignment, so a role-less actor, an Agency Admin included, gets ErrNotVisible. An assigned actor whose
// roles do not permit the action gets ErrForbidden.
func AuthorizeBrand(held []string, action BrandAction) error {
	if len(held) == 0 {
		return ErrNotVisible
	}
	switch action {
	case ReadCatalog, ReadMandate, ReadCampaigns, ReadStoryboards:
		return nil
	case ManageCatalog, ManageStoryboards, ManagePackages:
		if slices.Contains(held, "editor") || slices.Contains(held, "account_manager") {
			return nil
		}
	case ExtendGenerationLimit:
		if slices.Contains(held, "editor") {
			return nil
		}
	case ReadProduction, ReadVideo, ReadProductionNotes:
		if slices.ContainsFunc(held, func(r string) bool {
			return slices.Contains([]string{"account_manager", "editor", "qc_reviewer", "publisher"}, r)
		}) {
			return nil
		}
	case ReadPublication:
		if slices.ContainsFunc(held, func(r string) bool { return r != "client_viewer" }) {
			return nil
		}
	case ManageMandate, ManageCampaigns, ManageAccounts, ManageBrandKit:
		if slices.Contains(held, "account_manager") {
			return nil
		}
	case ConnectAccounts, SchedulePublication:
		if slices.Contains(held, "account_manager") || slices.Contains(held, "publisher") {
			return nil
		}
	case ReviewTakes:
		if slices.Contains(held, "qc_reviewer") {
			return nil
		}
	case DecidePackages:
		if slices.Contains(held, "brand_approver") {
			return nil
		}
	case EnterMetrics:
		if slices.Contains(held, "account_manager") || slices.Contains(held, "publisher") {
			return nil
		}
	}
	return ErrForbidden
}

// AuthorizeScheduling checks SchedulePublication for a person: an Account Manager passes by role, a Publisher only when the
// Brand Mandate in force selects them as Publisher (selected).
func AuthorizeScheduling(held []string, selected bool) error {
	if err := AuthorizeBrand(held, SchedulePublication); err != nil {
		return err
	}
	if !selected && !slices.Contains(held, "account_manager") {
		return ErrForbidden
	}
	return nil
}

// IsEditor reports whether a person with the roles in held is one of the Brand's Editors, who are told when their work comes back: a QC
// FAIL or a Revision Request. An Account Manager may do the same work but is not told.
func IsEditor(held []string) bool { return slices.Contains(held, "editor") }

// AuthorizeReport checks reading the Performance Report of a Brand where the actor holds the roles in held. A report holds only
// published Posts and their Metric Snapshots, never production material or cost, so the Agency Admin reads any Brand with no
// assignment; every other actor needs an assignment in any role, Client Viewer and Brand Approver included (ADR 0008). It is not a
// BrandAction because the Agency Admin passes without roles. The publication-read action stays closed to a Client Viewer.
func AuthorizeReport(actor Actor, held []string) error {
	if actor.AgencyRole == "agency_admin" || len(held) > 0 {
		return nil
	}
	return ErrNotVisible
}

// AuthorizePurge checks who may Purge a Brand's media: only an Agency Admin, with or without a Brand Assignment, as for the
// Performance Report. Anyone else who holds no role on the Brand may not know it exists (ErrNotVisible); one who does gets ErrForbidden.
func AuthorizePurge(actor Actor, held []string) error {
	switch {
	case actor.AgencyRole == "agency_admin":
		return nil
	case len(held) == 0:
		return ErrNotVisible
	}
	return ErrForbidden
}

// RolesFor returns the Brand roles AuthorizeBrand lets perform action, for queries that scope many Brands at once.
func RolesFor(action BrandAction) []string {
	return slices.DeleteFunc(slices.Clone(BrandRoles), func(r string) bool { return AuthorizeBrand([]string{r}, action) != nil })
}

// AgencyRoleFor returns the Agency-level role an Invitation for a Brand role also grants, or "" for none.
// An account_manager assignment is valid only for an Account Manager (ADR 0008).
func AgencyRoleFor(role string) string {
	if role == "account_manager" {
		return "account_manager"
	}
	return ""
}

// CanHoldAssignment reports whether a user with agencyRole may hold a Brand Assignment for role. A user with
// no Agency-level role gains the one the Invitation grants; an Agency Admin cannot also be an Account Manager.
func CanHoldAssignment(agencyRole, role string) bool {
	return AgencyRoleFor(role) == "" || agencyRole == "" || agencyRole == AgencyRoleFor(role)
}
