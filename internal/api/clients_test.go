package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// signedIn gives a signed-in browser for a user the test creates directly: the app has no endpoint
// that invites other roles yet. agencyRole is "", "agency_admin" or "account_manager".
func (e *env) signedIn(email, agencyRole string) *browser {
	e.t.Helper()
	token := "token-" + email
	if _, err := e.pool.Exec(e.t.Context(), `INSERT INTO invitations (email, agency_role, token_hash, expires_at)
		VALUES ($1, NULLIF($2, ''), sha256($3::bytea), $4)`, email, agencyRole, token, e.clock.Add(time.Hour)); err != nil {
		e.t.Fatal(err)
	}
	b := e.browser()
	if st := b.do("POST", "/api/v1/invitations/accept", map[string]string{"token": token, "password": adminPassword}, nil); st != http.StatusNoContent {
		e.t.Fatalf("accept for %s: status %d", email, st)
	}
	if st := b.signIn(email, adminPassword); st != http.StatusOK {
		e.t.Fatalf("sign in %s: status %d", email, st)
	}
	return b
}

type clientJSON struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	BrandCount int    `json:"brandCount"`
}

type brandJSON struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"clientId"`
	Name     string `json:"name"`
}

type clientDetailJSON struct {
	ID     int64       `json:"id"`
	Name   string      `json:"name"`
	Brands []brandJSON `json:"brands"`
}

func (b *browser) createClient(name string) clientJSON {
	b.e.t.Helper()
	var c clientJSON
	if st := b.do("POST", "/api/v1/clients", map[string]string{"name": name}, &c); st != http.StatusCreated {
		b.e.t.Fatalf("create client %q: status %d", name, st)
	}
	return c
}

func (b *browser) createBrand(clientID int64, name string) brandJSON {
	b.e.t.Helper()
	var br brandJSON
	if st := b.do("POST", fmt.Sprintf("/api/v1/clients/%d/brands", clientID), map[string]string{"name": name}, &br); st != http.StatusCreated {
		b.e.t.Fatalf("create brand %q: status %d", name, st)
	}
	return br
}

func (b *browser) listClients() []clientJSON {
	b.e.t.Helper()
	var out struct {
		Clients []clientJSON `json:"clients"`
	}
	if st := b.do("GET", "/api/v1/clients", nil, &out); st != http.StatusOK {
		b.e.t.Fatalf("list clients: status %d", st)
	}
	return out.Clients
}

func (b *browser) client(id int64) (clientDetailJSON, int) {
	b.e.t.Helper()
	var c clientDetailJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/clients/%d", id), nil, &c)
	return c, st
}

func names(clients []clientJSON) string {
	var n []string
	for _, c := range clients {
		n = append(n, c.Name)
	}
	return strings.Join(n, "|")
}

func TestAgencyAdminAndAccountManagerCreateRenameAndListClients(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")

	kopi := admin.createClient("  Kopi Lereng  ")
	if kopi.Name != "Kopi Lereng" {
		t.Fatalf("name is stored trimmed, got %q", kopi.Name)
	}
	glow := am.createClient("Glow Lab")

	for who, b := range map[string]*browser{"admin": admin, "account manager": am} {
		if got := names(b.listClients()); got != "Glow Lab|Kopi Lereng" {
			t.Fatalf("%s lists %q, want every Client by name", who, got)
		}
	}

	var renamed clientJSON
	if st := am.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", glow.ID), map[string]string{"name": "Glow Laboratory"}, &renamed); st != http.StatusOK || renamed.Name != "Glow Laboratory" || renamed.ID != glow.ID {
		t.Fatalf("account manager rename: status %d, %+v", st, renamed)
	}
	if st := admin.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", kopi.ID), map[string]string{"name": "kopi lereng"}, nil); st != http.StatusOK {
		t.Fatalf("a case-only rename of the same Client: status %d, want 200", st)
	}
	if got := names(admin.listClients()); got != "Glow Laboratory|kopi lereng" {
		t.Fatalf("after renames the list is %q", got)
	}
	if st := admin.do("PATCH", "/api/v1/clients/999999", map[string]string{"name": "Nobody"}, nil); st != http.StatusNotFound {
		t.Fatalf("rename of a missing Client: status %d, want 404", st)
	}
}

func TestOtherRolesAreForbiddenAndSignedOutRequestsAreRefused(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	client := admin.createClient("Kopi Lereng")
	brand := admin.createBrand(client.ID, "Kopi Pagi")

	// An Editor on the Brand holds no Agency-level role: a Brand Assignment grants no structure administration.
	editor := e.signedIn("editor@agency.test", "")
	if _, err := e.pool.Exec(e.t.Context(), `INSERT INTO brand_assignments (user_id, brand_id, role)
		SELECT id, $1, 'editor' FROM users WHERE email = 'editor@agency.test'`, brand.ID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/clients/%d", client.ID)
	body := map[string]string{"name": "Anything"}
	for _, call := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/v1/clients", nil},
		{"POST", "/api/v1/clients", body},
		{"GET", path, nil},
		{"PATCH", path, body},
		{"POST", path + "/brands", body},
	} {
		if st := editor.do(call.method, call.path, call.body, nil); st != http.StatusForbidden {
			t.Errorf("editor %s %s: status %d, want 403", call.method, call.path, st)
		}
		if st := e.browser().do(call.method, call.path, call.body, nil); st != http.StatusUnauthorized {
			t.Errorf("signed out %s %s: status %d, want 401", call.method, call.path, st)
		}
	}
	if got := names(admin.listClients()); got != "Kopi Lereng" {
		t.Fatalf("refused requests changed the Clients: %q", got)
	}
}

func TestDuplicateNamesConflictAndInvalidInputIsRejected(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	kopi := admin.createClient("Kopi Lereng")
	glow := admin.createClient("Glow Lab")
	pagi := admin.createBrand(kopi.ID, "Kopi Pagi")
	_ = pagi

	brands := func(id int64) string { return fmt.Sprintf("/api/v1/clients/%d/brands", id) }
	for name, call := range map[string]struct {
		method, path string
		body         any
		want         int
	}{
		"duplicate Client":                {"POST", "/api/v1/clients", map[string]string{"name": " KOPI lereng "}, http.StatusConflict},
		"rename to another Client's name": {"PATCH", fmt.Sprintf("/api/v1/clients/%d", glow.ID), map[string]string{"name": "kopi lereng"}, http.StatusConflict},
		"duplicate Brand in a Client":     {"POST", brands(kopi.ID), map[string]string{"name": "kopi PAGI"}, http.StatusConflict},
		"empty Client name":               {"POST", "/api/v1/clients", map[string]string{"name": ""}, http.StatusBadRequest},
		"blank Client name":               {"POST", "/api/v1/clients", map[string]string{"name": "   "}, http.StatusBadRequest},
		"too long Client name":            {"POST", "/api/v1/clients", map[string]string{"name": strings.Repeat("a", 101)}, http.StatusBadRequest},
		"blank rename":                    {"PATCH", fmt.Sprintf("/api/v1/clients/%d", glow.ID), map[string]string{"name": " "}, http.StatusBadRequest},
		"blank Brand name":                {"POST", brands(kopi.ID), map[string]string{"name": " "}, http.StatusBadRequest},
		"no body":                         {"POST", "/api/v1/clients", nil, http.StatusBadRequest},
		"Brand under a missing Client":    {"POST", brands(999999), map[string]string{"name": "Ghost"}, http.StatusNotFound},
		"Client id that is not a number":  {"GET", "/api/v1/clients/abc", nil, http.StatusNotFound},
	} {
		if st := admin.do(call.method, call.path, call.body, nil); st != call.want {
			t.Errorf("%s: status %d, want %d", name, st, call.want)
		}
	}
	if st := admin.do("POST", brands(glow.ID), map[string]string{"name": "Kopi Pagi"}, nil); st != http.StatusCreated {
		t.Fatalf("the same Brand name under another Client: status %d, want 201", st)
	}
	if got := names(admin.listClients()); got != "Glow Lab|Kopi Lereng" {
		t.Fatalf("refused requests changed the Clients: %q", got)
	}
}
