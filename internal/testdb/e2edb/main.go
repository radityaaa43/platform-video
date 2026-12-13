// Command e2edb recreates the empty platform_e2e database on the TEST_DATABASE_URL server, so each
// Playwright run (web/e2e) starts with no Agency Admin. The API migrates it on start.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/radityaaa43/platform-video/internal/testdb"
)

func main() {
	if err := run(context.Background(), os.Getenv("TEST_DATABASE_URL")); err != nil {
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
