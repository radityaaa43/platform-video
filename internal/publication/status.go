package publication

import (
	"context"
	"slices"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// Where a Publication Package stands, from its newest version's draft to its Post. Every response that shows a package or a
// Variant's packages carries one of these.
const (
	StatusDraft             = "draft"
	StatusWaiting           = "waiting_for_approval"
	StatusRevisionRequested = "revision_requested"
	StatusApproved          = "approved" // or submitted under a mandate that waives Approval
	StatusScheduled         = "scheduled"
	StatusUploadReady       = "upload_ready" // a manual account's package waits for a Publisher to upload it
	StatusSending           = "sending"
	StatusUncertain         = "uncertain" // the channel may have accepted the send
	StatusFailed            = "failed"
	StatusOnHold            = "on_hold"
	StatusLive              = "live"
	StatusCancelled         = "cancelled" // of an Intent only: its package is approved again
)

// statusOf is the status of a package version from its approval state ("" for a draft) and its Publication Intent ("" without
// one). A Revision Request outranks the intent, a live Post included: the version no longer counts as a Deliverable.
func statusOf(approval, intent string) string {
	switch approval {
	case "":
		return StatusDraft
	case "pending":
		return StatusWaiting
	case "revision_requested":
		return StatusRevisionRequested
	}
	switch intent {
	case "scheduled":
		return StatusScheduled
	case "upload_ready":
		return StatusUploadReady
	case "sent":
		return StatusSending
	case "uncertain":
		return StatusUncertain
	case "failed":
		return StatusFailed
	case "held":
		return StatusOnHold
	case "published":
		return StatusLive
	}
	return StatusApproved
}

// PublicationStatus is where the package stands.
func (p Package) PublicationStatus() string {
	if p.Approval == nil {
		return StatusDraft
	}
	return statusOf(p.Approval.State, p.IntentStatus)
}

// PublicationStatus is the state of this schedule, in the words its package uses.
func (i Intent) PublicationStatus() string {
	if i.Status == "cancelled" {
		return StatusCancelled
	}
	return statusOf("approved", i.Status)
}

// furthest orders the statuses of a Variant's packages: the Variant takes the first one any of them has.
var furthest = []string{StatusLive, StatusSending, StatusUncertain, StatusUploadReady, StatusScheduled, StatusOnHold, StatusFailed, StatusApproved, StatusRevisionRequested, StatusWaiting}

// VariantStatuses is the status of each Variant of the given Ads that has a submitted package: that of its furthest one. A
// Variant is past approval here exactly when deliverable_variants counts it, so the status agrees with the Deliverable count.
// A role that may not see packages (Client Viewer) learns that a Variant is approved, scheduled or live, not what holds up its
// Post.
func VariantStatuses(ctx context.Context, q *db.Queries, brand db.GetBrandAccessRow, adIDs []int64) (map[int64]string, error) {
	rows, err := q.ListVariantPackageStatuses(ctx, db.ListVariantPackageStatusesParams{BrandID: brand.ID, AdIds: adIDs})
	if err != nil {
		return nil, err
	}
	seesPackages := access.AuthorizeBrand(brand.HeldRoles, access.ReadPublication) == nil
	out := map[int64]string{}
	for _, r := range rows {
		status := statusOf(r.Approval, r.IntentStatus)
		if !r.Current {
			switch status {
			case StatusWaiting, StatusRevisionRequested:
				continue // a newer version was submitted in its place
			case StatusOnHold, StatusFailed:
				status = StatusApproved
			}
		}
		if !seesPackages {
			switch status {
			case StatusOnHold, StatusFailed:
				status = StatusApproved
			case StatusUploadReady, StatusSending, StatusUncertain:
				status = StatusScheduled
			}
		}
		if have, ok := out[r.VariantID]; !ok || slices.Index(furthest, status) < slices.Index(furthest, have) {
			out[r.VariantID] = status
		}
	}
	return out, nil
}
