import { join } from "node:path";
import { expect, test, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

import { overviewEnv as serverEnv } from "../playwright.config";
import * as seed from "./seed";

// Runs after workflow-storyboards-ai.spec.ts (files run alphabetically, one worker): Brand Katalog has its SKU, its locked Character
// "Nadia" and a Campaign by now; the Agency Admin and the Account Manager of Brand Katalog exist.
const adminEmail = "admin@agency.test";
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test"; // left by sku-references.spec.ts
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

/** The figure of the StatTile named `label`, as a number. */
async function tile(page: Page, label: string): Promise<number> {
  return Number(await page.locator("dt", { hasText: new RegExp(`^${label}$`) }).locator("xpath=following-sibling::dd[1]").innerText());
}

/** The panels hold what the tiles count: each tile equals the rows of its list (the lists are short here, below their cap). */
async function expectPanelsMatchTiles(page: Page) {
  for (const [panel, label] of [["Campaign", "Campaign"], ["Character", "Character"], ["Product dan SKU", "SKU"], ["Variant dalam produksi", "Variant dalam produksi"]] as const) {
    const region = page.getByRole("region", { name: panel, exact: true });
    await expect(region).toBeVisible();
    await expect(region.getByRole("listitem")).toHaveCount(await tile(page, label));
  }
}

/** The page's own header (title and actions); the shell's top bar is the banner landmark, this one is not. */
const pageHeader = (page: Page) => page.locator("header", { has: page.getByRole("heading", { level: 1 }) });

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

  // What Brand Katalog still lacks to be set up: a claim, and a Brand Approver whom its mandate names.
  await call(setup, "POST", `/brands/${katalogId}/claims`, {
    text: "Teruji secara dermatologis",
    sources: ["Laporan uji contoh"],
    scope: { kind: "brand", productIds: [], skuIds: [] },
    validFrom: "2026-01-01T00:00:00Z",
    validUntil: "2099-01-01T00:00:00Z",
  });
  await seed.invite(browser, await seed.signIn(browser, serverEnv, adminEmail), katalogId, "approver@katalog.test", "brand_approver");
  type Mandate = {
    version: { version: number; approvalAndQcRequired: boolean; approvalPolicy: string; segregationOfDuties: boolean; autoPublication: boolean; generationLimit: unknown; publishers: { id: number }[] };
    candidates: { brandApprovers: { id: number }[] };
  };
  const { version: rules, candidates } = await call<Mandate>(setup, "GET", `/brands/${katalogId}/mandate`);
  await call(setup, "PUT", `/brands/${katalogId}/mandate`, {
    baseVersion: rules.version,
    approvalAndQcRequired: rules.approvalAndQcRequired,
    approvalPolicy: rules.approvalPolicy,
    segregationOfDuties: rules.segregationOfDuties,
    autoPublication: rules.autoPublication,
    generationLimit: rules.generationLimit,
    brandApproverIds: candidates.brandApprovers.map((p) => p.id),
    publisherIds: rules.publishers.map((p) => p.id),
  });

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
        const checklist = m.getByRole("region", { name: "Siapkan Brand ini" });
        await expect(checklist.getByRole("link")).toHaveText(["Tambah Voice", "Tambah Scene", "Buat Character", "Tambah Product", "Catat klaim", "Tambah akun", "Atur persetujuan", "Buat Campaign"]);
        await expect(m.getByText("Semua beres")).toHaveCount(0);
        await expect(pageHeader(m).getByRole("link", { name: "Buat Campaign" })).toHaveCount(0); // the checklist leads until the Brand is set up
        for (const label of ["Campaign", "Character", "SKU", "Variant dalam produksi", "Take menunggu QC"]) await expect(m.locator("dt", { hasText: new RegExp(`^${label}$`) })).toBeVisible();
        await expectPanelsMatchTiles(m);
        await expect(m.getByText("Belum ada Variant dalam produksi")).toBeVisible();
        if (!phone) {
          const first = m.getByRole("navigation", { name: "Produksi" }).getByRole("link").first();
          await expect(first).toHaveText("Ringkasan");
          await expect(first).toHaveAttribute("aria-current", "page");
        }
        await expectNoHorizontalOverflow(m);
        await expectNoAxeViolations(m);
        await shot(m, `new-brand-${name}`);
      });

      await test.step(`${name}: the Campaign wizard names what the Brand lacks before its first field`, async () => {
        await m.goto(`/brands/${fresh.id}/campaigns`);
        await m.getByRole("button", { name: "Buat Campaign" }).click();
        const dialog = m.getByRole("dialog", { name: "Buat Campaign" });
        await expect(dialog.getByText("Brand ini belum siap untuk Campaign.")).toBeVisible();
        await expect(dialog.getByRole("textbox")).toHaveCount(0);
        await expect(dialog.getByRole("link", { name: "Buka Product" })).toHaveAttribute("href", `/brands/${fresh.id}/products`);
        await expectNoHorizontalOverflow(m);
        await expectNoAxeViolations(m);
        await shot(m, `wizard-missing-${name}`);
        await dialog.getByRole("link", { name: "Buka Character" }).click();
        await expect(m).toHaveURL(new RegExp(`/brands/${fresh.id}/characters$`));
      });

      await test.step(`${name}: once set up, the checklist is gone and the running Variants are listed`, async () => {
        await m.goto("/brands");
        await m.getByRole("link", { name: /Brand Katalog/ }).click();
        await expect(m.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
        await expect(m.getByRole("heading", { name: "Siapkan Brand ini" })).toHaveCount(0);
        await expectPanelsMatchTiles(m);
        expect(await tile(m, "Character")).toBeGreaterThan(0);
        expect(await tile(m, "SKU")).toBeGreaterThan(0);
        expect(await tile(m, "Campaign")).toBeGreaterThan(0);
        const campaignRow = m.getByRole("region", { name: "Campaign", exact: true }).getByRole("listitem").first();
        await expect(campaignRow).toContainText("Tenggat");
        await expect(campaignRow.getByRole("progressbar")).toBeVisible();
        await expect(m.getByRole("region", { name: "Character", exact: true }).getByText("Terkunci", { exact: true })).toBeVisible();
        await expect(pageHeader(m).getByRole("link", { name: "Buat Campaign" })).toBeVisible();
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

  await test.step("an Editor sees the three panels but no Campaign action; an Agency Admin sees the panels too", async () => {
    const e = await (await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: screens[1] })).newPage();
    await signIn(e, editorEmail);
    await e.goto("/brands");
    await e.getByRole("link", { name: /Brand Katalog/ }).click();
    await expect(e.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
    for (const panel of ["Campaign", "Character", "Product dan SKU"]) await expect(e.getByRole("region", { name: panel, exact: true })).toBeVisible();
    await expect(e.getByRole("link", { name: "Buat Campaign" })).toHaveCount(0);
    await expectNoHorizontalOverflow(e);
    await expectNoAxeViolations(e);
    await shot(e, "editor-390");

    await call(admin, "POST", `/brands/${fresh.id}/assignments`, { email: adminEmail, role: "editor" });
    await admin.goto(`/brands/${fresh.id}`);
    for (const panel of ["Campaign", "Character", "Product dan SKU"]) await expect(admin.getByRole("region", { name: panel, exact: true })).toBeVisible();
    await expect(admin.getByRole("link", { name: "Buat Campaign" })).toHaveCount(0);
    await expect(admin.getByRole("region", { name: "Siapkan Brand ini" })).toBeVisible();
    await expectNoAxeViolations(admin);
  });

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
    await expect(m.getByRole("navigation", { name: "Library" }).getByRole("link", { name: "Product", exact: true })).toHaveAttribute("data-active", "");
    await expectNoAxeViolations(m);
  });
  await context.close();
});
