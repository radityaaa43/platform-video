// Command worker works the Render Jobs that the API queues in PostgreSQL (River) when a Storyboard Version is locked:
// it submits each one to its Provider, polls it, and stores the result as a Take. It is its own process, apart from the
// API and from publishing, and it picks the Provider.
//
//	worker
//
// Fakes are the default, allowed only when APP_ENV is development or test; anywhere else the worker refuses to start and
// the jobs stay queued. PROVIDERS_LIVE=true opts into the live adapters (ADR-0015): keyframe stills on OpenAI Images,
// speech on ElevenLabs, talking video on HeyGen, image-to-video and Motion Transfer on fal.ai (Wan 2.2) and Automated QC
// on Claude vision, each needing its key, with PROVIDER_MAX_CALL_USD (default 5) refusing any single call estimated above it.
// Start it after the API has migrated the database.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/publication"
	"github.com/radityaaa43/platform-video/internal/qc"
	"github.com/radityaaa43/platform-video/internal/rights"
	"github.com/radityaaa43/platform-video/internal/storage"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv); err != nil {
		slog.Error("worker not running", "error", err)
		os.Exit(1)
	}
}

// providers picks the Providers. A live Provider is never a default: it runs only with PROVIDERS_LIVE=true, and then a
// key it needs that is missing refuses the start instead of falling back to a fake. Every live call is held under the
// per-call ceiling. store holds the Takes a live Provider reads; httpc is the live adapters' client.
func providers(getenv func(string) string, store storage.Storage, httpc *http.Client) (production.KeyframeProvider, production.ActionProvider, production.VoiceProvider, production.TalkingShotProvider, error) {
	switch env := getenv("APP_ENV"); env {
	case "development", "test":
	default:
		return nil, nil, nil, nil, fmt.Errorf("no live Provider is configured for APP_ENV=%q and fakes are allowed only in development and test; Render Jobs stay queued", env)
	}
	live, err := provider.LiveFromEnv(getenv, httpc)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if !live.On {
		return provider.NewFakeKeyframes(), provider.NewFakeActions(), &provider.Fake{}, provider.NewFakeTalking(), nil
	}
	slog.Warn("PROVIDERS_LIVE=true: keyframe runs on OpenAI, speech on ElevenLabs, talking video on HeyGen, image_to_video and motion_transfer on fal.ai, Automated QC on Claude")
	live.Stills.Storage, live.Talking.Storage = store, store
	// fal reads its inputs from presigned URLs. Only S3 Storage presigns; on the filesystem (no public address) fal
	// refuses each action job at no cost, naming the reason.
	if s3, ok := store.(*storage.S3); ok {
		live.Actions.Presign = s3.Presign
	}
	kf, act, voice, talking := production.CallCeiling(live.MaxCallMicros, live.Stills, live.Actions, live.Voice, live.Talking)
	return kf, act, voice, talking, nil
}

// reviewer picks the Automated QC Provider (ADR 0011): Claude vision with PROVIDERS_LIVE=true, held under the per-call
// ceiling, and the Fake otherwise. providers has already refused an incomplete live configuration.
func reviewer(getenv func(string) string, httpc *http.Client) (provider.QCProvider, error) {
	live, err := provider.LiveFromEnv(getenv, httpc)
	if err != nil || !live.On {
		return &provider.FakeQC{}, err
	}
	return provider.ClaudeQC{Claude: live.Planner}, nil
}

func run(ctx context.Context, getenv func(string) string) error {
	env, url, dir := getenv("APP_ENV"), getenv("DATABASE_URL"), getenv("STORAGE_DIR")
	if env == "development" { // the API's defaults
		url = cmp.Or(url, "postgres://platform:platform@127.0.0.1:5432/platform?sslmode=disable")
		dir = cmp.Or(dir, "var/storage")
	}
	s3, err := storage.S3FromEnv(getenv)
	if err != nil {
		return err
	}
	if url == "" || (dir == "" && s3 == nil) {
		return errors.New("DATABASE_URL and STORAGE_DIR (or the S3_ variables) are required")
	}
	var store storage.Storage = s3
	if s3 == nil {
		fsys, err := storage.NewFilesystem(dir)
		if err != nil {
			return fmt.Errorf("storage: %w", err)
		}
		defer fsys.Close()
		store = fsys
	}
	httpc := &http.Client{Timeout: 2 * time.Minute}
	kf, act, voice, talking, err := providers(getenv, store, httpc)
	if err != nil {
		return err
	}
	qcProvider, err := reviewer(getenv, httpc)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	runner, err := production.NewRunner(&production.Service{Pool: pool, Storage: store}, kf, act, voice, talking, time.Second)
	if err != nil {
		return err
	}
	// Automated QC for Brands whose mandate waives human QC (ADR 0011).
	var captioner publication.CaptionWriter
	if env == "development" { // as in the API: no live caption writer exists yet
		captioner = &provider.Fake{}
	}
	runner.Reviewer = qcProvider
	// The Step 04 voice description is written by the same Claude vision client when live, by the Fake otherwise.
	runner.Prompter = &provider.Fake{}
	if c, ok := qcProvider.(provider.ClaudeQC); ok {
		runner.Prompter = c.Claude
	}
	runner.QC = &qc.Service{Pool: pool, Storage: store, Assembly: runner, Animation: runner,
		Packages: &publication.Service{Pool: pool, Rights: &rights.Service{Pool: pool}, Captioner: captioner}}
	if err := runner.Start(ctx); err != nil {
		return err
	}
	slog.Info("worker started", "env", env)
	<-ctx.Done()
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return runner.Stop(stop)
}
