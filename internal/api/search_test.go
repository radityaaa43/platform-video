package api_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

type searchHitJSON struct {
	Type       string `json:"type"`
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Context    string `json:"context"`
	BrandID    int64  `json:"brandId"`
	BrandName  string `json:"brandName"`
	ClientName string `json:"clientName"`
	ProductID  int64  `json:"productId"`
	SKUID      *int64 `json:"skuId"`
	Version    *int32 `json:"version"`
}

type searchJSON struct {
	Total   int             `json:"total"`
	Limit   int             `json:"limit"`
	Offset  int             `json:"offset"`
	Results []searchHitJSON `json:"results"`
}

// search runs a Brand-scoped search; limit and offset are sent only when non-empty.
func (b *browser) search(q string, extra ...string) (searchJSON, int) {
	b.e.t.Helper()
	v := url.Values{"q": {q}}
	for i := 0; i+1 < len(extra); i += 2 {
		v.Set(extra[i], extra[i+1])
	}
	var out searchJSON
	st := b.do("GET", "/api/v1/search?"+v.Encode(), nil, &out)
	return out, st
}

// hits lists "type:name@brand" for each result, in order.
func (s searchJSON) hits() string {
	var out []string
	for _, h := range s.Results {
		out = append(out, fmt.Sprintf("%s:%s@%s", h.Type, h.Name, h.BrandName))
	}
	return strings.Join(out, ", ")
}

// searchShape is the pilot shape: Client A with Brands A1 and A2, Client B with Brand B1. Every Brand holds
// "rose" material; B1 also holds "zebra" and "secret" material that no A user may find.
type searchShape struct {
	admin, editorA, editorB *browser
	a1, a2, b1              brandJSON
}

func (e *env) searchShape() searchShape {
	e.t.Helper()
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	clientA, clientB := admin.createClient("Client A"), admin.createClient("Client B")
	s := searchShape{admin: admin, a1: admin.createBrand(clientA.ID, "A1"), a2: admin.createBrand(clientA.ID, "A2"), b1: admin.createBrand(clientB.ID, "B1")}
	s.editorA = e.joined(admin, s.a1.ID, "editor-a@mitra.test", "editor")
	if st := admin.grant(s.a2.ID, "editor-a@mitra.test", "editor"); st != http.StatusNoContent {
		e.t.Fatalf("grant A2: status %d", st)
	}
	s.editorB = e.joined(admin, s.b1.ID, "editor-b@mitra.test", "editor")

	seed := 0
	add := func(who *browser, brand brandJSON, product string, sku, file string) {
		p, st := who.createProduct(brand.ID, product)
		if st != http.StatusCreated {
			e.t.Fatalf("create Product %q: status %d", product, st)
		}
		if sku == "" {
			return
		}
		k, st := who.createSKU(brand.ID, p.ID, sku)
		if st != http.StatusCreated {
			e.t.Fatalf("create SKU %q: status %d", sku, st)
		}
		if file != "" {
			seed++
			if _, st := who.importRef(brand.ID, k.ID, file, pngFile(e.t, 300, 300, seed)); st != http.StatusCreated {
				e.t.Fatalf("import %q: status %d", file, st)
			}
		}
	}
	add(s.editorA, s.a1, "Rose Lipstick", "Rose 02", "rose-front.png")
	add(s.editorA, s.a1, "Matte Foundation", "", "")
	add(s.editorA, s.a2, "Rose Blush", "", "")
	add(s.editorB, s.b1, "Rose Perfume", "Rose Secret", "rose-secret.png")
	add(s.editorB, s.b1, "Zebra Only", "", "")
	return s
}

func TestSearchCoversProductsSKUsAndReferenceFilesOfTheActorsBrandsOnly(t *testing.T) {
	e := newEnv(t)
	s := e.searchShape()

	got, st := s.editorA.search("rose")
	want := "product:Rose Blush@A2, product:Rose Lipstick@A1, sku:Rose 02@A1, reference:rose-front.png@A1"
	if st != http.StatusOK || got.Total != 4 || got.hits() != want {
		t.Fatalf("A user: status %d, total %d, hits %q, want %q", st, got.Total, got.hits(), want)
	}
	for _, h := range got.Results {
		if h.ClientName != "Client A" || h.ID == 0 || h.ProductID == 0 {
			t.Fatalf("hit %+v lacks its place in the hierarchy", h)
		}
		if (h.Type != "product") != (h.SKUID != nil) || (h.Type == "reference") != (h.Version != nil) {
			t.Fatalf("hit %+v has the wrong skuId/version for its type", h)
		}
	}
	// Hits carry the SKU or Product they hang under.
	if got.Results[2].Context != "Rose Lipstick" || got.Results[3].Context != "Rose 02" || *got.Results[3].Version != 1 {
		t.Fatalf("contexts: %+v", got.Results)
	}

	if got, _ := s.editorB.search("ROSE"); got.Total != 3 || got.hits() != "product:Rose Perfume@B1, sku:Rose Secret@B1, reference:rose-secret.png@B1" {
		t.Fatalf("B user (case-insensitive): total %d, hits %q", got.Total, got.hits())
	}

	// A term found only in another Brand finds nothing, and its total is zero, not just an empty page.
	for _, term := range []string{"zebra", "perfume", "secret", "rose-secret"} {
		if got, st := s.editorA.search(term); st != http.StatusOK || got.Total != 0 || len(got.Results) != 0 || got.Results == nil {
			t.Fatalf("A user searching %q: status %d, total %d, hits %q", term, st, got.Total, got.hits())
		}
	}
	// LIKE wildcards are plain characters.
	if got, _ := s.editorA.search("%"); got.Total != 0 {
		t.Fatalf("%% matched %d", got.Total)
	}
	// An Agency Admin holds no assignment here, so production material is not theirs to find.
	if got, st := s.admin.search("rose"); st != http.StatusOK || got.Total != 0 {
		t.Fatalf("unassigned Agency Admin: status %d, total %d", st, got.Total)
	}
}

func TestSearchPaginatesWithTheTotalOfTheActorsBrandsOnly(t *testing.T) {
	e := newEnv(t)
	s := e.searchShape()

	var pages []string
	for _, offset := range []string{"0", "3", "4", "100"} {
		got, st := s.editorA.search("rose", "limit", "3", "offset", offset)
		if st != http.StatusOK || got.Total != 4 || got.Limit != 3 || fmt.Sprint(got.Offset) != offset {
			t.Fatalf("offset %s: status %d, %+v", offset, st, got)
		}
		pages = append(pages, got.hits())
	}
	if !strings.HasSuffix(pages[0], "sku:Rose 02@A1") || pages[1] != "reference:rose-front.png@A1" || pages[2] != "" || pages[3] != "" {
		t.Fatalf("pages %q", pages)
	}
	if first, st := s.editorA.search("rose"); st != http.StatusOK || first.Limit != 20 || first.Offset != 0 {
		t.Fatalf("defaults: status %d, limit %d, offset %d", st, first.Limit, first.Offset)
	}
}

func TestSearchRejectsBadInputAndNeedsASession(t *testing.T) {
	e := newEnv(t)
	s := e.searchShape()
	for name, args := range map[string][]string{
		"blank term":        {" "},
		"long term":         {strings.Repeat("x", 101)},
		"zero limit":        {"rose", "limit", "0"},
		"huge limit":        {"rose", "limit", "101"},
		"text limit":        {"rose", "limit", "many"},
		"negative start":    {"rose", "offset", "-1"},
		"overflowing start": {"rose", "offset", "4294967297"},
	} {
		if _, st := s.editorA.search(args[0], args[1:]...); st != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, st)
		}
	}
	if _, st := e.browser().search("rose"); st != http.StatusUnauthorized {
		t.Fatalf("signed out: status %d, want 401", st)
	}
}

func TestSearchFollowsRevocationOnTheNextRequest(t *testing.T) {
	e := newEnv(t)
	s := e.searchShape()
	if got, _ := s.editorA.search("rose"); got.Total != 4 {
		t.Fatalf("before revoking: total %d", got.Total)
	}

	if st := s.admin.unassign(s.a2.ID, e.userID("editor-a@mitra.test"), "editor"); st != http.StatusNoContent {
		t.Fatalf("revoke A2: status %d", st)
	}
	if got, _ := s.editorA.search("rose"); got.Total != 3 || slices.ContainsFunc(got.Results, func(h searchHitJSON) bool { return h.BrandName == "A2" }) {
		t.Fatalf("after revoking A2: total %d, hits %q", got.Total, got.hits())
	}

	if st := s.admin.unassign(s.a1.ID, e.userID("editor-a@mitra.test"), "editor"); st != http.StatusNoContent {
		t.Fatalf("revoke A1: status %d", st)
	}
	if got, st := s.editorA.search("rose"); st != http.StatusOK || got.Total != 0 || len(got.Results) != 0 {
		t.Fatalf("after revoking every Brand: status %d, total %d", st, got.Total)
	}

	if st := s.admin.disable(e.userID("editor-b@mitra.test")); st != http.StatusNoContent {
		t.Fatalf("disable B: status %d", st)
	}
	if _, st := s.editorB.search("rose"); st != http.StatusUnauthorized {
		t.Fatalf("disabled user: status %d, want 401", st)
	}
}

func TestSearchScopesEveryRoleAndMixedClientsToTheirOwnAssignments(t *testing.T) {
	e := newEnv(t)
	s := e.searchShape()
	viewer := e.joined(s.admin, s.a1.ID, "viewer@kopi.test", "client_viewer")
	if got, _ := viewer.search("rose"); got.Total != 3 || got.hits() != "product:Rose Lipstick@A1, sku:Rose 02@A1, reference:rose-front.png@A1" {
		t.Fatalf("Client Viewer on A1: total %d, hits %q", got.Total, got.hits())
	}

	// One person on Brands of two Clients finds material of both, and of nothing else.
	if st := s.admin.grant(s.b1.ID, "editor-a@mitra.test", "editor"); st != http.StatusNoContent {
		t.Fatalf("grant B1: status %d", st)
	}
	if got, _ := s.editorA.search("rose"); got.Total != 7 {
		t.Fatalf("editor on A1, A2 and B1: total %d, hits %q", got.Total, got.hits())
	}
	if got, _ := s.editorA.search("rose", "limit", "5", "offset", "5"); got.Total != 7 || len(got.Results) != 2 {
		t.Fatalf("second page: total %d, %d hits", got.Total, len(got.Results))
	}
}
