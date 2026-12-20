package migrations_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/radityaaa43/platform-video/internal/testdb"
)

// Locked Character Versions from before 00076 get subject "person", pronouns they/them and an empty description;
// drafts stay unset, so their lock still asks for subject and pronouns.
func TestLockedCharacterVersionsAreBackfilledWithNeutralIdentity(t *testing.T) {
	ctx := context.Background()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Fatal("TEST_DATABASE_URL is required: tests run against real PostgreSQL (see .env.example)")
	}
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	name := pgx.Identifier{"platform_test_backfill" + testdb.Suffix()}.Sanitize()
	for _, stmt := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/platform_test_backfill" + testdb.Suffix()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 75); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		WITH u AS (INSERT INTO users (email, password_hash) VALUES ('editor@mitra.test', 'x') RETURNING id),
		c AS (INSERT INTO characters (name, created_by) SELECT n, id FROM u, unnest(ARRAY['Nadia', 'Rani']) n RETURNING id, name, created_by)
		INSERT INTO character_versions (character_id, version, created_by, locked_by, locked_at)
		SELECT id, 1, created_by, CASE WHEN name = 'Nadia' THEN created_by END, CASE WHEN name = 'Nadia' THEN now() END FROM c`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 76); err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryContext(ctx, `SELECT c.name, v.subject, v.pronouns, v.physical_description
		FROM character_versions v JOIN characters c ON c.id = v.character_id ORDER BY c.name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string][3]string{}
	for rows.Next() {
		var n string
		var f [3]string
		if err := rows.Scan(&n, &f[0], &f[1], &f[2]); err != nil {
			t.Fatal(err)
		}
		got[n] = f
	}
	if want := map[string][3]string{"Nadia": {"person", "they_them", ""}, "Rani": {"", "", ""}}; got["Nadia"] != want["Nadia"] || got["Rani"] != want["Rani"] {
		t.Fatalf("after 00076: %v, want %v", got, want)
	}
}
