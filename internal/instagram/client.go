// Package instagram is the OAuth client of "Instagram API with Instagram Login": the authorization URL, the exchange of the
// returned code for a long-lived token, its renewal and the account name behind it. Fake is an in-process authorization server
// that speaks the same protocol, for tests and the development server; nothing here reaches Meta unless cmd/api is given a
// client id and secret.
//
// Instagram takes some secrets in the query string, so a failed request would put them in net/http's error text. Every error
// leaves this package without a URL, a response body or a token.
package instagram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Scopes are what a Brand account grants: its name, and publishing Reels to it.
const Scopes = "instagram_business_basic,instagram_business_content_publish"

// ErrRejected means Instagram refused the code or the token (an HTTP 4xx answer): the person must connect again. Any other
// error is a failure to ask, or an answer that cannot be used, and says nothing about the code or token.
var ErrRejected = errors.New("instagram rejected the code or token")

// Grant is a long-lived token and, from Exchange, the account name it belongs to.
type Grant struct {
	AccessToken string
	ExpiresIn   time.Duration
	Username    string
}

// Client talks to Instagram. An empty URL means Meta's own.
type Client struct {
	ClientID, ClientSecret string
	AuthorizeURL           string // https://www.instagram.com/oauth/authorize
	TokenURL               string // https://api.instagram.com/oauth/access_token
	GraphURL               string // https://graph.instagram.com
	HTTP                   *http.Client
}

func or(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

// AuthorizeLink is where the person logs in and approves the connection; Instagram sends them back to redirectURI with the
// same state and a code.
func (c *Client) AuthorizeLink(redirectURI, state string) string {
	q := url.Values{"client_id": {c.ClientID}, "redirect_uri": {redirectURI}, "response_type": {"code"}, "scope": {Scopes}, "state": {state}}
	return or(c.AuthorizeURL, "https://www.instagram.com/oauth/authorize") + "?" + q.Encode()
}

// Exchange trades the code for a long-lived token and reads the account name.
func (c *Client) Exchange(ctx context.Context, redirectURI, code string) (Grant, error) {
	var short struct {
		AccessToken string `json:"access_token"`
		Data        []struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	form := url.Values{"client_id": {c.ClientID}, "client_secret": {c.ClientSecret}, "grant_type": {"authorization_code"}, "redirect_uri": {redirectURI}, "code": {code}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, or(c.TokenURL, "https://api.instagram.com/oauth/access_token"), strings.NewReader(form.Encode()))
	if err != nil {
		return Grant{}, errors.New("instagram: bad token URL")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := c.do(req, &short); err != nil {
		return Grant{}, err
	}
	if short.AccessToken == "" && len(short.Data) > 0 { // the newer answer wraps the token in a data array
		short.AccessToken = short.Data[0].AccessToken
	}
	if short.AccessToken == "" {
		return Grant{}, errors.New("instagram: no token in the answer")
	}
	var long struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := c.graph(ctx, "/access_token", url.Values{"grant_type": {"ig_exchange_token"}, "client_secret": {c.ClientSecret}, "access_token": {short.AccessToken}}, &long); err != nil {
		return Grant{}, err
	}
	if long.AccessToken == "" || long.ExpiresIn <= 0 {
		return Grant{}, errors.New("instagram: no long-lived token in the answer")
	}
	var me struct {
		Username string `json:"username"`
	}
	if err := c.graph(ctx, "/me", url.Values{"fields": {"user_id,username"}, "access_token": {long.AccessToken}}, &me); err != nil {
		return Grant{}, err
	}
	return Grant{AccessToken: long.AccessToken, ExpiresIn: time.Duration(long.ExpiresIn) * time.Second, Username: me.Username}, nil
}

// Refresh renews a long-lived token for another period. Instagram refuses a token that has expired or is under 24 hours old.
func (c *Client) Refresh(ctx context.Context, token string) (Grant, error) {
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := c.graph(ctx, "/refresh_access_token", url.Values{"grant_type": {"ig_refresh_token"}, "access_token": {token}}, &out); err != nil {
		return Grant{}, err
	}
	if out.AccessToken == "" || out.ExpiresIn <= 0 {
		return Grant{}, errors.New("instagram: no token in the answer")
	}
	return Grant{AccessToken: out.AccessToken, ExpiresIn: time.Duration(out.ExpiresIn) * time.Second}, nil
}

func (c *Client) graph(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, or(c.GraphURL, "https://graph.instagram.com")+path+"?"+q.Encode(), nil)
	if err != nil {
		return errors.New("instagram: bad graph URL")
	}
	return c.do(req, out)
}

func (c *Client) do(req *http.Request, out any) error {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) { // its text carries the URL, and with it the secrets in the query
			return fmt.Errorf("instagram: request failed: %w", uerr.Err)
		}
		return errors.New("instagram: request failed")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode >= 400 && res.StatusCode < 500:
		return ErrRejected
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("instagram: status %d", res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out); err != nil {
		return errors.New("instagram: unreadable answer")
	}
	return nil
}
