// Package testdb gives each test package its own migrated PostgreSQL database, so `go test ./...`
// can run packages in parallel without one package truncating another's rows.
package testdb

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/db/migrations"
)

// URL returns the connection URL of database name on the TEST_DATABASE_URL server, creating and migrating it.
func URL(t *testing.T, name string) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Fatal("TEST_DATABASE_URL is required: tests run against real PostgreSQL (see .env.example)")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	// name comes from test code, never from input.
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42P04" { // 42P04: duplicate_database
			t.Fatal(err)
		}
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	if err := migrations.Up(ctx, u.String()); err != nil {
		t.Fatal(err)
	}
	return u.String()
}

// Pool opens database name (see URL), empties the given tables and closes the pool when the test ends.
func Pool(t *testing.T, name string, truncate string) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, URL(t, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, "TRUNCATE "+truncate+" RESTART IDENTITY CASCADE"); err != nil {
		t.Fatal(err)
	}
	return pool
}
