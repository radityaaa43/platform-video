// Package access is the one policy that decides what an actor may do (ADR 0008).
// Role-to-action rules live here and nowhere else; callers never compare roles themselves.
package access

import "errors"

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
	CreateBrand
)

// Authorize returns nil when actor may perform action, else ErrForbidden.
func Authorize(actor Actor, action Action) error {
	switch action {
	case ListClients, CreateClient, RenameClient, CreateBrand:
		if actor.AgencyRole == "agency_admin" || actor.AgencyRole == "account_manager" {
			return nil
		}
	}
	return ErrForbidden
}

// SeesEveryBrand reports whether the actor may list all Brands for administration. Production
// material is never covered: it needs a Brand Assignment even for an Agency Admin.
func SeesEveryBrand(actor Actor) bool { return actor.AgencyRole == "agency_admin" }

// AssignmentOnBrandCreate returns the Brand Assignment role the creator of a Brand receives, if any.
func AssignmentOnBrandCreate(actor Actor) (role string, ok bool) {
	if actor.AgencyRole == "account_manager" {
		return "account_manager", true
	}
	return "", false
}
