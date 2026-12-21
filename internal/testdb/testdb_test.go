package testdb

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

// A database migrated on another branch, whose newest version this branch lacks, makes goose refuse with
// "missing (out-of-order) migration". URL recreates such a stale test database instead of failing.
func TestURLRecreatesAStaleDatabase(t *testing.T) {
	ctx := context.Background()
	u := URL(t, "testdb_stale")
	conn, err := pgx.Connect(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	// This branch's newest migration looks unapplied, below a version only another branch has.
	if _, err := conn.Exec(ctx, `DELETE FROM goose_db_version WHERE version_id = (SELECT max(version_id) FROM goose_db_version);
		INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, true)`); err != nil {
		t.Fatal(err)
	}
	conn.Close(ctx)

	u = URL(t, "testdb_stale")
	conn, err = pgx.Connect(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var stale bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM goose_db_version WHERE version_id = 99999)").Scan(&stale); err != nil {
		t.Fatal(err)
	}
	if stale {
		t.Fatal("the stale database was kept")
	}
}

// Clone gives a test its own migrated, empty database and drops it when the test ends.
func TestCloneIsMigratedEmptyAndDroppedAfterTheTest(t *testing.T) {
	ctx := context.Background()
	seed, err := pgx.Connect(ctx, URL(t, "testdb_clone")) // an earlier run left a row in the template
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Exec(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, true)"); err != nil {
		t.Fatal(err)
	}
	seed.Close(ctx)
	var name string
	t.Run("clone", func(t *testing.T) {
		pool := Clone(t, "testdb_clone")
		var stale bool
		if err := pool.QueryRow(ctx, "SELECT current_database(), EXISTS (SELECT 1 FROM goose_db_version WHERE version_id = 99999)").Scan(&name, &stale); err != nil {
			t.Fatal(err)
		}
		if stale {
			t.Fatal("the clone holds a row an earlier run left in the template")
		}
		if _, err := pool.Exec(ctx, "SELECT 1 FROM users"); err != nil {
			t.Fatalf("the clone is not migrated: %v", err)
		}
	})
	conn, err := pgx.Connect(ctx, URL(t, "testdb_clone"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var left bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if name == "" || left {
		t.Fatalf("database %q was left behind", name)
	}
}
