package catalog

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/db"
)

// Owner is who owns a Character or a Voice: one Brand, or the Agency. A Brand reaches an Agency-owned asset only
// through a Usage Grant, which no query here resolves yet, so the Brand's library never lists one.
type Owner struct {
	BrandID int64
	Agency  bool
}

// AgencyOwner owns the Characters and Voices that belong to no Brand.
var AgencyOwner = Owner{Agency: true}

// column is the brand_id an owner's rows carry: NULL for the Agency.
func (o Owner) column() pgtype.Int8 { return pgtype.Int8{Int64: o.BrandID, Valid: !o.Agency} }

// auditBrand is the Brand an audit entry and a stored object belong to; 0 means none (the Agency).
func (o Owner) auditBrand() int64 {
	if o.Agency {
		return 0
	}
	return o.BrandID
}

// ownerAccess is what authorizeOwner learned: the Brand (zero for the Agency) and whether the actor may change the library.
type ownerAccess struct {
	Brand     db.GetBrandAccessRow
	CanManage bool
}

// authorizeOwner asks the Access module for action on the owner's library. A Brand's library follows the Brand
// Assignment rules; the Agency's is for Agency Admins and Account Managers.
func authorizeOwner(ctx context.Context, q *db.Queries, actor access.Actor, o Owner, action access.BrandAction) (ownerAccess, error) {
	if o.Agency {
		return ownerAccess{CanManage: true}, access.Authorize(actor, access.ManageAgencyLibrary)
	}
	brand, err := authorize(ctx, q, actor, o.BrandID, action)
	return ownerAccess{Brand: brand, CanManage: access.AuthorizeBrand(brand.HeldRoles, access.ManageCatalog) == nil}, err
}
