import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-z-tiktok-manual-upload.spec.ts (files run alphabetically, one worker): the TikTok package of Brand Katalog is
// live, so it is a Post. The Account Manager invites a Publisher, who enters its metrics by hand; an Editor sees the readings but no
// form. The rules behind it (one transaction, NULL against 0, append-only rows, the 403 and 404 matrix) are proved at the API seam in
// internal/api/metrics_test.go.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const publisherEmail = "publisher@katalog.test";
const password = "correct horse battery";

const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t146-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t146-${name}.png`), fullPage: true });
}

const csrfTokens = new WeakMap<Page, string>();

async function csrf(page: Page) {
  let token = csrfTokens.get(page);
  if (!token) {
    token = ((await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string }).csrfToken;
    csrfTokens.set(page, token);
  }
  return token;
}

/** Calls the JSON API as the person signed in on `page`, the way the app does. */
async function call<T = unknown>(page: Page, method: string, path: string, data?: unknown): Promise<T> {
  const res = await page.request.fetch(`/api/v1${path}`, { method, data, headers: { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": await csrf(page) } });
  expect(res.status(), `${method} ${path}`).toBeLessThan(300);
  return res.status() === 204 ? (undefined as T) : ((await res.json()) as T);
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
  return (await call<{ brands: { id: number; name: string }[] }>(page, "GET", "/brands")).brands.find((b) => b.name === "Brand Katalog")!.id;
}

/** Opens the Post of the live TikTok proof through the Publikasi page, as a person would. */
async function openPost(page: Page) {
  await page.goto(`/brands/${await katalogId(page)}/publication`);
  await expect(page.getByRole("heading", { name: "Publikasi", level: 1 })).toBeVisible();
  await page.getByRole("region", { name: "Jadwal publikasi" }).getByRole("listitem").filter({ hasText: "TikTok @lumbung.oat" }).getByRole("link", { name: /Lihat postingan/ }).click();
  await expect(page).toHaveURL(/\/posts\/\d+$/);
  await expect(page.getByRole("heading", { name: "Metrik terbaru", level: 2 })).toBeVisible();
}

const tile = (page: Page, label: string) => page.getByRole("region", { name: "Metrik terbaru" }).locator("dl > div").filter({ has: page.locator("dt", { hasText: label }) });

test("the Account Manager invites a Publisher to Brand Katalog", async ({ browser }) => {
  const manager = await newPerson(browser, managerEmail);
  const { link } = await call<{ link: string }>(manager, "POST", `/brands/${await katalogId(manager)}/invitations`, { email: publisherEmail, role: "publisher" });
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
  const page = await context.newPage();
  await page.goto(link);
  await page.getByLabel("Kata sandi baru").fill(password);
  await page.getByLabel("Ulangi kata sandi").fill(password);
  await page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(page).toHaveURL(/\/login\?accepted=1$/);
});

test("the Publisher enters metrics with one left empty and one at 0", async ({ browser }) => {
  const p = await newPerson(browser, publisherEmail);
  await openPost(p);
  await expect(p.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(p.getByRole("region", { name: "Brand", exact: true }).getByRole("link", { name: "Publikasi" })).toHaveAttribute("aria-current", "page"); // a Post sits under Publikasi in the Brand menu
  for (const label of ["Views", "Likes", "Comments", "Shares", "Saves", "Completion rate"]) await expect(tile(p, label)).toContainText("Belum tersedia");
  await expectNoAxeViolations(p);
  await shot(p, "post-empty-1440");

  const form = p.getByRole("region", { name: "Catat metrik" });
  await form.getByLabel("Views").fill("1200");
  await form.getByLabel("Likes").fill("0");
  await form.getByLabel("Shares").fill("-3");
  await form.getByLabel("Completion rate").fill("100,5");
  await form.getByRole("button", { name: "Simpan metrik" }).click();
  await expect(form.getByLabel("Shares")).toHaveAccessibleDescription(/bilangan bulat/);
  await expect(form.getByLabel("Completion rate")).toHaveAccessibleDescription(/0 sampai 100/);
  await expectNoAxeViolations(p);
  await shot(p, "post-errors-1440");

  await form.getByLabel("Shares").fill("");
  await form.getByLabel("Completion rate").fill("45,5");
  await form.getByRole("button", { name: "Simpan metrik" }).click();
  await expect(p.getByText("Metrik disimpan.")).toBeVisible();
  await expect(tile(p, "Views")).toContainText("1.200");
  await expect(tile(p, "Views")).toContainText(`Manual, diukur`);
  await expect(tile(p, "Views")).toContainText(`oleh ${publisherEmail}`);
  await expect(tile(p, "Likes")).toContainText("0");
  await expect(tile(p, "Likes")).not.toContainText("Belum tersedia");
  await expect(tile(p, "Comments")).toContainText("Belum tersedia");
  await expect(tile(p, "Completion rate")).toContainText("45,5%");
  await expectNoAxeViolations(p);
  await shot(p, "post-saved-1440");

  // A correction adds a reading and leaves the form filled with what is there now.
  await expect(form.getByLabel("Views")).toHaveValue("1200");
  await form.getByLabel("Views").fill("1500");
  await form.getByRole("button", { name: "Simpan metrik" }).click();
  await expect(tile(p, "Views")).toContainText("1.500");
  await expect(tile(p, "Likes")).toContainText("0");
});

test("an Editor sees the readings but no form", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openPost(p);
  await expect(tile(p, "Views")).toContainText("1.500");
  await expect(p.getByRole("region", { name: "Catat metrik" })).toHaveCount(0);
  await expect(p.getByRole("button", { name: "Simpan metrik" })).toHaveCount(0);
  await expectNoAxeViolations(p);
});

for (const screen of screens) {
  test(`the Post page fits the screen, ${screen.width} px`, async ({ browser }) => {
    const p = await newPerson(browser, publisherEmail, screen);
    await openPost(p);
    await expect(p.getByRole("region", { name: "Catat metrik" })).toBeVisible();
    await expectNoHorizontalOverflow(p);
    await expectNoAxeViolations(p);
    await shot(p, `post-${screen.width}`);
  });
}
