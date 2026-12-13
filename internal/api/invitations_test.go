package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

type invitationJSON struct {
	ID        int64  `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	Status    string `json:"status"`
	ExpiresAt string `json:"expiresAt"`
	Link      string `json:"link"`
}

type membersJSON struct {
	Brand          brandJSON `json:"brand"`
	InvitableRoles []string  `json:"invitableRoles"`
	Members        []struct {
		UserID int64    `json:"userId"`
		Email  string   `json:"email"`
		Roles  []string `json:"roles"`
	} `json:"members"`
	Invitations []invitationJSON `json:"invitations"`
}

// invite sends an Invitation request and returns the status with the decoded answer.
func (b *browser) invite(brandID int64, email, role string) (invitationJSON, int) {
	b.e.t.Helper()
	var inv invitationJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/invitations", brandID), map[string]string{"email": email, "role": role}, &inv)
	return inv, st
}

func (b *browser) mustInvite(brandID int64, email, role string) invitationJSON {
	b.e.t.Helper()
	inv, st := b.invite(brandID, email, role)
	if st != http.StatusCreated {
		b.e.t.Fatalf("invite %s as %s: status %d", email, role, st)
	}
	return inv
}

func (b *browser) members(brandID int64) (membersJSON, int) {
	b.e.t.Helper()
	var m membersJSON
	st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/members", brandID), nil, &m)
	return m, st
}

func (b *browser) revoke(brandID, invitationID int64) int {
	b.e.t.Helper()
	return b.do("DELETE", fmt.Sprintf("/api/v1/brands/%d/invitations/%d", brandID, invitationID), nil, nil)
}

// accept accepts the Invitation behind link as a new person who sets a password.
func (b *browser) accept(link, password string) int {
	b.e.t.Helper()
	return b.do("POST", "/api/v1/invitations/accept", map[string]string{"token": tokenFrom(b.e.t, link), "password": password}, nil)
}

// claim accepts the Invitation behind link on the signed-in account.
func (b *browser) claim(link string) int {
	b.e.t.Helper()
	return b.do("POST", "/api/v1/invitations/claim", map[string]string{"token": tokenFrom(b.e.t, link)}, nil)
}

// memberRoles returns "email:role,role" for each member of the Brand, as the Agency Admin sees them.
func (b *browser) memberRoles(brandID int64) []string {
	b.e.t.Helper()
	m, st := b.members(brandID)
	if st != http.StatusOK {
		b.e.t.Fatalf("members: status %d", st)
	}
	var out []string
	for _, p := range m.Members {
		out = append(out, p.Email+":"+strings.Join(p.Roles, ","))
	}
	return out
}

// joined invites email to the Brand through inviter, accepts the link with a new password and signs the person in.
func (e *env) joined(inviter *browser, brandID int64, email, role string) *browser {
	e.t.Helper()
	b := e.browser()
	if st := b.accept(inviter.mustInvite(brandID, email, role).Link, adminPassword); st != http.StatusNoContent {
		e.t.Fatalf("accept for %s: status %d", email, st)
	}
	if st := b.signIn(email, adminPassword); st != http.StatusOK {
		e.t.Fatalf("sign in %s: status %d", email, st)
	}
	return b
}

func TestAgencyAdminInvitesAnEditorWhoAcceptsWithAPassword(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")

	inv := admin.mustInvite(brand.ID, " Editor@Agency.Test ", "editor")
	if inv.Email != "editor@agency.test" || inv.Role != "editor" || inv.Status != "pending" {
		t.Fatalf("created Invitation %+v", inv)
	}
	if !strings.HasPrefix(inv.Link, e.srv.URL+"/invitation#") {
		t.Fatalf("link %q does not start with the app's invitation page", inv.Link)
	}

	invitee := e.browser()
	var shown struct {
		Email, Role, BrandName string
		AccountExists          bool
	}
	if st := invitee.do("POST", "/api/v1/invitations/lookup", map[string]string{"token": tokenFrom(t, inv.Link)}, &shown); st != http.StatusOK ||
		shown.Email != "editor@agency.test" || shown.Role != "editor" || shown.BrandName != "Kopi Pagi" || shown.AccountExists {
		t.Fatalf("lookup: status %d, %+v", st, shown)
	}
	if st := invitee.accept(inv.Link, adminPassword); st != http.StatusNoContent {
		t.Fatalf("accept: status %d", st)
	}
	if st := invitee.signIn("editor@agency.test", adminPassword); st != http.StatusOK {
		t.Fatalf("sign in after accepting: status %d", st)
	}

	if got := admin.memberRoles(brand.ID); !slices.Equal(got, []string{"editor@agency.test:editor"}) {
		t.Fatalf("members %v, want the Editor", got)
	}
	m, _ := admin.members(brand.ID)
	if len(m.Invitations) != 1 || m.Invitations[0].Status != "accepted" || m.Invitations[0].Link != "" {
		t.Fatalf("Invitations %+v, want one accepted and no link", m.Invitations)
	}
}

func TestWhoMayInviteWhichRoleOnWhichBrand(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")
	client := admin.createClient("Kopi Lereng")
	mine := am.createBrand(client.ID, "Kopi Pagi")
	others := admin.createBrand(client.ID, "Kopi Senja")
	editor := e.joined(admin, mine.ID, "editor@agency.test", "editor")

	// An Agency Admin invites every role to any Brand, assigned or not.
	for _, role := range []string{"account_manager", "editor", "qc_reviewer", "publisher", "brand_approver", "client_viewer"} {
		if _, st := admin.invite(others.ID, role+"@client.test", role); st != http.StatusCreated {
			t.Errorf("Agency Admin invites %s: status %d, want 201", role, st)
		}
	}
	// An Account Manager invites every role but the Agency-level one, on a Brand they hold an assignment on.
	for _, role := range []string{"editor", "qc_reviewer", "publisher", "brand_approver", "client_viewer"} {
		if _, st := am.invite(mine.ID, role+"@client.test", role); st != http.StatusCreated {
			t.Errorf("Account Manager invites %s: status %d, want 201", role, st)
		}
	}
	if m, _ := am.members(mine.ID); !slices.Equal(m.InvitableRoles, []string{"editor", "qc_reviewer", "publisher", "brand_approver", "client_viewer"}) {
		t.Errorf("Account Manager's invitable roles %v", m.InvitableRoles)
	}
	if _, st := am.invite(mine.ID, "boss@agency.test", "account_manager"); st != http.StatusForbidden {
		t.Errorf("Account Manager grants account_manager: status %d, want 403", st)
	}
	// A Brand the Account Manager has no assignment on does not exist for them.
	if _, st := am.invite(others.ID, "x@client.test", "editor"); st != http.StatusNotFound {
		t.Errorf("Account Manager invites on an unassigned Brand: status %d, want 404", st)
	}
	if _, st := am.members(others.ID); st != http.StatusNotFound {
		t.Errorf("Account Manager lists members of an unassigned Brand: status %d, want 404", st)
	}
	if _, st := admin.invite(9999, "x@client.test", "editor"); st != http.StatusNotFound {
		t.Errorf("invite to a missing Brand: status %d, want 404", st)
	}
	// Other roles on the Brand may not invite or see Invitations; a Brand they are not on does not exist.
	if _, st := editor.invite(mine.ID, "x@client.test", "editor"); st != http.StatusForbidden {
		t.Errorf("Editor invites: status %d, want 403", st)
	}
	if _, st := editor.members(mine.ID); st != http.StatusForbidden {
		t.Errorf("Editor lists members: status %d, want 403", st)
	}
	if _, st := editor.invite(others.ID, "x@client.test", "editor"); st != http.StatusNotFound {
		t.Errorf("Editor invites on another Brand: status %d, want 404", st)
	}
	// Another Account Manager's assignment on a different Brand grants nothing here.
	amB := e.signedIn("am-b@agency.test", "account_manager")
	if _, st := amB.invite(mine.ID, "x@client.test", "editor"); st != http.StatusNotFound {
		t.Errorf("another Account Manager invites: status %d, want 404", st)
	}
	if _, st := e.browser().invite(mine.ID, "x@client.test", "editor"); st != http.StatusUnauthorized {
		t.Errorf("signed-out invite: status %d, want 401", st)
	}
	for _, bad := range []struct{ email, role string }{{"not-an-email", "editor"}, {"a@b.test", "agency_admin"}, {"a@b.test", ""}} {
		if _, st := admin.invite(mine.ID, bad.email, bad.role); st != http.StatusBadRequest {
			t.Errorf("invite %+v: status %d, want 400", bad, st)
		}
	}
}

func TestAccountManagerRevokesOnlyInvitationsTheyMayGrant(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")
	brand := am.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	editor := e.joined(am, brand.ID, "editor@agency.test", "editor")

	adminOnly := admin.mustInvite(brand.ID, "boss@agency.test", "account_manager")
	if st := am.revoke(brand.ID, adminOnly.ID); st != http.StatusForbidden {
		t.Errorf("Account Manager revokes an account_manager Invitation: status %d, want 403", st)
	}
	if st := editor.revoke(brand.ID, adminOnly.ID); st != http.StatusForbidden {
		t.Errorf("Editor revokes: status %d, want 403", st)
	}
	if st := am.revoke(brand.ID, am.mustInvite(brand.ID, "v@client.test", "client_viewer").ID); st != http.StatusNoContent {
		t.Errorf("Account Manager revokes a Client Viewer Invitation: status %d, want 204", st)
	}
	if m, _ := admin.members(brand.ID); m.Invitations[1].Status != "pending" {
		t.Errorf("a refused revoke changed the Invitation to %q", m.Invitations[1].Status)
	}
}

func TestOnlyAnAgencyAdminGrantsTheAgencyLevelAccountManagerRole(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")

	am := e.joined(admin, brand.ID, "new-am@agency.test", "account_manager")
	var s sessionBody
	if st := am.do("GET", "/api/v1/session", nil, &s); st != http.StatusOK || s.User.AgencyRole != "account_manager" {
		t.Fatalf("session: status %d, %+v, want the Agency-level Account Manager role", st, s.User)
	}
	// The new Account Manager works on the Brand they were assigned to: they may now invite there.
	if _, st := am.invite(brand.ID, "ed@agency.test", "editor"); st != http.StatusCreated {
		t.Errorf("new Account Manager invites an Editor: status %d, want 201", st)
	}

	// An existing user without an Agency-level role gains it by claiming the Invitation; an Agency Admin is refused, since an Agency Admin cannot also be an Account Manager.
	editor := e.joined(admin, brand.ID, "editor@agency.test", "editor")
	if st := editor.claim(admin.mustInvite(brand.ID, "editor@agency.test", "account_manager").Link); st != http.StatusNoContent {
		t.Fatalf("claim: status %d", st)
	}
	if st := editor.do("GET", "/api/v1/session", nil, &s); st != http.StatusOK || s.User.AgencyRole != "account_manager" {
		t.Errorf("after claiming: %+v, want account_manager", s.User)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action = 'user.agency_role_granted'`); n != 1 {
		t.Errorf("%d agency_role_granted audit events, want 1 (the claim that gave the Editor the role)", n)
	}
	assignments := e.count(`SELECT count(*) FROM brand_assignments`)
	if st := admin.claim(admin.mustInvite(brand.ID, adminEmail, "account_manager").Link); st != http.StatusConflict || !strings.Contains(admin.body, "assignment_not_allowed") {
		t.Fatalf("admin claim: status %d %s, want 409 assignment_not_allowed", st, admin.body)
	}
	if after := e.count(`SELECT count(*) FROM brand_assignments`); after != assignments {
		t.Errorf("a refused claim by an Agency Admin changed assignments from %d to %d", assignments, after)
	}
	if st := admin.do("GET", "/api/v1/session", nil, &s); st != http.StatusOK || s.User.AgencyRole != "agency_admin" {
		t.Errorf("an Agency Admin claiming account_manager: %+v, want agency_admin kept", s.User)
	}
}

func TestInvitationTokenIsSingleUseHashedExpiringAndRevocable(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")

	inv := admin.mustInvite(brand.ID, "a@client.test", "editor")
	token := tokenFrom(t, inv.Link)
	if got, err := time.Parse(time.RFC3339Nano, inv.ExpiresAt); err != nil || !got.Equal(e.clock.Add(48*time.Hour)) {
		t.Errorf("expires at %s (%v), want 48 hours from %s", inv.ExpiresAt, err, e.clock)
	}
	if e.count(`SELECT count(*) FROM invitations WHERE token_hash = sha256($1::bytea)`, token) != 1 {
		t.Error("the Invitation is not stored under the SHA-256 digest of its token")
	}
	if len(token) < 43 {
		t.Errorf("token %q is shorter than 256 bits", token)
	}

	other := admin.mustInvite(brand.ID, "b@client.test", "editor")
	if tokenFrom(t, other.Link) == token {
		t.Error("two Invitations share a token")
	}

	// Revoked while pending: the link stops working and nothing is created.
	if st := admin.revoke(brand.ID, inv.ID); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	if st := e.browser().accept(inv.Link, adminPassword); st != http.StatusConflict {
		t.Errorf("accept a revoked Invitation: status %d, want 409", st)
	}
	if st := admin.revoke(brand.ID, inv.ID); st != http.StatusConflict {
		t.Errorf("revoke twice: status %d, want 409", st)
	}
	if st := admin.revoke(brand.ID, 9999); st != http.StatusNotFound {
		t.Errorf("revoke a missing Invitation: status %d, want 404", st)
	}

	// One second before the 48 hours are up the link still works; at 48 hours it does not.
	late := admin.mustInvite(brand.ID, "late@client.test", "editor")
	e.clock = e.clock.Add(48*time.Hour - time.Second)
	third := e.browser()
	if st := third.accept(other.Link, adminPassword); st != http.StatusNoContent {
		t.Errorf("accept just before expiry: status %d, want 204", st)
	}
	e.clock = e.clock.Add(time.Second)
	admin.signIn(adminEmail, adminPassword) // the jump in time ended the session
	if st := e.browser().accept(late.Link, adminPassword); st != http.StatusConflict {
		t.Errorf("accept an expired Invitation: status %d, want 409", st)
	}
	if st := admin.revoke(brand.ID, late.ID); st != http.StatusConflict {
		t.Errorf("revoke an expired Invitation: status %d, want 409", st)
	}
	if st := third.accept(other.Link, adminPassword); st != http.StatusConflict {
		t.Errorf("accept twice: status %d, want 409", st)
	}
	if st := admin.revoke(brand.ID, other.ID); st != http.StatusConflict {
		t.Errorf("revoke an accepted Invitation: status %d, want 409", st)
	}

	// Accepted, expired and revoked all show on the Brand, newest first.
	m, _ := admin.members(brand.ID)
	var got []string
	for _, i := range m.Invitations {
		got = append(got, i.Email+":"+i.Status)
		if i.Link != "" {
			t.Errorf("the list shows a link for %s", i.Email)
		}
	}
	if want := []string{"late@client.test:expired", "b@client.test:accepted", "a@client.test:revoked"}; !slices.Equal(got, want) {
		t.Errorf("Invitations %v, want %v", got, want)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email IN ('a@client.test', 'late@client.test')`); n != 0 {
		t.Errorf("%d accounts exist for refused Invitations, want 0", n)
	}
}

func TestExistingUserClaimsAnInvitationWhileSignedInWithItsEmail(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	client := admin.createClient("Kopi Lereng")
	one, two := admin.createBrand(client.ID, "Kopi Pagi"), admin.createBrand(client.ID, "Kopi Senja")
	editor := e.joined(admin, one.ID, "editor@agency.test", "editor")
	stranger := e.joined(admin, one.ID, "stranger@agency.test", "client_viewer")

	second := admin.mustInvite(two.ID, "editor@agency.test", "qc_reviewer")
	var shown struct {
		AccountExists bool
		BrandName     string
	}
	if st := e.browser().do("POST", "/api/v1/invitations/lookup", map[string]string{"token": tokenFrom(t, second.Link)}, &shown); st != http.StatusOK || !shown.AccountExists || shown.BrandName != "Kopi Senja" {
		t.Fatalf("lookup: status %d, %+v", st, shown)
	}
	// A password cannot create a second account for the email.
	if st := e.browser().accept(second.Link, adminPassword); st != http.StatusConflict {
		t.Errorf("accept with a password for an existing account: status %d, want 409", st)
	}
	if st := e.browser().claim(second.Link); st != http.StatusUnauthorized {
		t.Errorf("claim signed out: status %d, want 401", st)
	}
	before := e.count(`SELECT count(*) FROM brand_assignments`)
	if st := stranger.claim(second.Link); st != http.StatusForbidden || !strings.Contains(stranger.body, "invitation_wrong_email") {
		t.Errorf("claim with another account: status %d %s, want 403 invitation_wrong_email", st, stranger.body)
	}
	if after := e.count(`SELECT count(*) FROM brand_assignments`); after != before {
		t.Errorf("a refused claim changed assignments from %d to %d", before, after)
	}

	if st := editor.claim(second.Link); st != http.StatusNoContent {
		t.Fatalf("claim: status %d", st)
	}
	if got := admin.memberRoles(two.ID); !slices.Equal(got, []string{"editor@agency.test:qc_reviewer"}) {
		t.Errorf("members of the second Brand %v", got)
	}
	if st := editor.claim(second.Link); st != http.StatusConflict {
		t.Errorf("claim twice: status %d, want 409", st)
	}

	// One user holds several roles in one Brand.
	if st := editor.claim(admin.mustInvite(one.ID, "editor@agency.test", "qc_reviewer").Link); st != http.StatusNoContent {
		t.Fatalf("claim a second role: status %d", st)
	}
	want := []string{"editor@agency.test:editor,qc_reviewer", "stranger@agency.test:client_viewer"}
	if got := admin.memberRoles(one.ID); !slices.Equal(got, want) {
		t.Errorf("members of the first Brand %v", got)
	}
	// Claiming a role already held changes nothing and still uses the Invitation up.
	if st := editor.claim(admin.mustInvite(one.ID, "editor@agency.test", "editor").Link); st != http.StatusNoContent {
		t.Errorf("claim a role already held: status %d, want 204", st)
	}
	if got := admin.memberRoles(one.ID); !slices.Equal(got, want) {
		t.Errorf("members after re-claiming %v", got)
	}
}

func TestRefusedInvitationsChangeNothing(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	editor := e.joined(admin, brand.ID, "editor@agency.test", "editor")
	revoked := admin.mustInvite(brand.ID, "editor@agency.test", "qc_reviewer")
	admin.revoke(brand.ID, revoked.ID)
	expired := admin.mustInvite(brand.ID, "editor@agency.test", "publisher")
	e.clock = e.clock.Add(48 * time.Hour)
	editor.signIn("editor@agency.test", adminPassword) // the jump in time ended the session

	snapshot := func() [3]int {
		return [3]int{e.count(`SELECT count(*) FROM users`), e.count(`SELECT count(*) FROM brand_assignments`), e.count(`SELECT count(*) FROM invitations WHERE accepted_at IS NOT NULL`)}
	}
	before := snapshot()
	for name, link := range map[string]string{"revoked": revoked.Link, "expired": expired.Link} {
		if st := editor.claim(link); st != http.StatusConflict {
			t.Errorf("claim %s: status %d, want 409", name, st)
		}
	}
	if st := editor.do("POST", "/api/v1/invitations/claim", map[string]string{"token": "not-a-token"}, nil); st != http.StatusNotFound {
		t.Errorf("claim an unknown token: status %d, want 404", st)
	}
	if after := snapshot(); after != before {
		t.Errorf("refused Invitations changed users, assignments, accepted from %v to %v", before, after)
	}
}

// The acceptance's audit event is the last write; failing it must undo the account and the assignment too.
func TestAcceptingAnInvitationIsAtomic(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	editor := e.joined(admin, brand.ID, "editor@agency.test", "editor")
	newcomer := admin.mustInvite(brand.ID, "new@agency.test", "editor")
	claimable := admin.mustInvite(brand.ID, "editor@agency.test", "qc_reviewer")

	for _, sql := range []string{
		`CREATE FUNCTION fail_acceptance_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$`,
		`CREATE TRIGGER fail_acceptance_audit BEFORE INSERT ON audit_events FOR EACH ROW
			WHEN (NEW.action = 'invitation.accepted') EXECUTE FUNCTION fail_acceptance_audit()`,
	} {
		if _, err := e.pool.Exec(e.t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { e.pool.Exec(context.Background(), `DROP FUNCTION fail_acceptance_audit() CASCADE`) })
	assignments := e.count(`SELECT count(*) FROM brand_assignments`)

	if st := e.browser().accept(newcomer.Link, adminPassword); st != http.StatusInternalServerError {
		t.Errorf("accept: status %d, want 500", st)
	}
	if st := editor.claim(claimable.Link); st != http.StatusInternalServerError {
		t.Errorf("claim: status %d, want 500", st)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'new@agency.test'`); n != 0 {
		t.Errorf("a failed acceptance left %d user(s)", n)
	}
	if n := e.count(`SELECT count(*) FROM brand_assignments`); n != assignments {
		t.Errorf("assignments changed from %d to %d after failed acceptances", assignments, n)
	}
	if n := e.count(`SELECT count(*) FROM invitations WHERE accepted_at IS NOT NULL AND email = 'new@agency.test'`); n != 0 {
		t.Errorf("%d Invitations marked accepted after a failed acceptance", n)
	}
}

func TestInvitationEventsAreAuditedWithoutSecrets(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi")
	revoked := admin.mustInvite(brand.ID, "gone@client.test", "editor")
	admin.revoke(brand.ID, revoked.ID)
	joiner := e.browser()
	link := admin.mustInvite(brand.ID, "new@client.test", "editor").Link
	joiner.accept(link, adminPassword)
	joiner.signIn("new@client.test", adminPassword)

	rows, err := e.pool.Query(e.t.Context(), `SELECT action, brand_id = $1 FROM audit_events
		WHERE action LIKE 'invitation.%' OR action = 'brand_assignment.granted' ORDER BY id`, brand.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action string
		var inBrand *bool
		if err := rows.Scan(&action, &inBrand); err != nil {
			t.Fatal(err)
		}
		if inBrand != nil && *inBrand {
			action += "@brand"
		}
		got = append(got, action)
	}
	want := "invitation.issued invitation.accepted invitation.created@brand invitation.revoked@brand invitation.created@brand brand_assignment.granted@brand invitation.accepted@brand"
	if strings.Join(got, " ") != want {
		t.Errorf("audit events %q, want %q", strings.Join(got, " "), want)
	}

	// No event holds a token, a password or a session identifier.
	var dump string
	if err := e.pool.QueryRow(e.t.Context(), `SELECT string_agg(a::text, ' ') FROM audit_events a`).Scan(&dump); err != nil {
		t.Fatal(err)
	}
	var cookie string
	u, _ := url.Parse(e.srv.URL)
	for _, c := range joiner.c.Jar.Cookies(u) {
		cookie = c.Value
	}
	for name, secret := range map[string]string{"token": tokenFrom(t, link), "password": adminPassword, "session": cookie} {
		if secret == "" || strings.Contains(dump, secret) {
			t.Errorf("audit trail holds the %s (or the test had none): %q", name, secret)
		}
	}
}
