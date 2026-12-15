package instagram

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
)

// Fake client credentials: a Client pointed at a Fake uses these.
const (
	FakeClientID     = "fake-client-id"
	FakeClientSecret = "fake-client-secret"
)

// Fake is an Instagram authorization server in one process: the login page approves at once and sends the person back with a
// code; the code buys a short-lived token, that buys a long-lived one, and that one can be renewed and asked for the account
// name. Tests and the development server mount it; no secret of Meta's is involved.
type Fake struct {
	Username string // the account every login connects; "brand.instagram" when empty

	mu     sync.Mutex
	codes  map[string]bool // issued code -> not used yet
	short  map[string]bool
	tokens map[string]bool // live long-lived tokens
	issued []string
}

func (f *Fake) username() string {
	if f.Username == "" {
		return "brand.instagram"
	}
	return f.Username
}

func random() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Tokens returns every token the Fake has issued, long-lived or not, so a test can look for them where they must not be.
func (f *Fake) Tokens() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.issued...)
}

// ExpireTokens makes Instagram refuse every long-lived token from now on, as it does after 60 days or a revoked consent.
func (f *Fake) ExpireTokens() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens = map[string]bool{}
}

func (f *Fake) issue(set *map[string]bool) string {
	if *set == nil {
		*set = map[string]bool{}
	}
	t := "IGAA" + random()
	(*set)[t] = true
	f.issued = append(f.issued, t)
	return t
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query()
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/authorize":
		redirect, err := url.Parse(q.Get("redirect_uri"))
		if err != nil || q.Get("client_id") != FakeClientID || q.Get("response_type") != "code" || redirect.Scheme == "" {
			http.Error(w, "invalid authorization request", http.StatusBadRequest)
			return
		}
		if f.codes == nil {
			f.codes = map[string]bool{}
		}
		code := random()
		f.codes[code] = true
		rq := redirect.Query()
		rq.Set("code", code)
		rq.Set("state", q.Get("state"))
		redirect.RawQuery = rq.Encode()
		http.Redirect(w, r, redirect.String(), http.StatusFound)
	case r.Method == http.MethodPost && r.URL.Path == "/oauth/access_token":
		if r.ParseForm() != nil || r.PostForm.Get("client_id") != FakeClientID || r.PostForm.Get("client_secret") != FakeClientSecret ||
			r.PostForm.Get("grant_type") != "authorization_code" || !f.codes[r.PostForm.Get("code")] {
			reply(w, http.StatusBadRequest, map[string]any{"error_type": "OAuthException", "code": 400})
			return
		}
		delete(f.codes, r.PostForm.Get("code")) // a code is single use
		reply(w, http.StatusOK, map[string]any{"data": []map[string]any{{"access_token": f.issue(&f.short), "user_id": "17841400000000000", "permissions": Scopes}}})
	case r.Method == http.MethodGet && r.URL.Path == "/access_token":
		if q.Get("grant_type") != "ig_exchange_token" || q.Get("client_secret") != FakeClientSecret || !f.short[q.Get("access_token")] {
			reply(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"type": "OAuthException", "code": 190}})
			return
		}
		delete(f.short, q.Get("access_token"))
		reply(w, http.StatusOK, map[string]any{"access_token": f.issue(&f.tokens), "token_type": "bearer", "expires_in": 5184000})
	case r.Method == http.MethodGet && r.URL.Path == "/refresh_access_token":
		if q.Get("grant_type") != "ig_refresh_token" || !f.tokens[q.Get("access_token")] {
			reply(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"type": "OAuthException", "code": 190}})
			return
		}
		reply(w, http.StatusOK, map[string]any{"access_token": f.issue(&f.tokens), "token_type": "bearer", "expires_in": 5184000})
	case r.Method == http.MethodGet && r.URL.Path == "/me":
		if !f.tokens[q.Get("access_token")] {
			reply(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"type": "OAuthException", "code": 190}})
			return
		}
		reply(w, http.StatusOK, map[string]any{"user_id": "17841400000000000", "username": f.username()})
	default:
		http.NotFound(w, r)
	}
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Client returns a Client of the Fake served at base (no trailing slash), for the fake's own credentials.
func (f *Fake) Client(base string, h *http.Client) *Client {
	return &Client{ClientID: FakeClientID, ClientSecret: FakeClientSecret, AuthorizeURL: base + "/authorize", TokenURL: base + "/oauth/access_token", GraphURL: base, HTTP: h}
}
