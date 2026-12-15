package api

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/radityaaa43/platform-video/internal/publication"
)

// instagramCallbackPath is the redirect URI registered with Instagram, under PublicURL.
const instagramCallbackPath = "/api/v1/oauth/instagram/callback"

// startInstagramConnection begins connecting the Brand's Instagram account and returns the Instagram login to send the
// person to. Account Manager and Publisher.
func (s *server) startInstagramConnection(w http.ResponseWriter, r *http.Request) {
	link, err := s.pub.StartConnection(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"authorizationUrl": link})
}

// instagramCallback is where Instagram sends the person back. It answers with a redirect to the Brand's Publikasi page, whose
// `instagram` query says how it went: connected, denied or failed. A state that is not the person's own, or is used or
// expired, is 400: the Brand is not known then.
func (s *server) instagramCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	code := q.Get("code")
	if q.Get("error") != "" {
		code = "" // the person declined, or Instagram refused the login
	}
	brand, _, err := s.pub.CompleteConnection(r.Context(), actor(r), q.Get("state"), code)
	result := "connected"
	switch {
	case errors.Is(err, publication.ErrConnectDenied):
		result = "denied"
	case errors.Is(err, publication.ErrConnectFailed):
		result = "failed"
	case err != nil:
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/brands/%d/publication?instagram=%s", brand, result), http.StatusSeeOther)
}

// renewAccountConnection asks Instagram for another period on the account's token.
func (s *server) renewAccountConnection(w http.ResponseWriter, r *http.Request) {
	a, err := s.pub.RenewConnection(r.Context(), actor(r), brandID(r), pathID(r, "accountID"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, accountJSON(a))
}

// revokeAccountConnection forgets the account's token and returns the account to manual.
func (s *server) revokeAccountConnection(w http.ResponseWriter, r *http.Request) {
	if err := s.pub.RevokeConnection(r.Context(), actor(r), brandID(r), pathID(r, "accountID")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
