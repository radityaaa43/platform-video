package api_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// grant gives an existing account (by email) a Brand role.
func (b *browser) grant(brandID int64, email, role string) int {
	b.e.t.Helper()
	return b.do("POST", fmt.Sprintf("/api/v1/brands/%d/assignments", brandID), map[string]string{"email": email, "role": role}, nil)
}

// unassign takes one Brand role away from a user.
func (b *browser) unassign(brandID, userID int64, role string) int {
	b.e.t.Helper()
	return b.do("DELETE", fmt.Sprintf("/api/v1/brands/%d/assignments/%d/%s", brandID, userID, role), nil, nil)
}

func (b *browser) disable(userID int64) int {
	b.e.t.Helper()
	return b.do("POST", fmt.Sprintf("/api/v1/users/%d/disable", userID), nil, nil)
}

type userJSON struct {
	ID         int64  `json:"id"`
	Email      string `json:"email"`
	AgencyRole string `json:"agencyRole"`
	Disabled   bool   `json:"disabled"`
}

func (b *browser) users() ([]userJSON, int) {
	b.e.t.Helper()
	var out struct {
		Users []userJSON `json:"users"`
	}
	st := b.do("GET", "/api/v1/users", nil, &out)
	return out.Users, st
}

func (e *env) userID(email string) int64 {
	e.t.Helper()
	var id int64
	if err := e.pool.QueryRow(e.t.Context(), `SELECT id FROM users WHERE email = $1`, email).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// auditActions returns "action" for each audit event about the Brand whose action starts with prefix, oldest first.
func (e *env) auditActions(brandID int64, prefix string) []string {
	e.t.Helper()
	rows, err := e.pool.Query(e.t.Context(), `SELECT action FROM audit_events WHERE brand_id = $1 AND action LIKE $2 ORDER BY id`, brandID, prefix+"%")
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

func TestAgencyAdminGrantsAndRevokesRolesOfExistingUsers(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	client := admin.createClient("Kopi Lereng")
	one, two := admin.createBrand(client.ID, "Kopi Pagi"), admin.createBrand(client.ID, "Kopi Senja")
	e.joined(admin, one.ID, "person@agency.test", "editor")

	if st := admin.grant(two.ID, " Person@Agency.Test ", "client_viewer"); st != http.StatusNoContent {
		t.Fatalf("grant: status %d, want 204", st)
	}
	if st := admin.grant(two.ID, "person@agency.test", "qc_reviewer"); st != http.StatusNoContent {
		t.Fatalf("second role: status %d, want 204", st)
	}
	if got := admin.memberRoles(two.ID); !slices.Equal(got, []string{"person@agency.test:client_viewer,qc_reviewer"}) {
		t.Errorf("members of the second Brand %v", got)
	}
	if st := admin.grant(two.ID, "person@agency.test", "client_viewer"); st != http.StatusConflict || !strings.Contains(admin.body, "already_assigned") {
		t.Errorf("grant a held role: status %d %s, want 409 already_assigned", st, admin.body)
	}

	id := e.userID("person@agency.test")
	if st := admin.unassign(two.ID, id, "client_viewer"); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d, want 204", st)
	}
	if got := admin.memberRoles(two.ID); !slices.Equal(got, []string{"person@agency.test:qc_reviewer"}) {
		t.Errorf("members after revoking one role %v", got)
	}
	if st := admin.unassign(two.ID, id, "client_viewer"); st != http.StatusNotFound {
		t.Errorf("revoke a role not held: status %d, want 404", st)
	}
	// Only the revoked Brand changes: the first assignment stays.
	if got := admin.memberRoles(one.ID); !slices.Equal(got, []string{"person@agency.test:editor"}) {
		t.Errorf("members of the first Brand %v", got)
	}

	if got, want := e.auditActions(two.ID, "brand_assignment."), []string{"brand_assignment.granted", "brand_assignment.granted", "brand_assignment.revoked"}; !slices.Equal(got, want) {
		t.Errorf("audit events %v, want %v", got, want)
	}
	var actor, subject int64
	var role string
	if err := e.pool.QueryRow(e.t.Context(), `SELECT actor_user_id, subject_id, metadata->>'role' FROM audit_events
		WHERE action = 'brand_assignment.revoked'`).Scan(&actor, &subject, &role); err != nil {
		t.Fatal(err)
	}
	if actor != e.userID(adminEmail) || role != "client_viewer" {
		t.Errorf("revoke audited as actor %d role %q", actor, role)
	}
}

func TestGrantAndRevokeRefuseWhatInvitationsRefuse(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")
	client := admin.createClient("Kopi Lereng")
	mine, others := am.createBrand(client.ID, "Kopi Pagi"), admin.createBrand(client.ID, "Kopi Senja")
	editor := e.joined(am, mine.ID, "editor@agency.test", "editor")
	e.joined(admin, others.ID, "viewer@client.test", "client_viewer")
	e.joined(admin, mine.ID, "boss@agency.test", "account_manager")
	amID, editorID, bossID := e.userID("am@agency.test"), e.userID("editor@agency.test"), e.userID("boss@agency.test")
	assignments := e.count(`SELECT count(*) FROM brand_assignments`)
	// A refusal is itself audited as access.denied (ticket #11); it must leave no other entry.
	audits := e.count(`SELECT count(*) FROM audit_events WHERE action <> 'access.denied'`)

	for name, tc := range map[string]struct {
		who  *browser
		do   func(*browser) int
		want int
	}{
		"AM grants account_manager":                {am, func(b *browser) int { return b.grant(mine.ID, "editor@agency.test", "account_manager") }, http.StatusForbidden},
		"AM grants account_manager to themself":    {am, func(b *browser) int { return b.grant(mine.ID, "am@agency.test", "account_manager") }, http.StatusForbidden},
		"AM grants on a Brand they do not manage":  {am, func(b *browser) int { return b.grant(others.ID, "editor@agency.test", "editor") }, http.StatusNotFound},
		"AM grants themself on another Brand":      {am, func(b *browser) int { return b.grant(others.ID, "am@agency.test", "editor") }, http.StatusNotFound},
		"AM grants themself another role":          {am, func(b *browser) int { return b.grant(mine.ID, "am@agency.test", "qc_reviewer") }, http.StatusForbidden},
		"AM revokes account_manager":               {am, func(b *browser) int { return b.unassign(mine.ID, bossID, "account_manager") }, http.StatusForbidden},
		"AM revokes on a Brand they do not manage": {am, func(b *browser) int { return b.unassign(others.ID, e.userID("viewer@client.test"), "client_viewer") }, http.StatusNotFound},
		"Editor grants":                            {editor, func(b *browser) int { return b.grant(mine.ID, "viewer@client.test", "client_viewer") }, http.StatusForbidden},
		"Editor grants themself a role":            {editor, func(b *browser) int { return b.grant(mine.ID, "editor@agency.test", "qc_reviewer") }, http.StatusForbidden},
		"Editor revokes":                           {editor, func(b *browser) int { return b.unassign(mine.ID, amID, "account_manager") }, http.StatusForbidden},
		"Editor grants on another Brand":           {editor, func(b *browser) int { return b.grant(others.ID, "editor@agency.test", "editor") }, http.StatusNotFound},
		"Admin grants an unknown account":          {admin, func(b *browser) int { return b.grant(mine.ID, "nobody@client.test", "editor") }, http.StatusNotFound},
		"Admin grants on a missing Brand":          {admin, func(b *browser) int { return b.grant(9999, "editor@agency.test", "editor") }, http.StatusNotFound},
		"Admin grants an Agency-level role":        {admin, func(b *browser) int { return b.grant(mine.ID, "editor@agency.test", "agency_admin") }, http.StatusBadRequest},
		"Admin grants no role":                     {admin, func(b *browser) int { return b.grant(mine.ID, "editor@agency.test", "") }, http.StatusBadRequest},
		"Admin makes an Agency Admin an AM":        {admin, func(b *browser) int { return b.grant(mine.ID, adminEmail, "account_manager") }, http.StatusConflict},
		"Admin revokes a role that is not held":    {admin, func(b *browser) int { return b.unassign(mine.ID, editorID, "publisher") }, http.StatusNotFound},
		"signed out grants":                        {e.browser(), func(b *browser) int { return b.grant(mine.ID, "editor@agency.test", "editor") }, http.StatusUnauthorized},
		"signed out revokes":                       {e.browser(), func(b *browser) int { return b.unassign(mine.ID, editorID, "editor") }, http.StatusUnauthorized},
	} {
		if st := tc.do(tc.who); st != tc.want {
			t.Errorf("%s: status %d, want %d", name, st, tc.want)
		}
	}
	if n := e.count(`SELECT count(*) FROM brand_assignments`); n != assignments {
		t.Errorf("refused requests changed assignments from %d to %d", assignments, n)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action <> 'access.denied'`); n != audits {
		t.Errorf("refused requests wrote %d audit events", n-audits)
	}

	// An Account Manager may grant and revoke the roles they may invite, on their own Brand.
	if st := am.grant(mine.ID, "viewer@client.test", "client_viewer"); st != http.StatusNoContent {
		t.Errorf("AM grants client_viewer on their Brand: status %d, want 204", st)
	}
	if st := am.unassign(mine.ID, e.userID("viewer@client.test"), "client_viewer"); st != http.StatusNoContent {
		t.Errorf("AM revokes client_viewer on their Brand: status %d, want 204", st)
	}
}

func TestOnlyAnAgencyAdminGrantsAccountManagerAndItAddsTheAgencyLevelRole(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	editor := e.joined(admin, brand.ID, "editor@agency.test", "editor")

	if st := admin.grant(brand.ID, "editor@agency.test", "account_manager"); st != http.StatusNoContent {
		t.Fatalf("grant account_manager: status %d, want 204", st)
	}
	var s sessionBody
	if st := editor.do("GET", "/api/v1/session", nil, &s); st != http.StatusOK || s.User.AgencyRole != "account_manager" {
		t.Errorf("after the grant: status %d, %+v, want the Agency-level Account Manager role", st, s.User)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'user.agency_role_granted'`); n != 1 {
		t.Errorf("%d agency_role_granted events, want 1", n)
	}
	// The new Account Manager now manages the Brand.
	if st := editor.grant(brand.ID, adminEmail, "client_viewer"); st != http.StatusNoContent {
		t.Errorf("new Account Manager grants client_viewer: status %d, want 204", st)
	}
}

func TestAgencyAdminSelfAssignsToOpenABrandAndItIsAuditedAsSuch(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")

	if st := admin.grant(brand.ID, adminEmail, "editor"); st != http.StatusNoContent {
		t.Fatalf("self-assign: status %d, want 204", st)
	}
	if got := admin.memberRoles(brand.ID); !slices.Equal(got, []string{adminEmail + ":editor"}) {
		t.Errorf("members %v", got)
	}
	if got, want := e.auditActions(brand.ID, "brand_assignment."), []string{"brand_assignment.self_assigned"}; !slices.Equal(got, want) {
		t.Errorf("audit events %v, want %v", got, want)
	}
	if st := admin.unassign(brand.ID, e.userID(adminEmail), "editor"); st != http.StatusNoContent {
		t.Errorf("self-revoke: status %d, want 204", st)
	}
}

func TestRevokedAssignmentIsRefusedOnTheNextRequest(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")
	client := admin.createClient("Kopi Lereng")
	brand := am.createBrand(client.ID, "Kopi Pagi")
	editor := e.joined(am, brand.ID, "editor@agency.test", "editor")

	// An Editor is refused the member list while assigned, and the Brand vanishes once they are not.
	if _, st := editor.members(brand.ID); st != http.StatusForbidden {
		t.Fatalf("Editor lists members: status %d, want 403", st)
	}
	products := fmt.Sprintf("/api/v1/brands/%d/products", brand.ID)
	if st := editor.do("GET", products, nil, nil); st != http.StatusOK {
		t.Fatalf("Editor lists Products: status %d, want 200", st)
	}
	if st := admin.unassign(brand.ID, e.userID("editor@agency.test"), "editor"); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	if st := editor.do("GET", products, nil, nil); st != http.StatusNotFound {
		t.Errorf("revoked Editor lists Products: status %d, want 404", st)
	}
	if _, st := editor.members(brand.ID); st != http.StatusNotFound {
		t.Errorf("revoked Editor lists members: status %d, want 404 (the Brand does not exist for them)", st)
	}

	// The same holds for an Account Manager who loses the Brand.
	if _, st := am.members(brand.ID); st != http.StatusOK {
		t.Fatalf("Account Manager lists members: status %d", st)
	}
	if got, _ := am.client(client.ID); len(got.Brands) != 1 {
		t.Fatalf("Account Manager sees %d Brands, want 1", len(got.Brands))
	}
	if st := admin.unassign(brand.ID, e.userID("am@agency.test"), "account_manager"); st != http.StatusNoContent {
		t.Fatalf("revoke account_manager: status %d", st)
	}
	if _, st := am.members(brand.ID); st != http.StatusNotFound {
		t.Errorf("revoked Account Manager lists members: status %d, want 404", st)
	}
	if st := am.grant(brand.ID, "editor@agency.test", "editor"); st != http.StatusNotFound {
		t.Errorf("revoked Account Manager grants: status %d, want 404", st)
	}
	if _, st := am.invite(brand.ID, "x@client.test", "editor"); st != http.StatusNotFound {
		t.Errorf("revoked Account Manager invites: status %d, want 404", st)
	}
	if got, st := am.client(client.ID); st != http.StatusOK || len(got.Brands) != 0 {
		t.Errorf("revoked Account Manager sees %d Brands (status %d), want 0", len(got.Brands), st)
	}
}

func TestDisablingAUserEndsEverySessionAtOnce(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	first := e.joined(admin, brand.ID, "editor@agency.test", "editor")
	second := e.browser()
	second.signIn("editor@agency.test", adminPassword)
	id := e.userID("editor@agency.test")
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, id); n != 2 {
		t.Fatalf("%d sessions before disabling, want 2", n)
	}

	if st := admin.disable(id); st != http.StatusNoContent {
		t.Fatalf("disable: status %d, want 204", st)
	}
	for name, b := range map[string]*browser{"first session": first, "second session": second} {
		if st := b.do("GET", "/api/v1/session", nil, nil); st != http.StatusUnauthorized {
			t.Errorf("%s after disabling: status %d, want 401", name, st)
		}
	}
	if n := e.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, id); n != 0 {
		t.Errorf("%d sessions of the disabled user remain", n)
	}
	if st := e.browser().signIn("editor@agency.test", adminPassword); st != http.StatusUnauthorized {
		t.Errorf("sign-in of a disabled user: status %d, want 401", st)
	}
	if st := admin.disable(id); st != http.StatusNoContent {
		t.Errorf("disable twice: status %d, want 204", st)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'user.disabled' AND subject_id = $1`, id); n != 1 {
		t.Errorf("%d user.disabled events, want 1", n)
	}
	// Other people keep their sessions.
	if st := admin.do("GET", "/api/v1/session", nil, nil); st != http.StatusOK {
		t.Errorf("the admin's session: status %d, want 200", st)
	}
	users, st := admin.users()
	if st != http.StatusOK || len(users) != 2 || !users[1].Disabled || users[0].Disabled || users[0].AgencyRole != "agency_admin" {
		t.Errorf("users (status %d) %+v, want the admin active and the editor disabled", st, users)
	}
}

func TestOnlyAnAgencyAdminDisablesOrListsUsers(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")
	brand := am.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	editor := e.joined(am, brand.ID, "editor@agency.test", "editor")
	editorID := e.userID("editor@agency.test")

	for name, b := range map[string]*browser{"Account Manager": am, "Editor": editor} {
		if st := b.disable(editorID); st != http.StatusForbidden {
			t.Errorf("%s disables: status %d, want 403", name, st)
		}
		if _, st := b.users(); st != http.StatusForbidden {
			t.Errorf("%s lists users: status %d, want 403", name, st)
		}
	}
	if st := e.browser().disable(editorID); st != http.StatusUnauthorized {
		t.Errorf("signed-out disable: status %d, want 401", st)
	}
	if st := admin.disable(9999); st != http.StatusNotFound {
		t.Errorf("disable an unknown user: status %d, want 404", st)
	}
	if st := admin.disable(e.userID(adminEmail)); st != http.StatusConflict || !strings.Contains(admin.body, "cannot_disable_self") {
		t.Errorf("admin disables themself: status %d %s, want 409 cannot_disable_self", st, admin.body)
	}
	if st := editor.do("GET", "/api/v1/session", nil, nil); st != http.StatusOK {
		t.Errorf("refused disables ended the Editor's session: status %d", st)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'user.disabled'`); n != 0 {
		t.Errorf("refused disables wrote %d audit events", n)
	}
}

func TestAssignmentChangesAreAtomicWithTheirAuditEvent(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	editor := e.joined(admin, brand.ID, "editor@agency.test", "editor")
	e.joined(admin, brand.ID, "viewer@client.test", "client_viewer")

	for _, sql := range []string{
		`CREATE FUNCTION fail_assignment_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$`,
		`CREATE TRIGGER fail_assignment_audit BEFORE INSERT ON audit_events FOR EACH ROW
			WHEN (NEW.action IN ('brand_assignment.granted', 'brand_assignment.revoked', 'user.disabled')) EXECUTE FUNCTION fail_assignment_audit()`,
	} {
		if _, err := e.pool.Exec(e.t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { e.pool.Exec(context.Background(), `DROP FUNCTION fail_assignment_audit() CASCADE`) })
	assignments := e.count(`SELECT count(*) FROM brand_assignments`)

	if st := admin.grant(brand.ID, "editor@agency.test", "qc_reviewer"); st != http.StatusInternalServerError {
		t.Errorf("grant: status %d, want 500", st)
	}
	if st := admin.unassign(brand.ID, e.userID("viewer@client.test"), "client_viewer"); st != http.StatusInternalServerError {
		t.Errorf("revoke: status %d, want 500", st)
	}
	if st := admin.disable(e.userID("editor@agency.test")); st != http.StatusInternalServerError {
		t.Errorf("disable: status %d, want 500", st)
	}
	if n := e.count(`SELECT count(*) FROM brand_assignments`); n != assignments {
		t.Errorf("assignments changed from %d to %d after failed changes", assignments, n)
	}
	if st := editor.do("GET", "/api/v1/session", nil, nil); st != http.StatusOK {
		t.Errorf("a failed disable ended the session: status %d", st)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE disabled_at IS NOT NULL`); n != 0 {
		t.Errorf("a failed disable left %d disabled user(s)", n)
	}
}
