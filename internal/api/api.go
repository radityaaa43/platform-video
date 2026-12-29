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
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/assembly"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/campaign"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/cost"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/identity"
	"github.com/radityaaa43/platform-video/internal/mandate"
	"github.com/radityaaa43/platform-video/internal/notification"
	"github.com/radityaaa43/platform-video/internal/organization"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/publication"
	"github.com/radityaaa43/platform-video/internal/purge"
	"github.com/radityaaa43/platform-video/internal/qc"
	"github.com/radityaaa43/platform-video/internal/rights"
	"github.com/radityaaa43/platform-video/internal/storage"
	"github.com/radityaaa43/platform-video/internal/storyboard"
	"github.com/radityaaa43/platform-video/internal/workqueue"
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
	// Estimator prices the information-only cost estimate of a storyboard; nil means the Fake Provider's rates.
	Estimator storyboard.Estimator
	// Planner drafts storyboards for "Draf dengan AI"; nil means that choice answers 503. Only tests and development use the Fake.
	Planner storyboard.ScriptPlanner
	// Production queues a locked Storyboard Version's Render Jobs in the lock's transaction. cmd/api always sets it
	// (an insert-only production.Runner); the jobs are worked by cmd/worker, which picks the Provider. Only tests leave it nil.
	Production Producer
	// Captioner drafts the caption of a Publication Package; nil means captions are written by hand and "Draf caption dengan AI"
	// answers 503. Only tests and development use the Fake.
	Captioner publication.CaptionWriter
	// Instagram and TokenKey connect Brand Instagram accounts through OAuth; nil Instagram or an empty key means "Hubungkan Instagram"
	// answers 503. TokenKey (32 bytes) encrypts the tokens at rest. Tests and development use instagram.Fake; production a real Client.
	Instagram publication.Instagram
	TokenKey  []byte
}

// The __Host- prefix makes browsers refuse the cookie unless it is Secure, Path=/ and has no Domain.
const sessionCookie = "__Host-session"

type server struct {
	cfg    Config
	origin string
	ids    *identity.Service
	org    *organization.Service
	cat    *catalog.Service
	aud    *audit.Service
	rights *rights.Service
	man    *mandate.Service
	camp   *campaign.Service
	sb     *storyboard.Service
	prod   *production.Service
	notes  *notification.Service
	qc     *qc.Service
	video  *assembly.Service
	work   *workqueue.Service
	pub    *publication.Service
	purge  *purge.Service
}

// New returns the HTTP handler for /api/v1.
func New(cfg Config, ids *identity.Service) http.Handler {
	s := &server{cfg: cfg, origin: strings.TrimRight(cfg.PublicURL, "/"), ids: ids, org: &organization.Service{Pool: ids.Pool}, cat: &catalog.Service{Pool: ids.Pool, Storage: cfg.Storage}, rights: &rights.Service{Pool: ids.Pool, Now: ids.Now}, aud: &audit.Service{Pool: ids.Pool}, man: &mandate.Service{Pool: ids.Pool}, camp: &campaign.Service{Pool: ids.Pool, Now: ids.Now}, sb: &storyboard.Service{Pool: ids.Pool, Estimator: cfg.Estimator, Planner: cfg.Planner, Production: cfg.Production, Now: ids.Now}}
	s.prod = &production.Service{Pool: ids.Pool, Storage: cfg.Storage, Catalog: s.cat}
	s.notes = &notification.Service{Pool: ids.Pool}
	s.qc = &qc.Service{Pool: ids.Pool, Storage: cfg.Storage}
	if q, ok := cfg.Production.(qc.AssemblyQueue); ok { // the same insert-only Runner that queues production queues assembly
		s.qc.Assembly = q
	}
	if q, ok := cfg.Production.(qc.AnimationQueue); ok { // and animates a keyframe still that passes
		s.qc.Animation = q
	}
	s.work = &workqueue.Service{Pool: ids.Pool, QC: s.qc, Notes: s.notes}
	s.pub = &publication.Service{Pool: ids.Pool, Rights: s.rights, Captioner: cfg.Captioner, Instagram: cfg.Instagram, TokenKey: cfg.TokenKey, RedirectURI: s.origin + instagramCallbackPath, Now: ids.Now}
	s.qc.Packages = s.pub
	s.purge = &purge.Service{Pool: ids.Pool, Storage: cfg.Storage, Now: ids.Now}
	s.video = &assembly.Service{Pool: ids.Pool, Storage: cfg.Storage, Catalog: s.cat, Rights: s.rights}
	if q, ok := cfg.Production.(assembly.Queue); ok {
		s.video.Queue = q
	}
	if q, ok := cfg.Production.(assembly.FinalQCQueue); ok { // Automated QC of an External Finish and of an imported clip
		s.video.FinalQC = q
	}
	if q, ok := cfg.Production.(catalog.StudyQueue); ok { // and the Render Jobs of Character Studies
		s.cat.Studies = q
	}
	if t, ok := cfg.Planner.(catalog.TraitExtractor); ok { // Claude, or the Fake, drafts storyboards and extracts traits alike
		s.cat.Traits = t
	}
	if q, ok := cfg.Production.(production.TakeQCQueue); ok {
		s.prod.AutoQC = q
	}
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
			r.Patch("/clients/{clientID}", s.updateClient)
			r.Post("/clients/{clientID}/brands", s.createBrand)
			r.Post("/invitations/claim", s.claimInvitation)
			r.Get("/brands/{brandID}/members", s.listBrandMembers)
			r.Post("/brands/{brandID}/invitations", s.createInvitation)
			r.Delete("/brands/{brandID}/invitations/{invitationID}", s.revokeInvitation)
			r.Get("/brands", s.listMyBrands)
			r.Get("/search", s.search)
			r.Get("/work-queue", s.getWorkQueue)
			r.Get("/dashboard/campaigns", s.getDashboardCampaigns)
			r.Get("/dashboard/deliverables", s.getDashboardDeliverables)
			r.Get("/dashboard/posts", s.getDashboardPosts)
			r.Get("/qc/takes", s.listQCTakes)
			r.Get("/qc/video-versions", s.listFinalQC)
			r.Post("/brands/{brandID}/video-versions/{videoVersionID}/review", s.recordFinalReview)
			r.Post("/brands/{brandID}/storyboard-versions/{versionID}/external-finishes", s.uploadExternalFinish)
			r.Post("/brands/{brandID}/takes/{takeID}/review", s.recordTakeReview)
			r.Put("/brands/{brandID}/shots/{shotID}/selected-take", s.selectTake)
			r.Get("/brands/{brandID}/takes/{takeID}/stream", s.serveTake)
			r.Get("/brands/{brandID}/takes/{takeID}/poster", s.serveTakePoster)
			r.Post("/brands/{brandID}/storyboard-versions/{versionID}/assembly-retries", s.retryAssembly)
			r.Get("/brands/{brandID}/video-versions/{videoVersionID}/stream", s.serveVideo("", false))
			r.Get("/brands/{brandID}/video-versions/{videoVersionID}/poster", s.serveVideoPoster)
			r.Get("/brands/{brandID}/video-versions/{videoVersionID}/download", s.serveVideo("", true))
			r.Get("/brands/{brandID}/video-versions/{videoVersionID}/subtitles", s.serveVideo("vtt", false))
			r.Get("/brands/{brandID}/video-versions/{videoVersionID}/subtitles.srt", s.serveVideo("srt", true))
			r.Get("/purge-ready", s.purgeReady)
			r.Get("/brands/{brandID}/video-versions/{videoVersionID}/purge-preview", s.previewVideoVersionPurge)
			r.Post("/brands/{brandID}/video-versions/{videoVersionID}/purge", s.purgeVideoVersion)
			r.Get("/brands/{brandID}/purge-preview", s.previewBrandPurge)
			r.Post("/brands/{brandID}/purge", s.purgeBrand)
			r.Post("/brands/{brandID}/publication-intents/{intentID}/takedown-tasks", s.openPurgeTakedownTask)
			r.Get("/brands/{brandID}/accounts", s.listAccounts)
			r.Post("/brands/{brandID}/accounts", s.recordAccount)
			r.Post("/brands/{brandID}/instagram-connections", s.startInstagramConnection)
			r.Get("/oauth/instagram/callback", s.instagramCallback)
			r.Post("/brands/{brandID}/accounts/{accountID}/connection/renewals", s.renewAccountConnection)
			r.Delete("/brands/{brandID}/accounts/{accountID}/connection", s.revokeAccountConnection)
			r.Get("/brands/{brandID}/publication-packages", s.listPackages)
			r.Get("/brands/{brandID}/publication-packages/{packageID}", s.getPackage)
			r.Put("/brands/{brandID}/publication-packages/{packageID}", s.editPackage)
			r.Get("/brands/{brandID}/publication-packages/{packageID}/video", s.servePackageVideo(false))
			r.Get("/brands/{brandID}/publication-packages/{packageID}/subtitles", s.servePackageVideo(true))
			r.Post("/brands/{brandID}/publication-packages/{packageID}/approvals", s.decidePackage)
			r.Post("/brands/{brandID}/publication-packages/{packageID}/submissions", s.submitPackage)
			r.Post("/brands/{brandID}/video-versions/{videoVersionID}/package-submissions", s.submitVideoPackages)
			r.Post("/brands/{brandID}/video-versions/{videoVersionID}/package-approvals", s.decideVideoPackages)
			r.Post("/brands/{brandID}/publication-packages/{packageID}/caption-drafts", s.draftCaption)
			r.Post("/brands/{brandID}/publication-packages/{packageID}/intents", s.scheduleIntent)
			r.Get("/brands/{brandID}/publication-intents", s.listIntents)
			r.Put("/brands/{brandID}/publication-intents/{intentID}/schedule", s.rescheduleIntent)
			r.Post("/brands/{brandID}/publication-intents/{intentID}/cancellations", s.cancelIntent)
			r.Post("/brands/{brandID}/publication-intents/{intentID}/retries", s.retryIntent)
			r.Get("/brands/{brandID}/publication-intents/{intentID}/upload-package", s.downloadUploadPackage)
			r.Post("/brands/{brandID}/publication-intents/{intentID}/upload-proofs", s.recordUploadProof)
			r.Get("/brands/{brandID}/posts/{intentID}", s.getPost)
			r.Post("/brands/{brandID}/posts/{intentID}/metric-snapshots", s.recordMetrics)
			r.Get("/brands/{brandID}/performance-report", s.getPerformanceReport)
			r.Post("/brands/{brandID}/takedown-tasks/{taskID}/completions", s.completeTakedown)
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
			r.Get("/audit-events", s.listAuditEvents)
			r.Get("/brands/{brandID}/scenes", s.listScenes)
			r.Post("/brands/{brandID}/scenes", s.createScene)
			r.Post("/brands/{brandID}/scenes/{sceneID}/versions", s.addSceneVersion)
			r.Get("/brands/{brandID}/scenes/{sceneID}/versions/{version}/preview", s.previewScene)
			r.Get("/brands/{brandID}/claims", s.listClaims)
			r.Post("/brands/{brandID}/claims", s.createClaim)
			r.Get("/brands/{brandID}/claims/{claimID}", s.getClaim)
			r.Post("/brands/{brandID}/claims/{claimID}/versions", s.addClaimVersion)
			r.Post("/brands/{brandID}/claims/{claimID}/revoke", s.revokeClaim)
			r.Get("/brands/{brandID}/claims/{claimID}/validity", s.claimValidity)
			r.Get("/brands/{brandID}/usage-grants", s.listGrants)
			r.Post("/brands/{brandID}/usage-grants", s.createGrant)
			r.Get("/brands/{brandID}/usage-grants/{grantID}", s.getGrant)
			r.Post("/brands/{brandID}/usage-grants/{grantID}/revoke", s.revokeGrant)
			r.Get("/brands/{brandID}/mandate", s.getMandate)
			r.Put("/brands/{brandID}/mandate", s.changeMandate)
			r.Get("/brands/{brandID}/mandate/versions", s.listMandateVersions)
			r.Get("/brands/{brandID}/voices", s.listVoices)
			r.Post("/brands/{brandID}/voices", s.createVoice)
			r.Post("/brands/{brandID}/voices/{voiceID}/versions", s.lockVoiceVersion)
			r.Get("/brands/{brandID}/voices/{voiceID}/versions/{version}/audio", s.previewVoiceVersion)
			r.Get("/agency/voices", s.listVoices)
			r.Post("/agency/voices", s.createVoice)
			r.Post("/agency/voices/{voiceID}/versions", s.lockVoiceVersion)
			r.Get("/agency/voices/{voiceID}/versions/{version}/audio", s.previewVoiceVersion)
			r.Get("/brands/{brandID}/music", s.listMusic)
			r.Post("/brands/{brandID}/music", s.addMusic)
			r.Get("/brands/{brandID}/characters", s.listCharacters)
			r.Post("/brands/{brandID}/characters", s.createCharacter)
			r.Post("/brands/{brandID}/characters/{characterID}/versions/{version}/images", s.addCharacterImage)
			r.Get("/brands/{brandID}/characters/{characterID}/versions/{version}/images/{imageID}/preview", s.previewCharacterImage())
			r.Post("/brands/{brandID}/characters/{characterID}/versions/{version}/checks/{check}", s.recordCharacterCheck)
			r.Get("/brands/{brandID}/characters/{characterID}/versions/{version}/checks/{checkID}/evidence", s.previewCharacterEvidence())
			r.Post("/brands/{brandID}/characters/{characterID}/versions/{version}/lock", s.lockCharacterVersion)
			r.Put("/brands/{brandID}/characters/{characterID}/versions/{version}", s.setCharacterIdentity)
			r.Get("/brands/{brandID}/characters/{characterID}/versions/{version}/studies", s.listCharacterStudies)
			r.Post("/brands/{brandID}/characters/{characterID}/versions/{version}/studies", s.generateCharacterStudies)
			r.Post("/brands/{brandID}/characters/{characterID}/versions/{version}/studies/traits", s.extractCharacterTraits)
			r.Get("/brands/{brandID}/characters/{characterID}/versions/{version}/studies/{studyID}/image", s.previewCharacterStudy())
			r.Post("/brands/{brandID}/characters/{characterID}/versions/{version}/studies/{studyID}/choose", s.chooseCharacterStudy)
			r.Post("/brands/{brandID}/characters/{characterID}/versions/{version}/studies/{studyID}/voice", s.saveCharacterStudyVoice)
			r.Get("/brands/{brandID}/overview", s.brandOverview)
			r.Get("/brands/{brandID}/campaigns", s.listCampaigns)
			r.Post("/brands/{brandID}/campaigns", s.createCampaign)
			r.Get("/brands/{brandID}/campaigns/options", s.campaignOptions)
			r.Get("/brands/{brandID}/campaigns/{campaignID}", s.getCampaign)
			r.Put("/brands/{brandID}/campaigns/{campaignID}", s.updateCampaign)
			r.Get("/brands/{brandID}/campaigns/{campaignID}/ads", s.listAds)
			r.Post("/brands/{brandID}/campaigns/{campaignID}/ads", s.createAd)
			r.Get("/brands/{brandID}/campaigns/{campaignID}/ads/{adID}", s.getAd)
			r.Get("/brands/{brandID}/storyboard-versions/{versionID}", s.getStoryboardVersion)
			r.Put("/brands/{brandID}/storyboard-versions/{versionID}/order", s.reorderShots)
			r.Post("/brands/{brandID}/storyboard-versions/{versionID}/spread", s.spreadDuration)
			r.Post("/brands/{brandID}/storyboard-versions/{versionID}/lock", s.lockStoryboardVersion)
			r.Put("/brands/{brandID}/storyboard-versions/{versionID}/shots/{shotID}", s.updateShot)
			r.Delete("/brands/{brandID}/storyboard-versions/{versionID}/shots/{shotID}", s.removeShot)
			r.Post("/brands/{brandID}/storyboard-versions/{versionID}/shots/{shotID}/duplicate", s.duplicateShot)
			r.Post("/brands/{brandID}/shots/{shotID}/takes", s.importFootage)
			r.Post("/brands/{brandID}/storyboard-versions/{versionID}/shots/{shotID}/regenerations", s.regenerateShot)
			r.Post("/brands/{brandID}/shots/{shotID}/limit-extensions", s.extendLimit)
			r.Get("/notifications", s.listNotifications)
			r.Post("/notifications/{notificationID}/read", s.readNotification)
			r.Get("/agency/characters", s.listCharacters)
			r.Post("/agency/characters", s.createCharacter)
			r.Post("/agency/characters/{characterID}/versions/{version}/images", s.addCharacterImage)
			r.Get("/agency/characters/{characterID}/versions/{version}/images/{imageID}/preview", s.previewCharacterImage())
			r.Post("/agency/characters/{characterID}/versions/{version}/checks/{check}", s.recordCharacterCheck)
			r.Get("/agency/characters/{characterID}/versions/{version}/checks/{checkID}/evidence", s.previewCharacterEvidence())
			r.Post("/agency/characters/{characterID}/versions/{version}/lock", s.lockCharacterVersion)
			r.Put("/agency/characters/{characterID}/versions/{version}", s.setCharacterIdentity)
			r.Get("/agency/characters/{characterID}/versions/{version}/studies", s.listCharacterStudies)
			r.Post("/agency/characters/{characterID}/versions/{version}/studies", s.generateCharacterStudies)
			r.Post("/agency/characters/{characterID}/versions/{version}/studies/traits", s.extractCharacterTraits)
			r.Get("/agency/characters/{characterID}/versions/{version}/studies/{studyID}/image", s.previewCharacterStudy())
			r.Post("/agency/characters/{characterID}/versions/{version}/studies/{studyID}/choose", s.chooseCharacterStudy)
			r.Post("/agency/characters/{characterID}/versions/{version}/studies/{studyID}/voice", s.saveCharacterStudyVoice)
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
		ID         int64        `json:"id"`
		Name       string       `json:"name"`
		BrandCount int64        `json:"brandCount"`
		Cost       *cost.Totals `json:"cost,omitempty"` // only for an Agency Admin
	}
	rows, err := s.org.ListClients(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q := db.New(s.ids.Pool)
	totals, err := cost.Clients(r.Context(), q, actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []summary{}
	for _, c := range rows {
		item := summary{ID: c.ID, Name: c.Name, BrandCount: c.BrandCount}
		if totals != nil {
			t := totals[c.ID]
			item.Cost = &t
		}
		out = append(out, item)
	}
	total, err := cost.Total(r.Context(), q, actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	res := map[string]any{"clients": out}
	if total != nil {
		res["total"] = total
	}
	// Agency Overhead belongs to no Brand or Client: only an Agency Admin sees it.
	if overhead, err := cost.Overhead(r.Context(), q, actor(r)); err != nil {
		s.fail(w, r, err)
		return
	} else if overhead != nil {
		res["agencyOverhead"] = overhead
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) getClient(w http.ResponseWriter, r *http.Request) {
	c, err := s.org.GetClient(r.Context(), actor(r), clientID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q := db.New(s.ids.Pool)
	clientTotals, err := cost.Clients(r.Context(), q, actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	brandTotals, err := cost.Brands(r.Context(), q, actor(r), c.ID, 0)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type brandCard struct {
		brandJSON
		CampaignCount int32        `json:"campaignCount"`
		ApprovalCount int32        `json:"approvalCount"`  // submitted packages still waiting for their Approval
		Cost          *cost.Totals `json:"cost,omitempty"` // only for an Agency Admin
	}
	brands := []brandCard{}
	for _, b := range c.Brands {
		card := brandCard{brandJSON: brandJSON{ID: b.ID, ClientID: b.ClientID, Name: b.Name}, CampaignCount: b.CampaignCount, ApprovalCount: b.ApprovalCount}
		if t, ok := brandTotals[b.ID]; ok {
			card.Cost = &t
		}
		brands = append(brands, card)
	}
	res := map[string]any{"id": c.ID, "name": c.Name, "contractEndDate": c.ContractEndDate, "retentionMonths": c.RetentionMonths, "brands": brands}
	if clientTotals != nil {
		res["cost"] = clientTotals[c.ID]
	}
	writeJSON(w, http.StatusOK, res)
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

// updateClient renames the Client and/or changes its Retention Policy; a field left out stays, null clears a Retention Policy field.
func (s *server) updateClient(w http.ResponseWriter, r *http.Request) {
	var in organization.ClientUpdate
	if !decode(w, r, &in) {
		return
	}
	c, err := s.org.UpdateClient(r.Context(), actor(r), clientID(r), in)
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
	var gate *catalog.GateError
	var invalid *campaign.InvalidError
	var invalidPolicy *organization.InvalidError
	var invalidShot *storyboard.InvalidError
	var draftErr *storyboard.DraftError
	var claimsErr *assembly.ClaimsError
	var storyboardGate *storyboard.GateError
	var captionErr *publication.CaptionError
	var refusal *publication.Refusal
	var invalidMetrics *publication.InvalidError
	switch {
	case errors.As(err, &throttled):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(throttled.RetryAfter.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "too_many_attempts")
	case errors.Is(err, access.ErrNotVisible):
		s.recordDenied(r, http.StatusNotFound)
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, access.ErrForbidden):
		s.recordDenied(r, http.StatusForbidden)
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, organization.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, purge.ErrPurged):
		writeError(w, http.StatusGone, "media_purged")
	case errors.Is(err, purge.ErrNameMismatch):
		writeError(w, http.StatusUnprocessableEntity, "name_mismatch")
	case errors.Is(err, purge.ErrAlreadyPurged):
		writeError(w, http.StatusConflict, "already_purged")
	case errors.Is(err, publication.ErrVideoPurged):
		writeError(w, http.StatusConflict, "video_version_purged")
	case errors.Is(err, publication.ErrMusicLicense):
		writeError(w, http.StatusConflict, "music_license_expired")
	case errors.Is(err, publication.ErrAfterPurgeDeadline):
		writeError(w, http.StatusConflict, "after_purge_deadline")
	case errors.As(err, &invalid):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input", "fields": invalid.Fields})
	case errors.As(err, &invalidPolicy):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input", "fields": invalidPolicy.Fields})
	case errors.As(err, &invalidMetrics):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input", "fields": invalidMetrics.Fields})
	case errors.As(err, &invalidShot):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_input", "fields": invalidShot.Fields})
	case errors.As(err, &draftErr) && draftErr.Code == "claims":
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "claim_not_approved", "claimIds": draftErr.ClaimIDs})
	case errors.As(err, &draftErr):
		writeError(w, http.StatusBadGateway, "draft_"+draftErr.Code)
	case errors.As(err, &captionErr) && captionErr.Code == "claims":
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "caption_claim_not_approved", "claimIds": captionErr.ClaimIDs})
	case errors.As(err, &captionErr):
		writeError(w, http.StatusBadGateway, "caption_"+captionErr.Code)
	case errors.Is(err, publication.ErrCaptionerUnavailable):
		writeError(w, http.StatusServiceUnavailable, "captioner_unavailable")
	case errors.Is(err, publication.ErrDraftInFlight):
		writeError(w, http.StatusConflict, "caption_in_flight")
	case errors.Is(err, publication.ErrConnectionUnavailable):
		writeError(w, http.StatusServiceUnavailable, "instagram_unavailable")
	case errors.Is(err, publication.ErrStateInvalid):
		writeError(w, http.StatusBadRequest, "oauth_state_invalid")
	case errors.Is(err, publication.ErrNotConnected):
		writeError(w, http.StatusConflict, "not_connected")
	case errors.Is(err, publication.ErrReconnectRequired):
		writeError(w, http.StatusConflict, "reconnect_required")
	case errors.Is(err, publication.ErrProviderFailed):
		writeError(w, http.StatusBadGateway, "instagram_unreachable")
	case errors.Is(err, publication.ErrAccountExists):
		writeError(w, http.StatusConflict, "account_exists")
	case errors.As(err, &refusal):
		writeError(w, http.StatusConflict, refusal.Code)
	case errors.Is(err, publication.ErrCommentRequired):
		writeError(w, http.StatusBadRequest, "comment_required")
	case errors.Is(err, publication.ErrNotApproved):
		writeError(w, http.StatusConflict, "package_not_approved")
	case errors.Is(err, publication.ErrAlreadyScheduled):
		writeError(w, http.StatusConflict, "already_scheduled")
	case errors.Is(err, publication.ErrNotRetryable):
		writeError(w, http.StatusConflict, "not_retryable")
	case errors.Is(err, publication.ErrSendStarted):
		writeError(w, http.StatusConflict, "send_started")
	case errors.Is(err, publication.ErrScheduleEnded):
		writeError(w, http.StatusConflict, "schedule_ended")
	case errors.Is(err, publication.ErrTakedownExists):
		writeError(w, http.StatusConflict, "takedown_task_exists")
	case errors.Is(err, publication.ErrNotLive):
		writeError(w, http.StatusConflict, "not_live")
	case errors.Is(err, publication.ErrNotUploadReady):
		writeError(w, http.StatusConflict, "not_upload_ready")
	case errors.Is(err, publication.ErrRevalidationFailed):
		writeError(w, http.StatusConflict, "revalidation_failed")
	case errors.Is(err, publication.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input")
	case errors.Is(err, storyboard.ErrPlannerUnavailable):
		writeError(w, http.StatusServiceUnavailable, "planner_unavailable")
	case errors.Is(err, catalog.ErrExtractorUnavailable):
		writeError(w, http.StatusServiceUnavailable, "extractor_unavailable")
	case errors.As(err, &storyboardGate):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "gate_failed", "missing": lockGapsJSON(storyboardGate.Missing)})
	case errors.Is(err, production.ErrNotRegenerable):
		writeError(w, http.StatusConflict, "not_regenerable")
	case errors.Is(err, production.ErrAttemptInFlight):
		writeError(w, http.StatusConflict, "attempt_in_flight")
	case errors.Is(err, production.ErrNotAwaitingExtension):
		writeError(w, http.StatusConflict, "not_awaiting_limit_extension")
	case errors.Is(err, production.ErrInvalidExtension), errors.Is(err, production.ErrInvalidExpressiveness):
		writeError(w, http.StatusBadRequest, "invalid_input")
	case errors.Is(err, production.ErrNotFootageShot):
		writeError(w, http.StatusConflict, "not_footage_shot")
	case errors.Is(err, qc.ErrCreatorUnknown):
		s.recordDenied(r, http.StatusForbidden)
		writeError(w, http.StatusForbidden, "creator_unknown")
	case errors.As(err, &claimsErr):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "claim_not_approved", "claimIds": claimsErr.ClaimIDs})
	case errors.Is(err, assembly.ErrVersionNotLocked):
		writeError(w, http.StatusConflict, "version_not_locked")
	case errors.Is(err, assembly.ErrNothingToRetry):
		writeError(w, http.StatusConflict, "nothing_to_retry")
	case errors.Is(err, qc.ErrAlreadyReviewed):
		writeError(w, http.StatusConflict, "already_reviewed")
	case errors.Is(err, qc.ErrSuperseded):
		writeError(w, http.StatusConflict, "video_version_superseded")
	case errors.Is(err, qc.ErrNotReviewable):
		writeError(w, http.StatusConflict, "take_not_reviewable")
	case errors.Is(err, qc.ErrNotPass):
		writeError(w, http.StatusConflict, "take_not_pass")
	case errors.Is(err, qc.ErrReasonRequired):
		writeError(w, http.StatusBadRequest, "reason_required")
	case errors.Is(err, qc.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input")
	case errors.Is(err, storyboard.ErrVersionLocked):
		writeError(w, http.StatusConflict, "version_locked")
	case errors.Is(err, storyboard.ErrChanged):
		writeError(w, http.StatusConflict, "storyboard_changed")
	case errors.Is(err, storyboard.ErrTooManyShots):
		writeError(w, http.StatusConflict, "shot_limit")
	case errors.Is(err, storyboard.ErrLastShot):
		writeError(w, http.StatusConflict, "last_shot")
	case errors.Is(err, storyboard.ErrDurationUnreachable):
		writeError(w, http.StatusConflict, "duration_unreachable")
	case errors.Is(err, campaign.ErrVersionNotLocked):
		writeError(w, http.StatusConflict, "character_version_not_locked")
	case errors.Is(err, mandate.ErrChanged):
		writeError(w, http.StatusConflict, "mandate_changed")
	case errors.Is(err, mandate.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input")
	case errors.Is(err, organization.ErrNameTaken), errors.Is(err, catalog.ErrNameTaken), errors.Is(err, campaign.ErrNameTaken):
		writeError(w, http.StatusConflict, "name_taken")
	case errors.Is(err, organization.ErrInvalidInput), errors.Is(err, catalog.ErrInvalidInput), errors.Is(err, rights.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input")
	case errors.As(err, &gate):
		missing := []map[string]string{}
		for _, g := range gate.Missing {
			missing = append(missing, map[string]string{"check": g.Check, "message": g.Message})
		}
		writeJSON(w, http.StatusConflict, map[string]any{"error": "gate_failed", "missing": missing})
	case errors.Is(err, catalog.ErrStudyNotReady):
		writeError(w, http.StatusConflict, "study_not_ready")
	case errors.Is(err, catalog.ErrStudySaved):
		writeError(w, http.StatusConflict, "study_saved")
	case errors.Is(err, catalog.ErrVersionLocked):
		writeError(w, http.StatusConflict, "version_locked")
	case errors.As(err, &rejection):
		writeError(w, http.StatusBadRequest, string(rejection))
	case errors.Is(err, rights.ErrAlreadyRevoked):
		writeError(w, http.StatusConflict, "already_revoked")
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
		Email           string `json:"email"`
		Role            string `json:"role"`
		SelectInMandate bool   `json:"selectInMandate"`
	}
	if !decode(w, r, &in) {
		return
	}
	inv, err := s.ids.CreateInvitation(r.Context(), actor(r), brandID(r), in.Email, in.Role, in.SelectInMandate)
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
	res := map[string]any{
		"brand":          brandJSON{ID: m.Brand.ID, ClientID: m.Brand.ClientID, Name: m.Brand.Name},
		"invitableRoles": m.InvitableRoles,
		"members":        members,
		"invitations":    invitations,
	}
	// The Brand overview shows the Brand's cost to an Agency Admin.
	totals, err := cost.Brands(r.Context(), db.New(s.ids.Pool), actor(r), 0, m.Brand.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if t, ok := totals[m.Brand.ID]; ok {
		res["cost"] = t
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) grantAssignment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email           string `json:"email"`
		Role            string `json:"role"`
		SelectInMandate bool   `json:"selectInMandate"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.ids.GrantAssignment(r.Context(), actor(r), brandID(r), in.Email, in.Role, in.SelectInMandate); err != nil {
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
	assignments, err := s.ids.ListUserBrandRoles(r.Context(), actor(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type brandRole struct {
		BrandID   int64  `json:"brandId"`
		BrandName string `json:"brandName"`
		Role      string `json:"role"`
	}
	type user struct {
		ID         int64       `json:"id"`
		Email      string      `json:"email"`
		AgencyRole string      `json:"agencyRole"`
		Disabled   bool        `json:"disabled"`
		BrandRoles []brandRole `json:"brandRoles"`
	}
	users := []user{}
	byID := map[int64]int{}
	for _, u := range rows {
		byID[u.ID] = len(users)
		users = append(users, user{ID: u.ID, Email: u.Email, AgencyRole: u.AgencyRole.String, Disabled: u.Disabled, BrandRoles: []brandRole{}})
	}
	for _, a := range assignments {
		if i, ok := byID[a.UserID]; ok {
			users[i].BrandRoles = append(users[i].BrandRoles, brandRole{BrandID: a.BrandID, BrandName: a.BrandName, Role: a.Role})
		}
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

// recordDenied audits a 403 or 404 the Access module gave on a Brand's resource, so an Agency Admin can spot
// probing across Brands. A failure to record is logged and never changes the answer. Only the route pattern
// is kept, never the path or body.
func (s *server) recordDenied(r *http.Request, status int) {
	sess, ok := r.Context().Value(ctxKey{}).(identity.Session)
	brand := brandID(r)
	if !ok || brand == 0 {
		return
	}
	err := s.aud.Denied(r.Context(), sess.User.ID, brand, status == http.StatusNotFound, map[string]string{
		"status": strconv.Itoa(status), "method": r.Method, "route": chi.RouteContext(r.Context()).RoutePattern(),
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "recording denied access failed", "error", err)
	}
}

func int8Ptr(v pgtype.Int8) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

func textPtr(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

// listAuditEvents answers GET /audit-events: brandId, actorId, action and before filter, limit sizes the page.
func (s *server) listAuditEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := audit.Filter{Action: q.Get("action"), Limit: 50}
	for name, dst := range map[string]*int64{"brandId": &f.BrandID, "actorId": &f.ActorID, "before": &f.BeforeID} {
		if v := q.Get(name); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input")
				return
			}
			*dst = n
		}
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			writeError(w, http.StatusBadRequest, "invalid_input")
			return
		}
		f.Limit = int32(n)
	}
	page, err := s.aud.List(r.Context(), actor(r), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type event struct {
		ID          int64           `json:"id"`
		CreatedAt   time.Time       `json:"createdAt"`
		Action      string          `json:"action"`
		ActorID     *int64          `json:"actorId"`
		ActorEmail  *string         `json:"actorEmail"`
		BrandID     *int64          `json:"brandId"`
		BrandName   *string         `json:"brandName"`
		SubjectType string          `json:"subjectType"`
		SubjectID   *int64          `json:"subjectId"`
		Metadata    json.RawMessage `json:"metadata"`
	}
	events := []event{}
	for _, e := range page.Events {
		events = append(events, event{e.ID, e.CreatedAt.Time, e.Action, int8Ptr(e.ActorUserID), textPtr(e.ActorEmail), int8Ptr(e.BrandID), textPtr(e.BrandName), e.SubjectType, int8Ptr(e.SubjectID), e.Metadata})
	}
	brands := []map[string]any{}
	for _, b := range page.Brands {
		brands = append(brands, map[string]any{"id": b.ID, "name": b.Name, "clientName": b.ClientName})
	}
	people := []map[string]any{}
	for _, p := range page.People {
		people = append(people, map[string]any{"id": p.ID, "email": p.Email})
	}
	var next *int64
	if page.NextBefore != 0 {
		next = &page.NextBefore
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events, "nextBefore": next, "actions": page.Actions, "brands": brands, "people": people})
}
