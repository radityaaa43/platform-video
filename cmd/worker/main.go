// Command worker works the Render Jobs that the API queues in PostgreSQL (River) when a Storyboard Version is locked:
// it submits each one to its Provider, polls it, and stores the result as a Take. It is its own process, apart from the
// API and from publishing, and it picks the Provider.
//
//	worker
//
// Only the fake Providers exist, and they are allowed only when APP_ENV is development or test. Anywhere else the worker
// refuses to start and the jobs stay queued: a live Provider needs its own adapter and explicit configuration, never a
// default. Start it after the API has migrated the database.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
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

// providers picks the Providers for env. A live Provider is never a default, and none is configurable yet.
func providers(env string) (production.KeyframeProvider, production.ActionProvider, production.VoiceProvider, production.TalkingShotProvider, error) {
	switch env {
	case "development", "test":
		return provider.NewFakeKeyframes(), provider.NewFakeActions(), &provider.Fake{}, provider.NewFakeTalking(), nil
	}
	return nil, nil, nil, nil, fmt.Errorf("no live Provider is configured for APP_ENV=%q and fakes are allowed only in development and test; Render Jobs stay queued", env)
}

func run(ctx context.Context, getenv func(string) string) error {
	env, url, dir := getenv("APP_ENV"), getenv("DATABASE_URL"), getenv("STORAGE_DIR")
	kf, act, voice, talking, err := providers(env)
	if err != nil {
		return err
	}
	if env == "development" { // the API's defaults
		url = cmp.Or(url, "postgres://platform:platform@127.0.0.1:5432/platform?sslmode=disable")
		dir = cmp.Or(dir, "var/storage")
	}
	if url == "" || dir == "" {
		return errors.New("DATABASE_URL and STORAGE_DIR are required")
	}
	store, err := storage.NewFilesystem(dir)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	defer store.Close()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	runner, err := production.NewRunner(&production.Service{Pool: pool, Storage: store}, kf, act, voice, talking, time.Second)
	if err != nil {
		return err
	}
	// Automated QC for Brands whose mandate waives human QC (ADR 0011). providers already refused every environment but those
	// that allow fakes, so the Fake QC Provider is the only one here; it never reads the media.
	var captioner publication.CaptionWriter
	if env == "development" { // as in the API: no live caption writer exists yet
		captioner = &provider.Fake{}
	}
	runner.Reviewer = &provider.FakeQC{}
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
