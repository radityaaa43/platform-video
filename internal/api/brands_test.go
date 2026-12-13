package api_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func brandNames(c clientDetailJSON) string {
	var n []string
	for _, b := range c.Brands {
		n = append(n, b.Name)
	}
	return strings.Join(n, "|")
}

// count runs a scalar query over the test database.
func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(e.t.Context(), query, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestPilotShapeAccountManagersSeeOnlyTheBrandsTheyCreated(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	amA := e.signedIn("am-a@agency.test", "account_manager")
	amB := e.signedIn("am-b@agency.test", "account_manager")

	clientA := admin.createClient("Kopi Lereng")
	clientB := amB.createClient("Glow Lab")
	a1 := amA.createBrand(clientA.ID, "Kopi Pagi")
	admin.createBrand(clientA.ID, "Kopi Senja")
	amB.createBrand(clientB.ID, "Glow Skin")

	if a1.ClientID != clientA.ID || a1.Name != "Kopi Pagi" {
		t.Fatalf("created Brand %+v", a1)
	}
	// Only Account Managers are assigned to the Brands they create; an Agency Admin is not.
	if got := e.count(`SELECT count(*) FROM brand_assignments`); got != 2 {
		t.Fatalf("%d Brand Assignments, want 2 (one per Account Manager)", got)
	}
	if got := e.count(`SELECT count(*) FROM brand_assignments a JOIN users u ON u.id = a.user_id
		WHERE u.email = 'am-a@agency.test' AND a.brand_id = $1 AND a.role = 'account_manager'`, a1.ID); got != 1 {
		t.Fatal("the Account Manager has no account_manager assignment on the Brand they created")
	}

	// The assignment on A1 grants nothing on the Client's other Brand (A2) or on Client B's Brand.
	if c, st := amA.client(clientA.ID); st != http.StatusOK || brandNames(c) != "Kopi Pagi" {
		t.Fatalf("Account Manager A sees %q (status %d) in Client A, want only Kopi Pagi", brandNames(c), st)
	}
	if c, st := amA.client(clientB.ID); st != http.StatusOK || len(c.Brands) != 0 {
		t.Fatalf("Account Manager A sees %q in Client B, want none", brandNames(c))
	}
	if c, st := amB.client(clientA.ID); st != http.StatusOK || len(c.Brands) != 0 {
		t.Fatalf("Account Manager B sees %q in Client A, want none", brandNames(c))
	}
	counts := map[string]int{}
	for _, c := range amA.listClients() {
		counts[c.Name] = c.BrandCount
	}
	if counts["Kopi Lereng"] != 1 || counts["Glow Lab"] != 0 {
		t.Fatalf("Account Manager A's Brand counts %v, want Kopi Lereng 1, Glow Lab 0", counts)
	}

	// The administration view lists every Client and Brand without needing an assignment.
	if c, st := admin.client(clientA.ID); st != http.StatusOK || brandNames(c) != "Kopi Pagi|Kopi Senja" {
		t.Fatalf("Agency Admin sees %q (status %d) in Client A, want both Brands", brandNames(c), st)
	}
	if c, _ := admin.client(clientB.ID); brandNames(c) != "Glow Skin" {
		t.Fatalf("Agency Admin sees %q in Client B", brandNames(c))
	}
	total := 0
	for _, c := range admin.listClients() {
		total += c.BrandCount
	}
	if total != 3 {
		t.Fatalf("Agency Admin's Brand counts add up to %d, want 3", total)
	}
}

func TestAuditEventsRecordClientsAndBrandsWithTheirBrand(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")
	client := admin.createClient("Kopi Lereng")
	admin.do("PATCH", fmt.Sprintf("/api/v1/clients/%d", client.ID), map[string]string{"name": "Kopi Lereng Co"}, nil)
	brand := am.createBrand(client.ID, "Kopi Pagi")

	rows, err := e.pool.Query(e.t.Context(), `SELECT action, brand_id FROM audit_events
		WHERE action LIKE 'client.%' OR action LIKE 'brand%' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action string
		var brandID *int64
		if err := rows.Scan(&action, &brandID); err != nil {
			t.Fatal(err)
		}
		if brandID != nil && *brandID == brand.ID {
			action += "@brand"
		}
		got = append(got, action)
	}
	if want := "client.created client.renamed brand.created@brand brand_assignment.granted@brand"; strings.Join(got, " ") != want {
		t.Fatalf("audit events %q, want %q", strings.Join(got, " "), want)
	}
}

// The assignment's audit event is the last write; failing it must undo the Brand and the assignment too.
func TestBrandCreationIsAtomic(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")
	client := admin.createClient("Kopi Lereng")

	ctx := e.t.Context()
	for _, sql := range []string{
		`CREATE FUNCTION fail_assignment_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$`,
		`CREATE TRIGGER fail_assignment_audit BEFORE INSERT ON audit_events FOR EACH ROW
			WHEN (NEW.action = 'brand_assignment.granted') EXECUTE FUNCTION fail_assignment_audit()`,
	} {
		if _, err := e.pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { e.pool.Exec(context.Background(), `DROP FUNCTION fail_assignment_audit() CASCADE`) })
	auditBefore := e.count(`SELECT count(*) FROM audit_events`)

	if st := am.do("POST", fmt.Sprintf("/api/v1/clients/%d/brands", client.ID), map[string]string{"name": "Kopi Pagi"}, nil); st != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", st)
	}
	for table, n := range map[string]int{
		"brands":            e.count(`SELECT count(*) FROM brands`),
		"brand_assignments": e.count(`SELECT count(*) FROM brand_assignments`),
	} {
		if n != 0 {
			t.Errorf("%s has %d rows after a failed Brand creation, want 0", table, n)
		}
	}
	if n := e.count(`SELECT count(*) FROM audit_events`); n != auditBefore {
		t.Errorf("audit_events grew from %d to %d after a failed Brand creation", auditBefore, n)
	}
}
