package instagram_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/instagram"
)

// A request that cannot be made must not put the token or the app secret, which travel in the query, into its error.
func TestAFailedRequestsErrorCarriesNoSecret(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close() // nothing listens at its address any more
	c := &instagram.Client{ClientID: "id", ClientSecret: "app-secret-value", GraphURL: closed.URL, TokenURL: closed.URL + "/oauth/access_token"}
	_, err := c.Refresh(context.Background(), "IGAAtoken-value")
	if err == nil {
		t.Fatal("no error from an unreachable server")
	}
	if errors.Is(err, instagram.ErrRejected) {
		t.Fatal("an unreachable server is not a rejection")
	}
	for _, secret := range []string{"IGAAtoken-value", "app-secret-value", "access_token", closed.URL} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error %q carries %q", err, secret)
		}
	}
	_, err = c.Exchange(context.Background(), "https://app.test/callback", "code-value")
	if err == nil || strings.Contains(err.Error(), "code-value") || strings.Contains(err.Error(), "app-secret-value") {
		t.Fatalf("exchange error %v", err)
	}
}

func TestInstagramRefusingATokenIsARejection(t *testing.T) {
	f := &instagram.Fake{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	if _, err := f.Client(srv.URL, nil).Refresh(context.Background(), "unknown"); !errors.Is(err, instagram.ErrRejected) {
		t.Fatalf("error %v, want ErrRejected", err)
	}
}
