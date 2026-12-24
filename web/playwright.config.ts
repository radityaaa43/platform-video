import { readFileSync, readdirSync } from "node:fs";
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
export const shellEnv = groupEnv("shell", 1000);
export const teamEnv = groupEnv("team", 1100);
export const characterEnv = groupEnv("character", 1200);
export const overviewEnv = groupEnv("overview", 1300);
export const takesEnv = groupEnv("takes", 1400);
export const costEnv = groupEnv("cost", 1500);
export const approvalEnv = groupEnv("approval", 1600);
export const layoutEnv = groupEnv("layout", 1700);
export const unsavedEnv = groupEnv("unsaved", 1800);
export const autoEnv = groupEnv("auto", 1900);
export const sceneEnv = groupEnv("scene", 2000);
export const regenerationEnv = groupEnv("regeneration", 2100);

type Env = typeof serverEnv;

/**
 * The groups: each runs alone from an empty database against its own api, worker and publisher
 * (`npx playwright test --project=<group>`), and CI runs them in parallel. Inside a group the specs still run in
 * file-name order, one worker, each building on the rows the earlier ones made. A group with `seed` first runs
 * e2e/<seed>.setup.ts, which makes over the API what its specs expect to exist; groups that start alike share one. See e2e/README.md.
 */
const groups: { name: string; env: Env; seed?: string; specs: string[]; independent?: true }[] = [
  {
    name: "admin",
    env: serverEnv,
    specs: ["axe", "first-agency-admin", "lost-connection", "pilot-shape", "search", "server-error", "settings-brand-mandate", "shell-pending", "sign-in-return"],
  },
  {
    name: "shell",
    env: shellEnv,
    seed: "bootstrap",
    specs: ["studio-navigation", "studio-shell", "workflow-zzzzzzz-purge-brand", "workflow-zzzzzzzz-purge-ready", "z-page-titles"],
  },
  { name: "team", env: teamEnv, seed: "bootstrap", specs: ["team-invitations", "team-members", "team-z-admin-lists", "user-audit-trail"] },
  { name: "theme", env: themeEnv, seed: "theme", specs: ["studio-theme"], independent: true },
  { name: "pilot", env: acceptanceEnv, specs: ["pilot-acceptance"] },
  { name: "library", env: libraryEnv, seed: "bootstrap", specs: ["products-skus", "rights", "sku-references"] },
  {
    name: "character",
    env: characterEnv,
    seed: "character",
    specs: ["voice-character-library", "voice-character-lip-sync", "voice-character-studies"],
  },
  { name: "scene", env: sceneEnv, seed: "character", specs: ["scene-library"] },
  { name: "campaign", env: campaignEnv, seed: "campaign", specs: ["workflow-campaign", "workflow-storyboard", "workflow-video-versions-accounts"] },
  {
    name: "overview",
    env: overviewEnv,
    seed: "production",
    specs: [
      "workflow-storyboards-ai", "workflow-z-brand-overview", "workflow-z-instagram-connection", "workflow-zzzz-dashboard-filters",
      "workflow-zzzzzz-brand-kit-music",
    ],
  },
  { name: "production", env: productionEnv, seed: "production", specs: ["workflow-storyboards-lock"] },
  { name: "regeneration", env: regenerationEnv, seed: "video", specs: ["workflow-storyboards-regeneration"] },
  { name: "takes", env: takesEnv, seed: "video", specs: ["workflow-take-qc"] },
  { name: "cost", env: costEnv, seed: "video", specs: ["workflow-storyboards-production-cost"] },
  { name: "video", env: videoEnv, seed: "video", specs: ["workflow-video-version", "workflow-video-versions-final-qc"] },
  { name: "approval", env: approvalEnv, seed: "approval", specs: ["workflow-video-versions-packages", "workflow-z-approval-portal"] },
  {
    name: "publication",
    env: publicationEnv,
    seed: "publication",
    specs: [
      "workflow-z-instagram-publishing", "workflow-z-tiktok-manual-upload", "workflow-z-tiktok-metrics", "workflow-zz-auto-publication",
      "workflow-zz-performance-report", "workflow-zzzzz-m4-acceptance", "workflow-zzzzzz-purge",
    ],
  },
  { name: "layout", env: layoutEnv, seed: "layout", specs: ["workflow-zz-campaign-board", "workflow-zz-publication-layout"] },
  { name: "views", env: viewsEnv, seed: "views", specs: ["workflow-video-versions-tabs", "workflow-viewer-roles"] },
  { name: "unsaved", env: unsavedEnv, seed: "views", specs: ["workflow-zz-unsaved-work"] },
  { name: "journey", env: journeyEnv, seed: "journey", specs: ["workflow-zzz-acceptance"] },
  { name: "auto", env: autoEnv, seed: "journey", specs: ["workflow-zzz-acceptance-auto"] },
];

/** The environment a setup file seeds: that of the group whose `<group>-seed` project runs it. */
export const seedEnv = (project: string) => groups.find((g) => `${g.name}-seed` === project)!.env;

// A spec in no group would silently never run, and one in two groups would run twice.
const assigned = groups.flatMap((g) => g.specs.map((s) => `${s}.spec.ts`));
const files = readdirSync(join(import.meta.dirname, "e2e")).filter((f) => f.endsWith(".spec.ts"));
for (const file of new Set([...files, ...assigned])) {
  const n = files.includes(file) ? assigned.filter((a) => a === file).length : 0;
  if (n !== 1) throw new Error(`e2e/${file} must be a spec in exactly one group of playwright.config.ts (e2e/README.md).`);
}

// So would a group that no e2e job of CI names.
const jobs = readFileSync(join(import.meta.dirname, "../.github/workflows/ci.yml"), "utf8").match(/^ +groups: .*\|\| '\["(.*)"\]'/m)![1]!.split(/[", +]+/);
for (const { name } of groups) if (!jobs.includes(name)) throw new Error(`Playwright group "${name}" is in no e2e job of .github/workflows/ci.yml.`);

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
  // A page tested in both themes and both widths runs in CI in light at 1440 px and dark at 390 px: that is each theme and each
  // width once, and the other two pairs took a fifth of all test time. The title names the theme, then the width.
  grepInvert: process.env.CI ? /\blight\b.*\b(390|mobile)|\bdark\b.*\b(1440|desktop)/ : undefined,
  // CI's budget per e2e job, above the 2.5 minutes a whole job should take, to leave room for a slow runner. A job that runs past it fails (e2e/budget-reporter.ts says
  // so); split its groups as e2e/README.md describes, never raise this.
  globalTimeout: process.env.CI ? 3 * 60_000 : 0,
  // The longest tests walk through a whole page and take up to 30 s on a slow runner; each expect still has its own 5 s.
  timeout: 60_000,
  // A CI job runs two tests at once, and the theme job three; inside another group the specs are a chain on one database.
  // Every test of a project without a seed runs before any seeded group starts, so in ci.yml pair the seedless groups with each other.
  workers: !process.env.CI ? 1 : process.env.E2E_GROUPS?.startsWith("theme") ? 3 : 2,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }], ["./e2e/budget-reporter.ts"]] : "list",
  // The trace leaves out its screencast, which costs every passing test CPU time; a failed test gets a screenshot instead.
  use: { trace: { mode: "retain-on-failure", screenshots: false }, screenshot: "only-on-failure", locale: "id-ID" },
  // A project's servers start only when the project, or one that depends on it, is selected.
  projects: groups.flatMap(({ name, env, seed, specs, independent }) => {
    const use = { ...devices["Desktop Chrome"], baseURL: env.PUBLIC_URL };
    const order = independent ? { fullyParallel: true } : { workers: 1 };
    const group = { name, testMatch: only(specs), use, dependencies: seed ? [`${name}-seed`] : [], ...order };
    if (!seed) return [{ ...group, webServer: servers(env) }];
    return [{ name: `${name}-seed`, testMatch: only([seed], "setup"), use, webServer: servers(env) }, group];
  }),
});
