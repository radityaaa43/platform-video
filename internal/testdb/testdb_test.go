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
