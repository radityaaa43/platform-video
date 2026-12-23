package api_test

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type scopeJSON struct {
	Kind       string  `json:"kind"`
	ProductIDs []int64 `json:"productIds"`
	SkuIDs     []int64 `json:"skuIds"`
}

type claimVersionJSON struct {
	Version    int       `json:"version"`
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

type claimsJSON struct {
	Brand     brandJSON   `json:"brand"`
	CanManage bool        `json:"canManage"`
	Claims    []claimJSON `json:"claims"`
}

// The test clock (newEnv) stands at 2026-12-14 09:00 UTC.
const (
	periodStart = "2026-12-01T00:00:00Z"
	periodEnd   = "2027-12-01T00:00:00Z"
)

func claimBody(text string, scope scopeJSON) map[string]any {
	return map[string]any{
		"text":       text,
		"sources":    []string{"Dokumen uji BPOM 2026"},
		"scope":      scope,
		"validFrom":  periodStart,
		"validUntil": periodEnd,
	}
}

var wholeBrand = scopeJSON{Kind: "brand", ProductIDs: []int64{}, SkuIDs: []int64{}}

func (b *browser) claims(brandID int64) (claimsJSON, int) {
	b.e.t.Helper()
	var c claimsJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/claims", brandID), nil, &c)
	return c, st
}

func (b *browser) readClaim(brandID, claimID int64) (claimJSON, int) {
	b.e.t.Helper()
	var c claimJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/claims/%d", brandID, claimID), nil, &c)
	return c, st
}

func (b *browser) createClaim(brandID int64, body any) (claimJSON, int) {
	b.e.t.Helper()
	var c claimJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/claims", brandID), body, &c)
	return c, st
}

func (b *browser) versionClaim(brandID, claimID int64, body any) (claimJSON, int) {
	b.e.t.Helper()
	var c claimJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/claims/%d/versions", brandID, claimID), body, &c)
	return c, st
}

func (b *browser) revokeClaim(brandID, claimID int64) (claimJSON, int) {
	b.e.t.Helper()
	var c claimJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/claims/%d/revoke", brandID, claimID), nil, &c)
	return c, st
}

func TestAccountManagerCreatesVersionsAndRevokesApprovedClaims(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	other := admin.createBrand(admin.createClient("Glow Lab").ID, "Glow Skin")
	manager := e.joined(admin, brand.ID, "am@mitra.test", "account_manager")
	productID, skuID := e.seedCatalog(brand.ID)
	foreignProduct, foreignSKU := e.seedCatalog(other.ID)

	created, st := manager.createClaim(brand.ID, claimBody("  Tanpa pemanis buatan  ", wholeBrand))
	if st != http.StatusCreated || created.Status != "active" || len(created.Versions) != 1 {
		t.Fatalf("create Claim: status %d, %+v", st, created)
	}
	v1 := created.Versions[0]
	if v1.Version != 1 || v1.Text != "Tanpa pemanis buatan" || v1.Scope.Kind != "brand" || len(v1.Sources) != 1 ||
		!v1.ValidFrom.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || !v1.ValidUntil.Equal(time.Date(2027, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("first version %+v", v1)
	}

	// A new version replaces what the Claim says; the old one stays readable.
	updated, st := manager.versionClaim(brand.ID, created.ID, claimBody("Tanpa pemanis buatan dan pengawet", scopeJSON{Kind: "skus", SkuIDs: []int64{skuID}}))
	if st != http.StatusCreated || len(updated.Versions) != 2 || updated.Versions[0].Version != 2 || updated.Versions[1].Version != 1 ||
		updated.Versions[0].Scope.Kind != "skus" || len(updated.Versions[0].Scope.SkuIDs) != 1 || updated.Versions[0].Scope.SkuIDs[0] != skuID ||
		updated.Versions[0].Scope.ProductIDs == nil || updated.Versions[1].Text != "Tanpa pemanis buatan" {
		t.Fatalf("new version: status %d, %+v", st, updated)
	}
	if _, st := manager.versionClaim(brand.ID, created.ID, claimBody("Untuk produk", scopeJSON{Kind: "products", ProductIDs: []int64{productID, productID}})); st != http.StatusCreated {
		t.Fatalf("version scoped to a Product (repeated ID): status %d", st)
	}

	list, st := manager.claims(brand.ID)
	if st != http.StatusOK || !list.CanManage || list.Brand.ID != brand.ID || len(list.Claims) != 1 || list.Claims[0].ID != created.ID || len(list.Claims[0].Versions) != 3 {
		t.Fatalf("list Claims: status %d, %+v", st, list)
	}
	if got, st := manager.readClaim(brand.ID, created.ID); st != http.StatusOK || len(got.Versions) != 3 || got.Versions[0].Scope.Kind != "products" {
		t.Fatalf("read Claim: status %d, %+v", st, got)
	}

	// Input the server refuses changes nothing.
	good := claimBody("Teks", wholeBrand)
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for key, val := range good {
			m[key] = val
		}
		m[k] = v
		return m
	}
	for name, body := range map[string]map[string]any{
		"blank text":          with("text", "   "),
		"long text":           with("text", strings.Repeat("x", 501)),
		"no sources":          with("sources", []string{}),
		"blank source":        with("sources", []string{" "}),
		"long source":         with("sources", []string{strings.Repeat("x", 301)}),
		"too many sources":    with("sources", []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}),
		"period backwards":    with("validUntil", periodStart),
		"unknown scope":       with("scope", scopeJSON{Kind: "campaign"}),
		"Products w/o IDs":    with("scope", scopeJSON{Kind: "products"}),
		"SKUs w/o IDs":        with("scope", scopeJSON{Kind: "skus"}),
		"Brand with IDs":      with("scope", scopeJSON{Kind: "brand", SkuIDs: []int64{skuID}}),
		"Products and SKUs":   with("scope", scopeJSON{Kind: "products", ProductIDs: []int64{productID}, SkuIDs: []int64{skuID}}),
		"another Brand's SKU": with("scope", scopeJSON{Kind: "skus", SkuIDs: []int64{foreignSKU}}),
		"missing Product":     with("scope", scopeJSON{Kind: "products", ProductIDs: []int64{foreignProduct, 999999}}),
		"not a date":          with("validFrom", "tomorrow"),
	} {
		if _, st := manager.createClaim(brand.ID, body); st != http.StatusBadRequest {
			t.Errorf("create with %s: status %d, want 400", name, st)
		}
		if _, st := manager.versionClaim(brand.ID, created.ID, body); st != http.StatusBadRequest {
			t.Errorf("version with %s: status %d, want 400", name, st)
		}
	}
	if list, _ := manager.claims(brand.ID); len(list.Claims) != 1 || len(list.Claims[0].Versions) != 3 {
		t.Fatalf("refused requests changed the Claims: %+v", list)
	}

	// Revoking ends the Claim for good: it keeps its history and takes no new version.
	revoked, st := manager.revokeClaim(brand.ID, created.ID)
	if st != http.StatusOK || revoked.Status != "revoked" || revoked.RevokedAt == nil || len(revoked.Versions) != 3 {
		t.Fatalf("revoke: status %d, %+v", st, revoked)
	}
	if _, st := manager.revokeClaim(brand.ID, created.ID); st != http.StatusConflict {
		t.Fatalf("revoke twice: status %d, want 409", st)
	}
	if _, st := manager.versionClaim(brand.ID, created.ID, good); st != http.StatusConflict {
		t.Fatalf("version of a revoked Claim: status %d, want 409", st)
	}
}

type validityJSON struct {
	Valid  bool   `json:"valid"`
	Reason string `json:"reason"`
}

func (b *browser) validity(brandID, claimID, skuID int64, at string) (validityJSON, int) {
	b.e.t.Helper()
	path := fmt.Sprintf("/api/v1/brands/%d/claims/%d/validity?skuId=%d", brandID, claimID, skuID)
	if at != "" {
		path += "&at=" + at
	}
	var v validityJSON
	st := b.do("GET", path, nil, &v)
	return v, st
}

// assign gives the signed-in Agency Admin a Brand Assignment, as self-assignment does.
func (e *env) assign(admin *browser, brandID int64, role string) {
	e.t.Helper()
	if st := admin.claim(admin.mustInvite(brandID, adminEmail, role).Link); st != http.StatusNoContent {
		e.t.Fatalf("assign the Agency Admin as %s: status %d", role, st)
	}
}

func (e *env) seedSKU(brandID, productID int64, name string) (skuID int64) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.t.Context(), `INSERT INTO skus (brand_id, product_id, name) VALUES ($1, $2, $3) RETURNING id`, brandID, productID, name).Scan(&skuID); err != nil {
		e.t.Fatal(err)
	}
	return skuID
}

func TestTheAPIAnswersWhetherAClaimIsValidForASKUAtATime(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	other := admin.createBrand(admin.createClient("Glow Lab").ID, "Glow Skin")
	manager := e.joined(admin, brand.ID, "am@mitra.test", "account_manager")
	viewer := e.joined(admin, brand.ID, "viewer@kopi.test", "client_viewer")
	lipstick, rose02 := e.seedCatalog(brand.ID)
	rose03 := e.seedSKU(brand.ID, lipstick, "Rose 03")
	var foundation, foundationSKU int64
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO products (brand_id, name) VALUES ($1, 'Foundation') RETURNING id`, brand.ID).Scan(&foundation); err != nil {
		t.Fatal(err)
	}
	foundationSKU = e.seedSKU(brand.ID, foundation, "Natural")
	_, foreignSKU := e.seedCatalog(other.ID)

	brandWide, _ := manager.createClaim(brand.ID, claimBody("Halal", wholeBrand))
	byProduct, _ := manager.createClaim(brand.ID, claimBody("Tahan 12 jam", scopeJSON{Kind: "products", ProductIDs: []int64{lipstick}}))
	bySKU, _ := manager.createClaim(brand.ID, claimBody("Warna Rose 02", scopeJSON{Kind: "skus", SkuIDs: []int64{rose02}}))

	inPeriod := "2026-12-14T09:00:00Z"
	for _, c := range []struct {
		name  string
		claim int64
		sku   int64
		at    string
		want  validityJSON
	}{
		{"Brand-wide, any SKU", brandWide.ID, foundationSKU, inPeriod, validityJSON{Valid: true}},
		{"Product scope, its SKU", byProduct.ID, rose03, inPeriod, validityJSON{Valid: true}},
		{"Product scope, another Product's SKU", byProduct.ID, foundationSKU, inPeriod, validityJSON{Reason: "out_of_scope"}},
		{"SKU scope, that SKU", bySKU.ID, rose02, inPeriod, validityJSON{Valid: true}},
		{"SKU scope, its sibling SKU", bySKU.ID, rose03, inPeriod, validityJSON{Reason: "out_of_scope"}},
		{"before the period", brandWide.ID, rose02, "2026-11-30T23:59:59Z", validityJSON{Reason: "not_started"}},
		{"first instant of the period", brandWide.ID, rose02, periodStart, validityJSON{Valid: true}},
		{"last instant of the period", brandWide.ID, rose02, "2027-11-30T23:59:59Z", validityJSON{Valid: true}},
		{"end of the period", brandWide.ID, rose02, periodEnd, validityJSON{Reason: "expired"}},
		{"no time given means now (the test clock)", brandWide.ID, rose02, "", validityJSON{Valid: true}},
	} {
		for who, b := range map[string]*browser{"Account Manager": manager, "Client Viewer": viewer} {
			if got, st := b.validity(brand.ID, c.claim, c.sku, c.at); st != http.StatusOK || got != c.want {
				t.Errorf("%s, %s: status %d, %+v, want %+v", c.name, who, st, got, c.want)
			}
		}
	}

	// A new version changes the answer from then on; revoking ends it.
	if _, st := manager.versionClaim(brand.ID, bySKU.ID, claimBody("Warna Rose 03", scopeJSON{Kind: "skus", SkuIDs: []int64{rose03}})); st != http.StatusCreated {
		t.Fatalf("new version: status %d", st)
	}
	if got, _ := manager.validity(brand.ID, bySKU.ID, rose02, inPeriod); got.Reason != "out_of_scope" {
		t.Errorf("SKU dropped by a newer version: %+v", got)
	}
	if got, _ := manager.validity(brand.ID, bySKU.ID, rose03, inPeriod); !got.Valid {
		t.Errorf("SKU added by a newer version: %+v", got)
	}
	// A newer version that starts later takes over only then; before that, and for earlier times, the older one speaks.
	later := claimBody("Tahan 24 jam", wholeBrand)
	later["validFrom"], later["validUntil"] = "2027-06-01T00:00:00Z", "2028-06-01T00:00:00Z"
	if _, st := manager.versionClaim(brand.ID, byProduct.ID, later); st != http.StatusCreated {
		t.Fatalf("version that starts later: status %d", st)
	}
	for _, c := range []struct {
		name string
		sku  int64
		at   string
		want validityJSON
	}{
		{"before the newer version starts, the older scope holds", foundationSKU, inPeriod, validityJSON{Reason: "out_of_scope"}},
		{"before the newer version starts, its SKU is still covered", rose03, inPeriod, validityJSON{Valid: true}},
		{"once the newer version starts, its scope holds", foundationSKU, "2027-07-01T00:00:00Z", validityJSON{Valid: true}},
		{"a time before the newer version was written", foundationSKU, "2026-12-14T08:00:00Z", validityJSON{Reason: "out_of_scope"}},
	} {
		if got, st := manager.validity(brand.ID, byProduct.ID, c.sku, c.at); st != http.StatusOK || got != c.want {
			t.Errorf("%s: status %d, %+v, want %+v", c.name, st, got, c.want)
		}
	}
	if _, st := manager.revokeClaim(brand.ID, brandWide.ID); st != http.StatusOK {
		t.Fatalf("revoke: status %d", st)
	}
	if got, _ := manager.validity(brand.ID, brandWide.ID, rose02, inPeriod); got.Reason != "revoked" {
		t.Errorf("revoked Claim: %+v", got)
	}
	if got, _ := manager.validity(brand.ID, brandWide.ID, rose02, "2026-12-14T08:59:59Z"); !got.Valid {
		t.Errorf("a time before the revocation is judged as before: %+v", got)
	}

	// Bad questions and other Brands' resources.
	if _, st := manager.validity(brand.ID, byProduct.ID, 999999, ""); st != http.StatusNotFound {
		t.Errorf("unknown SKU: status %d, want 404", st)
	}
	if _, st := manager.validity(brand.ID, byProduct.ID, foreignSKU, ""); st != http.StatusNotFound {
		t.Errorf("another Brand's SKU: status %d, want 404", st)
	}
	if _, st := manager.validity(brand.ID, 999999, rose02, ""); st != http.StatusNotFound {
		t.Errorf("unknown Claim: status %d, want 404", st)
	}
	if _, st := manager.validity(brand.ID, byProduct.ID, rose02, "yesterday"); st != http.StatusBadRequest {
		t.Errorf("unparsable time: status %d, want 400", st)
	}
	if st := manager.do("GET", fmt.Sprintf("/api/v1/brands/%d/claims/%d/validity", brand.ID, byProduct.ID), nil, nil); st != http.StatusBadRequest {
		t.Errorf("no SKU: status %d, want 400", st)
	}
}

func TestClaimStatusFollowsThePeriodOfTheNewestVersion(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	manager := e.joined(admin, brand.ID, "am@mitra.test", "account_manager")

	body := func(from, until string) map[string]any {
		b := claimBody("Teks", wholeBrand)
		b["validFrom"], b["validUntil"] = from, until
		return b
	}
	scheduled, _ := manager.createClaim(brand.ID, body("2027-01-01T00:00:00Z", "2027-02-01T00:00:00Z"))
	expired, _ := manager.createClaim(brand.ID, body("2026-01-01T00:00:00Z", "2026-12-14T09:00:00Z"))
	active, _ := manager.createClaim(brand.ID, body(periodStart, periodEnd))
	if scheduled.Status != "scheduled" || expired.Status != "expired" || active.Status != "active" {
		t.Fatalf("statuses %q %q %q", scheduled.Status, expired.Status, active.Status)
	}
	if c, _ := manager.versionClaim(brand.ID, active.ID, body("2027-06-01T00:00:00Z", "2027-07-01T00:00:00Z")); c.Status != "scheduled" {
		t.Errorf("a newer version that starts later: status %q", c.Status)
	}
}

type grantJSON struct {
	ID         int64      `json:"id"`
	AssetKind  string     `json:"assetKind"`
	AssetID    int64      `json:"assetId"`
	AssetName  *string    `json:"assetName"`
	Scope      string     `json:"scope"`
	ValidFrom  time.Time  `json:"validFrom"`
	ValidUntil time.Time  `json:"validUntil"`
	RevokedAt  *time.Time `json:"revokedAt"`
	Status     string     `json:"status"`
}

type grantableJSON struct {
	AssetKind  string `json:"assetKind"`
	AssetID    int64  `json:"assetId"`
	Name       string `json:"name"`
	PreviewURL string `json:"previewUrl"`
}

type grantsJSON struct {
	Brand     brandJSON       `json:"brand"`
	CanManage bool            `json:"canManage"`
	Grants    []grantJSON     `json:"grants"`
	Grantable []grantableJSON `json:"grantable"`
}

func grantBody(kind string, assetID int64) map[string]any {
	return map[string]any{"assetKind": kind, "assetId": assetID, "scope": "Kampanye skincare, media sosial", "validFrom": periodStart, "validUntil": periodEnd}
}

func (b *browser) grants(brandID int64) (grantsJSON, int) {
	b.e.t.Helper()
	var g grantsJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/usage-grants", brandID), nil, &g)
	return g, st
}

func (b *browser) readGrant(brandID, grantID int64) int {
	b.e.t.Helper()
	return b.do("GET", fmt.Sprintf("/api/v1/brands/%d/usage-grants/%d", brandID, grantID), nil, nil)
}

func (b *browser) createGrant(brandID int64, body any) (grantJSON, int) {
	b.e.t.Helper()
	var g grantJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/usage-grants", brandID), body, &g)
	return g, st
}

func (b *browser) revokeGrant(brandID, grantID int64) (grantJSON, int) {
	b.e.t.Helper()
	var g grantJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/usage-grants/%d/revoke", brandID, grantID), nil, &g)
	return g, st
}

func TestAgencyAdminAndAccountManagerRecordUsageGrantsRevocableForFaceAndVoiceSeparately(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	manager := e.joined(admin, brand.ID, "am@mitra.test", "account_manager")
	editor := e.joined(admin, brand.ID, "editor@mitra.test", "editor")
	character, _ := admin.createCharacterAt("/api/v1/agency/characters", "Maya", "", "maya.png", pngFile(t, 300, 300, 1))
	agencyVoice, _ := manager.createVoiceAt("/api/v1/agency/voices", "Suara Maya")

	// An Agency Admin needs a Brand Assignment first: without one the Brand is as missing as any other.
	if _, st := admin.createGrant(brand.ID, grantBody("character", character.ID)); st != http.StatusNotFound {
		t.Fatalf("Agency Admin without an assignment records a grant: status %d, want 404", st)
	}
	if _, st := admin.grants(brand.ID); st != http.StatusNotFound {
		t.Fatalf("Agency Admin without an assignment lists grants: status %d, want 404", st)
	}
	e.assign(admin, brand.ID, "editor")

	face, st := admin.createGrant(brand.ID, grantBody("character", character.ID))
	if st != http.StatusCreated || face.AssetKind != "character" || face.AssetID != character.ID || face.Status != "active" || face.RevokedAt != nil || face.Scope != "Kampanye skincare, media sosial" {
		t.Fatalf("Agency Admin records a Character grant: status %d, %+v", st, face)
	}
	voice, st := manager.createGrant(brand.ID, grantBody("voice", agencyVoice.ID))
	if st != http.StatusCreated || voice.AssetKind != "voice" {
		t.Fatalf("Account Manager records a Voice grant: status %d, %+v", st, voice)
	}

	// The face grant ends; the Voice grant for the same Character stays.
	if g, st := manager.revokeGrant(brand.ID, face.ID); st != http.StatusOK || g.Status != "revoked" || g.RevokedAt == nil {
		t.Fatalf("revoke the face grant: status %d, %+v", st, g)
	}
	list, st := editor.grants(brand.ID)
	if st != http.StatusOK || list.CanManage || len(list.Grants) != 2 || list.Grants[0].ID != voice.ID || list.Grants[0].Status != "active" || list.Grants[1].Status != "revoked" {
		t.Fatalf("Editor reads the grants: status %d, %+v", st, list)
	}
	if _, st := admin.revokeGrant(brand.ID, face.ID); st != http.StatusConflict {
		t.Fatalf("revoke twice: status %d, want 409", st)
	}
	if g, st := admin.revokeGrant(brand.ID, voice.ID); st != http.StatusOK || g.Status != "revoked" {
		t.Fatalf("Agency Admin revokes the Voice grant: status %d, %+v", st, g)
	}

	// An Editor reads but cannot record or revoke.
	if _, st := editor.createGrant(brand.ID, grantBody("voice", agencyVoice.ID)); st != http.StatusForbidden {
		t.Fatalf("Editor records a grant: status %d, want 403", st)
	}
	if _, st := editor.revokeGrant(brand.ID, voice.ID); st != http.StatusForbidden {
		t.Fatalf("Editor revokes a grant: status %d, want 403", st)
	}

	good := grantBody("voice", agencyVoice.ID)
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for key, val := range good {
			m[key] = val
		}
		m[k] = v
		return m
	}
	for name, body := range map[string]map[string]any{
		"unknown kind":     with("assetKind", "logo"),
		"no asset":         with("assetId", 0),
		"blank scope":      with("scope", "  "),
		"long scope":       with("scope", strings.Repeat("x", 301)),
		"period backwards": with("validUntil", periodStart),
		"not a date":       with("validFrom", "soon"),
	} {
		if _, st := manager.createGrant(brand.ID, body); st != http.StatusBadRequest {
			t.Errorf("record with %s: status %d, want 400", name, st)
		}
	}
	if list, _ := manager.grants(brand.ID); len(list.Grants) != 2 {
		t.Fatalf("refused requests changed the grants: %+v", list)
	}
	past := with("validFrom", "2026-01-01T00:00:00Z")
	past["validUntil"] = "2026-06-01T00:00:00Z"
	if g, _ := manager.createGrant(brand.ID, past); g.Status != "expired" {
		t.Errorf("a grant whose period is over: status %q", g.Status)
	}
}

func TestUsageGrantsNameTheirAssetOnlyWhenTheBrandMayKnowIt(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, _, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	png := pngFile(t, 300, 300, 1)

	face, _ := admin.createCharacterAt("/api/v1/agency/characters", "Nadia Indonesia", "", "nadia.png", png)
	voice, _ := manager.createVoiceAt("/api/v1/agency/voices", "Suara Nadia")
	own, _ := manager.createVoice(brandID, "Suara Brand Katalog")
	// Another Brand's own Voice: the grant may cite its id, but its name is not for this Brand to read.
	other := admin.createBrand(admin.createClient("Kopi Dua").ID, "Kopi Siang")
	secret, _ := e.joined(admin, other.ID, "am2@mitra.test", "account_manager").createVoice(other.ID, "Rahasia Brand Lain")

	// Straight into the database: grants recorded before the server checked the asset may cite any id.
	e.seedGrantOf(brandID, "character", face.ID)
	e.seedGrantOf(brandID, "voice", voice.ID)
	e.seedGrantOf(brandID, "voice", own.ID)
	e.seedGrantOf(brandID, "voice", secret.ID)
	e.seedGrantOf(brandID, "character", 999999)
	list, st := viewer.grants(brandID)
	if st != http.StatusOK || len(list.Grants) != 5 {
		t.Fatalf("Client Viewer reads the grants: status %d, %+v", st, list)
	}
	name := func(g grantJSON) string {
		if g.AssetName == nil {
			return "<null>"
		}
		return *g.AssetName
	}
	// Newest first.
	for i, want := range []string{"<null>", "<null>", "Suara Brand Katalog", "Suara Nadia", "Nadia Indonesia"} {
		if got := name(list.Grants[i]); got != want {
			t.Errorf("grant %d (%s #%d) is named %q, want %q", i, list.Grants[i].AssetKind, list.Grants[i].AssetID, got, want)
		}
	}
}

func TestOnlyTheAgencysOwnCharactersAndVoicesAreOfferedAndAcceptedForAUsageGrant(t *testing.T) {
	e := newEnv(t)
	brandID, _, admin, editor, viewer := e.catalogWithEditor()
	manager := e.joined(admin, brandID, "manager@mitra.test", "account_manager")
	png, audio := pngFile(t, 300, 300, 1), wavFile(1)

	face, _ := admin.createCharacterAt("/api/v1/agency/characters", "Maya", "", "maya.png", png)
	silent, _ := manager.createVoiceAt("/api/v1/agency/voices", "Suara Tanpa Contoh")
	// No route uploads audio to an Agency Voice, so a Brand's Voice with audio changes owner in the database.
	voice, _ := editor.createVoice(brandID, "Suara Maya")
	if _, st := editor.lockVoiceVersion(brandID, voice.ID, "id-ID", "maya.wav", audio); st != http.StatusCreated {
		t.Fatalf("Voice Version: status %d", st)
	}
	e.exec(`UPDATE voice_versions SET brand_id = NULL WHERE voice_id = $1`, voice.ID)
	e.exec(`UPDATE voices SET brand_id = NULL WHERE id = $1`, voice.ID)

	own, _ := editor.createVoice(brandID, "Suara Brand Katalog")
	ownFace, _ := editor.createCharacter(brandID, "Wajah Brand Katalog", "", "own.png", png)
	other := admin.createBrand(admin.createClient("Kopi Dua").ID, "Kopi Siang")
	secret, _ := e.joined(admin, other.ID, "am2@mitra.test", "account_manager").createVoice(other.ID, "Rahasia Brand Lain")

	list, st := manager.grants(brandID)
	if st != http.StatusOK || len(list.Grantable) != 3 {
		t.Fatalf("Account Manager lists what may be granted: status %d, %+v", st, list.Grantable)
	}
	// Characters first, then Voices, each by name.
	for i, want := range []grantableJSON{{AssetKind: "character", AssetID: face.ID, Name: "Maya"}, {AssetKind: "voice", AssetID: voice.ID, Name: "Suara Maya"}, {AssetKind: "voice", AssetID: silent.ID, Name: "Suara Tanpa Contoh"}} {
		got := list.Grantable[i]
		got.PreviewURL = ""
		if got != want {
			t.Errorf("asset %d: %+v, want %+v", i, got, want)
		}
	}
	if list.Grantable[2].PreviewURL != "" {
		t.Errorf("a Voice without audio has the preview %q", list.Grantable[2].PreviewURL)
	}
	for i, want := range [][]byte{png, audio} {
		url := list.Grantable[i].PreviewURL
		if st := manager.send("GET", url, "", nil, nil, nil); st != http.StatusOK || !bytes.Equal(manager.raw, want) {
			t.Errorf("preview %q: status %d, %d bytes", url, st, len(manager.raw))
		}
		if st := editor.send("GET", url, "", nil, nil, nil); st != http.StatusForbidden {
			t.Errorf("Editor opens the preview %q: status %d, want 403", url, st)
		}
	}
	for who, b := range map[string]*browser{"Editor": editor, "Client Viewer": viewer} {
		if list, st := b.grants(brandID); st != http.StatusOK || list.Grantable == nil || len(list.Grantable) != 0 {
			t.Errorf("%s may record no grant but is offered assets: status %d, %+v", who, st, list.Grantable)
		}
	}

	for name, body := range map[string]map[string]any{
		"the Brand's own Voice":     grantBody("voice", own.ID),
		"the Brand's own Character": grantBody("character", ownFace.ID),
		"another Brand's Voice":     grantBody("voice", secret.ID),
		"a missing Character":       grantBody("character", 999999),
	} {
		if _, st := manager.createGrant(brandID, body); st != http.StatusBadRequest {
			t.Errorf("record a grant for %s: status %d, want 400", name, st)
		}
	}
	if got := e.count(`SELECT count(*) FROM usage_grants`); got != 0 {
		t.Errorf("%d Usage Grants after refused requests, want 0", got)
	}
	for _, a := range list.Grantable {
		if _, st := manager.createGrant(brandID, grantBody(a.AssetKind, a.AssetID)); st != http.StatusCreated {
			t.Errorf("record a grant for the offered %s: status %d, want 201", a.Name, st)
		}
	}
}

func TestRightsRoleByBrandMatrix(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	agencyVoice, _ := admin.createVoiceAt("/api/v1/agency/voices", "Suara Agency")
	clientA, clientB := admin.createClient("Kopi Lereng"), admin.createClient("Glow Lab")
	brandIDs := map[string]int64{
		"A1": admin.createBrand(clientA.ID, "Kopi Pagi").ID,
		"A2": admin.createBrand(clientA.ID, "Kopi Senja").ID,
		"B1": admin.createBrand(clientB.ID, "Glow Skin").ID,
	}
	claimIDs, grantIDs, skuIDs := map[string]int64{}, map[string]int64{}, map[string]int64{}
	for name, id := range brandIDs {
		claimIDs[name] = e.seedClaim(id)
		grantIDs[name] = e.seedGrant(id)
		_, skuIDs[name] = e.seedCatalog(id)
	}

	// access: "rw" reads and changes, "r" only reads, "-" holds no assignment on the Brand.
	// claims and grants are the two resources; they differ only for an Agency Admin and an Account Manager.
	people := []struct {
		name          string
		grants        [][2]string // Brand, role
		claims, usage [3]string   // A1, A2, B1
		self          bool        // the Agency Admin takes the assignments, instead of a new user
	}{
		{"Agency Admin without assignments", nil, [3]string{"-", "-", "-"}, [3]string{"-", "-", "-"}, false},
		{"Account Manager of A1", [][2]string{{"A1", "account_manager"}}, [3]string{"rw", "-", "-"}, [3]string{"rw", "-", "-"}, false},
		{"Editor of A1", [][2]string{{"A1", "editor"}}, [3]string{"r", "-", "-"}, [3]string{"r", "-", "-"}, false},
		{"QC Reviewer of A1", [][2]string{{"A1", "qc_reviewer"}}, [3]string{"r", "-", "-"}, [3]string{"r", "-", "-"}, false},
		{"Publisher of A1", [][2]string{{"A1", "publisher"}}, [3]string{"r", "-", "-"}, [3]string{"r", "-", "-"}, false},
		{"Brand Approver of A1", [][2]string{{"A1", "brand_approver"}}, [3]string{"r", "-", "-"}, [3]string{"r", "-", "-"}, false},
		{"Client Viewer of A1", [][2]string{{"A1", "client_viewer"}}, [3]string{"r", "-", "-"}, [3]string{"r", "-", "-"}, false},
		{"Editor of B1", [][2]string{{"B1", "editor"}}, [3]string{"-", "-", "r"}, [3]string{"-", "-", "r"}, false},
		{"Client Viewer of A1 and Account Manager of B1", [][2]string{{"A1", "client_viewer"}, {"B1", "account_manager"}}, [3]string{"r", "-", "rw"}, [3]string{"r", "-", "rw"}, false},
		{"Agency Admin self-assigned as Editor of A1", [][2]string{{"A1", "editor"}}, [3]string{"r", "-", "-"}, [3]string{"rw", "-", "-"}, true},
	}
	statuses := func(access string) (read, write int) {
		switch access {
		case "r":
			return http.StatusOK, http.StatusForbidden
		case "rw":
			return http.StatusOK, http.StatusCreated
		}
		return http.StatusNotFound, http.StatusNotFound
	}
	for i, p := range people {
		who := admin
		if p.self {
			e.assign(admin, brandIDs[p.grants[0][0]], p.grants[0][1])
		} else if len(p.grants) > 0 {
			email := fmt.Sprintf("person%d@mitra.test", i)
			who = e.joined(admin, brandIDs[p.grants[0][0]], email, p.grants[0][1])
			for _, g := range p.grants[1:] {
				if st := who.claim(admin.mustInvite(brandIDs[g[0]], email, g[1]).Link); st != http.StatusNoContent {
					t.Fatalf("%s: claim %v: status %d", p.name, g, st)
				}
			}
		}
		for j, brand := range []string{"A1", "A2", "B1"} {
			id := brandIDs[brand]
			check := func(what string, got, want int) {
				t.Helper()
				if got != want {
					t.Errorf("%s on %s, %s: status %d, want %d", p.name, brand, what, got, want)
				}
			}
			readWant, writeWant := statuses(p.claims[j])
			_, st := who.claims(id)
			check("list Claims", st, readWant)
			_, st = who.readClaim(id, claimIDs[brand])
			check("read Claim", st, readWant)
			_, st = who.validity(id, claimIDs[brand], skuIDs[brand], "")
			check("ask Claim validity", st, readWant)
			_, st = who.createClaim(id, claimBody("Teks", wholeBrand))
			check("create Claim", st, writeWant)
			_, st = who.versionClaim(id, claimIDs[brand], claimBody("Teks", wholeBrand))
			check("version Claim", st, writeWant)

			readWant, writeWant = statuses(p.usage[j])
			_, st = who.grants(id)
			check("list Usage Grants", st, readWant)
			check("read Usage Grant", who.readGrant(id, grantIDs[brand]), readWant)
			_, st = who.createGrant(id, grantBody("voice", agencyVoice.ID))
			check("record Usage Grant", st, writeWant)

			// Another Brand's resource, asked for through this Brand, is as missing as an unknown ID.
			if p.claims[j] == "-" && p.usage[j] == "-" {
				continue
			}
			for other, otherID := range claimIDs {
				if other == brand {
					continue
				}
				if p.claims[j] != "-" {
					_, st = who.readClaim(id, otherID)
					check("read "+other+"'s Claim", st, http.StatusNotFound)
					_, st = who.versionClaim(id, otherID, claimBody("Teks", wholeBrand))
					check("version "+other+"'s Claim", st, map[string]int{"r": http.StatusForbidden, "rw": http.StatusNotFound}[p.claims[j]])
					_, st = who.revokeClaim(id, otherID)
					check("revoke "+other+"'s Claim", st, map[string]int{"r": http.StatusForbidden, "rw": http.StatusNotFound}[p.claims[j]])
				}
				if p.usage[j] != "-" {
					check("read "+other+"'s Usage Grant", who.readGrant(id, grantIDs[other]), http.StatusNotFound)
					_, st = who.revokeGrant(id, grantIDs[other])
					check("revoke "+other+"'s Usage Grant", st, map[string]int{"r": http.StatusForbidden, "rw": http.StatusNotFound}[p.usage[j]])
				}
			}
		}
	}
	// A refused or invisible request wrote nothing: every row beyond the seeds came from an "rw" cell above.
	if got := e.count(`SELECT count(*) FROM approved_claim_versions WHERE brand_id = ANY($1)`, []int64{brandIDs["A1"], brandIDs["A2"], brandIDs["B1"]}); got != 3+4 {
		t.Errorf("%d Claim versions, want 7", got)
	}
	// Three seeds, one recorded by each Account Manager (A1, B1) and one by the self-assigned Agency Admin.
	if got := e.count(`SELECT count(*) FROM usage_grants`); got != 6 {
		t.Errorf("%d Usage Grants, want 6", got)
	}
}

// seedClaim inserts a Claim with one version straight into the database, as a fixture.
func (e *env) seedClaim(brandID int64) (claimID int64) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.t.Context(), `WITH c AS (
			INSERT INTO approved_claims (brand_id, created_by) VALUES ($1, (SELECT id FROM users WHERE email = $2)) RETURNING id, created_by
		), v AS (
			INSERT INTO approved_claim_versions (brand_id, claim_id, version, text, sources, scope_kind, valid_from, valid_until, created_by)
			SELECT $1, id, 1, 'Seed', '{src}', 'brand', $3, $4, created_by FROM c
		) SELECT id FROM c`, brandID, adminEmail, periodStart, periodEnd).Scan(&claimID); err != nil {
		e.t.Fatal(err)
	}
	return claimID
}

func (e *env) seedGrant(brandID int64) (grantID int64) {
	e.t.Helper()
	return e.seedGrantOf(brandID, "character", 1)
}

func (e *env) seedGrantOf(brandID int64, kind string, assetID int64) (grantID int64) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.t.Context(), `INSERT INTO usage_grants (brand_id, asset_kind, asset_id, scope, valid_from, valid_until, created_by)
		VALUES ($1, $2, $3, 'Seed', $4, $5, (SELECT id FROM users WHERE email = $6)) RETURNING id`, brandID, kind, assetID, periodStart, periodEnd, adminEmail).Scan(&grantID); err != nil {
		e.t.Fatal(err)
	}
	return grantID
}

func TestAnotherBrandsClaimOrGrantIsIndistinguishableFromAMissingOne(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	a1 := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	b1 := admin.createBrand(admin.createClient("Glow Lab").ID, "Glow Skin")
	manager := e.joined(admin, a1.ID, "am@mitra.test", "account_manager")
	claimB, grantB := e.seedClaim(b1.ID), e.seedGrant(b1.ID)

	type reply struct {
		status int
		body   string
	}
	ask := func(method, path string) reply {
		st := manager.do(method, path, nil, nil)
		return reply{st, manager.body}
	}
	for _, c := range []struct{ method, foreign, missing string }{
		{"GET", fmt.Sprintf("/api/v1/brands/%d/claims", b1.ID), "/api/v1/brands/999999/claims"},
		{"GET", fmt.Sprintf("/api/v1/brands/%d/claims/%d", a1.ID, claimB), fmt.Sprintf("/api/v1/brands/%d/claims/999999", a1.ID)},
		{"GET", fmt.Sprintf("/api/v1/brands/%d/claims/abc", a1.ID), fmt.Sprintf("/api/v1/brands/%d/claims/999999", a1.ID)},
		{"POST", fmt.Sprintf("/api/v1/brands/%d/claims/%d/revoke", a1.ID, claimB), fmt.Sprintf("/api/v1/brands/%d/claims/999999/revoke", a1.ID)},
		{"GET", fmt.Sprintf("/api/v1/brands/%d/usage-grants", b1.ID), "/api/v1/brands/999999/usage-grants"},
		{"GET", fmt.Sprintf("/api/v1/brands/%d/usage-grants/%d", a1.ID, grantB), fmt.Sprintf("/api/v1/brands/%d/usage-grants/999999", a1.ID)},
		{"POST", fmt.Sprintf("/api/v1/brands/%d/usage-grants/%d/revoke", a1.ID, grantB), fmt.Sprintf("/api/v1/brands/%d/usage-grants/999999/revoke", a1.ID)},
	} {
		foreign, missing := ask(c.method, c.foreign), ask(c.method, c.missing)
		if foreign.status != http.StatusNotFound || foreign != missing {
			t.Errorf("%s %s: %+v, but a missing one answers %+v", c.method, c.foreign, foreign, missing)
		}
	}
	// Nothing of Brand B changed.
	if got := e.count(`SELECT count(*) FROM approved_claims WHERE revoked_at IS NOT NULL`) + e.count(`SELECT count(*) FROM usage_grants WHERE revoked_at IS NOT NULL`); got != 0 {
		t.Fatalf("%d rows revoked through another Brand", got)
	}
}

func TestClaimAndGrantChangesAreAuditedWithTheirBrand(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	manager := e.joined(admin, brand.ID, "am@mitra.test", "account_manager")
	e.assign(admin, brand.ID, "editor")

	c, _ := manager.createClaim(brand.ID, claimBody("Halal", wholeBrand))
	manager.versionClaim(brand.ID, c.ID, claimBody("Halal MUI", wholeBrand))
	manager.revokeClaim(brand.ID, c.ID)
	voice, _ := manager.createVoiceAt("/api/v1/agency/voices", "Suara Agency")
	g, _ := admin.createGrant(brand.ID, grantBody("voice", voice.ID))
	admin.revokeGrant(brand.ID, g.ID)
	manager.createClaim(brand.ID, claimBody("", wholeBrand)) // refused: leaves no event

	for action, want := range map[string]int{"claim.created": 1, "claim.versioned": 1, "claim.revoked": 1, "usage_grant.created": 1, "usage_grant.revoked": 1} {
		if got := e.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND brand_id = $2`, action, brand.ID); got != want {
			t.Errorf("%d %q events, want %d", got, action, want)
		}
	}
	if got := e.count(`SELECT count(*) FROM audit_events WHERE action LIKE 'claim.%' AND actor_user_id = (SELECT id FROM users WHERE email = 'am@mitra.test')`); got != 3 {
		t.Errorf("%d Claim events by the Account Manager, want 3", got)
	}
}

func TestParallelNewVersionsOfOneClaimAreNumberedWithoutGaps(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	manager := e.joined(admin, brand.ID, "am@mitra.test", "account_manager")
	c, _ := manager.createClaim(brand.ID, claimBody("Halal", wholeBrand))

	const n = 6
	done := make(chan int, n)
	browsers := make([]*browser, n) // each request needs its own browser: a browser keeps the last response
	for i := range browsers {
		browsers[i] = e.browser()
		if st := browsers[i].signIn("am@mitra.test", adminPassword); st != http.StatusOK {
			t.Fatalf("sign in: status %d", st)
		}
	}
	for _, b := range browsers {
		go func() {
			_, st := b.versionClaim(brand.ID, c.ID, claimBody("Halal", wholeBrand))
			done <- st
		}()
	}
	for range n {
		if st := <-done; st != http.StatusCreated {
			t.Errorf("parallel new version: status %d", st)
		}
	}
	if got, _ := manager.readClaim(brand.ID, c.ID); len(got.Versions) != n+1 || got.Versions[0].Version != n+1 {
		t.Fatalf("versions after %d parallel adds: %+v", n, got.Versions)
	}
}
