package api_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"
)

// Ticket #261: giving someone the Brand Approver or Publisher role can also select them in the Brand Mandate, always as a new
// version and only by someone who may manage the mandate.

func (b *browser) grantAndSelect(brandID int64, email, role string) int {
	b.e.t.Helper()
	return b.do("POST", fmt.Sprintf("/api/v1/brands/%d/assignments", brandID), map[string]any{"email": email, "role": role, "selectInMandate": true}, nil)
}

func (b *browser) inviteAndSelect(brandID int64, email, role string) (invitationJSON, int) {
	b.e.t.Helper()
	var inv invitationJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/invitations", brandID), map[string]any{"email": email, "role": role, "selectInMandate": true}, &inv)
	return inv, st
}

func emailsOf(people []personJSON) []string {
	out := []string{}
	for _, p := range people {
		out = append(out, p.Email)
	}
	slices.Sort(out)
	return out
}

// wantMandate checks the version in force and whom it selects.
func (b *browser) wantMandate(brandID int64, version int, approvers, publishers []string) mandateVersionJSON {
	b.e.t.Helper()
	v, st := b.mandate(brandID)
	if st != http.StatusOK || v.Version.Version != version || !slices.Equal(emailsOf(v.Version.BrandApprovers), approvers) || !slices.Equal(emailsOf(v.Version.Publishers), publishers) {
		b.e.t.Errorf("mandate: status %d, version %d, approvers %v, publishers %v; want version %d, %v, %v", st, v.Version.Version,
			emailsOf(v.Version.BrandApprovers), emailsOf(v.Version.Publishers), version, approvers, publishers)
	}
	return v.Version
}

func TestAssigningARoleCanSelectThePersonInTheMandateAsANewVersion(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Acme").ID, "Aurora")
	manager := e.joined(admin, brand.ID, "am@agency.test", "account_manager")
	e.joined(admin, brand.ID, "ana@agency.test", "editor")
	e.joined(admin, brand.ID, "budi@agency.test", "editor")
	none := []string{}

	if st := manager.grant(brand.ID, "ana@agency.test", "publisher"); st != http.StatusNoContent {
		t.Fatalf("grant: status %d", st)
	}
	manager.wantMandate(brand.ID, 1, none, none) // nobody is selected without being asked for

	custom := defaultMandate(1)
	custom.ApprovalPolicy, custom.SegregationOfDuties, custom.AutoPublication, custom.GenerationLimit.TalkingTakes = "all", true, true, 5
	if _, st := manager.putMandate(brand.ID, custom); st != http.StatusOK {
		t.Fatalf("change mandate: status %d", st)
	}
	if st := manager.grantAndSelect(brand.ID, "budi@agency.test", "publisher"); st != http.StatusNoContent {
		t.Fatalf("grant and select a Publisher: status %d, %s", st, manager.body)
	}
	v := manager.wantMandate(brand.ID, 3, none, []string{"budi@agency.test"})
	if v.CreatedBy == nil || *v.CreatedBy != "am@agency.test" || v.ApprovalPolicy != "all" || !v.SegregationOfDuties || !v.AutoPublication || !v.ApprovalAndQCRequired || v.GenerationLimit != custom.GenerationLimit {
		t.Errorf("only the selection may change: %+v", v)
	}
	if st := manager.grantAndSelect(brand.ID, "ana@agency.test", "brand_approver"); st != http.StatusNoContent {
		t.Fatalf("grant and select a Brand Approver: status %d, %s", st, manager.body)
	}
	manager.wantMandate(brand.ID, 4, []string{"ana@agency.test"}, []string{"budi@agency.test"})
	if ev := admin.mustAudit(fmt.Sprintf("brandId=%d&action=brand_mandate.changed", brand.ID)).Events; len(ev) != 3 || ev[0].Metadata["version"] != "4" || ev[0].Metadata["changed"] != "brandApprovers" || *ev[0].ActorEmail != "am@agency.test" {
		t.Errorf("audit: %+v", ev)
	}

	// Someone the mandate still names gets the role back without another version.
	if st := manager.unassign(brand.ID, e.userID("budi@agency.test"), "publisher"); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	if st := manager.grantAndSelect(brand.ID, "budi@agency.test", "publisher"); st != http.StatusNoContent {
		t.Fatalf("grant again: status %d", st)
	}
	manager.wantMandate(brand.ID, 4, []string{"ana@agency.test"}, []string{"budi@agency.test"})

	// Refused as a whole: neither the role nor the selection is recorded.
	before := admin.memberRoles(brand.ID)
	if st := admin.grantAndSelect(brand.ID, "ana@agency.test", "client_viewer"); st != http.StatusBadRequest {
		t.Errorf("select a Client Viewer: status %d, want 400", st)
	}
	if st := admin.grantAndSelect(brand.ID, "budi@agency.test", "brand_approver"); st != http.StatusForbidden {
		t.Errorf("an Agency Admin may not manage the mandate: status %d, want 403", st)
	}
	if after := admin.memberRoles(brand.ID); !slices.Equal(after, before) {
		t.Errorf("a refused grant changed the roles: %v, want %v", after, before)
	}
	manager.wantMandate(brand.ID, 4, []string{"ana@agency.test"}, []string{"budi@agency.test"})

	// The next version leaves out whoever lost the role, so granting it again without the offer selects nobody.
	e.joined(admin, brand.ID, "citra@agency.test", "editor")
	if st := manager.unassign(brand.ID, e.userID("budi@agency.test"), "publisher"); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	if st := manager.grantAndSelect(brand.ID, "citra@agency.test", "publisher"); st != http.StatusNoContent {
		t.Fatalf("grant and select another Publisher: status %d, %s", st, manager.body)
	}
	if st := manager.grant(brand.ID, "budi@agency.test", "publisher"); st != http.StatusNoContent {
		t.Fatalf("grant without selecting: status %d", st)
	}
	manager.wantMandate(brand.ID, 5, []string{"ana@agency.test"}, []string{"citra@agency.test"})
}

// A mandate change locks the Brand, then its author through the foreign key. Accepting must not hold the inviter while it
// waits for the Brand, or the two deadlock.
func TestAcceptingAnInvitationDoesNotDeadlockWithAMandateChangeByItsInviter(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Acme").ID, "Aurora")
	manager := e.joined(admin, brand.ID, "am@agency.test", "account_manager")
	inv, st := manager.inviteAndSelect(brand.ID, "publisher@agency.test", "publisher")
	if st != http.StatusCreated {
		t.Fatalf("invite: status %d, %s", st, manager.body)
	}

	tx, err := e.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var pid int
	if err := tx.QueryRow(t.Context(), `SELECT pg_backend_pid() FROM brands WHERE id = $1 FOR NO KEY UPDATE`, brand.ID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	accepted, invitee := make(chan int, 1), e.browser()
	go func() { accepted <- invitee.accept(inv.Link, adminPassword) }()
	for deadline := time.Now().Add(30 * time.Second); e.count(`SELECT count(*) FROM pg_stat_activity WHERE $1::int = ANY(pg_blocking_pids(pid))`, pid) == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the acceptance never waited for the Brand")
		}
	}
	if _, err := tx.Exec(t.Context(), `SELECT 1 FROM users WHERE id = $1 FOR KEY SHARE NOWAIT`, e.userID("am@agency.test")); err != nil {
		t.Errorf("the waiting acceptance holds the inviter: %v", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := <-accepted; st != http.StatusNoContent {
		t.Errorf("accept: status %d", st)
	}
	manager.wantMandate(brand.ID, 2, []string{}, []string{"publisher@agency.test"})
}

func TestParallelSelectionsAllEndUpInTheMandate(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Acme").ID, "Aurora")
	e.joined(admin, brand.ID, "am@agency.test", "account_manager")
	emails := []string{"p1@agency.test", "p2@agency.test", "p3@agency.test", "p4@agency.test"}
	managers := make([]*browser, len(emails))
	for i, email := range emails {
		e.joined(admin, brand.ID, email, "editor")
		managers[i] = e.browser()
		managers[i].signIn("am@agency.test", adminPassword)
	}
	statuses := make([]int, len(emails))
	var wg sync.WaitGroup
	for i, email := range emails {
		wg.Go(func() { statuses[i] = managers[i].grantAndSelect(brand.ID, email, "publisher") })
	}
	wg.Wait()
	if !slices.Equal(statuses, []int{204, 204, 204, 204}) {
		t.Errorf("statuses %v", statuses)
	}
	managers[0].wantMandate(brand.ID, 5, []string{}, emails)
}

func TestAnInvitationCanSelectThePersonInTheMandateOnceAccepted(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brand := admin.createBrand(admin.createClient("Acme").ID, "Aurora")
	manager := e.joined(admin, brand.ID, "am@agency.test", "account_manager")
	editor := e.joined(admin, brand.ID, "editor@agency.test", "editor")
	none := []string{}
	mustInvite := func(who *browser, email, role string) string {
		t.Helper()
		inv, st := who.inviteAndSelect(brand.ID, email, role)
		if st != http.StatusCreated {
			t.Fatalf("invite %s: status %d, %s", email, st, who.body)
		}
		return inv.Link
	}

	// A new account.
	link := mustInvite(manager, "approver@agency.test", "brand_approver")
	manager.wantMandate(brand.ID, 1, none, none) // nothing changes until the person joins
	if st := e.browser().accept(link, adminPassword); st != http.StatusNoContent {
		t.Fatalf("accept: status %d", st)
	}
	if v := manager.wantMandate(brand.ID, 2, []string{"approver@agency.test"}, none); v.CreatedBy == nil || *v.CreatedBy != "am@agency.test" {
		t.Errorf("the version belongs to the person who chose it: %+v", v)
	}
	// An existing account claims it.
	if st := editor.claim(mustInvite(manager, "editor@agency.test", "publisher")); st != http.StatusNoContent {
		t.Fatalf("claim: status %d", st)
	}
	manager.wantMandate(brand.ID, 3, []string{"approver@agency.test"}, []string{"editor@agency.test"})

	if _, st := manager.inviteAndSelect(brand.ID, "x@agency.test", "editor"); st != http.StatusBadRequest {
		t.Errorf("select an Editor: status %d, want 400", st)
	}
	if _, st := admin.inviteAndSelect(brand.ID, "x@agency.test", "publisher"); st != http.StatusForbidden {
		t.Errorf("an Agency Admin may not manage the mandate: status %d, want 403", st)
	}

	// The inviter must still be allowed to manage the mandate when the Invitation is accepted; the role is granted either way.
	second := e.joined(admin, brand.ID, "am2@agency.test", "account_manager")
	third := e.joined(admin, brand.ID, "am3@agency.test", "account_manager")
	fromRevoked, fromDisabled := mustInvite(second, "late1@agency.test", "publisher"), mustInvite(third, "late2@agency.test", "publisher")
	if st := admin.unassign(brand.ID, e.userID("am2@agency.test"), "account_manager"); st != http.StatusNoContent {
		t.Fatalf("revoke: status %d", st)
	}
	if st := admin.disable(e.userID("am3@agency.test")); st != http.StatusNoContent {
		t.Fatalf("disable: status %d", st)
	}
	for _, link := range []string{fromRevoked, fromDisabled} {
		if st := e.browser().accept(link, adminPassword); st != http.StatusNoContent {
			t.Fatalf("accept: status %d", st)
		}
	}
	manager.wantMandate(brand.ID, 3, []string{"approver@agency.test"}, []string{"editor@agency.test"})
	if roles := admin.memberRoles(brand.ID); !slices.Contains(roles, "late1@agency.test:publisher") || !slices.Contains(roles, "late2@agency.test:publisher") {
		t.Errorf("members %v", roles)
	}

	// Staff and an unselected Brand Approver read whom to ask for a change: the Account Managers still active on the Brand.
	if v, st := editor.mandate(brand.ID); st != http.StatusOK || !slices.Equal(v.AccountManagers, []string{"am@agency.test"}) {
		t.Errorf("account managers: status %d, %v", st, v.AccountManagers)
	}
	unselected := e.joined(admin, brand.ID, "approver2@agency.test", "brand_approver")
	if v, st := unselected.mandate(brand.ID); st != http.StatusOK || !slices.Equal(v.AccountManagers, []string{"am@agency.test"}) {
		t.Errorf("unselected Brand Approver: status %d, %v", st, v.AccountManagers)
	}
	change := defaultMandate(3)
	change.BrandApproverIDs = []int64{e.userID("approver2@agency.test")}
	if _, st := manager.putMandate(brand.ID, change); st != http.StatusOK {
		t.Fatalf("select the Brand Approver: status %d", st)
	}
	for name, b := range map[string]*browser{"selected Brand Approver": unselected, "Client Viewer": e.joined(admin, brand.ID, "viewer@agency.test", "client_viewer")} {
		if v, st := b.mandate(brand.ID); st != http.StatusOK || len(v.AccountManagers) != 0 {
			t.Errorf("%s reads staff emails: status %d, %v", name, st, v.AccountManagers)
		}
	}
}
