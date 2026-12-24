import { join } from "node:path";

import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-zz-auto-publication.spec.ts (files run alphabetically, one worker): the TikTok Post of Brand Katalog is live and the
// Publisher has entered its metrics (views 1500, likes 0, completion rate 45.5, the rest left empty) in workflow-z-tiktok-metrics.spec.ts.
// The Client Viewer reads them in the Performance Report; the rules behind it (access, period, latest reading, no cost) are proved at the
// API seam in internal/api/report_test.go.
const viewerEmail = "viewer@katalog.test";
const adminEmail = "admin@agency.test";
const password = "correct horse battery";

const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t148-<name>.png there. */
async function shot(page: Page, name: string) {
  if (!process.env.SHOTS_DIR) return;
  await page.setViewportSize({ width: page.viewportSize()!.width, height: 2600 }); // the page scrolls inside its panel: a tall window shows all of it
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t148-${name}.png`) });
}

async function signIn(page: Page, email: string) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
}

async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0]) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport });
  const page = await context.newPage();
  await signIn(page, email);
  return page;
}

async function katalogId(page: Page) {
  const res = await page.request.get("/api/v1/brands");
  return ((await res.json()) as { brands: { id: number; name: string }[] }).brands.find((b) => b.name === "Brand Katalog")!.id;
}

const tiktokPost = (page: Page) => page.getByRole("article", { name: /^TikTok @lumbung\.oat/ }).first();
const tile = (post: Locator, label: string) => post.locator("dl > div").filter({ has: post.page().locator("dt", { hasText: label }) });

test("a Client Viewer reads the Performance Report of their Brand, with no cost", async ({ browser }) => {
  const v = await newPerson(browser, viewerEmail);
  const id = await katalogId(v);
  await v.goto(`/brands/${id}`);
  await expect(v.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
  // Publikasi is closed to a Client Viewer; the report is in their navigation.
  await expect(v.getByRole("link", { name: "Publikasi" })).toHaveCount(0);
  await v.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Performance Report" }).click();
  await expect(v.getByRole("heading", { name: "Performance Report", level: 1 })).toBeVisible();
  await expect(v).toHaveTitle("Performance Report, Brand Katalog, Studio");
  await expect(v.getByRole("link", { name: "30 hari" })).toHaveAttribute("aria-current", "true");

  const post = tiktokPost(v);
  await expect(post).toBeVisible();
  await expect(tile(post, "Views")).toContainText("1.500");
  await expect(tile(post, "Likes")).toContainText("0");
  await expect(tile(post, "Likes")).not.toContainText("Belum tersedia");
  await expect(tile(post, "Comments")).toContainText("Belum tersedia");
  await expect(tile(post, "Shares")).toContainText("Belum tersedia");
  await expect(tile(post, "Completion rate")).toContainText("45,5%");
  await expect(tile(post, "Views")).toContainText("Manual, diukur");
  await expect(post.getByRole("link", { name: /Buka postingan/ })).toHaveAttribute("href", /^https:\/\/.*tiktok\.com\//);
  await expect(v.getByRole("main")).not.toContainText(/biaya|US\$|cost/i);
  await expectNoAxeViolations(v);
  await shot(v, "report-1440");

  // The publication data stays closed to them, however they ask.
  expect((await v.request.get(`/api/v1/brands/${id}/publication-intents`)).status()).toBe(403);

  // Presets and a custom range live in the address; a period without Posts says so.
  await v.getByRole("link", { name: "7 hari" }).click();
  await expect(v).toHaveURL(/\?period=7d$/);
  await expect(v.getByRole("link", { name: "7 hari" })).toHaveAttribute("aria-current", "true");
  await v.getByRole("link", { name: "Bulan ini" }).click();
  await expect(v).toHaveURL(/\?period=month$/);
  await v.getByLabel("Dari").fill("2020-01-01");
  await v.getByLabel("Sampai").fill("2020-01-31");
  await v.getByRole("button", { name: "Terapkan" }).click();
  await expect(v).toHaveURL(/\?period=custom&from=2020-01-01&to=2020-01-31$/);
  await expect(v.getByText("Belum ada Post pada periode ini")).toBeVisible();
  await expect(v.getByRole("article")).toHaveCount(0);
  await expectNoAxeViolations(v);
  await shot(v, "report-empty-1440");

  // The address alone reproduces a view.
  await v.reload();
  await expect(v.getByText("Belum ada Post pada periode ini")).toBeVisible();
  await expect(v.getByLabel("Dari")).toHaveValue("2020-01-01");
});

test("an Agency Admin with no assignment still reads the report of any Brand", async ({ browser }) => {
  const viewer = await newPerson(browser, viewerEmail);
  const id = await katalogId(viewer);
  const a = await newPerson(browser, adminEmail);
  await a.goto(`/brands/${id}/performance-report`);
  await expect(a.getByRole("heading", { name: "Performance Report", level: 1 })).toBeVisible();
  await expect(tile(tiktokPost(a), "Views")).toContainText("1.500");
  await expectNoAxeViolations(a);
});

for (const screen of screens) {
  test(`the Performance Report fits the screen, ${screen.width} px`, async ({ browser }) => {
    const v = await newPerson(browser, viewerEmail, screen);
    await v.goto(`/brands/${await katalogId(v)}/performance-report`);
    await expect(v.getByRole("heading", { name: "Performance Report", level: 1 })).toBeVisible();
    await expect(tiktokPost(v)).toBeVisible();
    await expectNoHorizontalOverflow(v);
    await expectNoAxeViolations(v);
    await shot(v, `report-${screen.width}`);
  });
}
