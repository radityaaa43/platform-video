import { tmpdir } from "node:os";
import { join } from "node:path";
import { defineConfig, devices } from "@playwright/test";

// The Go API serves the built app (dist/) and /api/v1 from one origin, as in production, against a
// fresh platform_e2e database. Run `npm run build` first; scripts/check.sh does.
const base = process.env.TEST_DATABASE_URL ?? "postgres://platform:platform@127.0.0.1:5432/platform_test?sslmode=disable";
const databaseURL = new URL(base);
databaseURL.pathname = "/platform_e2e" + (process.env.TEST_DB_SUFFIX ?? ""); // parallel worktrees
export const port = Number(process.env.E2E_PORT ?? 8091);
export const serverEnv = {
  APP_ENV: "development",
  TEST_DATABASE_URL: base,
  DATABASE_URL: databaseURL.toString(),
  PUBLIC_URL: `http://localhost:${port}`, // browsers keep Secure cookies on http://localhost
  ADDR: `127.0.0.1:${port}`,
  WEB_DIR: "web/dist",
  STORAGE_DIR: join(tmpdir(), `platform-e2e-storage${process.env.TEST_DB_SUFFIX ?? ""}`),
};

export default defineConfig({
  testDir: "e2e",
  forbidOnly: !!process.env.CI,
  workers: 1, // one database, and the flow bootstraps the only Agency Admin
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: { baseURL: serverEnv.PUBLIC_URL, trace: "retain-on-failure", locale: "id-ID" },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "go run ./internal/testdb/e2edb && go run ./cmd/api serve",
    cwd: "..",
    env: serverEnv,
    url: `http://127.0.0.1:${port}/`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
