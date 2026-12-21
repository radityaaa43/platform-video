// Command api serves the /api/v1 HTTP API and the built web app from one origin, and bootstraps
// the first Agency Admin.
//
//	api serve
//	api bootstrap-admin -email admin@agency.example
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/db/migrations"
	"github.com/radityaaa43/platform-video/internal/api"
	"github.com/radityaaa43/platform-video/internal/identity"
	"github.com/radityaaa43/platform-video/internal/instagram"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/publication"
	"github.com/radityaaa43/platform-video/internal/storage"
	"github.com/radityaaa43/platform-video/internal/storyboard"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

type config struct {
	Env            string
	DatabaseURL    string
	PublicURL      string
	Addr           string
	WebDir         string
	ClientIPHeader string
	StorageDir     string      // the filesystem Storage, used when S3 is nil
	S3             *storage.S3 // the S3_ variables: MinIO in development, Cloudflare R2 before the pilot holds real Client material
	// TokenKey encrypts Instagram account tokens at rest; the client id and secret are those of the Instagram app. Empty id and secret
	// mean no Instagram app: development then uses the in-process fake, production leaves "Hubungkan Instagram" unavailable.
	TokenKey                     []byte
	InstagramID, InstagramSecret string
	Live                         provider.Live // PROVIDERS_LIVE, as the worker reads it (ADR-0015)
}

// loadConfig reads the environment. Development has local defaults; production has none, so a
// missing value fails at start instead of quietly running with a development setting.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{
		Env:            getenv("APP_ENV"),
		DatabaseURL:    getenv("DATABASE_URL"),
		PublicURL:      strings.TrimRight(getenv("PUBLIC_URL"), "/"),
		Addr:           getenv("ADDR"),
		WebDir:         getenv("WEB_DIR"),
		ClientIPHeader: getenv("CLIENT_IP_HEADER"),
		StorageDir:     getenv("STORAGE_DIR"),
	}
	c.InstagramID, c.InstagramSecret = getenv("INSTAGRAM_CLIENT_ID"), getenv("INSTAGRAM_CLIENT_SECRET")
	if (c.InstagramID == "") != (c.InstagramSecret == "") {
		return c, errors.New("INSTAGRAM_CLIENT_ID and INSTAGRAM_CLIENT_SECRET are set together or not at all")
	}
	if v := getenv("ACCOUNT_TOKEN_KEY"); v != "" {
		key, err := publication.ParseTokenKey(v)
		if err != nil {
			return c, fmt.Errorf("ACCOUNT_TOKEN_KEY %w", err) // never the value
		}
		c.TokenKey = key
	}
	if c.Env == "production" && c.InstagramID != "" && c.TokenKey == nil {
		return c, errors.New("ACCOUNT_TOKEN_KEY is required when INSTAGRAM_CLIENT_ID is set in production")
	}
	var err error
	// Of the live adapters, this process calls only the script planner; a draft at max_tokens may take minutes.
	if c.Live, err = provider.LiveFromEnv(getenv, &http.Client{Timeout: 5 * time.Minute}); err != nil {
		return c, err
	}
	if c.S3, err = storage.S3FromEnv(getenv); err != nil {
		return c, err
	}
	switch c.Env {
	case "development":
		if c.DatabaseURL == "" {
			c.DatabaseURL = "postgres://platform:platform@127.0.0.1:5432/platform?sslmode=disable"
		}
		if c.PublicURL == "" {
			c.PublicURL = "http://localhost:5173" // the Vite dev server, which proxies /api
		}
		if c.Addr == "" {
			c.Addr = "127.0.0.1:8080"
		}
		if c.StorageDir == "" {
			c.StorageDir = "var/storage"
		}
		return c, nil
	case "production":
		required := [][2]string{{"DATABASE_URL", c.DatabaseURL}, {"PUBLIC_URL", c.PublicURL}, {"ADDR", c.Addr}, {"WEB_DIR", c.WebDir}}
		if c.S3 == nil {
			required = append(required, [2]string{"STORAGE_DIR", c.StorageDir})
		}
		for _, kv := range required {
			if kv[1] == "" {
				return c, fmt.Errorf("%s is required when APP_ENV=production", kv[0])
			}
		}
		if !strings.HasPrefix(c.PublicURL, "https://") {
			return c, errors.New("PUBLIC_URL must be https:// when APP_ENV=production")
		}
		return c, nil
	}
	return c, errors.New(`APP_ENV must be "development" or "production"`)
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: api serve | api bootstrap-admin -email <address>")
	}
	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	if err := migrations.Up(ctx, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	ids := &identity.Service{Pool: pool, PublicURL: cfg.PublicURL, Now: time.Now}

	switch args[0] {
	case "bootstrap-admin":
		fs := flag.NewFlagSet("bootstrap-admin", flag.ContinueOnError)
		email := fs.String("email", "", "email address of the first Agency Admin")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		link, err := ids.IssueAdminInvitation(ctx, *email)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Agency Admin Invitation for %s. It is shown once and expires in %s:\n%s\n",
			strings.ToLower(strings.TrimSpace(*email)), identity.InvitationTTL, link)
		return nil
	case "serve":
		if cfg.S3 != nil {
			return serve(ctx, cfg, ids, cfg.S3)
		}
		store, err := storage.NewFilesystem(cfg.StorageDir)
		if err != nil {
			return fmt.Errorf("storage: %w", err)
		}
		defer store.Close()
		return serve(ctx, cfg, ids, store)
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func serve(ctx context.Context, cfg config, ids *identity.Service, store storage.Storage) error {
	apiCfg := api.Config{PublicURL: cfg.PublicURL, WebDir: cfg.WebDir, ClientIPHeader: cfg.ClientIPHeader, Storage: store}
	if cfg.Env == "development" { // no live caption writer exists yet: production answers 503 instead of faking a caption
		apiCfg.Captioner = &provider.Fake{}
	}
	// A lock always queues its production in River, in its own transaction, in every environment. This server only
	// inserts; cmd/worker works the jobs and picks the Provider. The Providers here are the rate card for the estimate and
	// Provider name stored on each job; they generate nothing.
	planner, kf, act, voice, talking := providersFor(cfg)
	apiCfg.Planner = planner
	inserter, err := production.NewInserter(&production.Service{Pool: ids.Pool, Storage: store}, kf, act, voice, talking)
	if err != nil {
		return err
	}
	// Voice-description Studies are priced and named by the voice prompter the worker calls: Claude when live.
	inserter.Prompter = &provider.Fake{}
	if cfg.Live.On {
		inserter.Prompter = cfg.Live.Planner
	}
	apiCfg.Production = inserter
	var fakeInstagram http.Handler
	apiCfg.Instagram, apiCfg.TokenKey, fakeInstagram, err = instagramFor(cfg)
	if err != nil {
		return err
	}
	root := api.New(apiCfg, ids)
	if fakeInstagram != nil { // development without an Instagram app: its fake authorization server is served beside the API
		mux := http.NewServeMux()
		mux.Handle(fakeInstagramPath+"/", http.StripPrefix(fakeInstagramPath, fakeInstagram))
		mux.Handle("/", root)
		root = mux
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	if cfg.Env == "production" && cfg.ClientIPHeader == "" {
		slog.Warn("CLIENT_IP_HEADER is unset: sign-in throttling counts the connection address, which behind a reverse proxy is the proxy's")
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("api listening", "addr", cfg.Addr, "env", cfg.Env)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

// providersFor follows the worker's switch (ADR-0015). Without PROVIDERS_LIVE, development drafts with the fake planner
// (production answers 503 instead of faking a draft) and jobs are priced and named by the fakes. With it, drafting calls
// Claude, and jobs are priced and named by the live adapters the worker calls.
func providersFor(cfg config) (storyboard.ScriptPlanner, production.KeyframeProvider, production.ActionProvider, production.VoiceProvider, production.TalkingShotProvider) {
	if cfg.Live.On {
		return cfg.Live.Planner, cfg.Live.Stills, cfg.Live.Actions, cfg.Live.Voice, cfg.Live.Talking
	}
	var planner storyboard.ScriptPlanner
	if cfg.Env == "development" {
		planner = &provider.Fake{}
	}
	return planner, provider.NewFakeKeyframes(), provider.NewFakeActions(), &provider.Fake{}, provider.NewFakeTalking()
}

// fakeInstagramPath is where development serves the fake Instagram authorization server.
const fakeInstagramPath = "/fake-instagram"

// instagramFor picks how Instagram accounts are connected: the real Client with the Instagram app's id and secret; else, in
// development, the in-process Fake (its login approves at once, no Meta account is involved); else nothing, and connecting
// answers 503. A development key that is not set is random for this run, so connections made earlier cannot be opened and ask
// to be connected again.
func instagramFor(cfg config) (publication.Instagram, []byte, http.Handler, error) {
	key := cfg.TokenKey
	if key == nil && cfg.Env == "development" {
		key = make([]byte, publication.TokenKeyLen)
		if _, err := rand.Read(key); err != nil {
			return nil, nil, nil, err
		}
	}
	switch {
	case cfg.InstagramID != "":
		return &instagram.Client{ClientID: cfg.InstagramID, ClientSecret: cfg.InstagramSecret}, key, nil, nil
	case cfg.Env == "development":
		fake := &instagram.Fake{}
		return fake.Client(cfg.PublicURL+fakeInstagramPath, nil), key, fake, nil
	}
	return nil, nil, nil, nil
}
