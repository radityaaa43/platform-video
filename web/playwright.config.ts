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
  ACCOUNT_TOKEN_KEY: Buffer.from("e2e-fictitious-token-key-32byte!").toString("base64"), // fictitious; the publish worker opens the account tokens the API sealed with it
};

// The pilot acceptance flow starts from the bootstrap command, so it gets its own database and server.
export const acceptancePort = port + 100;
const acceptanceSuffix = (process.env.TEST_DB_SUFFIX ?? "") + "_pilot";
const acceptanceURL = new URL(base);
acceptanceURL.pathname = "/platform_e2e" + acceptanceSuffix;
export const acceptanceEnv = {
  ...serverEnv,
  DATABASE_URL: acceptanceURL.toString(),
  TEST_DB_SUFFIX: acceptanceSuffix,
  PUBLIC_URL: `http://localhost:${acceptancePort}`,
  ADDR: `127.0.0.1:${acceptancePort}`,
  STORAGE_DIR: join(tmpdir(), `platform-e2e-storage${acceptanceSuffix}`),
};

export default defineConfig({
  testDir: "e2e",
  forbidOnly: !!process.env.CI,
  workers: 1, // one database, and the flow bootstraps the only Agency Admin
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: { baseURL: serverEnv.PUBLIC_URL, trace: "retain-on-failure", locale: "id-ID" },
  projects: [
    { name: "chromium", testIgnore: /pilot-acceptance/, use: { ...devices["Desktop Chrome"] } },
    { name: "pilot-acceptance", testMatch: /pilot-acceptance/, use: { ...devices["Desktop Chrome"], baseURL: acceptanceEnv.PUBLIC_URL } },
  ],
  // Playwright starts these one after another, so each worker starts once its API has created and migrated the database.
  // The API only queues Render Jobs when a Storyboard Version is locked; the worker is the separate process that works them.
  // The publisher is the same for Publication Intents: its own process, with the fake Instagram channel.
  webServer: [
    { env: serverEnv, port },
    { env: acceptanceEnv, port: acceptancePort },
  ].flatMap(({ env, port }) => [
    {
      command: "go run ./internal/testdb/e2edb && go run ./cmd/api serve",
      cwd: "..",
      env,
      url: `http://127.0.0.1:${port}/`,
      reuseExistingServer: false,
      timeout: 120_000,
    },
    {
      command: "go run ./cmd/worker",
      cwd: "..",
      env,
      wait: { stderr: /worker started/ },
      reuseExistingServer: false,
      timeout: 120_000,
    },
    {
      command: "go run ./cmd/publisher",
      cwd: "..",
      env,
      wait: { stderr: /publisher started/ },
      reuseExistingServer: false,
      timeout: 120_000,
    },
  ]),
});
