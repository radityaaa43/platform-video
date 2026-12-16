package api_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
)

// Ticket #119: the Client page counts each Brand's Campaigns and packages waiting for Approval; the Pengguna list shows
// each account's Brand roles.

type brandCountsJSON struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	CampaignCount int    `json:"campaignCount"`
	ApprovalCount int    `json:"approvalCount"`
}

func (f *approvalFixture) brandCounts(who *browser) map[int64]brandCountsJSON {
	f.e.t.Helper()
	var clientID int64
	if err := f.e.pool.QueryRow(f.e.t.Context(), `SELECT client_id FROM brands WHERE id = $1`, f.brandID).Scan(&clientID); err != nil {
		f.e.t.Fatal(err)
	}
	var out struct {
		Brands []brandCountsJSON `json:"brands"`
	}
	if st := who.do("GET", fmt.Sprintf("/api/v1/clients/%d", clientID), nil, &out); st != http.StatusOK {
		f.e.t.Fatalf("client: status %d", st)
	}
	m := map[int64]brandCountsJSON{}
	for _, b := range out.Brands {
		m[b.ID] = b
	}
	return m
}

func TestClientPageCountsCampaignsAndPackagesWaitingForApproval(t *testing.T) {
	f := newApprovalFixture(t)
	f.mandate(true, "any", 0)
	var clientID int64
	if err := f.e.pool.QueryRow(t.Context(), `SELECT client_id FROM brands WHERE id = $1`, f.brandID).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	empty := f.admin.createBrand(clientID, "Brand Kosong")

	c := f.brandCounts(f.admin)
	if got := c[f.brandID]; got.CampaignCount != 1 || got.ApprovalCount != 0 {
		t.Errorf("before any package: %+v, want 1 Campaign and 0 waiting", got)
	}
	if got := c[empty.ID]; got.CampaignCount != 0 || got.ApprovalCount != 0 {
		t.Errorf("empty Brand: %+v, want zeros", got)
	}

	ig, _ := f.submitted(f.vs[0])
	if got := f.brandCounts(f.admin)[f.brandID].ApprovalCount; got != 2 {
		t.Errorf("two submitted packages: %d waiting, want 2", got)
	}
	if _, st := f.approvers[0].decide(f.brandID, ig.ID, "approved", ""); st != http.StatusCreated {
		t.Fatalf("decide: status %d", st)
	}
	if got := f.brandCounts(f.admin)[f.brandID].ApprovalCount; got != 1 {
		t.Errorf("after one approval: %d waiting, want 1", got)
	}
}

func TestUsersListCarriesBrandRoles(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	client := admin.createClient("Kopi Lereng")
	one, two := admin.createBrand(client.ID, "Kopi Pagi"), admin.createBrand(client.ID, "Kopi Senja")
	e.joined(admin, one.ID, "person@agency.test", "editor")
	admin.grant(two.ID, "person@agency.test", "qc_reviewer")
	e.signedIn("loose@agency.test", "")

	var out struct {
		Users []struct {
			Email      string `json:"email"`
			BrandRoles []struct {
				BrandID   int64  `json:"brandId"`
				BrandName string `json:"brandName"`
				Role      string `json:"role"`
			} `json:"brandRoles"`
		} `json:"users"`
	}
	if st := admin.do("GET", "/api/v1/users", nil, &out); st != http.StatusOK {
		t.Fatalf("users: status %d", st)
	}
	got := map[string][]string{}
	for _, u := range out.Users {
		if u.BrandRoles == nil {
			t.Errorf("%s: brandRoles must be an empty list, not null", u.Email)
		}
		for _, r := range u.BrandRoles {
			got[u.Email] = append(got[u.Email], fmt.Sprintf("%s:%s", r.BrandName, r.Role))
		}
	}
	if want := []string{"Kopi Pagi:editor", "Kopi Senja:qc_reviewer"}; !slices.Equal(got["person@agency.test"], want) {
		t.Errorf("person's roles %v, want %v", got["person@agency.test"], want)
	}
	if len(got["loose@agency.test"]) != 0 {
		t.Errorf("an account with no assignment shows %v", got["loose@agency.test"])
	}
}
