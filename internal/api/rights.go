package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/rights"
)

type scopeJSON struct {
	Kind       string  `json:"kind"`
	ProductIDs []int64 `json:"productIds"`
	SkuIDs     []int64 `json:"skuIds"`
}

type claimVersionJSON struct {
	Version    int32     `json:"version"`
	Text       string    `json:"text"`
	Sources    []string  `json:"sources"`
	Scope      scopeJSON `json:"scope"`
	ValidFrom  time.Time `json:"validFrom"`
	ValidUntil time.Time `json:"validUntil"`
	CreatedAt  time.Time `json:"createdAt"`
}

type claimJSON struct {
	ID        int64              `json:"id"`
	Status    string             `json:"status"`
	RevokedAt *time.Time         `json:"revokedAt"`
	Versions  []claimVersionJSON `json:"versions"`
}

// claimBody is a new Claim or a new version of one.
type claimBody struct {
	Text       string    `json:"text"`
	Sources    []string  `json:"sources"`
	Scope      scopeJSON `json:"scope"`
	ValidFrom  time.Time `json:"validFrom"`
	ValidUntil time.Time `json:"validUntil"`
}

func (b claimBody) input() rights.ClaimInput {
	return rights.ClaimInput{
		Text: b.Text, Sources: b.Sources, ValidFrom: b.ValidFrom, ValidUntil: b.ValidUntil,
		Scope: rights.Scope{Kind: b.Scope.Kind, ProductIDs: b.Scope.ProductIDs, SKUIDs: b.Scope.SkuIDs},
	}
}

// nonNil makes an absent ID list an empty JSON array, as the contract promises.
func nonNil(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

func toClaimJSON(c rights.Claim) claimJSON {
	out := claimJSON{ID: c.ID, Status: c.Status, RevokedAt: c.RevokedAt, Versions: make([]claimVersionJSON, len(c.Versions))}
	for i, v := range c.Versions {
		out.Versions[i] = claimVersionJSON{
			Version: v.Version, Text: v.Text, Sources: v.Sources, ValidFrom: v.ValidFrom, ValidUntil: v.ValidUntil, CreatedAt: v.CreatedAt,
			Scope: scopeJSON{Kind: v.Scope.Kind, ProductIDs: nonNil(v.Scope.ProductIDs), SkuIDs: nonNil(v.Scope.SKUIDs)},
		}
	}
	return out
}

func (s *server) listClaims(w http.ResponseWriter, r *http.Request) {
	c, err := s.rights.ListClaims(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	claims := make([]claimJSON, len(c.Claims))
	for i, cl := range c.Claims {
		claims[i] = toClaimJSON(cl)
	}
	writeJSON(w, http.StatusOK, map[string]any{"brand": brandJSON{ID: c.Brand.ID, ClientID: c.Brand.ClientID, Name: c.Brand.Name}, "canManage": c.CanManage, "claims": claims})
}

func (s *server) getClaim(w http.ResponseWriter, r *http.Request) {
	c, err := s.rights.GetClaim(r.Context(), actor(r), brandID(r), pathID(r, "claimID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toClaimJSON(c))
}

func (s *server) createClaim(w http.ResponseWriter, r *http.Request) {
	var in claimBody
	if !decode(w, r, &in) {
		return
	}
	c, err := s.rights.CreateClaim(r.Context(), actor(r), brandID(r), in.input())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toClaimJSON(c))
}

func (s *server) addClaimVersion(w http.ResponseWriter, r *http.Request) {
	var in claimBody
	if !decode(w, r, &in) {
		return
	}
	c, err := s.rights.AddClaimVersion(r.Context(), actor(r), brandID(r), pathID(r, "claimID"), in.input())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toClaimJSON(c))
}

func (s *server) revokeClaim(w http.ResponseWriter, r *http.Request) {
	c, err := s.rights.RevokeClaim(r.Context(), actor(r), brandID(r), pathID(r, "claimID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.sweepLive(r)
	writeJSON(w, http.StatusOK, toClaimJSON(c))
}

// claimValidity answers for the SKU in ?skuId at the time in ?at (default: now).
func (s *server) claimValidity(w http.ResponseWriter, r *http.Request) {
	skuID, err := strconv.ParseInt(r.URL.Query().Get("skuId"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input")
		return
	}
	var at time.Time // zero means now
	if raw := r.URL.Query().Get("at"); raw != "" {
		if at, err = time.Parse(time.RFC3339, raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input")
			return
		}
	}
	v, err := s.rights.ClaimValidity(r.Context(), actor(r), brandID(r), pathID(r, "claimID"), skuID, at.UTC())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"valid": v.Valid}
	if v.Reason != "" {
		out["reason"] = v.Reason
	}
	writeJSON(w, http.StatusOK, out)
}

type grantJSON struct {
	ID         int64      `json:"id"`
	AssetKind  string     `json:"assetKind"`
	AssetID    int64      `json:"assetId"`
	AssetName  *string    `json:"assetName"`
	Scope      string     `json:"scope"`
	ValidFrom  time.Time  `json:"validFrom"`
	ValidUntil time.Time  `json:"validUntil"`
	CreatedAt  time.Time  `json:"createdAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
	Status     string     `json:"status"`
}

func toGrantJSON(g rights.Grant) grantJSON {
	var name *string
	if g.AssetName != "" {
		name = &g.AssetName
	}
	return grantJSON{ID: g.ID, AssetKind: g.AssetKind, AssetID: g.AssetID, AssetName: name, Scope: g.Scope, ValidFrom: g.ValidFrom, ValidUntil: g.ValidUntil, CreatedAt: g.CreatedAt, RevokedAt: g.RevokedAt, Status: g.Status}
}

type grantableJSON struct {
	AssetKind  string `json:"assetKind"`
	AssetID    int64  `json:"assetId"`
	Name       string `json:"name"`
	PreviewURL string `json:"previewUrl,omitempty"`
}

func toGrantableJSON(a db.ListGrantableAssetsRow) grantableJSON {
	out := grantableJSON{AssetKind: a.AssetKind, AssetID: a.ID, Name: a.Name}
	switch {
	case a.Version == 0: // no portrait or audio yet
	case a.AssetKind == "character":
		out.PreviewURL = fmt.Sprintf("/api/v1/agency/characters/%d/versions/%d/images/%d/preview", a.ID, a.Version, a.ImageID)
	default:
		out.PreviewURL = fmt.Sprintf("/api/v1/agency/voices/%d/versions/%d/audio", a.ID, a.Version)
	}
	return out
}

func (s *server) listGrants(w http.ResponseWriter, r *http.Request) {
	g, err := s.rights.ListGrants(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	grants := make([]grantJSON, len(g.Grants))
	for i, x := range g.Grants {
		grants[i] = toGrantJSON(x)
	}
	grantable := make([]grantableJSON, len(g.Grantable))
	for i, a := range g.Grantable {
		grantable[i] = toGrantableJSON(a)
	}
	writeJSON(w, http.StatusOK, map[string]any{"brand": brandJSON{ID: g.Brand.ID, ClientID: g.Brand.ClientID, Name: g.Brand.Name}, "canManage": g.CanManage, "grants": grants, "grantable": grantable})
}

func (s *server) getGrant(w http.ResponseWriter, r *http.Request) {
	g, err := s.rights.GetGrant(r.Context(), actor(r), brandID(r), pathID(r, "grantID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toGrantJSON(g))
}

func (s *server) createGrant(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AssetKind  string    `json:"assetKind"`
		AssetID    int64     `json:"assetId"`
		Scope      string    `json:"scope"`
		ValidFrom  time.Time `json:"validFrom"`
		ValidUntil time.Time `json:"validUntil"`
	}
	if !decode(w, r, &in) {
		return
	}
	g, err := s.rights.CreateGrant(r.Context(), actor(r), brandID(r), rights.GrantInput{AssetKind: in.AssetKind, AssetID: in.AssetID, Scope: in.Scope, ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toGrantJSON(g))
}

func (s *server) revokeGrant(w http.ResponseWriter, r *http.Request) {
	g, err := s.rights.RevokeGrant(r.Context(), actor(r), brandID(r), pathID(r, "grantID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.sweepLive(r)
	writeJSON(w, http.StatusOK, toGrantJSON(g))
}
