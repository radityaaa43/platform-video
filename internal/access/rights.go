package access

import "slices"

// RightsAction is something an actor asks to do with a Brand's Approved Claims or Usage Grants.
type RightsAction int

const (
	ReadClaims        RightsAction = iota // see Approved Claims
	ManageClaims                          // create, version and revoke Approved Claims
	ReadUsageGrants                       // see Usage Grants
	ManageUsageGrants                     // record and revoke Usage Grants
)

// AuthorizeRights checks action on a Brand where actor holds the roles in held. Claims and Usage Grants are Brand
// material, so a role-less actor, an Agency Admin included, gets ErrNotVisible: an Agency Admin first takes a Brand
// Assignment (self-assignment is audited). Every assigned role reads. An Account Manager assigned on the Brand
// changes Claims; an Account Manager or an assigned Agency Admin records and revokes Usage Grants.
func AuthorizeRights(actor Actor, held []string, action RightsAction) error {
	if len(held) == 0 {
		return ErrNotVisible
	}
	switch action {
	case ReadClaims, ReadUsageGrants:
		return nil
	case ManageClaims:
		if slices.Contains(held, "account_manager") {
			return nil
		}
	case ManageUsageGrants:
		if slices.Contains(held, "account_manager") || actor.AgencyRole == "agency_admin" {
			return nil
		}
	}
	return ErrForbidden
}
