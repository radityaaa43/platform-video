import { expect, test, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

import { teamEnv as serverEnv } from "../playwright.config";

// Runs after team-members.spec.ts (files run alphabetically, one worker): the Agency Admin and viewer@mitra.test exist.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const viewerEmail = "viewer@mitra.test";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

async function signIn(page: Page, email: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
}

/** When SHOTS_DIR is set, saves a screenshot named t82-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: `${process.env.SHOTS_DIR}/t82-${name}.png`, fullPage: true });
}

async function choose(page: Page, filter: string, option: string | RegExp) {
  await page.getByRole("combobox", { name: filter }).click();
  await page.getByRole("option", { name: option }).click();
}

test("an Agency Admin browses the audit trail and filters it; probing by another person shows up", async ({ page, browser }) => {
  await test.step("another role has no audit page and its probing of a missing Brand is recorded", async () => {
    const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
    const viewer = await context.newPage();
    await viewer.goto("/login");
    await signIn(viewer, viewerEmail);
    await expect(viewer.getByText(viewerEmail)).toBeVisible();
    await expect(viewer.getByRole("link", { name: "Jejak audit" })).toHaveCount(0);
    await viewer.goto("/audit");
    await expect(viewer.getByRole("heading", { name: "Halaman tidak ditemukan", level: 1 })).toBeVisible();
    await viewer.goto("/brands/77777/products");
    await expect(viewer.getByRole("heading", { name: "Halaman tidak ditemukan", level: 1 })).toBeVisible();
    await context.close();
  });

  await page.goto("/login");
  await signIn(page, adminEmail);
  await page.getByRole("link", { name: "Jejak audit" }).click();
  await expect(page.getByRole("heading", { name: "Jejak audit", level: 1 })).toBeVisible();
  const rows = page.getByRole("row");
  await expect(rows.filter({ hasText: "77777" })).toHaveCount(1); // the viewer's probe is among the newest events
  await expectNoAxeViolations(page);

  await test.step("filter by action", async () => {
    await choose(page, "Aksi", "Akses ditolak");
    await expect(page).toHaveURL(/action=access\.denied/);
    const denied = rows.filter({ hasText: "77777" });
    await expect(denied).toHaveCount(1);
    await expect(denied).toContainText(viewerEmail);
    await expect(denied).toContainText("Mencoba membuka Product di Brand ID 77777, tetapi datanya tidak tersedia bagi akun ini.");
    await expect(denied).not.toContainText(/route|\/api\/v1|status:/); // a sentence, never the raw route string
    await expect(rows.filter({ hasText: "Masuk" })).toHaveCount(0);
    await expectNoAxeViolations(page);
  });

  await test.step("filter by person narrows further, and reset clears every filter", async () => {
    await choose(page, "Orang", adminEmail);
    await expect(rows.filter({ hasText: "77777" })).toHaveCount(0);
    await expect(rows.filter({ hasText: viewerEmail })).toHaveCount(0);
    await page.getByRole("link", { name: "Atur ulang" }).click();
    await expect(page).toHaveURL(/\/audit$/);
    await expect(rows.filter({ hasText: "77777" })).toHaveCount(1);
    await expect(rows.filter({ hasText: "Masuk" }).first()).toBeVisible();
  });

  await shot(page, "audit-light");
  await page.getByRole("button", { name: "Mode gelap" }).click();
  await shot(page, "audit-dark");
  await page.getByRole("button", { name: "Mode terang" }).click();

  await test.step("events read as sentences, and an email stays on one line", async () => {
    const created = rows.filter({ hasText: "Undangan dibuat" }).first();
    await expect(created).toContainText(/Undangan untuk \S+@\S+ sebagai /);
    await expect(rows.filter({ hasText: /\buser #\d|\binvitation #\d|role: |email: / })).toHaveCount(0);
    const email = rows.filter({ hasText: "Masuk" }).first().getByRole("cell").nth(2);
    await expect(email).toContainText("@");
    expect(await email.evaluate((el) => { const r = document.createRange(); r.selectNodeContents(el); return r.getClientRects().length; })).toBe(1);
  });

  await test.step("filter by Brand lists only that Brand's events", async () => {
    await choose(page, "Brand", /Brand Undangan/);
    await expect(page).toHaveURL(/brandId=\d+/);
    await expect(rows.filter({ hasText: "77777" })).toHaveCount(0); // the probe named no existing Brand
    await expect(rows.filter({ hasText: "Peran Brand diberikan" }).first()).toBeVisible();
  });
});

test("the audit page fits a 390 px phone", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/login");
  await signIn(page, adminEmail);
  await expect(page).toHaveURL(/\/dashboard$/);
  await page.goto("/audit");
  await expect(page.getByRole("heading", { name: "Jejak audit", level: 1 })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await shot(page, "audit-390");
});
