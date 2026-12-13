// Package api is the /api/v1 HTTP JSON API (contract: api/openapi.yaml).
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/identity"
	"github.com/radityaaa43/platform-video/internal/organization"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// Config holds what the HTTP layer needs from the environment.
type Config struct {
	PublicURL string // the one origin serving the SPA and the API; mutations must come from it
	WebDir    string // built web app (web/dist) served for every non-API path; empty in development
	// ClientIPHeader names the request header in which the reverse proxy puts the client address
	// (Nginx: X-Real-IP, which it overwrites). Empty means the connection's own address. Set it only
	// behind a proxy that overwrites the header: otherwise clients can forge it to evade throttling.
	ClientIPHeader string
	// Storage holds Product Reference Pack files. Handlers and the Catalog use only the interface.
	Storage storage.Storage
}

// The __Host- prefix makes browsers refuse the cookie unless it is Secure, Path=/ and has no Domain.
const sessionCookie = "__Host-session"

type server struct {
	cfg    Config
	origin string
	ids    *identity.Service
	org    *organization.Service
	cat    *catalog.Service
}

// New returns the HTTP handler for /api/v1.
func New(cfg Config, ids *identity.Service) http.Handler {
	s := &server{cfg: cfg, origin: strings.TrimRight(cfg.PublicURL, "/"), ids: ids, org: &organization.Service{Pool: ids.Pool}, cat: &catalog.Service{Pool: ids.Pool, Storage: cfg.Storage}}
	r := chi.NewRouter()
	r.Use(securityHeaders, s.sameOrigin)
	r.Route("/api/v1", func(r chi.Router) {
		// No session exists yet, so these mutations have no CSRF token: sameOrigin and SameSite=Lax guard them.
		r.Post("/invitations/lookup", s.lookupInvitation)
		r.Post("/invitations/accept", s.acceptInvitation)
		r.Post("/session", s.signIn)
		r.Group(func(r chi.Router) {
			r.Use(s.authenticated)
			r.Get("/session", s.currentSession)
			r.Delete("/session", s.signOut)
			r.Get("/clients", s.listClients)
			r.Post("/clients", s.createClient)
			r.Get("/clients/{clientID}", s.getClient)
			r.Patch("/clients/{clientID}", s.renameClient)
			r.Post("/clients/{clientID}/brands", s.createBrand)
			r.Post("/invitations/claim", s.claimInvitation)
			r.Get("/brands/{brandID}/members", s.listBrandMembers)
			r.Post("/brands/{brandID}/invitations", s.createInvitation)
			r.Delete("/brands/{brandID}/invitations/{invitationID}", s.revokeInvitation)
			r.Get("/brands", s.listMyBrands)
			r.Get("/brands/{brandID}/products", s.listProducts)
			r.Post("/brands/{brandID}/products", s.createProduct)
			r.Get("/brands/{brandID}/products/{productID}", s.getProduct)
			r.Post("/brands/{brandID}/products/{productID}/skus", s.createSKU)
			r.Get("/brands/{brandID}/skus/{skuID}", s.getSKU)
			r.Post("/brands/{brandID}/assignments", s.grantAssignment)
			r.Delete("/brands/{brandID}/assignments/{userID}/{role}", s.revokeAssignment)
			r.Get("/users", s.listUsers)
			r.Post("/users/{userID}/disable", s.disableUser)
			r.Get("/brands/{brandID}/skus/{skuID}/references", s.listReferences)
			r.Post("/brands/{brandID}/skus/{skuID}/references", s.importReference)
			r.Get("/brands/{brandID}/skus/{skuID}/references/{version}/preview", s.serveReference(false))
			r.Get("/brands/{brandID}/skus/{skuID}/references/{version}/download", s.serveReference(true))
		})
	})
	if cfg.WebDir != "" {
		r.Handle("/*", spa(cfg.WebDir))
	}
	return r
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

// spa serves the built web app; any path that is not a file gets index.html so React Router can route it.
// os.DirFS refuses ".." and absolute paths, so requests cannot leave dir.
func spa(dir string) http.Handler {
	fsys := os.DirFS(dir)
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(fsys, name); name == "" || err != nil || info.IsDir() {
			http.ServeFileFS(w, r, fsys, "index.html")
			return
		}
		files.ServeHTTP(w, r)
	})
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// sameOrigin refuses state-changing requests whose Origin is not the app's own origin.
func (s *server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !safeMethod(r.Method) && r.Header.Get("Origin") != s.origin {
			writeError(w, http.StatusForbidden, "bad_origin")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type ctxKey struct{}

// authenticated loads the live session (401 without one) and requires the CSRF token on mutations.
func (s *server) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.ids.Authenticate(r.Context(), cookieValue(r))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !safeMethod(r.Method) && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(sess.CSRFToken)) != 1 {
			writeError(w, http.StatusForbidden, "bad_csrf_token")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
	})
}

func session(r *http.Request) identity.Session { return r.Context().Value(ctxKey{}).(identity.Session) }

func cookieValue(r *http.Request) string {
	if c, err := r.Cookie(sessionCookie); err == nil {
		return c.Value
	}
	return ""
}

type tokenBody struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (s *server) lookupInvitation(w http.ResponseWriter, r *http.Request) {
	var in tokenBody
	if !decode(w, r, &in) {
		return
	}
	inv, err := s.ids.LookupInvitation(r.Context(), in.Token)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": inv.Email, "agencyRole": inv.AgencyRole, "brandName": inv.BrandName, "role": inv.Role, "accountExists": inv.AccountExists})
}

func (s *server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var in tokenBody
	if !decode(w, r, &in) {
		return
	}
	if err := s.ids.AcceptInvitation(r.Context(), in.Token, in.Password); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) signIn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, err := s.ids.SignIn(r.Context(), in.Email, in.Password, cookieValue(r), s.clientAddr(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Session cookie (no Max-Age): the server enforces idle and absolute lifetimes.
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: sess.Token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusOK, sessionJSON(sess))
}

// clientAddr is the address sign-in attempts are throttled by.
func (s *server) clientAddr(r *http.Request) string {
	if s.cfg.ClientIPHeader != "" {
		if v := strings.TrimSpace(r.Header.Get(s.cfg.ClientIPHeader)); v != "" {
			return v
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *server) currentSession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, sessionJSON(session(r)))
}

func (s *server) signOut(w http.ResponseWriter, r *http.Request) {
	if err := s.ids.SignOut(r.Context(), session(r).Token); err != nil {
		s.fail(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

func actor(r *http.Request) access.Actor {
	u := session(r).User
	return access.Actor{UserID: u.ID, AgencyRole: u.AgencyRole}
}

// clientID reads the {clientID} path segment; an unparsable one names no Client, so it is a 404.
func clientID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(chi.URLParam(r, "clientID"), 10, 64)
	return id
}

type nameBody struct {
	Name string `json:"name"`
}

type clientJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type brandJSON struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"clientId"`
	Name     string `json:"name"`
}

func (s *server) listClients(w http.ResponseWriter, r *http.Request) {
	type summary struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		BrandCount int64  `json:"brandCount"`
	}
	rows, err := s.org.ListClients(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []summary{}
	for _, c := range rows {
		out = append(out, summary{ID: c.ID, Name: c.Name, BrandCount: c.BrandCount})
	}
	writeJSON(w, http.StatusOK, map[string]any{"clients": out})
}

func (s *server) getClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.org.GetClient(r.Context(), actor(r), clientID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	brands := []brandJSON{}
	for _, b := range c.Brands {
		brands = append(brands, brandJSON{ID: b.ID, ClientID: b.ClientID, Name: b.Name})
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": c.ID, "name": c.Name, "brands": brands})
}

func (s *server) createClient(w http.ResponseWriter, r *http.Request) {
	var in nameBody
	if !decode(w, r, &in) {
		return
	}
	c, err := s.org.CreateClient(r.Context(), actor(r), in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, clientJSON{ID: c.ID, Name: c.Name})
}

func (s *server) renameClient(w http.ResponseWriter, r *http.Request) {
	var in nameBody
	if !decode(w, r, &in) {
		return
	}
	c, err := s.org.RenameClient(r.Context(), actor(r), clientID(r), in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, clientJSON{ID: c.ID, Name: c.Name})
}

func (s *server) createBrand(w http.ResponseWriter, r *http.Request) {
	var in nameBody
	if !decode(w, r, &in) {
		return
	}
	b, err := s.org.CreateBrand(r.Context(), actor(r), clientID(r), in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, brandJSON{ID: b.ID, ClientID: b.ClientID, Name: b.Name})
}

func sessionJSON(s identity.Session) map[string]any {
	return map[string]any{
		"user":      map[string]string{"email": s.User.Email, "agencyRole": s.User.AgencyRole},
		"csrfToken": s.CSRFToken,
	}
}

// decode reads a small JSON body; on failure it has already answered 400.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input")
		return false
	}
	return true
}

// fail maps domain errors to the ADR 0008 statuses; anything else is logged without request data.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var throttled *identity.ThrottledError
	var rejection catalog.Rejection
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &throttled):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(throttled.RetryAfter.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "too_many_attempts")
	case errors.Is(err, access.ErrNotVisible):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, access.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, organization.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, organization.ErrNameTaken), errors.Is(err, catalog.ErrNameTaken):
		writeError(w, http.StatusConflict, "name_taken")
	case errors.Is(err, organization.ErrInvalidInput), errors.Is(err, catalog.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input")
	case errors.As(err, &rejection):
		writeError(w, http.StatusBadRequest, string(rejection))
	case errors.As(err, &tooBig):
		writeError(w, http.StatusBadRequest, string(catalog.FileTooLarge))
	case errors.Is(err, identity.ErrNoSession):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
	case errors.Is(err, identity.ErrBadCredentials):
		writeError(w, http.StatusUnauthorized, "bad_credentials")
	case errors.Is(err, identity.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input")
	case errors.Is(err, identity.ErrInvitationNotFound):
		writeError(w, http.StatusNotFound, "invitation_not_found")
	case errors.Is(err, identity.ErrInvitationUsed):
		writeError(w, http.StatusConflict, "invitation_used")
	case errors.Is(err, identity.ErrInvitationRevoked):
		writeError(w, http.StatusConflict, "invitation_revoked")
	case errors.Is(err, identity.ErrInvitationExpired):
		writeError(w, http.StatusConflict, "invitation_expired")
	case errors.Is(err, identity.ErrInvitationWrongEmail):
		writeError(w, http.StatusForbidden, "invitation_wrong_email")
	case errors.Is(err, identity.ErrAssignmentNotAllowed):
		writeError(w, http.StatusConflict, "assignment_not_allowed")
	case errors.Is(err, identity.ErrEmailTaken):
		writeError(w, http.StatusConflict, "email_taken")
	case errors.Is(err, identity.ErrAlreadyAssigned):
		writeError(w, http.StatusConflict, "already_assigned")
	case errors.Is(err, identity.ErrCannotDisableSelf):
		writeError(w, http.StatusConflict, "cannot_disable_self")
	case errors.Is(err, identity.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "user_not_found")
	default:
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError sends {"error": code}; the web app maps codes to Indonesian messages.
func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func (s *server) claimInvitation(w http.ResponseWriter, r *http.Request) {
	var in tokenBody
	if !decode(w, r, &in) {
		return
	}
	if err := s.ids.ClaimInvitation(r.Context(), session(r).User, in.Token); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// brandID reads the {brandID} path segment; an unparsable one names no Brand, so it is a 404.
func brandID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(chi.URLParam(r, "brandID"), 10, 64)
	return id
}

type invitationJSON struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expiresAt"`
	Link      string    `json:"link,omitempty"`
}

func toInvitationJSON(i identity.BrandInvitation) invitationJSON {
	return invitationJSON{ID: i.ID, Email: i.Email, Role: i.Role, Status: i.Status, ExpiresAt: i.ExpiresAt, Link: i.Link}
}

func (s *server) createInvitation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	inv, err := s.ids.CreateInvitation(r.Context(), actor(r), brandID(r), in.Email, in.Role)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toInvitationJSON(inv))
}

func (s *server) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "invitationID"), 10, 64)
	if err := s.ids.RevokeInvitation(r.Context(), actor(r), brandID(r), id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listBrandMembers(w http.ResponseWriter, r *http.Request) {
	m, err := s.ids.ListBrandMembers(r.Context(), actor(r), brandID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type member struct {
		UserID int64    `json:"userId"`
		Email  string   `json:"email"`
		Roles  []string `json:"roles"`
	}
	members := []member{}
	for _, p := range m.Members {
		members = append(members, member{UserID: p.UserID, Email: p.Email, Roles: p.Roles})
	}
	invitations := []invitationJSON{}
	for _, i := range m.Invitations {
		invitations = append(invitations, toInvitationJSON(i))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"brand":          brandJSON{ID: m.Brand.ID, ClientID: m.Brand.ClientID, Name: m.Brand.Name},
		"invitableRoles": m.InvitableRoles,
		"members":        members,
		"invitations":    invitations,
	})
}

func (s *server) grantAssignment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.ids.GrantAssignment(r.Context(), actor(r), brandID(r), in.Email, in.Role); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// userID reads the {userID} path segment; an unparsable one names no user, so it is a 404.
func userID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
	return id
}

func (s *server) revokeAssignment(w http.ResponseWriter, r *http.Request) {
	if err := s.ids.RevokeAssignment(r.Context(), actor(r), brandID(r), userID(r), chi.URLParam(r, "role")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.ids.ListUsers(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type user struct {
		ID         int64  `json:"id"`
		Email      string `json:"email"`
		AgencyRole string `json:"agencyRole"`
		Disabled   bool   `json:"disabled"`
	}
	users := []user{}
	for _, u := range rows {
		users = append(users, user{ID: u.ID, Email: u.Email, AgencyRole: u.AgencyRole.String, Disabled: u.Disabled})
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *server) disableUser(w http.ResponseWriter, r *http.Request) {
	if err := s.ids.DisableUser(r.Context(), actor(r), userID(r)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
