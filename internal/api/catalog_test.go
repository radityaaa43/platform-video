package api_test

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
)

type skuJSON struct {
	ID        int64  `json:"id"`
	ProductID int64  `json:"productId"`
	Name      string `json:"name"`
}

type productJSON struct {
	ID   int64     `json:"id"`
	Name string    `json:"name"`
	SKUs []skuJSON `json:"skus"`
}

type catalogJSON struct {
	Brand     brandJSON     `json:"brand"`
	CanManage bool          `json:"canManage"`
	Products  []productJSON `json:"products"`
}

func (b *browser) catalog(brandID int64) (catalogJSON, int) {
	b.e.t.Helper()
	var c catalogJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/products", brandID), nil, &c)
	return c, st
}

func (b *browser) createProduct(brandID int64, name string) (productJSON, int) {
	b.e.t.Helper()
	var p productJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/products", brandID), map[string]string{"name": name}, &p)
	return p, st
}

func (b *browser) createSKU(brandID, productID int64, name string) (skuJSON, int) {
	b.e.t.Helper()
	var s skuJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/products/%d/skus", brandID, productID), map[string]string{"name": name}, &s)
	return s, st
}

func (b *browser) product(brandID, productID int64) int {
	b.e.t.Helper()
	return b.do("GET", fmt.Sprintf("/api/v1/brands/%d/products/%d", brandID, productID), nil, nil)
}

func (b *browser) sku(brandID, skuID int64) int {
	b.e.t.Helper()
	return b.do("GET", fmt.Sprintf("/api/v1/brands/%d/skus/%d", brandID, skuID), nil, nil)
}

func (b *browser) myBrands() []struct {
	ID         int64    `json:"id"`
	ClientName string   `json:"clientName"`
	Name       string   `json:"name"`
	Roles      []string `json:"roles"`
} {
	b.e.t.Helper()
	var out struct {
		Brands []struct {
			ID         int64    `json:"id"`
			ClientName string   `json:"clientName"`
			Name       string   `json:"name"`
			Roles      []string `json:"roles"`
		} `json:"brands"`
	}
	if st := b.do("GET", "/api/v1/brands", nil, &out); st != http.StatusOK {
		b.e.t.Fatalf("my brands: status %d", st)
	}
	return out.Brands
}

// seedCatalog inserts a Product with one SKU straight into the database, as a fixture.
func (e *env) seedCatalog(brandID int64) (productID, skuID int64) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.t.Context(), `INSERT INTO products (brand_id, name) VALUES ($1, 'Seed') RETURNING id`, brandID).Scan(&productID); err != nil {
		e.t.Fatal(err)
	}
	if err := e.pool.QueryRow(e.t.Context(), `INSERT INTO skus (brand_id, product_id, name) VALUES ($1, $2, 'Seed') RETURNING id`, brandID, productID).Scan(&skuID); err != nil {
		e.t.Fatal(err)
	}
	return productID, skuID
}

func TestEditorAndAccountManagerBuildAProductsAndSKUs(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	client := admin.createClient("Kopi Lereng")
	a1 := admin.createBrand(client.ID, "Kopi Pagi")
	a2 := admin.createBrand(client.ID, "Kopi Senja")
	editor := e.joined(admin, a1.ID, "editor@mitra.test", "editor")
	manager := e.joined(admin, a1.ID, "am@mitra.test", "account_manager")
	other := e.joined(admin, a2.ID, "editor2@mitra.test", "editor")

	lipstick, st := editor.createProduct(a1.ID, "  Rose Lipstick ")
	if st != http.StatusCreated || lipstick.Name != "Rose Lipstick" || lipstick.SKUs == nil || len(lipstick.SKUs) != 0 {
		t.Fatalf("create Product: status %d, %+v", st, lipstick)
	}
	if _, st := manager.createProduct(a1.ID, "Matte Foundation"); st != http.StatusCreated {
		t.Fatalf("Account Manager creates a Product: status %d", st)
	}
	rose, st := editor.createSKU(a1.ID, lipstick.ID, "Rose 02")
	if st != http.StatusCreated || rose.ProductID != lipstick.ID || rose.Name != "Rose 02" {
		t.Fatalf("create SKU: status %d, %+v", st, rose)
	}
	if _, st := manager.createSKU(a1.ID, lipstick.ID, "Rose 03"); st != http.StatusCreated {
		t.Fatalf("Account Manager creates a SKU: status %d", st)
	}

	c, st := manager.catalog(a1.ID)
	if st != http.StatusOK || !c.CanManage || c.Brand.ID != a1.ID || len(c.Products) != 2 ||
		c.Products[0].Name != "Matte Foundation" || len(c.Products[0].SKUs) != 0 ||
		c.Products[1].Name != "Rose Lipstick" || len(c.Products[1].SKUs) != 2 || c.Products[1].SKUs[0].Name != "Rose 02" {
		t.Fatalf("catalog: status %d, %+v", st, c)
	}
	if st := editor.product(a1.ID, lipstick.ID); st != http.StatusOK {
		t.Fatalf("read Product by ID: status %d", st)
	}
	if st := editor.sku(a1.ID, rose.ID); st != http.StatusOK {
		t.Fatalf("read SKU by ID: status %d", st)
	}

	// Names are unique within their scope, ignoring case; the same name is free in another Brand and Product.
	if _, st := editor.createProduct(a1.ID, "rose lipstick"); st != http.StatusConflict {
		t.Fatalf("duplicate Product name: status %d, want 409", st)
	}
	if _, st := editor.createSKU(a1.ID, lipstick.ID, "ROSE 02"); st != http.StatusConflict {
		t.Fatalf("duplicate SKU name: status %d, want 409", st)
	}
	if _, st := other.createProduct(a2.ID, "Rose Lipstick"); st != http.StatusCreated {
		t.Fatalf("same Product name in another Brand: status %d, want 201", st)
	}
	for _, name := range []string{"", "   ", strings.Repeat("x", 101)} {
		if _, st := editor.createProduct(a1.ID, name); st != http.StatusBadRequest {
			t.Fatalf("Product name %q: status %d, want 400", name, st)
		}
		if _, st := editor.createSKU(a1.ID, lipstick.ID, name); st != http.StatusBadRequest {
			t.Fatalf("SKU name %q: status %d, want 400", name, st)
		}
	}
	if _, st := editor.createSKU(a1.ID, 999999, "Ghost"); st != http.StatusNotFound {
		t.Fatalf("SKU under a missing Product: status %d, want 404", st)
	}

	// The refused requests changed nothing.
	if c, _ := editor.catalog(a1.ID); len(c.Products) != 2 || len(c.Products[1].SKUs) != 2 {
		t.Fatalf("refused requests changed the catalog: %+v", c)
	}
}

func TestCatalogRoleByBrandMatrix(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	clientA, clientB := admin.createClient("Kopi Lereng"), admin.createClient("Glow Lab")
	brandIDs := map[string]int64{
		"A1": admin.createBrand(clientA.ID, "Kopi Pagi").ID,
		"A2": admin.createBrand(clientA.ID, "Kopi Senja").ID,
		"B1": admin.createBrand(clientB.ID, "Glow Skin").ID,
	}
	productIDs, skuIDs := map[string]int64{}, map[string]int64{}
	for name, id := range brandIDs {
		productIDs[name], skuIDs[name] = e.seedCatalog(id)
	}

	// access: "rw" reads and changes, "r" only reads, "-" holds no assignment on the Brand.
	people := []struct {
		name   string
		grants [][2]string // Brand, role
		access [3]string   // A1, A2, B1
	}{
		{"Agency Admin without assignments", nil, [3]string{"-", "-", "-"}},
		{"Account Manager of A1", [][2]string{{"A1", "account_manager"}}, [3]string{"rw", "-", "-"}},
		{"Editor of A1", [][2]string{{"A1", "editor"}}, [3]string{"rw", "-", "-"}},
		{"QC Reviewer of A1", [][2]string{{"A1", "qc_reviewer"}}, [3]string{"r", "-", "-"}},
		{"Publisher of A1", [][2]string{{"A1", "publisher"}}, [3]string{"r", "-", "-"}},
		{"Brand Approver of A1", [][2]string{{"A1", "brand_approver"}}, [3]string{"r", "-", "-"}},
		{"Client Viewer of A1", [][2]string{{"A1", "client_viewer"}}, [3]string{"r", "-", "-"}},
		{"Editor of B1", [][2]string{{"B1", "editor"}}, [3]string{"-", "-", "rw"}},
		{"Client Viewer of A1 and Editor of A2", [][2]string{{"A1", "client_viewer"}, {"A2", "editor"}}, [3]string{"r", "rw", "-"}},
	}
	for i, p := range people {
		who := admin
		if len(p.grants) > 0 {
			email := fmt.Sprintf("person%d@mitra.test", i)
			who = e.joined(admin, brandIDs[p.grants[0][0]], email, p.grants[0][1])
			for _, g := range p.grants[1:] {
				if st := who.claim(admin.mustInvite(brandIDs[g[0]], email, g[1]).Link); st != http.StatusNoContent {
					t.Fatalf("%s: claim %v: status %d", p.name, g, st)
				}
			}
		}
		for j, brand := range []string{"A1", "A2", "B1"} {
			access, id := p.access[j], brandIDs[brand]
			readWant, writeWant := http.StatusNotFound, http.StatusNotFound
			switch access {
			case "r":
				readWant, writeWant = http.StatusOK, http.StatusForbidden
			case "rw":
				readWant, writeWant = http.StatusOK, http.StatusCreated
			}
			check := func(what string, got, want int) {
				t.Helper()
				if got != want {
					t.Errorf("%s on %s, %s: status %d, want %d", p.name, brand, what, got, want)
				}
			}
			_, st := who.catalog(id)
			check("list Products", st, readWant)
			check("read Product", who.product(id, productIDs[brand]), readWant)
			check("read SKU", who.sku(id, skuIDs[brand]), readWant)
			_, st = who.createProduct(id, fmt.Sprintf("Product %d", i))
			check("create Product", st, writeWant)
			_, st = who.createSKU(id, productIDs[brand], fmt.Sprintf("SKU %d", i))
			check("create SKU", st, writeWant)

			// Another Brand's Product or SKU, asked for through this Brand, is as missing as an unknown ID.
			if access == "-" {
				continue
			}
			for other, otherID := range productIDs {
				if other == brand {
					continue
				}
				check("read "+other+"'s Product", who.product(id, otherID), http.StatusNotFound)
				check("read "+other+"'s SKU", who.sku(id, skuIDs[other]), http.StatusNotFound)
				_, st = who.createSKU(id, otherID, "Smuggled")
				check("create a SKU under "+other+"'s Product", st, map[string]int{"r": http.StatusForbidden, "rw": http.StatusNotFound}[access])
			}
		}

		// Search finds the Product and SKU seed of exactly the Brands where the person holds a role, and counts only those.
		wantHits := map[string]int{}
		for j, brand := range []string{"A1", "A2", "B1"} {
			if p.access[j] != "-" {
				wantHits[map[string]string{"A1": "Kopi Pagi", "A2": "Kopi Senja", "B1": "Glow Skin"}[brand]] = 2
			}
		}
		found, st := who.search("seed")
		gotHits := map[string]int{}
		for _, h := range found.Results {
			gotHits[h.BrandName]++
		}
		if st != http.StatusOK || found.Total != 2*len(wantHits) || !maps.Equal(gotHits, wantHits) {
			t.Errorf("%s, search: status %d, total %d, hits per Brand %v, want %v", p.name, st, found.Total, gotHits, wantHits)
		}
	}

	// Three seeds plus one Product and one SKU for each of the four "rw" cells above; nothing else was written.
	if got := e.count(`SELECT count(*) FROM products`); got != 7 {
		t.Fatalf("%d Products, want 7", got)
	}
	if got := e.count(`SELECT count(*) FROM skus`); got != 7 {
		t.Fatalf("%d SKUs, want 7", got)
	}
}

func TestAnotherBrandsResourceIsIndistinguishableFromAMissingOne(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	clientA, clientB := admin.createClient("Kopi Lereng"), admin.createClient("Glow Lab")
	a1, b1 := admin.createBrand(clientA.ID, "Kopi Pagi"), admin.createBrand(clientB.ID, "Glow Skin")
	editor := e.joined(admin, a1.ID, "editor@mitra.test", "editor")
	productB, skuB := e.seedCatalog(b1.ID)

	type reply struct {
		status int
		body   string
	}
	ask := func(path string) reply {
		st := editor.do("GET", path, nil, nil)
		return reply{st, editor.body}
	}
	for _, c := range []struct{ foreign, missing string }{
		{fmt.Sprintf("/api/v1/brands/%d/products", b1.ID), "/api/v1/brands/999999/products"},
		{fmt.Sprintf("/api/v1/brands/%d/products/%d", b1.ID, productB), "/api/v1/brands/999999/products/999999"},
		{fmt.Sprintf("/api/v1/brands/%d/skus/%d", b1.ID, skuB), "/api/v1/brands/999999/skus/999999"},
		{fmt.Sprintf("/api/v1/brands/%d/products/%d", a1.ID, productB), fmt.Sprintf("/api/v1/brands/%d/products/999999", a1.ID)},
		{fmt.Sprintf("/api/v1/brands/%d/skus/%d", a1.ID, skuB), fmt.Sprintf("/api/v1/brands/%d/skus/999999", a1.ID)},
		{fmt.Sprintf("/api/v1/brands/%d/products/abc", a1.ID), fmt.Sprintf("/api/v1/brands/%d/products/999999", a1.ID)},
	} {
		foreign, missing := ask(c.foreign), ask(c.missing)
		if foreign.status != http.StatusNotFound || foreign != missing {
			t.Errorf("GET %s: %+v, but a missing one answers %+v", c.foreign, foreign, missing)
		}
	}
}

func TestClientViewerSeesABrandOnlyOnceAssignedAndRevocationIsImmediate(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	client := admin.createClient("Kopi Lereng")
	a1 := admin.createBrand(client.ID, "Kopi Pagi")
	viewer := e.joined(admin, a1.ID, "viewer@kopi.test", "client_viewer")
	e.seedCatalog(a1.ID)

	brandNames := func(b *browser) string {
		var n []string
		for _, br := range b.myBrands() {
			n = append(n, br.Name)
		}
		return strings.Join(n, "|")
	}
	if got := brandNames(viewer); got != "Kopi Pagi" {
		t.Fatalf("Client Viewer sees %q, want Kopi Pagi", got)
	}

	newBrand := admin.createBrand(client.ID, "Kopi Malam")
	if got := brandNames(viewer); got != "Kopi Pagi" {
		t.Fatalf("a new Brand under the same Client shows to the Client Viewer: %q", got)
	}
	if _, st := viewer.catalog(newBrand.ID); st != http.StatusNotFound {
		t.Fatalf("catalog of an unassigned new Brand: status %d, want 404", st)
	}
	if got := brandNames(admin); got != "" {
		t.Fatalf("an Agency Admin without assignments sees Brands %q", got)
	}
	if st := viewer.do("GET", "/api/v1/brands", nil, nil); st != http.StatusOK {
		t.Fatalf("list Brands: status %d", st)
	}

	if st := viewer.claim(admin.mustInvite(newBrand.ID, "viewer@kopi.test", "client_viewer").Link); st != http.StatusNoContent {
		t.Fatalf("claim: status %d", st)
	}
	if got := brandNames(viewer); got != "Kopi Malam|Kopi Pagi" {
		t.Fatalf("after assignment the Client Viewer sees %q", got)
	}
	if c, st := viewer.catalog(newBrand.ID); st != http.StatusOK || c.CanManage {
		t.Fatalf("assigned Client Viewer: status %d, canManage %v", st, c.CanManage)
	}

	// Revocation applies to the very next request.
	if _, err := e.pool.Exec(e.t.Context(), `DELETE FROM brand_assignments WHERE brand_id = $1`, a1.ID); err != nil {
		t.Fatal(err)
	}
	if _, st := viewer.catalog(a1.ID); st != http.StatusNotFound {
		t.Fatalf("catalog after the assignment was revoked: status %d, want 404", st)
	}
	if got := brandNames(viewer); got != "Kopi Malam" {
		t.Fatalf("after revocation the Client Viewer sees %q", got)
	}
}

func TestCatalogRequiresSignInAndCreationsAreAudited(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	client := admin.createClient("Kopi Lereng")
	a1 := admin.createBrand(client.ID, "Kopi Pagi")
	editor := e.joined(admin, a1.ID, "editor@mitra.test", "editor")
	productID, skuID := e.seedCatalog(a1.ID)

	signedOut := e.browser()
	for _, call := range []struct{ method, path string }{
		{"GET", "/api/v1/brands"},
		{"GET", fmt.Sprintf("/api/v1/brands/%d/products", a1.ID)},
		{"POST", fmt.Sprintf("/api/v1/brands/%d/products", a1.ID)},
		{"GET", fmt.Sprintf("/api/v1/brands/%d/products/%d", a1.ID, productID)},
		{"POST", fmt.Sprintf("/api/v1/brands/%d/products/%d/skus", a1.ID, productID)},
		{"GET", fmt.Sprintf("/api/v1/brands/%d/skus/%d", a1.ID, skuID)},
	} {
		if st := signedOut.do(call.method, call.path, map[string]string{"name": "x"}, nil); st != http.StatusUnauthorized {
			t.Errorf("signed out %s %s: status %d, want 401", call.method, call.path, st)
		}
	}

	product, _ := editor.createProduct(a1.ID, "Rose Lipstick")
	editor.createSKU(a1.ID, product.ID, "Rose 02")
	rows, err := e.pool.Query(e.t.Context(), `SELECT action, brand_id, subject_type FROM audit_events WHERE action LIKE 'product.%' OR action LIKE 'sku.%' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action, subject string
		var brandID int64
		if err := rows.Scan(&action, &brandID, &subject); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s@%d:%s", action, brandID, subject))
	}
	if want := fmt.Sprintf("product.created@%d:product sku.created@%d:sku", a1.ID, a1.ID); strings.Join(got, " ") != want {
		t.Fatalf("audit events %q, want %q", strings.Join(got, " "), want)
	}
}
