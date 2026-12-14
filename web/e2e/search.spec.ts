import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

import { serverEnv } from "../playwright.config";

// Runs after pilot-shape.spec.ts (files run alphabetically, one worker): the Agency Admin exists by now.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const managerEmail = "manager@cari.test";

async function expectNoAxeViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(violations).toEqual([]);
}

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves t9-<name>-light.png and t9-<name>-dark.png there. */
async function shot(page: Page, name: string) {
  if (!process.env.SHOTS_DIR) return;
  const wasDark = await page.evaluate(() => document.documentElement.classList.contains("dark"));
  for (const theme of ["light", "dark"]) {
    await page.evaluate((t) => document.documentElement.classList.toggle("dark", t === "dark"), theme);
    await page.waitForTimeout(500); // let the theme's color transitions finish before the picture
    await page.screenshot({ path: join(process.env.SHOTS_DIR, `t9-${name}-${theme}.png`), fullPage: true });
  }
  await page.evaluate((d) => document.documentElement.classList.toggle("dark", d), wasDark);
}

async function signIn(page: Page, email: string) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.getByText(email)).toBeVisible();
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

async function search(page: Page, term: string) {
  await page.getByLabel("Nama yang dicari").fill(term);
  await page.getByRole("button", { name: "Cari", exact: true }).click();
}

test("a person finds Products, SKUs and files by name in their own Brands only, page by page", async ({ page, browser }) => {
  test.setTimeout(90_000); // about thirty API calls and five page loads, one after the other
  await signIn(page, adminEmail);
  const client = await call<{ id: number }>(page, "POST", "/clients", { name: "Mitra Cari" });
  const open = await call<{ id: number }>(page, "POST", `/clients/${client.id}/brands`, { name: "Pagi Cari" });
  const secret = await call<{ id: number }>(page, "POST", `/clients/${client.id}/brands`, { name: "Senja Cari" });
  const invitation = await call<{ link: string }>(page, "POST", `/brands/${open.id}/invitations`, { email: managerEmail, role: "account_manager" });

  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
  const m = await context.newPage();
  await m.setViewportSize({ width: 1440, height: 900 });
  await m.goto(invitation.link);
  await m.getByLabel("Kata sandi baru").fill(password);
  await m.getByLabel("Ulangi kata sandi").fill(password);
  await m.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(m).toHaveURL(/\/login\?accepted=1$/);
  await signIn(m, managerEmail);
  await call(page, "POST", `/brands/${secret.id}/assignments`, { email: managerEmail, role: "account_manager" });

  const serum = await call<{ id: number }>(m, "POST", `/brands/${open.id}/products`, { name: "Serum Mawar" });
  await call(m, "POST", `/brands/${open.id}/products/${serum.id}/skus`, { name: "Mawar 30 ml" });
  await call(m, "POST", `/brands/${secret.id}/products`, { name: "Parfum Rahasia" });
  for (let i = 1; i <= 21; i++) await call(m, "POST", `/brands/${open.id}/products`, { name: `Katalog ${String(i).padStart(2, "0")}` });

  await test.step("the search page is one click from the navigation and finds Products and SKUs", async () => {
    await m.getByRole("link", { name: "Cari", exact: true }).click();
    await expect(m.getByRole("heading", { name: "Cari", level: 1 })).toBeVisible();
    await shot(m, "search-empty");
    await expectNoAxeViolations(m);
    await search(m, "MAWAR");
    await expect(m).toHaveURL(/\/search\?q=MAWAR$/);
    await expect(m.getByText("2 hasil untuk “MAWAR”")).toBeVisible();
    await expect(m.getByRole("link", { name: /^Product Serum Mawar/ })).toBeVisible();
    await expect(m.getByRole("link", { name: /^SKU Mawar 30 ml/ })).toContainText("Serum Mawar · Pagi Cari · Mitra Cari");
    await shot(m, "search-results");
    await expectNoAxeViolations(m);
    await expectNoHorizontalOverflow(m);
    await m.getByRole("link", { name: /^SKU Mawar 30 ml/ }).click();
    await expect(m.getByRole("heading", { name: "Mawar 30 ml", level: 1 })).toBeVisible();
  });

  await test.step("another Brand's material is found only while the person is assigned to it", async () => {
    await m.goto("/search?q=rahasia");
    await expect(m.getByText("1 hasil untuk “rahasia”")).toBeVisible();
    await expect(m.getByRole("link", { name: /^Product Parfum Rahasia/ })).toContainText("Senja Cari");
    const users = await call<{ users: { id: number; email: string }[] }>(page, "GET", "/users");
    const userId = users.users.find((u) => u.email === managerEmail)!.id;
    await call(page, "DELETE", `/brands/${secret.id}/assignments/${userId}/account_manager`);
    await m.reload();
    await expect(m.getByText("Tidak ada hasil", { exact: true })).toBeVisible();
    await expect(m.getByText("bernama “rahasia”")).toBeVisible();
    await shot(m, "search-none");
    await expectNoAxeViolations(m);
  });

  await test.step("long result lists are paged and the total counts every page", async () => {
    await search(m, "katalog");
    await expect(m.getByText("21 hasil untuk “katalog”")).toBeVisible();
    await expect(m.getByRole("list").getByRole("link", { name: /^Product Katalog/ })).toHaveCount(20);
    await expect(m.getByText("Halaman 1 dari 2")).toBeVisible();
    await expect(m.getByRole("link", { name: "Ke halaman sebelumnya" })).toHaveCount(0);
    await expectNoAxeViolations(m);
    await m.getByRole("link", { name: "Ke halaman berikutnya" }).click();
    await expect(m).toHaveURL(/offset=20$/);
    await expect(m.getByRole("list").getByRole("link", { name: /^Product Katalog/ })).toHaveCount(1);
    await expect(m.getByText("Halaman 2 dari 2")).toBeVisible();
    await expect(m.getByRole("link", { name: "Ke halaman berikutnya" })).toHaveCount(0);
    await m.getByRole("link", { name: "Ke halaman sebelumnya" }).click();
    await expect(m.getByText("Halaman 1 dari 2")).toBeVisible();
  });

  await test.step("the page fits a 390 px phone", async () => {
    await m.setViewportSize({ width: 390, height: 844 });
    await m.goto("/search?q=katalog");
    await expect(m.getByText("21 hasil untuk “katalog”")).toBeVisible();
    await shot(m, "search-mobile");
    await expectNoHorizontalOverflow(m);
    await expectNoAxeViolations(m);
  });

  await test.step("a term over 100 characters is refused with a message", async () => {
    await m.goto(`/search?q=${"x".repeat(101)}`);
    await expect(m.getByRole("alert")).toContainText("paling banyak 100 karakter");
    await expectNoAxeViolations(m);
  });
  await context.close();
});
