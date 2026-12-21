package main

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/radityaaa43/platform-video/internal/identity"
	"github.com/radityaaa43/platform-video/internal/testdb"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestBootstrapAdminPrintsOneInvitationLinkUntilAnAdminExists(t *testing.T) {
	pool := testdb.Pool(t, "platform_test_cmd_api", "clients, audit_events, sessions, invitations, users")
	env := envOf(map[string]string{
		"APP_ENV":      "development",
		"DATABASE_URL": testdb.URL(t, "platform_test_cmd_api"),
		"PUBLIC_URL":   "https://studio.test",
	})
	ctx := context.Background()

	var out bytes.Buffer
	if err := run(ctx, []string{"bootstrap-admin", "-email", "admin@agency.test"}, env, &out); err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`https://studio\.test/invitation#[A-Za-z0-9_-]{43}`).FindAllString(out.String(), -1)
	if len(links) != 1 {
		t.Fatalf("want exactly one Invitation link, got output:\n%s", out.String())
	}

	ids := &identity.Service{Pool: pool, PublicURL: "https://studio.test", Now: time.Now}
	_, token, _ := strings.Cut(links[0], "#")
	if err := ids.AcceptInvitation(ctx, token, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"bootstrap-admin", "-email", "second@agency.test"}, env, &out); err == nil {
		t.Fatal("bootstrap must refuse once an Agency Admin exists")
	}
}

func TestProductionConfigHasNoDevelopmentDefaults(t *testing.T) {
	full := map[string]string{
		"APP_ENV":      "production",
		"DATABASE_URL": "postgres://app@db.internal/platform",
		"PUBLIC_URL":   "https://studio.example",
		"ADDR":         "127.0.0.1:8080",
		"WEB_DIR":      "/srv/web",
		"STORAGE_DIR":  "/srv/storage",
	}
	if _, err := loadConfig(envOf(full)); err != nil {
		t.Fatalf("complete production config: %v", err)
	}
	for _, key := range []string{"APP_ENV", "DATABASE_URL", "PUBLIC_URL", "ADDR", "WEB_DIR", "STORAGE_DIR"} {
		m := map[string]string{}
		for k, v := range full {
			m[k] = v
		}
		delete(m, key)
		if _, err := loadConfig(envOf(m)); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("without %s: err %v, want it named", key, err)
		}
	}
	insecure := map[string]string{}
	for k, v := range full {
		insecure[k] = v
	}
	insecure["PUBLIC_URL"] = "http://studio.example"
	if _, err := loadConfig(envOf(insecure)); err == nil {
		t.Error("production must refuse a non-https PUBLIC_URL")
	}

	dev, err := loadConfig(envOf(map[string]string{"APP_ENV": "development"}))
	if err != nil || dev.PublicURL != "http://localhost:5173" || dev.DatabaseURL == "" || dev.StorageDir == "" {
		t.Errorf("development defaults: %+v, %v", dev, err)
	}
}

// Storage stays on the filesystem without S3 variables; some of them without the rest stop the start, naming what is
// missing; all of them replace STORAGE_DIR, also in production.
func TestS3StorageIsAllOrNothing(t *testing.T) {
	if c, err := loadConfig(envOf(map[string]string{"APP_ENV": "development"})); err != nil || c.S3 != nil {
		t.Errorf("no S3 variables: %v, %v, want the filesystem", c.S3, err)
	}
	if _, err := loadConfig(envOf(map[string]string{"APP_ENV": "development", "S3_REGION": "auto"})); err == nil ||
		!strings.Contains(err.Error(), "S3_ENDPOINT and S3_BUCKET and S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY") {
		t.Errorf("only S3_REGION: %v, want the four missing variables named", err)
	}
	prod := map[string]string{"APP_ENV": "production", "DATABASE_URL": "postgres://app@db/platform", "PUBLIC_URL": "https://studio.example", "ADDR": "127.0.0.1:8080", "WEB_DIR": "/srv/web",
		"S3_ENDPOINT": "https://storage.example", "S3_BUCKET": "platform", "S3_ACCESS_KEY_ID": "id", "S3_SECRET_ACCESS_KEY": "secret"}
	if c, err := loadConfig(envOf(prod)); err != nil || c.S3 == nil {
		t.Errorf("production on S3 without STORAGE_DIR: %v, %v", c.S3, err)
	}
}

// The API follows the worker's PROVIDERS_LIVE switch (ADR-0015): its jobs are priced and named by the Providers the worker
// calls, and drafting runs on Claude when live is on, never on a fake.
func TestTheAPIFollowsTheLiveProviderSwitch(t *testing.T) {
	if _, err := loadConfig(envOf(map[string]string{"APP_ENV": "development", "PROVIDERS_LIVE": "true", "HEYGEN_API_KEY": "k", "ANTHROPIC_API_KEY": "k"})); err == nil || !strings.Contains(err.Error(), "ELEVENLABS_API_KEY") {
		t.Errorf("live without the ElevenLabs key: %v", err)
	}
	if _, err := loadConfig(envOf(map[string]string{"APP_ENV": "development", "PROVIDERS_LIVE": "true", "ELEVENLABS_API_KEY": "k", "HEYGEN_API_KEY": "k", "FAL_KEY": "k",
		"ELEVENLABS_USD_PER_1K_CHARS": "0.08", "HEYGEN_USD_PER_SECOND": "0.10", "FAL_USD_PER_SECOND": "0.08"})); err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") {
		t.Errorf("live without the Anthropic key: %v", err)
	}
	c, err := loadConfig(envOf(map[string]string{"APP_ENV": "development"}))
	if err != nil {
		t.Fatal(err)
	}
	if planner, kf, act, voice, talking := providersFor(c); planner == nil || kf.Name() != "fake" || act.Name() != "fake" || voice.Name() != "fake" || talking.Name() != "fake" {
		t.Errorf("default: %v %s %s %s %s, want fakes", planner, kf.Name(), act.Name(), voice.Name(), talking.Name())
	}
	c, err = loadConfig(envOf(map[string]string{"APP_ENV": "development", "PROVIDERS_LIVE": "true", "ELEVENLABS_API_KEY": "k", "HEYGEN_API_KEY": "k", "FAL_KEY": "k",
		"ANTHROPIC_API_KEY": "k", "OPENAI_API_KEY": "k", "ELEVENLABS_USD_PER_1K_CHARS": "0.08", "HEYGEN_USD_PER_SECOND": "0.10", "FAL_USD_PER_SECOND": "0.08"}))
	if err != nil {
		t.Fatal(err)
	}
	if planner, kf, act, voice, talking := providersFor(c); planner == nil || planner.Name() != "claude" || kf.Name() != "openai" || act.Name() != "fal" || voice.Name() != "elevenlabs" || talking.Name() != "heygen" {
		t.Errorf("live: %v %s %s %s %s", planner, kf.Name(), act.Name(), voice.Name(), talking.Name())
	}
	if c.Live.Planner.MaxCallMicros != 5_000_000 { // a draft is held under PROVIDER_MAX_CALL_USD, default US$5
		t.Errorf("draft ceiling: %d", c.Live.Planner.MaxCallMicros)
	}
}

func TestInstagramConfigIsAllOrNothingAndTheKeyIsValidated(t *testing.T) {
	good := "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=" // 32 bytes of 0x01, base64
	dev := func(extra map[string]string) map[string]string {
		m := map[string]string{"APP_ENV": "development"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	if _, err := loadConfig(envOf(dev(map[string]string{"INSTAGRAM_CLIENT_ID": "id"}))); err == nil {
		t.Error("a client id without a secret must be refused")
	}
	for _, bad := range []string{"not base64!", "AAAA"} {
		if _, err := loadConfig(envOf(dev(map[string]string{"ACCOUNT_TOKEN_KEY": bad}))); err == nil || strings.Contains(err.Error(), bad) {
			t.Errorf("key %q: err %v, want a refusal that does not echo it", bad, err)
		}
	}
	c, err := loadConfig(envOf(dev(map[string]string{"ACCOUNT_TOKEN_KEY": good, "INSTAGRAM_CLIENT_ID": "id", "INSTAGRAM_CLIENT_SECRET": "secret"})))
	if err != nil || len(c.TokenKey) != 32 {
		t.Fatalf("complete Instagram config: %+v, %v", c, err)
	}

	prod := map[string]string{"APP_ENV": "production", "DATABASE_URL": "postgres://app@db/platform", "PUBLIC_URL": "https://studio.example", "ADDR": "127.0.0.1:8080", "WEB_DIR": "/srv/web", "STORAGE_DIR": "/srv/storage",
		"INSTAGRAM_CLIENT_ID": "id", "INSTAGRAM_CLIENT_SECRET": "secret"}
	if _, err := loadConfig(envOf(prod)); err == nil || !strings.Contains(err.Error(), "ACCOUNT_TOKEN_KEY") {
		t.Errorf("production with an Instagram app and no key: %v", err)
	}
	prod["ACCOUNT_TOKEN_KEY"] = good
	if _, err := loadConfig(envOf(prod)); err != nil {
		t.Errorf("complete production config: %v", err)
	}

	// Without an Instagram app: development gets the fake, production gets nothing.
	if client, key, fake, err := instagramFor(config{Env: "development", PublicURL: "http://localhost:5173"}); err != nil || client == nil || len(key) != 32 || fake == nil {
		t.Errorf("development: %v %d %v %v", client, len(key), fake, err)
	}
	if client, _, fake, err := instagramFor(config{Env: "production"}); err != nil || client != nil || fake != nil {
		t.Errorf("production: %v %v %v", client, fake, err)
	}
}
