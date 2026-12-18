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
	name += Suffix() // parallel worktrees share one server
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
		// A test database is disposable: one left by another branch (goose "missing (out-of-order) migration")
		// or a half-run migration is recreated once. A migration that fails on a fresh database still fails.
		id := pgx.Identifier{name}.Sanitize()
		if _, dropErr := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+id+" WITH (FORCE)"); dropErr != nil {
			t.Fatal(err, dropErr)
		}
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+id); err != nil {
			t.Fatal(err)
		}
		if err := migrations.Up(ctx, u.String()); err != nil {
			t.Fatal(err)
		}
	}
	return u.String()
}

// Suffix is TEST_DB_SUFFIX, appended to every test database name so parallel worktrees on one
// PostgreSQL server never share a database. Only lowercase letters, digits and underscores pass.
func Suffix() string {
	s := os.Getenv("TEST_DB_SUFFIX")
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			panic("TEST_DB_SUFFIX may contain only a-z, 0-9 and _")
		}
	}
	return s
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
