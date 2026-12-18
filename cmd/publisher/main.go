// Command publisher works the Publication Intents that the API queues in PostgreSQL (River, queue "publish") when a Publisher
// schedules a package: at the scheduled time it revalidates, sends the Reel to Instagram with an operation ID and records every
// attempt. It is its own process, apart from the API and from the render worker.
//
//	publisher
//
// Only the fake Instagram channel and the fake Insights adapter exist, and they are allowed only when APP_ENV is development or test. Anywhere else the publisher
// refuses to start and the intents stay queued: a live channel needs its own adapter and explicit configuration, never a default.
// It reads ACCOUNT_TOKEN_KEY to open the stored account tokens, the same key the API encrypts them with. Start it after the API has
// migrated the database.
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

	"github.com/radityaaa43/platform-video/internal/instagram"
	"github.com/radityaaa43/platform-video/internal/publication"
	"github.com/radityaaa43/platform-video/internal/rights"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv); err != nil {
		slog.Error("publisher not running", "error", err)
		os.Exit(1)
	}
}

// channel picks the Instagram channel for env. A live channel is never a default, and none is configurable yet.
func channel(env string) (publication.Channel, error) {
	switch env {
	case "development", "test":
		return &instagram.FakeReels{}, nil
	}
	return nil, fmt.Errorf("no live Instagram channel is configured for APP_ENV=%q and the fake is allowed only in development and test; Publication Intents stay queued", env)
}

// insights picks the Instagram Insights adapter for env, on the same terms as channel: the fake only in development and test, and no
// live adapter until Meta grants the insights permission.
func insights(env string) (publication.Insights, error) {
	switch env {
	case "development", "test":
		return &instagram.FakeInsights{}, nil
	}
	return nil, fmt.Errorf("no live Instagram Insights adapter is configured for APP_ENV=%q and the fake is allowed only in development and test", env)
}

func run(ctx context.Context, getenv func(string) string) error {
	env, url := getenv("APP_ENV"), getenv("DATABASE_URL")
	ch, err := channel(env)
	if err != nil {
		return err
	}
	ins, err := insights(env)
	if err != nil {
		return err
	}
	if env == "development" { // the API's default
		url = cmp.Or(url, "postgres://platform:platform@127.0.0.1:5432/platform?sslmode=disable")
	}
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	key, err := publication.ParseTokenKey(getenv("ACCOUNT_TOKEN_KEY"))
	if err != nil {
		return fmt.Errorf("ACCOUNT_TOKEN_KEY %w", err) // never the value
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc := &publication.Service{Pool: pool, Rights: &rights.Service{Pool: pool}, TokenKey: key}
	pub, err := publication.NewPublisher(svc, ch, time.Second)
	if err != nil {
		return err
	}
	pub.Insights = ins
	if err := pub.Start(ctx); err != nil {
		return err
	}
	slog.Info("publisher started", "env", env)
	<-ctx.Done()
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return pub.Stop(stop)
}
