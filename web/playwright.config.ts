import { readdirSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { defineConfig, devices, type PlaywrightTestConfig } from "@playwright/test";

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

/** The environment of a group after the first: its own database, storage and port, so groups never see each other's rows. */
function groupEnv(name: string, offset: number) {
  const suffix = (process.env.TEST_DB_SUFFIX ?? "") + "_" + name;
  const url = new URL(base);
  url.pathname = "/platform_e2e" + suffix;
  return {
    ...serverEnv,
    DATABASE_URL: url.toString(),
    TEST_DB_SUFFIX: suffix,
    PUBLIC_URL: `http://localhost:${port + offset}`,
    ADDR: `127.0.0.1:${port + offset}`,
    STORAGE_DIR: join(tmpdir(), `platform-e2e-storage${suffix}`),
  };
}

// The pilot acceptance flow starts from the bootstrap command, so it gets its own database and server.
export const acceptanceEnv = groupEnv("pilot", 100);
export const acceptancePort = port + 100;
export const libraryEnv = groupEnv("library", 200);
export const productionEnv = groupEnv("production", 300);
export const journeyEnv = groupEnv("journey", 400);
export const themeEnv = groupEnv("theme", 500);
export const videoEnv = groupEnv("video", 600);
export const publicationEnv = groupEnv("publication", 700);
export const viewsEnv = groupEnv("views", 800);
export const campaignEnv = groupEnv("campaign", 900);

type Env = typeof serverEnv;

/**
 * The groups: each runs alone from an empty database against its own api, worker and publisher
 * (`npx playwright test --project=<group>`), and CI runs them in parallel. Inside a group the specs still run in
 * file-name order, one worker, each building on the rows the earlier ones made. A group with `seed` first runs
 * e2e/<group>.setup.ts, which makes over the API what its specs expect to exist. See e2e/README.md.
 */
const groups: { name: string; env: Env; seed?: true; specs: string[] }[] = [
  {
    name: "admin",
    env: serverEnv,
    specs: [
      "axe", "first-agency-admin", "lost-connection", "pilot-shape", "search", "server-error", "settings-brand-mandate", "shell-pending", "sign-in-return",
      "studio-navigation", "studio-shell", "team-invitations", "team-members", "team-z-admin-lists", "user-audit-trail",
      "workflow-zzzzzzz-purge-brand", "workflow-zzzzzzzz-purge-ready", "z-page-titles",
    ],
  },
  { name: "theme", env: themeEnv, seed: true, specs: ["studio-theme"] },
  { name: "pilot", env: acceptanceEnv, specs: ["pilot-acceptance"] },
  {
    name: "library",
    env: libraryEnv,
    seed: true,
    specs: ["products-skus", "rights", "scene-library", "sku-references", "voice-character-library", "voice-character-lip-sync", "voice-character-studies"],
  },
  {
    name: "campaign",
    env: campaignEnv,
    seed: true,
    specs: [
      "workflow-campaign", "workflow-storyboard", "workflow-storyboards-ai", "workflow-video-versions-accounts", "workflow-z-brand-overview",
      "workflow-z-instagram-connection", "workflow-zzzz-dashboard-filters", "workflow-zzzzzz-brand-kit-music",
    ],
  },
  {
    name: "production",
    env: productionEnv,
    seed: true,
    specs: ["workflow-storyboards-lock", "workflow-storyboards-regeneration", "workflow-take-qc"],
  },
  {
    name: "video",
    env: videoEnv,
    seed: true,
    specs: [
      "workflow-storyboards-production-cost", "workflow-video-version", "workflow-video-versions-final-qc", "workflow-video-versions-packages",
      "workflow-z-approval-portal",
    ],
  },
  {
    name: "publication",
    env: publicationEnv,
    seed: true,
    specs: [
      "workflow-z-instagram-publishing", "workflow-z-tiktok-manual-upload", "workflow-z-tiktok-metrics", "workflow-zz-auto-publication",
      "workflow-zz-campaign-board", "workflow-zz-performance-report", "workflow-zz-publication-layout", "workflow-zzzzz-m4-acceptance",
      "workflow-zzzzzz-purge",
    ],
  },
  {
    name: "views",
    env: viewsEnv,
    seed: true,
    specs: ["workflow-video-versions-tabs", "workflow-viewer-roles", "workflow-zz-unsaved-work"],
  },
  { name: "journey", env: journeyEnv, seed: true, specs: ["workflow-zzz-acceptance"] },
];

// A spec in no group would silently never run, and one in two groups would run twice.
const assigned = groups.flatMap((g) => g.specs.map((s) => `${s}.spec.ts`));
const files = readdirSync(join(import.meta.dirname, "e2e")).filter((f) => f.endsWith(".spec.ts"));
for (const file of new Set([...files, ...assigned])) {
  const n = files.includes(file) ? assigned.filter((a) => a === file).length : 0;
  if (n !== 1) throw new Error(`e2e/${file} must be a spec in exactly one group of playwright.config.ts (e2e/README.md).`);
}

/** One group's api, worker and publisher. The worker and publisher start once the api has created and migrated the database. */
function servers(env: Env): NonNullable<PlaywrightTestConfig["webServer"]> {
  const port = Number(new URL(env.PUBLIC_URL).port);
  // The API only queues Render Jobs when a Storyboard Version is locked; the worker is the separate process that works them.
  // The publisher is the same for Publication Intents: its own process, with the fake Instagram channel.
  return [
    {
      command: "go run ./internal/testdb/e2edb && go run ./cmd/api serve",
      cwd: "..",
      env,
      url: `http://127.0.0.1:${port}/`,
      reuseExistingServer: false,
      timeout: 120_000,
    },
    { command: "go run ./cmd/worker", cwd: "..", env, wait: { stderr: /worker started/ }, reuseExistingServer: false, timeout: 120_000 },
    { command: "go run ./cmd/publisher", cwd: "..", env, wait: { stderr: /publisher started/ }, reuseExistingServer: false, timeout: 120_000 },
  ];
}

const only = (names: string[], kind = "spec") => new RegExp(`[\\\\/](${names.join("|")})\\.${kind}\\.ts$`);

export default defineConfig({
  testDir: "e2e",
  forbidOnly: !!process.env.CI,
  // CI's budget per group: a job spends about a minute before Playwright starts, so 4 minutes here keep it near 5. A group that
  // runs past it fails (e2e/budget-reporter.ts says so); split it as e2e/README.md describes, never raise this.
  globalTimeout: process.env.CI ? 4 * 60_000 : 0,
  workers: 1, // inside a group the specs are a chain on one database
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }], ["./e2e/budget-reporter.ts"]] : "list",
  use: { trace: "retain-on-failure", locale: "id-ID" },
  // A project's servers start only when the project, or one that depends on it, is selected.
  projects: groups.flatMap(({ name, env, seed, specs }) => {
    const use = { ...devices["Desktop Chrome"], baseURL: env.PUBLIC_URL };
    const group = { name, testMatch: only(specs), use, dependencies: seed ? [`${name}-seed`] : [] };
    if (!seed) return [{ ...group, webServer: servers(env) }];
    return [{ name: `${name}-seed`, testMatch: only([name], "setup"), use, webServer: servers(env) }, group];
  }),
});
