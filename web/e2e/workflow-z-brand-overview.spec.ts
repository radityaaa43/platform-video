import { join } from "node:path";
import { expect, test, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

import { serverEnv } from "../playwright.config";

// Runs last of the workflow specs (files run alphabetically, one worker): Brand Katalog has its SKU, its locked Character
// "Nadia" and a Campaign by now; the Agency Admin and the Account Manager of Brand Katalog exist.
const adminEmail = "admin@agency.test";
const managerEmail = "manager@katalog.test";
const password = "correct horse battery";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves t78-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t78-${name}.png`), fullPage: true });
}

const csrfTokens = new WeakMap<Page, string>();

/** Calls the JSON API as the person signed in on `page`, the way the app does. */
async function call<T = unknown>(page: Page, method: string, path: string, data?: unknown): Promise<T> {
  let csrfToken = csrfTokens.get(page);
  if (!csrfToken) {
    csrfToken = ((await (await page.request.get("/api/v1/session")).json()) as { csrfToken: string }).csrfToken;
    csrfTokens.set(page, csrfToken);
  }
  const res = await page.request.fetch(`/api/v1${path}`, { method, data, headers: { Origin: serverEnv.PUBLIC_URL, "X-CSRF-Token": csrfToken } });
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

test("a Brand link lands on the overview, which guides a new Brand to its first Campaign and then lists the running Variants", async ({ browser }) => {
  test.setTimeout(120_000);
  const admin = await (await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" })).newPage();
  await signIn(admin, adminEmail);
  const client = await call<{ id: number }>(admin, "POST", "/clients", { name: "Mitra Ringkasan" });
  const fresh = await call<{ id: number }>(admin, "POST", `/clients/${client.id}/brands`, { name: "Brand Baru" });
  await call(admin, "POST", `/brands/${fresh.id}/assignments`, { email: managerEmail, role: "account_manager" });

  // One Variant still in draft, so the running list is never empty whatever the earlier specs left behind.
  const setup = await (await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" })).newPage();
  await signIn(setup, managerEmail);
  const katalogId = (await call<{ brands: { id: number; name: string }[] }>(setup, "GET", "/brands")).brands.find((b) => b.name === "Brand Katalog")!.id;
  const campaigns = await call<{ campaigns: { id: number }[] }>(setup, "GET", `/brands/${katalogId}/campaigns`);
  await call(setup, "POST", `/brands/${katalogId}/campaigns/${campaigns.campaigns[0]!.id}/ads`, { coreMessage: "Ringkasan Variant", mode: "manual", variants: 1 });

  for (const colorScheme of themes) {
    for (const viewport of screens) {
      const phone = viewport.width < 768;
      const name = `${colorScheme}-${viewport.width}`;
      const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
      const m = await context.newPage();
      await signIn(m, managerEmail);

      await test.step(`${name}: a new Brand shows its setup checklist with an action per step`, async () => {
        await m.goto("/brands");
        await m.getByRole("link", { name: /Brand Baru/ }).click();
        await expect(m).toHaveURL(new RegExp(`/brands/${fresh.id}$`));
        await expect(m.getByRole("heading", { name: "Brand Baru", level: 1 })).toBeVisible();
        await expect(m.getByRole("heading", { name: "Siapkan Brand ini", level: 2 })).toBeVisible();
        for (const action of ["Buat Character", "Tambah Product", "Buat Campaign"]) await expect(m.getByRole("link", { name: action })).toBeVisible();
        for (const label of ["Campaign", "Variant dalam produksi", "Take menunggu QC"]) await expect(m.locator("dt", { hasText: label })).toBeVisible();
        await expect(m.getByText("Belum ada Variant berjalan")).toBeVisible();
        if (!phone) {
          const first = m.getByRole("navigation", { name: "Produksi" }).getByRole("link").first();
          await expect(first).toHaveText("Ringkasan");
          await expect(first).toHaveAttribute("aria-current", "page");
        }
        await expectNoHorizontalOverflow(m);
        await expectNoAxeViolations(m);
        await shot(m, `new-brand-${name}`);
      });

      await test.step(`${name}: once set up, the checklist is gone and the running Variants are listed`, async () => {
        await m.goto("/brands");
        await m.getByRole("link", { name: /Brand Katalog/ }).click();
        await expect(m.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
        await expect(m.getByRole("heading", { name: "Siapkan Brand ini" })).toHaveCount(0);
        await expect(m.getByRole("heading", { name: "Variant berjalan", level: 2 })).toBeVisible();
        await expect(m.getByRole("link", { name: /Variant \d/ }).first()).toBeVisible();
        await expectNoHorizontalOverflow(m);
        await expectNoAxeViolations(m);
        await shot(m, `running-${name}`);
      });
      await context.close();
    }
  }

  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: screens[0] });
  const m = await context.newPage();
  await signIn(m, managerEmail);

  await test.step("Brand settings and the Brand access page link to each other", async () => {
    await m.goto(`/clients/${client.id}/brands/${fresh.id}`);
    await m.getByRole("link", { name: "Pengaturan Brand", exact: true }).first().click();
    await expect(m.getByRole("heading", { name: "Pengaturan Brand", level: 1 })).toBeVisible();
    await m.getByRole("link", { name: "Akses Brand" }).click();
    await expect(m).toHaveURL(new RegExp(`/clients/${client.id}/brands/${fresh.id}$`));
  });

  await test.step("the SKU page keeps the Brand menu and the Brand crumb", async () => {
    const catalog = await call<{ products: { skus: { id: number }[] }[] }>(m, "GET", `/brands/${katalogId}/products`);
    await m.goto(`/brands/${katalogId}/skus/${catalog.products.flatMap((p) => p.skus)[0]!.id}`);
    await expect(m.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "Brand Katalog" })).toBeVisible();
    await expect(m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Product", exact: true })).toHaveAttribute("aria-current", "page");
    await expectNoAxeViolations(m);
  });
  await context.close();
});
