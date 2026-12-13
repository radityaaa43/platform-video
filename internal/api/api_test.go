package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/identity"
	"github.com/radityaaa43/platform-video/internal/testdb"
)

// env is one API server over a clean test database, with a clock the test can move.
type env struct {
	t     *testing.T
	srv   *httptest.Server
	ids   *identity.Service
	pool  *pgxpool.Pool
	clock time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.Pool(t, "platform_test_api", "clients, audit_events, sessions, invitations, users")
	e := &env{t: t, pool: pool, clock: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)}
	e.srv = httptest.NewUnstartedServer(nil)
	publicURL := "https://" + e.srv.Listener.Addr().String()
	e.ids = &identity.Service{Pool: pool, PublicURL: publicURL, Now: func() time.Time { return e.clock }}
	e.srv.Config.Handler = api.New(api.Config{PublicURL: publicURL}, e.ids)
	e.srv.StartTLS()
	t.Cleanup(e.srv.Close)
	return e
}

// browser is a same-origin client: it keeps cookies, sends Origin and echoes the CSRF token.
type browser struct {
	e    *env
	c    *http.Client
	csrf string
}

func (e *env) browser() *browser {
	jar, _ := cookiejar.New(nil)
	c := *e.srv.Client() // Client() is shared; each browser needs its own jar
	c.Jar = jar
	return &browser{e: e, c: &c}
}

// do sends a JSON request and decodes a JSON response into out (when non-nil).
func (b *browser) do(method, path string, body, out any) int {
	b.e.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, b.e.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", b.e.srv.URL)
	if b.csrf != "" {
		req.Header.Set("X-CSRF-Token", b.csrf)
	}
	res, err := b.c.Do(req)
	if err != nil {
		b.e.t.Fatal(err)
	}
	defer res.Body.Close()
	resBody, err := io.ReadAll(res.Body)
	if err != nil {
		b.e.t.Fatal(err)
	}
	b.e.checkContract(req, res, resBody)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(resBody, out); err != nil {
			b.e.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return res.StatusCode
}

// checkContract fails the test when a response is not what api/openapi.yaml promises for that
// route and status. Requests are not validated: tests send invalid ones on purpose.
func (e *env) checkContract(req *http.Request, res *http.Response, body []byte) {
	e.t.Helper()
	ctx := context.Background()
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		e.t.Fatal(err)
	}
	if err := doc.Validate(ctx); err != nil {
		e.t.Fatalf("api/openapi.yaml: %v", err)
	}
	doc.Servers = openapi3.Servers{{URL: e.srv.URL + "/api/v1"}}
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		e.t.Fatal(err)
	}
	route, params, err := router.FindRoute(req)
	if err != nil {
		e.t.Fatalf("%s %s is not in api/openapi.yaml: %v", req.Method, req.URL.Path, err)
	}
	in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route}
	if err := openapi3filter.ValidateResponse(ctx, &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in,
		Status:                 res.StatusCode,
		Header:                 res.Header,
		Body:                   io.NopCloser(bytes.NewReader(body)),
	}); err != nil {
		e.t.Fatalf("%s %s %d breaks api/openapi.yaml: %v", req.Method, req.URL.Path, res.StatusCode, err)
	}
}

type sessionBody struct {
	User struct {
		Email      string `json:"email"`
		AgencyRole string `json:"agencyRole"`
	} `json:"user"`
	CSRFToken string `json:"csrfToken"`
}

// signIn signs b in and remembers the session's CSRF token.
func (b *browser) signIn(email, password string) int {
	var s sessionBody
	status := b.do("POST", "/api/v1/session", map[string]string{"email": email, "password": password}, &s)
	b.csrf = s.CSRFToken
	return status
}

// tokenFrom returns the Invitation token carried in the link's fragment.
func tokenFrom(t *testing.T, link string) string {
	t.Helper()
	_, token, ok := strings.Cut(link, "#")
	if !ok || token == "" {
		t.Fatalf("link %q carries no token fragment", link)
	}
	return token
}

const adminEmail, adminPassword = "admin@agency.test", "correct horse battery"

// bootstrapAdmin issues the first Agency Admin Invitation and accepts it in the browser.
func (e *env) bootstrapAdmin() *browser {
	e.t.Helper()
	link, err := e.ids.IssueAdminInvitation(context.Background(), adminEmail)
	if err != nil {
		e.t.Fatal(err)
	}
	b := e.browser()
	if st := b.do("POST", "/api/v1/invitations/accept", map[string]string{"token": tokenFrom(e.t, link), "password": adminPassword}, nil); st != http.StatusNoContent {
		e.t.Fatalf("accept: status %d", st)
	}
	return b
}

func TestFirstAgencyAdminSignsInSeesClientsAndSignsOut(t *testing.T) {
	e := newEnv(t)
	b := e.bootstrapAdmin()

	if st := b.signIn(adminEmail, adminPassword); st != http.StatusOK {
		t.Fatalf("sign in: status %d", st)
	}
	var s sessionBody
	if st := b.do("GET", "/api/v1/session", nil, &s); st != http.StatusOK || s.User.Email != adminEmail || s.User.AgencyRole != "agency_admin" {
		t.Fatalf("session: status %d, %+v", st, s)
	}
	var clients struct {
		Clients []any `json:"clients"`
	}
	if st := b.do("GET", "/api/v1/clients", nil, &clients); st != http.StatusOK || clients.Clients == nil || len(clients.Clients) != 0 {
		t.Fatalf("clients: status %d, %+v", st, clients)
	}

	if st := b.do("DELETE", "/api/v1/session", nil, nil); st != http.StatusNoContent {
		t.Fatalf("sign out: status %d", st)
	}
	if st := b.do("GET", "/api/v1/clients", nil, nil); st != http.StatusUnauthorized {
		t.Fatalf("clients after sign out: status %d, want 401", st)
	}
}

func TestClientsRequireSignIn(t *testing.T) {
	e := newEnv(t)
	res, err := e.srv.Client().Get(e.srv.URL + "/api/v1/clients")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", res.StatusCode)
	}
}

func TestMutationsNeedSameOriginAndCSRFToken(t *testing.T) {
	e := newEnv(t)
	b := e.bootstrapAdmin()
	b.signIn(adminEmail, adminPassword)

	csrf := b.csrf
	b.csrf = "wrong"
	if st := b.do("DELETE", "/api/v1/session", nil, nil); st != http.StatusForbidden {
		t.Fatalf("sign out with a wrong CSRF token: status %d, want 403", st)
	}
	b.csrf = csrf
	req, _ := http.NewRequest("DELETE", e.srv.URL+"/api/v1/session", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("X-CSRF-Token", csrf)
	res, err := b.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("sign out from another origin: status %d, want 403", res.StatusCode)
	}
	if st := b.do("GET", "/api/v1/session", nil, nil); st != http.StatusOK {
		t.Fatalf("session must survive refused sign-outs: status %d", st)
	}
}

func TestInvitationIsSingleUseAndExpires(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	b := e.browser()

	lateLink, err := e.ids.IssueAdminInvitation(ctx, "late@agency.test")
	if err != nil {
		t.Fatal(err)
	}
	link, err := e.ids.IssueAdminInvitation(ctx, " Admin@Agency.Test ")
	if err != nil {
		t.Fatal(err)
	}
	token := tokenFrom(t, link)
	var inv struct{ Email, AgencyRole string }
	if st := b.do("POST", "/api/v1/invitations/lookup", map[string]string{"token": token}, &inv); st != http.StatusOK || inv.Email != adminEmail || inv.AgencyRole != "agency_admin" {
		t.Fatalf("lookup: status %d, %+v", st, inv)
	}
	if st := b.do("POST", "/api/v1/invitations/accept", map[string]string{"token": token, "password": "short"}, nil); st != http.StatusBadRequest {
		t.Fatalf("weak password: status %d, want 400", st)
	}
	accept := map[string]string{"token": token, "password": adminPassword}
	if st := b.do("POST", "/api/v1/invitations/accept", accept, nil); st != http.StatusNoContent {
		t.Fatalf("accept after a refused attempt: status %d, want 204", st)
	}
	if st := b.do("POST", "/api/v1/invitations/accept", accept, nil); st != http.StatusConflict {
		t.Fatalf("second accept: status %d, want 409", st)
	}
	if st := b.do("POST", "/api/v1/invitations/lookup", map[string]string{"token": "not-a-token"}, nil); st != http.StatusNotFound {
		t.Fatalf("unknown token: status %d, want 404", st)
	}

	e.clock = e.clock.Add(identity.InvitationTTL)
	late := map[string]string{"token": tokenFrom(t, lateLink), "password": adminPassword}
	if st := b.do("POST", "/api/v1/invitations/accept", late, nil); st != http.StatusConflict {
		t.Fatalf("expired accept: status %d, want 409", st)
	}
	if st := b.signIn("late@agency.test", adminPassword); st != http.StatusUnauthorized {
		t.Fatalf("expired Invitation must not create an account: sign in status %d", st)
	}
}

func TestSignInFailureDoesNotRevealTheEmail(t *testing.T) {
	e := newEnv(t)
	e.bootstrapAdmin()
	for _, email := range []string{adminEmail, "nobody@agency.test"} {
		var body struct{ Error string }
		b := e.browser()
		req := map[string]string{"email": email, "password": "wrong password!"}
		raw, _ := json.Marshal(req)
		r, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/session", bytes.NewReader(raw))
		r.Header.Set("Origin", e.srv.URL)
		res, err := b.c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized || body.Error != "bad_credentials" {
			t.Fatalf("%s: status %d error %q", email, res.StatusCode, body.Error)
		}
	}
}

func TestSessionRotatesOnSignInAndExpires(t *testing.T) {
	e := newEnv(t)
	b := e.bootstrapAdmin()
	b.signIn(adminEmail, adminPassword)
	first := b.c.Jar.Cookies(mustURL(t, e.srv.URL))

	b.signIn(adminEmail, adminPassword)
	stale := e.browser()
	stale.c.Jar.SetCookies(mustURL(t, e.srv.URL), first)
	if st := stale.do("GET", "/api/v1/session", nil, nil); st != http.StatusUnauthorized {
		t.Fatalf("pre-sign-in session must end: status %d, want 401", st)
	}

	e.clock = e.clock.Add(identity.SessionIdle - time.Minute)
	if st := b.do("GET", "/api/v1/session", nil, nil); st != http.StatusOK {
		t.Fatalf("active session: status %d", st)
	}
	e.clock = e.clock.Add(identity.SessionIdle)
	if st := b.do("GET", "/api/v1/session", nil, nil); st != http.StatusUnauthorized {
		t.Fatalf("idle session: status %d, want 401", st)
	}

	b.signIn(adminEmail, adminPassword)
	for elapsed := time.Duration(0); elapsed < identity.SessionMaxAge; elapsed += identity.SessionIdle / 2 {
		e.clock = e.clock.Add(identity.SessionIdle / 2)
		b.do("GET", "/api/v1/session", nil, nil)
	}
	if st := b.do("GET", "/api/v1/session", nil, nil); st != http.StatusUnauthorized {
		t.Fatalf("session past its maximum age: status %d, want 401", st)
	}
}

// The audit trail has no reading endpoint until ticket #11, so this test reads the table.
func TestAuditEventsCarryNoSecrets(t *testing.T) {
	e := newEnv(t)
	b := e.bootstrapAdmin()
	b.signIn(adminEmail, adminPassword)
	session := b.c.Jar.Cookies(mustURL(t, e.srv.URL))[0].Value
	b.do("DELETE", "/api/v1/session", nil, nil)

	rows, err := e.pool.Query(context.Background(), `SELECT action, metadata::text FROM audit_events ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for rows.Next() {
		var action, meta string
		if err := rows.Scan(&action, &meta); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, action)
		for _, secret := range []string{adminPassword, session, b.csrf} {
			if strings.Contains(meta, secret) {
				t.Fatalf("%s metadata %s contains a secret", action, meta)
			}
		}
	}
	want := "invitation.issued invitation.accepted auth.sign_in auth.sign_out"
	if got := strings.Join(actions, " "); got != want {
		t.Fatalf("audit actions %q, want %q", got, want)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
