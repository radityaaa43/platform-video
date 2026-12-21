package api_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/instagram"
)

// Ticket #32: a Brand's Instagram account is connected through OAuth. The authorization server is instagram.Fake behind a real
// HTTP listener, so the whole flow (login redirect, callback, code exchange, long-lived token, account name) runs over HTTP.

type connectedAccountJSON struct {
	accountJSON
	TokenExpiresAt *time.Time `json:"tokenExpiresAt"`
}

// connectionEnv is an env whose Instagram is a Fake, with the key that encrypts tokens.
type connectionEnv struct {
	*env
	fake *instagram.Fake
}

var testTokenKey = bytes.Repeat([]byte{7}, 32)

func newConnectionEnv(t *testing.T) *connectionEnv {
	t.Helper()
	fake := &instagram.Fake{Username: "Lumbung.Oat"}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	e := newEnv(t, func(c *api.Config) {
		c.Instagram = fake.Client(srv.URL, nil)
		c.TokenKey = testTokenKey
	})
	return &connectionEnv{env: e, fake: fake}
}

// brandPeople is a Brand with an Account Manager, a Publisher, an Editor and a Client Viewer.
func (e *connectionEnv) brandPeople() (brandID int64, admin, manager, publisher, editor, viewer *browser) {
	e.t.Helper()
	admin = e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brandID = admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi").ID
	manager = e.joined(admin, brandID, "manager@agency.test", "account_manager")
	publisher = e.joined(admin, brandID, "publisher@agency.test", "publisher")
	editor = e.joined(admin, brandID, "editor@agency.test", "editor")
	viewer = e.joined(admin, brandID, "viewer@kopi.test", "client_viewer")
	return brandID, admin, manager, publisher, editor, viewer
}

// noFollow sends a GET with b's cookies and does not follow a redirect; it returns the status and Location.
func (b *browser) noFollow(rawURL string) (int, string) {
	b.e.t.Helper()
	c := *b.c
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, _ := http.NewRequest("GET", rawURL, nil)
	res, err := c.Do(req)
	if err != nil {
		b.e.t.Fatal(err)
	}
	defer res.Body.Close()
	if strings.HasPrefix(rawURL, b.e.srv.URL) {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		b.body, b.header = buf.String(), res.Header
		b.e.checkContract(req, res, buf.Bytes())
	}
	return res.StatusCode, res.Header.Get("Location")
}

// startConnection posts "Hubungkan Instagram" and returns the Instagram login address.
func (b *browser) startConnection(brandID int64) (string, int) {
	b.e.t.Helper()
	var out struct {
		AuthorizationURL string `json:"authorizationUrl"`
	}
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/instagram-connections", brandID), nil, &out)
	return out.AuthorizationURL, st
}

// approve does what the person does at Instagram: opens the login, which sends them back to the app with a code. It returns
// the callback address, still pointing at the app.
func (b *browser) approve(loginURL string) string {
	b.e.t.Helper()
	st, location := b.noFollow(loginURL)
	if st != http.StatusFound || !strings.Contains(location, "code=") {
		b.e.t.Fatalf("Instagram login: status %d, Location %q", st, location)
	}
	return location
}

// connect runs the whole flow and returns the status and Location of the callback.
func (b *browser) connect(brandID int64) (int, string) {
	b.e.t.Helper()
	login, st := b.startConnection(brandID)
	if st != http.StatusCreated {
		b.e.t.Fatalf("start: status %d, %s", st, b.body)
	}
	return b.noFollow(b.approve(login))
}

func (b *browser) renew(brandID, accountID int64) (connectedAccountJSON, int) {
	b.e.t.Helper()
	var a connectedAccountJSON
	st := b.do("POST", fmt.Sprintf("/api/v1/brands/%d/accounts/%d/connection/renewals", brandID, accountID), nil, &a)
	return a, st
}

func (b *browser) revokeConnection(brandID, accountID int64) int {
	b.e.t.Helper()
	return b.do("DELETE", fmt.Sprintf("/api/v1/brands/%d/accounts/%d/connection", brandID, accountID), nil, nil)
}

func (b *browser) connectedAccounts(brandID int64) ([]connectedAccountJSON, bool) {
	b.e.t.Helper()
	var out struct {
		CanConnect bool                   `json:"canConnect"`
		Accounts   []connectedAccountJSON `json:"accounts"`
	}
	if st := b.do("GET", fmt.Sprintf("/api/v1/brands/%d/accounts", brandID), nil, &out); st != http.StatusOK {
		b.e.t.Fatalf("accounts: status %d", st)
	}
	return out.Accounts, out.CanConnect
}

func TestAnAccountManagerConnectsInstagramThroughOAuth(t *testing.T) {
	e := newConnectionEnv(t)
	brandID, admin, manager, publisher, editor, viewer := e.brandPeople()

	st, location := manager.connect(brandID)
	if want := fmt.Sprintf("/brands/%d/settings?instagram=connected", brandID); st != http.StatusSeeOther || location != want {
		t.Fatalf("callback: status %d, Location %q, want %q", st, location, want)
	}
	accounts, canConnect := manager.connectedAccounts(brandID)
	if len(accounts) != 1 || !canConnect {
		t.Fatalf("accounts %+v, canConnect %v", accounts, canConnect)
	}
	a := accounts[0]
	// The name is Instagram's, spelling included, and the mode is api.
	if a.Channel != "instagram" || a.Handle != "Lumbung.Oat" || a.Mode != "api" || a.TokenExpiresAt == nil || !a.TokenExpiresAt.Equal(e.clock.Add(5184000*time.Second)) {
		t.Fatalf("connected account %+v", a)
	}
	if got := e.auditActions(brandID, "brand_account."); len(got) != 1 || got[0] != "brand_account.connected" {
		t.Fatalf("audit %v", got)
	}

	// Roles: Account Manager and Publisher connect; an Editor and a Client Viewer do not; neither can another Brand's people.
	if _, st := publisher.startConnection(brandID); st != http.StatusCreated {
		t.Fatalf("Publisher starts: status %d", st)
	}
	if _, st := editor.startConnection(brandID); st != http.StatusForbidden {
		t.Fatalf("Editor starts: status %d, want 403", st)
	}
	if _, st := viewer.startConnection(brandID); st != http.StatusForbidden {
		t.Fatalf("Client Viewer starts: status %d, want 403", st)
	}
	if _, st := admin.startConnection(brandID); st != http.StatusNotFound { // an Agency Admin holds no role on the Brand
		t.Fatalf("Agency Admin starts: status %d, want 404", st)
	}
	if _, st := e.browser().startConnection(brandID); st != http.StatusUnauthorized {
		t.Fatalf("signed out: status %d, want 401", st)
	}
	if _, canConnect := editor.connectedAccounts(brandID); canConnect {
		t.Error("an Editor is told it can connect")
	}
	if _, canConnect := publisher.connectedAccounts(brandID); !canConnect {
		t.Error("a Publisher is told it cannot connect")
	}
}

func TestConnectingAnInstagramAccountAlreadyRecordedByHandUpgradesItInPlace(t *testing.T) {
	e := newConnectionEnv(t)
	brandID, _, manager, publisher, _, _ := e.brandPeople()
	manual, st := manager.recordAccount(brandID, "instagram", "lumbung.oat") // another letter case than Instagram's
	if st != http.StatusCreated {
		t.Fatalf("record: status %d", st)
	}
	if _, location := publisher.connect(brandID); !strings.HasSuffix(location, "instagram=connected") {
		t.Fatalf("callback Location %q", location)
	}
	accounts, _ := manager.connectedAccounts(brandID)
	if len(accounts) != 1 || accounts[0].ID != manual.ID || accounts[0].Mode != "api" || accounts[0].Handle != "Lumbung.Oat" {
		t.Fatalf("accounts after connecting: %+v, want the manual account %d upgraded", accounts, manual.ID)
	}
	// Connecting again is a reconnection of the same account.
	if _, location := manager.connect(brandID); !strings.HasSuffix(location, "instagram=connected") {
		t.Fatalf("reconnect Location %q", location)
	}
	if accounts, _ := manager.connectedAccounts(brandID); len(accounts) != 1 {
		t.Fatalf("reconnecting made %d accounts", len(accounts))
	}
}

func TestAConnectionStateIsSingleUseShortLivedAndTheStarterOwn(t *testing.T) {
	e := newConnectionEnv(t)
	brandID, _, manager, publisher, _, _ := e.brandPeople()
	callback := func(b *browser, location string) int {
		t.Helper()
		u, _ := url.Parse(location)
		st, _ := b.noFollow(e.srv.URL + u.RequestURI())
		return st
	}

	login, _ := manager.startConnection(brandID)
	back := manager.approve(login)
	if st := callback(publisher, back); st != http.StatusBadRequest { // another person's state
		t.Fatalf("another person's state: status %d, want 400", st)
	}
	if st := callback(manager, back); st != http.StatusBadRequest { // the failed attempt used it up
		t.Fatalf("a used state: status %d, want 400", st)
	}

	login, _ = manager.startConnection(brandID)
	back = manager.approve(login)
	e.clock = e.clock.Add(11 * time.Minute)
	if st := callback(manager, back); st != http.StatusBadRequest {
		t.Fatalf("an expired state: status %d, want 400", st)
	}

	login, _ = manager.startConnection(brandID)
	back = manager.approve(login)
	if st := callback(manager, strings.Replace(back, "state=", "state=x", 1)); st != http.StatusBadRequest {
		t.Fatalf("a forged state: status %d, want 400", st)
	}
	if st := callback(manager, back); st != http.StatusSeeOther { // the genuine one still works
		t.Fatalf("the genuine state: status %d, want 303", st)
	}
	if st := callback(manager, back); st != http.StatusBadRequest {
		t.Fatalf("the genuine state used twice: status %d, want 400", st)
	}
	if n := e.count(`SELECT count(*) FROM instagram_connection_states`); n != 0 {
		t.Fatalf("%d states left", n) // the expired ones are swept when the next one starts
	}
}

func TestDecliningOrAnUnusableAccountNameConnectsNothing(t *testing.T) {
	e := newConnectionEnv(t)
	brandID, _, manager, _, _, _ := e.brandPeople()

	login, _ := manager.startConnection(brandID)
	u, _ := url.Parse(manager.approve(login))
	q := u.Query()
	st, location := manager.noFollow(e.srv.URL + u.Path + "?error=access_denied&state=" + url.QueryEscape(q.Get("state")))
	if want := fmt.Sprintf("/brands/%d/settings?instagram=denied", brandID); st != http.StatusSeeOther || location != want {
		t.Fatalf("declined: status %d, Location %q", st, location)
	}

	// A name outside Instagram's rules is not stored.
	e.fake.Username = "not a valid name!"
	if st, location := manager.connect(brandID); st != http.StatusSeeOther || !strings.HasSuffix(location, "instagram=failed") {
		t.Fatalf("bad name: status %d, Location %q", st, location)
	}
	// A code Instagram refuses is a failure too.
	e.fake.Username = ""
	login, _ = manager.startConnection(brandID)
	u, _ = url.Parse(manager.approve(login))
	st, location = manager.noFollow(e.srv.URL + u.Path + "?code=made-up&state=" + url.QueryEscape(u.Query().Get("state")))
	if st != http.StatusSeeOther || !strings.HasSuffix(location, "instagram=failed") {
		t.Fatalf("refused code: status %d, Location %q", st, location)
	}
	if accounts, _ := manager.connectedAccounts(brandID); len(accounts) != 0 {
		t.Fatalf("accounts %+v, want none", accounts)
	}
	if n := e.count(`SELECT count(*) FROM audit_events WHERE action LIKE 'brand_account.%'`); n != 0 {
		t.Fatalf("%d audit events for connections that did not happen", n)
	}
}

func TestRenewingAConnectedAccountGivesItANewPeriod(t *testing.T) {
	e := newConnectionEnv(t)
	brandID, _, manager, publisher, editor, _ := e.brandPeople()
	manual, _ := manager.recordAccount(brandID, "tiktok", "lumbung.oat")
	manager.connect(brandID)
	accounts, _ := manager.connectedAccounts(brandID)
	var account connectedAccountJSON
	for _, a := range accounts {
		if a.Channel == "instagram" {
			account = a
		}
	}
	var before []byte
	if err := e.pool.QueryRow(t.Context(), `SELECT token_ciphertext FROM brand_account_connections WHERE account_id = $1`, account.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}

	e.clock = e.clock.Add(2 * time.Hour) // the Fake does not enforce Instagram's 24-hour minimum
	renewed, st := publisher.renew(brandID, account.ID)
	if st != http.StatusOK || renewed.Mode != "api" || renewed.TokenExpiresAt == nil || !renewed.TokenExpiresAt.Equal(e.clock.Add(5184000*time.Second)) {
		t.Fatalf("renew: status %d, %+v", st, renewed)
	}
	var after []byte
	if err := e.pool.QueryRow(t.Context(), `SELECT token_ciphertext FROM brand_account_connections WHERE account_id = $1`, account.ID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before, after) {
		t.Error("the stored token did not change")
	}
	if got := e.auditActions(brandID, "brand_account.renewed"); len(got) != 1 {
		t.Fatalf("audit %v", got)
	}

	if _, st := editor.renew(brandID, account.ID); st != http.StatusForbidden {
		t.Fatalf("Editor renews: status %d, want 403", st)
	}
	if _, st := manager.renew(brandID, manual.ID); st != http.StatusConflict || !strings.Contains(manager.body, "not_connected") {
		t.Fatalf("renew a manual account: status %d, %s", st, manager.body)
	}
	if _, st := manager.renew(brandID, 999999); st != http.StatusNotFound {
		t.Fatalf("renew a missing account: status %d, want 404", st)
	}

	// Instagram refuses a token that expired: the person must connect again, and the stored token stays as it was.
	e.fake.ExpireTokens()
	if _, st := manager.renew(brandID, account.ID); st != http.StatusConflict || !strings.Contains(manager.body, "reconnect_required") {
		t.Fatalf("renew an expired token: status %d, %s", st, manager.body)
	}
	if got := e.auditActions(brandID, "brand_account.renewed"); len(got) != 1 {
		t.Fatalf("a refused renewal was audited: %v", got)
	}
	if _, location := manager.connect(brandID); !strings.HasSuffix(location, "instagram=connected") {
		t.Fatalf("reconnect Location %q", location)
	}
	if _, st := manager.renew(brandID, account.ID); st != http.StatusOK {
		t.Fatalf("renew after reconnecting: status %d", st)
	}
}

func TestAStoredTokenThatCannotBeOpenedAsksForANewConnection(t *testing.T) {
	e := newConnectionEnv(t)
	brandID, _, manager, _, _, _ := e.brandPeople()
	manager.connect(brandID)
	other, _ := manager.recordAccount(brandID, "instagram", "second.account")
	e.fake.Username = "second.account"
	manager.connect(brandID)
	_ = other
	accounts, _ := manager.connectedAccounts(brandID)
	if len(accounts) != 2 {
		t.Fatalf("accounts %+v", accounts)
	}
	// Copy one account's ciphertext onto the other's row: it is bound to its own account and does not open there.
	if _, err := e.pool.Exec(t.Context(), `UPDATE brand_account_connections SET token_ciphertext = (SELECT token_ciphertext FROM brand_account_connections WHERE account_id = $1) WHERE account_id = $2`, accounts[0].ID, accounts[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, st := manager.renew(brandID, accounts[1].ID); st != http.StatusConflict || !strings.Contains(manager.body, "reconnect_required") {
		t.Fatalf("renew with a swapped ciphertext: status %d, %s", st, manager.body)
	}
}

func TestRevokingAConnectedAccountForgetsItsTokenAndReturnsItToManual(t *testing.T) {
	e := newConnectionEnv(t)
	brandID, _, manager, publisher, editor, _ := e.brandPeople()
	manager.connect(brandID)
	accounts, _ := manager.connectedAccounts(brandID)
	id := accounts[0].ID

	if st := editor.revokeConnection(brandID, id); st != http.StatusForbidden {
		t.Fatalf("Editor revokes: status %d, want 403", st)
	}
	if st := publisher.revokeConnection(brandID, id); st != http.StatusNoContent {
		t.Fatalf("Publisher revokes: status %d", st)
	}
	accounts, _ = manager.connectedAccounts(brandID)
	if len(accounts) != 1 || accounts[0].Mode != "manual" || accounts[0].TokenExpiresAt != nil {
		t.Fatalf("after revoking: %+v", accounts)
	}
	if n := e.count(`SELECT count(*) FROM brand_account_connections`); n != 0 {
		t.Fatalf("%d tokens kept after revoking", n)
	}
	if st := manager.revokeConnection(brandID, id); st != http.StatusConflict {
		t.Fatalf("revoke twice: status %d, want 409", st)
	}
	if _, st := manager.renew(brandID, id); st != http.StatusConflict {
		t.Fatalf("renew a revoked account: status %d, want 409", st)
	}
	if got := e.auditActions(brandID, "brand_account.revoked"); len(got) != 1 {
		t.Fatalf("audit %v", got)
	}
	// It can be connected again.
	if _, location := manager.connect(brandID); !strings.HasSuffix(location, "instagram=connected") {
		t.Fatalf("reconnect Location %q", location)
	}
}

func TestAnotherBrandsAccountIsAsMissingAsAnUnknownOne(t *testing.T) {
	e := newConnectionEnv(t)
	brandID, admin, manager, _, _, _ := e.brandPeople()
	manager.connect(brandID)
	accounts, _ := manager.connectedAccounts(brandID)
	otherID := e.otherBrand(admin, "Teh Pagi")
	otherManager := e.joined(admin, otherID, "manager@teh.test", "account_manager")

	if _, st := otherManager.renew(otherID, accounts[0].ID); st != http.StatusNotFound {
		t.Fatalf("renew through another Brand: status %d, want 404", st)
	}
	if st := otherManager.revokeConnection(otherID, accounts[0].ID); st != http.StatusNotFound {
		t.Fatalf("revoke through another Brand: status %d, want 404", st)
	}
	if _, st := otherManager.renew(brandID, accounts[0].ID); st != http.StatusNotFound {
		t.Fatalf("renew on a Brand they are not in: status %d, want 404", st)
	}
	if st := otherManager.revokeConnection(brandID, accounts[0].ID); st != http.StatusNotFound {
		t.Fatalf("revoke on a Brand they are not in: status %d, want 404", st)
	}
	if got, _ := manager.connectedAccounts(brandID); len(got) != 1 || got[0].Mode != "api" {
		t.Fatalf("the account changed: %+v", got)
	}
}

func TestWithoutAnInstagramAppConnectingIsUnavailable(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	brandID := admin.createBrand(admin.createClient("Kopi Lereng").ID, "Kopi Pagi").ID
	manager := e.joined(admin, brandID, "manager@agency.test", "account_manager")
	if _, st := manager.startConnection(brandID); st != http.StatusServiceUnavailable {
		t.Fatalf("start: status %d, want 503", st)
	}
	if st, _ := manager.noFollow(e.srv.URL + "/api/v1/oauth/instagram/callback?code=c&state=s"); st != http.StatusServiceUnavailable {
		t.Fatalf("callback: status %d, want 503", st)
	}
}

// lockedBuffer is a log destination the server's goroutines and the test share.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// No token Instagram issued, short-lived or long-lived, appears in the API answers, the audit trail, the logs or any column
// but the encrypted one; the stored ciphertext is not the token either.
func TestNoInstagramTokenAppearsInResponsesLogsOrTheAuditTrail(t *testing.T) {
	runAlone(t, "slog.SetDefault is process-wide: parallel tests would log into this test's buffer")
	logs := &lockedBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	e := newConnectionEnv(t)
	brandID, _, manager, publisher, _, _ := e.brandPeople()
	var bodies []string
	note := func(b *browser) { bodies = append(bodies, b.body, fmt.Sprint(b.header)) }

	login, _ := manager.startConnection(brandID)
	note(manager)
	back := manager.approve(login)
	u, _ := url.Parse(back)
	manager.noFollow(e.srv.URL + u.RequestURI())
	note(manager)
	accounts, _ := manager.connectedAccounts(brandID)
	note(manager)
	e.clock = e.clock.Add(2 * time.Hour) // the Fake does not enforce Instagram's 24-hour minimum
	publisher.renew(brandID, accounts[0].ID)
	note(publisher)
	e.fake.ExpireTokens()
	publisher.renew(brandID, accounts[0].ID) // refused: its answer and the log must not carry the token either
	note(publisher)
	publisher.revokeConnection(brandID, accounts[0].ID)
	note(publisher)

	tokens := e.fake.Tokens()
	if len(tokens) < 3 { // short-lived, long-lived and renewed
		t.Fatalf("only %d tokens issued", len(tokens))
	}
	for _, token := range tokens {
		for _, text := range append(bodies, logs.String()) {
			if strings.Contains(text, token) {
				t.Fatalf("token %.8s... appears in a response or in the logs", token)
			}
		}
	}
	e.noSecretIn(`SELECT a::text FROM audit_events a`, tokens)
	e.noSecretIn(`SELECT a::text FROM brand_accounts a`, tokens)
	e.noSecretIn(`SELECT s::text FROM instagram_connection_states s`, tokens)
	e.noSecretIn(`SELECT s::text FROM instagram_connection_states s`, []string{u.Query().Get("state")}) // only a digest of the state is kept
	e.noSecretIn(`SELECT a::text FROM audit_events a`, []string{u.Query().Get("state"), u.Query().Get("code")})

	// While connected, the one column that holds a token holds it only encrypted.
	if st, location := manager.connect(brandID); st != http.StatusSeeOther || !strings.HasSuffix(location, "instagram=connected") {
		t.Fatalf("reconnect: status %d, Location %q", st, location)
	}
	rows, err := e.pool.Query(context.Background(), `SELECT token_ciphertext FROM brand_account_connections`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		n++
		for _, token := range e.fake.Tokens() {
			if bytes.Contains(raw, []byte(token)) {
				t.Fatal("a token is stored in the clear")
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d connections, want 1", n)
	}
}
