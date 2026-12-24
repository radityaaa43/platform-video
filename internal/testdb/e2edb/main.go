// Command e2edb recreates the empty platform_e2e database on the TEST_DATABASE_URL server, so each
// Playwright run (web/e2e) starts with no Agency Admin. The API migrates it on start.
//
// "e2edb expire-invitations" instead ages every pending Invitation in the DATABASE_URL database past
// its expiry, so a browser test can open an expired link without waiting 48 hours. "e2edb make-due" brings
// every Publication Intent scheduled within ten minutes, and its River job, forward to now.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/testdb"
)

func main() {
	do := run
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "expire-invitations":
			do = exec(`UPDATE invitations SET expires_at = now() - interval '1 hour' WHERE accepted_at IS NULL AND revoked_at IS NULL`)
		case "make-due":
			do = exec(`WITH due AS (
				UPDATE publication_intents SET scheduled_at = now()
				WHERE status = 'scheduled' AND scheduled_at < now() + interval '10 minutes' RETURNING id)
				UPDATE river_job SET scheduled_at = now()
				WHERE kind = 'publication_intent' AND state = 'scheduled' AND (args->>'intent_id')::bigint IN (SELECT id FROM due)`)
		}
	}
	if err := do(context.Background(), os.Getenv("TEST_DATABASE_URL")); err != nil {
		fmt.Fprintln(os.Stderr, "e2edb:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, url string) error {
	if url == "" {
		return fmt.Errorf("TEST_DATABASE_URL is required (see .env.example)")
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	db := "platform_e2e" + testdb.Suffix() // Suffix allows only [a-z0-9_]
	for _, sql := range []string{"DROP DATABASE IF EXISTS " + db + " WITH (FORCE)", "CREATE DATABASE " + db} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}

// exec returns a command that runs sql in the DATABASE_URL database, which must be a platform_e2e one.
func exec(sql string) func(context.Context, string) error {
	return func(ctx context.Context, _ string) error {
		url := os.Getenv("DATABASE_URL")
		if !strings.Contains(url, "/platform_e2e") {
			return fmt.Errorf("DATABASE_URL must name a platform_e2e database, got %q", url)
		}
		conn, err := pgx.Connect(ctx, url)
		if err != nil {
			return err
		}
		defer conn.Close(ctx)
		_, err = conn.Exec(ctx, sql)
		return err
	}
}
