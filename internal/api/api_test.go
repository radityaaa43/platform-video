package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/identity"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/storage"
	"github.com/radityaaa43/platform-video/internal/testdb"
)

// TestMain hashes passwords cheaply: every Invitation accepted here costs one hash, and at production
// cost that dominated the package under the race detector.
func TestMain(m *testing.M) {
	identity.UseCheapPasswordHashInTests()
	os.Exit(m.Run())
}

// env is one API server over a clean test database, with a clock the test can move.
type env struct {
	t     *testing.T
	srv   *httptest.Server
	ids   *identity.Service
	pool  *pgxpool.Pool
	clock time.Time
	files string // the directory behind the filesystem Storage

	planner     *provider.Fake // the script planner behind "Draf dengan AI", unless a test replaces it
	captioner   *provider.Fake // the caption writer behind "Draf caption dengan AI"; editCaption, when set, changes what it answers
	editCaption func(*provider.Caption)

	invitationToken string // the raw token of the last bootstrapAdmin Invitation
}

// parallelDecided holds each test that already called t.Parallel or opted out through runAlone, so a
// test building two envs calls t.Parallel once.
var parallelDecided sync.Map

// runAlone keeps t out of the parallel run; call it before newEnv, with the one-line reason.
func runAlone(t *testing.T, why string) {
	t.Helper()
	if _, decided := parallelDecided.LoadOrStore(t, true); decided {
		t.Fatal("runAlone must come before newEnv, which already made this test parallel")
	}
	t.Logf("runs alone: %s", why)
}

// newEnv runs t in parallel (unless runAlone opted it out) on its own database, cloned from a migrated template.
func newEnv(t *testing.T, opts ...func(*api.Config)) *env {
	t.Helper()
	if _, decided := parallelDecided.LoadOrStore(t, true); !decided {
		t.Parallel()
	}
	pool := testdb.Clone(t, "platform_test_api")
	e := &env{t: t, pool: pool, clock: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), planner: &provider.Fake{}, captioner: &provider.Fake{}}
	e.srv = httptest.NewUnstartedServer(nil)
	publicURL := "https://" + e.srv.Listener.Addr().String()
	e.ids = &identity.Service{Pool: pool, PublicURL: publicURL, Now: func() time.Time { return e.clock }}
	e.files = t.TempDir()
	store, err := storage.NewFilesystem(e.files)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() }) // before TempDir's removal: Windows cannot delete an open directory
	cfg := api.Config{PublicURL: publicURL, Storage: store, Planner: e.planner, Captioner: envCaptioner{e}}
	for _, opt := range opts {
		opt(&cfg)
	}
	e.srv.Config.Handler = api.New(cfg, e.ids)
	e.srv.StartTLS()
	t.Cleanup(e.srv.Close)
	return e
}

// browser is a same-origin client: it keeps cookies, sends Origin and echoes the CSRF token.
type browser struct {
	e      *env
	c      *http.Client
	csrf   string
	addr   string      // sent as X-Real-IP, the way the reverse proxy reports the client address
	header http.Header // headers of the last response
	body   string      // body of the last response
	raw    []byte      // the same, as bytes (set by send)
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
	if b.addr != "" {
		req.Header.Set("X-Real-IP", b.addr)
	}
	res, err := b.c.Do(req)
	if err != nil {
		b.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b.header = res.Header
	resBody, err := io.ReadAll(res.Body)
	if err != nil {
		b.e.t.Fatal(err)
	}
	b.body = string(resBody)
	b.e.checkContract(req, res, resBody)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(resBody, out); err != nil {
			b.e.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return res.StatusCode
}

// contract is api/openapi.yaml, loaded once for the whole package. contractSchemas keeps its compiled schemas: without it
// every response compiled its schema again, about two thirds of the package's own CPU time.
var (
	contract = sync.OnceValues(func() (routers.Router, error) {
		doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
		if err != nil {
			return nil, err
		}
		if err := doc.Validate(context.Background()); err != nil {
			return nil, fmt.Errorf("api/openapi.yaml: %w", err)
		}
		doc.Servers = openapi3.Servers{{URL: "/api/v1"}} // any host: each env serves on its own port
		return gorillamux.NewRouter(doc)
	})
	contractSchemas openapi3.JSONSchema2020Cache
)

// checkContract fails the test when a response is not what api/openapi.yaml promises for that
// route and status. Requests are not validated: tests send invalid ones on purpose.
func (e *env) checkContract(req *http.Request, res *http.Response, body []byte) {
	e.t.Helper()
	router, err := contract()
	if err != nil {
		e.t.Fatal(err)
	}
	route, params, err := router.FindRoute(req)
	if err != nil {
		e.t.Fatalf("%s %s is not in api/openapi.yaml: %v", req.Method, req.URL.Path, err)
	}
	options := &openapi3filter.Options{SchemaValidationOptions: []openapi3.SchemaValidationOption{openapi3.WithJSONSchema2020Cache(&contractSchemas)}}
	if err := openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route, Options: options},
		Status:                 res.StatusCode,
		Header:                 res.Header,
		Body:                   io.NopCloser(bytes.NewReader(body)),
		Options:                options,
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
	e.invitationToken = tokenFrom(e.t, link)
	b := e.browser()
	if st := b.do("POST", "/api/v1/invitations/accept", map[string]string{"token": e.invitationToken, "password": adminPassword}, nil); st != http.StatusNoContent {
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

func TestInvitationIsSingleUseExpiresAndIsReplacedByANewerLink(t *testing.T) {
	e := newEnv(t)
	b := e.browser()
	issue := func(email string) string {
		t.Helper()
		link, err := e.ids.IssueAdminInvitation(context.Background(), email)
		if err != nil {
			t.Fatal(err)
		}
		return tokenFrom(t, link)
	}
	accept := func(token, password string) int {
		return b.do("POST", "/api/v1/invitations/accept", map[string]string{"token": token, "password": password}, nil)
	}

	expired := issue("late@agency.test")
	e.clock = e.clock.Add(identity.InvitationTTL)
	if st := accept(expired, adminPassword); st != http.StatusConflict {
		t.Fatalf("expired accept: status %d, want 409", st)
	}
	if st := b.signIn("late@agency.test", adminPassword); st != http.StatusUnauthorized {
		t.Fatalf("expired Invitation must not create an account: sign in status %d", st)
	}

	replaced := issue(adminEmail)
	token := issue(" Admin@Agency.Test ")
	if st := accept(replaced, adminPassword); st != http.StatusConflict {
		t.Fatalf("bootstrap link replaced by a newer one: status %d, want 409", st)
	}
	var inv struct{ Email, AgencyRole string }
	if st := b.do("POST", "/api/v1/invitations/lookup", map[string]string{"token": token}, &inv); st != http.StatusOK || inv.Email != adminEmail || inv.AgencyRole != "agency_admin" {
		t.Fatalf("lookup: status %d, %+v", st, inv)
	}
	if st := accept(token, "short"); st != http.StatusBadRequest {
		t.Fatalf("weak password: status %d, want 400", st)
	}
	if st := accept(token, adminPassword); st != http.StatusNoContent {
		t.Fatalf("accept after a refused attempt: status %d, want 204", st)
	}
	if st := accept(token, adminPassword); st != http.StatusConflict {
		t.Fatalf("second accept: status %d, want 409", st)
	}
	if st := b.do("POST", "/api/v1/invitations/lookup", map[string]string{"token": "not-a-token"}, nil); st != http.StatusNotFound {
		t.Fatalf("unknown token: status %d, want 404", st)
	}
}

func TestClientsListIsOrderedByName(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO clients (name) VALUES ('Kopi Lereng'), ('Glow Lab')`); err != nil {
		t.Fatal(err)
	}
	var list struct {
		Clients []struct{ Name string } `json:"clients"`
	}
	if st := admin.do("GET", "/api/v1/clients", nil, &list); st != http.StatusOK || len(list.Clients) != 2 || list.Clients[0].Name != "Glow Lab" {
		t.Fatalf("admin clients: status %d, %+v (want both, by name)", st, list)
	}
}

func TestSignInFailureLooksTheSameWhetherOrNotTheEmailExists(t *testing.T) {
	e := newEnv(t)
	e.bootstrapAdmin()
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO users (email, password_hash, disabled_at)
		SELECT 'gone@agency.test', password_hash, now() FROM users`); err != nil {
		t.Fatal(err)
	}
	attempts := []struct{ email, password string }{
		{adminEmail, "wrong password!"},       // known account, wrong password
		{"nobody@agency.test", adminPassword}, // unknown account
		{"gone@agency.test", adminPassword},   // disabled account with the right password
	}
	var want string
	for _, a := range attempts {
		b := e.browser()
		if st := b.signIn(a.email, a.password); st != http.StatusUnauthorized {
			t.Fatalf("%s: status %d, want 401", a.email, st)
		}
		if want == "" {
			want = b.body
		}
		if b.body != want || len(b.c.Jar.Cookies(mustURL(t, e.srv.URL))) != 0 {
			t.Fatalf("%s: body %q (want %q) or a cookie was set", a.email, b.body, want)
		}
	}
}

// failures signs in with a wrong password n times from b and returns the status of each.
func (b *browser) failures(email string, n int) []int {
	var got []int
	for range n {
		got = append(got, b.signIn(email, "wrong password!"))
	}
	return got
}

func TestRepeatedFailedSignInsAreThrottledPerAccount(t *testing.T) {
	e := newEnv(t)
	e.bootstrapAdmin()
	b := e.browser()

	// An unknown email is throttled exactly like a known one, so throttling does not reveal accounts.
	for _, email := range []string{" Admin@Agency.Test ", "nobody@agency.test"} {
		if got := b.failures(email, 5); !slices.Equal(got, []int{401, 401, 401, 401, 401}) {
			t.Fatalf("%s: first failures answered %v", email, got)
		}
		if st := b.signIn(email, adminPassword); st != http.StatusTooManyRequests {
			t.Fatalf("%s: sixth attempt (right password) status %d, want 429", email, st)
		}
		if got := b.header.Get("Retry-After"); got != "900" {
			t.Fatalf("%s: Retry-After %q, want 900", email, got)
		}
	}
	if st := b.signIn("other@agency.test", "wrong password!"); st != http.StatusUnauthorized {
		t.Fatalf("another account is not throttled by these failures: status %d, want 401", st)
	}

	e.clock = e.clock.Add(identity.SignInThrottleWindow - time.Second)
	if st := b.signIn(adminEmail, adminPassword); st != http.StatusTooManyRequests || b.header.Get("Retry-After") != "1" {
		t.Fatalf("just before the window ends: status %d, Retry-After %q", st, b.header.Get("Retry-After"))
	}
	e.clock = e.clock.Add(time.Second)
	if st := b.signIn(adminEmail, adminPassword); st != http.StatusOK {
		t.Fatalf("after the window: status %d, want 200", st)
	}
}

// Parallel guesses must not all slip past the limit before any of them is counted.
func TestParallelFailedSignInsCannotExceedTheAccountLimit(t *testing.T) {
	e := newEnv(t)
	e.bootstrapAdmin()
	statuses := make(chan int, 12)
	for range cap(statuses) {
		go func() { statuses <- e.browser().signIn(adminEmail, "wrong password!") }()
	}
	var tried, throttled int
	for range cap(statuses) {
		switch <-statuses {
		case http.StatusUnauthorized:
			tried++
		case http.StatusTooManyRequests:
			throttled++
		}
	}
	if tried != 5 || throttled != 7 {
		t.Fatalf("%d attempts reached the password check and %d were throttled, want 5 and 7", tried, throttled)
	}
}

func TestSuccessfulSignInForgetsEarlierFailuresOfTheAccount(t *testing.T) {
	e := newEnv(t)
	e.bootstrapAdmin()
	b := e.browser()
	b.failures(adminEmail, 4)
	if st := b.signIn(adminEmail, adminPassword); st != http.StatusOK {
		t.Fatalf("sign in: status %d", st)
	}
	if got := b.failures(adminEmail, 4); slices.Contains(got, http.StatusTooManyRequests) {
		t.Fatalf("failures after a success were throttled: %v", got)
	}
}

func TestRepeatedFailedSignInsAreThrottledPerClientAddress(t *testing.T) {
	e := newEnv(t, func(c *api.Config) { c.ClientIPHeader = "X-Real-IP" })
	e.bootstrapAdmin()
	attacker, other := e.browser(), e.browser()
	attacker.addr, other.addr = "203.0.113.7", "203.0.113.8"

	for i := range 20 { // each account stays under its own limit
		attacker.signIn(fmt.Sprintf("guess%d@agency.test", i), "wrong password!")
	}
	if st := attacker.signIn(adminEmail, adminPassword); st != http.StatusTooManyRequests {
		t.Fatalf("21st attempt from one address: status %d, want 429", st)
	}
	if st := other.signIn(adminEmail, adminPassword); st != http.StatusOK {
		t.Fatalf("another address: status %d, want 200", st)
	}
}

func TestClientAddressHeaderIsIgnoredUnlessConfigured(t *testing.T) {
	e := newEnv(t)
	e.bootstrapAdmin()
	b := e.browser()
	for i := range 20 {
		b.addr = fmt.Sprintf("203.0.113.%d", i) // a forged address per attempt must not evade the limit
		b.signIn(fmt.Sprintf("guess%d@agency.test", i), "wrong password!")
	}
	b.addr = "198.51.100.1"
	if st := b.signIn(adminEmail, adminPassword); st != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429", st)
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

// Reads the table directly; audit_test.go checks the same for every audited action.
func TestAuditEventsCarryNoSecrets(t *testing.T) {
	e := newEnv(t)
	b := e.bootstrapAdmin()
	b.signIn(adminEmail, adminPassword)
	session := b.c.Jar.Cookies(mustURL(t, e.srv.URL))[0].Value
	secrets := []string{e.invitationToken, adminPassword, session}
	// Invitations, users and sessions hold only digests and hashes of these.
	for _, table := range []string{"invitations", "users", "sessions"} {
		e.noSecretIn(`SELECT t::text FROM `+table+` t`, secrets)
	}
	b.do("DELETE", "/api/v1/session", nil, nil)

	e.noSecretIn(`SELECT a::text FROM audit_events a`, append(secrets, b.csrf))
	rows, err := e.pool.Query(context.Background(), `SELECT action FROM audit_events ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, action)
	}
	want := "invitation.issued invitation.accepted auth.sign_in auth.sign_out"
	if got := strings.Join(actions, " "); got != want {
		t.Fatalf("audit actions %q, want %q", got, want)
	}
}

// noSecretIn fails when any row the query returns, as text, contains one of the secrets.
func (e *env) noSecretIn(query string, secrets []string) {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), query)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			e.t.Fatal(err)
		}
		for _, secret := range secrets {
			if secret != "" && strings.Contains(row, secret) {
				e.t.Fatalf("row %s contains a secret", row)
			}
		}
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
