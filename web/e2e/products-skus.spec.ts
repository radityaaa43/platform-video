import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

import { libraryEnv as serverEnv } from "../playwright.config";

// Runs first in the library group (bootstrap.setup.ts bootstraps the Agency Admin and nothing else).
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const managerEmail = "manager@katalog.test";
const viewerEmail = "viewer@katalog.test";

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

async function signIn(page: Page, email: string) {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
}

/** Opens the invitation form, picks the role, and returns the link shown once. */
async function invite(page: Page, email: string, role: string): Promise<string> {
  await page.getByRole("button", { name: "Undang orang" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Email").fill(email);
  await dialog.getByRole("radio", { name: role }).click();
  await dialog.getByRole("button", { name: "Buat undangan" }).click();
  const link = await dialog.getByLabel("Tautan undangan").inputValue();
  await dialog.getByRole("button", { name: "Selesai" }).click();
  await expect(dialog).toBeHidden();
  return link;
}

/** Accepts an Invitation as a new person in their own browser context and signs in. */
async function acceptAndSignIn(browser: Browser, link: string, email: string) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
  const page = await context.newPage();
  await page.goto(link);
  await page.getByLabel("Kata sandi baru").fill(password);
  await page.getByLabel("Ulangi kata sandi").fill(password);
  await page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(page).toHaveURL(/\/login\?accepted=1$/);
  await signIn(page, email);
  await expect(page.getByText(email)).toBeVisible();
  return { context, page };
}

async function addClientAndBrand(page: Page, client: string, brand: string) {
  await page.getByRole("button", { name: "Tambah Client" }).click();
  await page.getByRole("dialog").getByLabel("Nama Client").fill(client);
  await page.getByRole("dialog").getByRole("button", { name: "Simpan Client" }).click();
  await expect(page).toHaveURL(/\/clients\/\d+$/); // a saved Client opens on its own page
  await page.getByRole("button", { name: "Tambah Brand" }).click();
  await page.getByRole("dialog").getByLabel("Nama Brand").fill(brand);
  await page.getByRole("dialog").getByRole("button", { name: "Simpan Brand" }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/); // a saved Brand opens on its access page
}

async function openBrand(page: Page, brand: string): Promise<string> {
  await page.getByRole("link", { name: new RegExp(brand) }).click();
  await expect(page.getByRole("heading", { name: brand, level: 1 })).toBeVisible();
  return page.url().match(/\/brands\/(\d+)/)![1]!;
}

test("an Account Manager builds Products and SKUs that a Client Viewer only reads", async ({ page, browser }) => {
  let managerLink = "";
  let viewerLink = "";
  let brandId = "";
  let otherBrandId = "";

  await test.step("the Agency Admin sets up two Brands and invites a manager and a viewer to one", async () => {
    await page.goto("/clients");
    await signIn(page, adminEmail);
    await addClientAndBrand(page, "Mitra Katalog", "Brand Katalog");
    await page.goBack(); // to the Client, to add a second Brand
    await page.getByRole("button", { name: "Tambah Brand" }).click();
    await page.getByRole("dialog").getByLabel("Nama Brand").fill("Brand Lain");
    await page.getByRole("dialog").getByRole("button", { name: "Simpan Brand" }).click();
    await expect(page).toHaveURL(/\/brands\/\d+$/);
    otherBrandId = page.url().match(/\/brands\/(\d+)/)![1]!;
    await page.goBack();
    brandId = await openBrand(page, "Brand Katalog");
    managerLink = await invite(page, managerEmail, "Account Manager");
    viewerLink = await invite(page, viewerEmail, "Client Viewer");
  });

  await test.step("an Agency Admin without an assignment is offered the assignment on the Brand's Products", async () => {
    await page.getByRole("link", { name: "Brand saya", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Brand saya", level: 1 })).toBeVisible();
    await expect(page.getByText("Belum ada Brand")).toBeVisible();
    await expectNoAxeViolations(page);
    await page.goto(`/brands/${brandId}/products`);
    await expect(page.getByText("Anda belum ditugaskan ke Brand ini", { exact: true })).toBeVisible();
    await expectNoAxeViolations(page);
  });

  const manager = await acceptAndSignIn(browser, managerLink, managerEmail);
  const viewer = await acceptAndSignIn(browser, viewerLink, viewerEmail);

  await test.step("the Account Manager adds a Product and SKUs", async () => {
    const m = manager.page;
    await m.getByRole("link", { name: "Brand saya", exact: true }).click();
    await m.getByRole("link", { name: /Brand Katalog/ }).click();
    await expect(m.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
    await m.goto(`${m.url()}/products`);
    await expect(m.getByRole("heading", { name: "Product", level: 1 })).toBeVisible();
    await expect(m.getByText("Belum ada Product")).toBeVisible();
    await expectNoAxeViolations(m);

    await m.getByRole("button", { name: "Tambah Product" }).click();
    await m.getByRole("dialog").getByLabel("Nama Product").fill("   ");
    await m.getByRole("dialog").getByRole("button", { name: "Simpan Product" }).click();
    await expect(m.getByRole("dialog").getByLabel("Nama Product")).toHaveAccessibleDescription(/Isi nama/);
    await expectNoAxeViolations(m);
    await m.getByRole("dialog").getByLabel("Nama Product").fill("Rose Lipstick");
    await m.getByRole("dialog").getByRole("button", { name: "Simpan Product" }).click();
    await expect(m.getByRole("dialog")).toBeHidden();
    await expect(m.getByRole("heading", { name: "Rose Lipstick", level: 2 })).toBeVisible();
    await expect(m.getByText("Belum ada SKU di Product ini.")).toBeVisible();

    await m.getByRole("button", { name: "Tambah SKU untuk Rose Lipstick" }).click();
    await m.getByRole("dialog").getByLabel("Nama SKU").fill("Rose 02");
    await m.getByRole("dialog").getByRole("button", { name: "Simpan SKU" }).click();
    await expect(m.getByRole("dialog")).toBeHidden();
    await expect(m.getByRole("listitem").filter({ hasText: /^Rose 02$/ })).toBeVisible();

    await m.getByRole("button", { name: "Tambah SKU untuk Rose Lipstick" }).click();
    await m.getByRole("dialog").getByLabel("Nama SKU").fill("rose 02");
    await m.getByRole("dialog").getByRole("button", { name: "Simpan SKU" }).click();
    await expect(m.getByRole("dialog").getByLabel("Nama SKU")).toHaveAccessibleDescription(/Nama ini sudah dipakai/);
    await expectNoAxeViolations(m);
    await m.keyboard.press("Escape");
    await expect(m.getByRole("dialog")).toBeHidden();
    await expectNoAxeViolations(m);
  });

  await test.step("the Client Viewer lands on the Dashboard, opens their Brands and sees the catalog read-only", async () => {
    const v = viewer.page;
    await expect(v).toHaveURL(/\/dashboard$/);
    await v.getByRole("link", { name: "Brand saya", exact: true }).click();
    await expect(v).toHaveURL(/\/brands$/);
    await expect(v.getByRole("link", { name: "Client", exact: true })).toBeHidden();
    await expect(v.getByRole("link", { name: /Brand Katalog/ })).toBeVisible();
    await expect(v.getByRole("link", { name: /Brand Lain/ })).toHaveCount(0);
    await expectNoAxeViolations(v);

    await v.getByRole("link", { name: /Brand Katalog/ }).click();
    await expect(v).toHaveURL(/\/brands\/\d+$/);
    await v.goto(`${v.url()}/products`);
    await expect(v.getByRole("heading", { name: "Rose Lipstick", level: 2 })).toBeVisible();
    await expect(v.getByRole("listitem").filter({ hasText: /^Rose 02$/ })).toBeVisible();
    await expect(v.getByText("Anda hanya bisa melihat Product dan SKU di Brand ini.")).toBeVisible();
    await expect(v.getByRole("button", { name: /Tambah/ })).toHaveCount(0);
    await expectNoAxeViolations(v);
  });

  await test.step("a direct link to a Brand the viewer is not assigned to shows the not-found page", async () => {
    const v = viewer.page;
    await v.goto(`/brands/${otherBrandId}/products`);
    await expect(v.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
    await expectNoAxeViolations(v);
    await v.goto(`/brands/999999/products`);
    await expect(v.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
  });

  await manager.context.close();
  await viewer.context.close();
});

test("the Brand and Product pages fit a 390 px phone", async ({ browser }) => {
  // The Agency Admin has no assignment, so sign in as the manager the first test created.
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport: { width: 390, height: 844 } });
  const page = await context.newPage();
  await page.goto("/login");
  await signIn(page, managerEmail);
  await expect(page).toHaveURL(/\/dashboard$/);
  await page.goto("/brands");
  await expect(page.getByRole("heading", { name: "Brand saya", level: 1 })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);

  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.goto(`${page.url()}/products`);
  await expect(page.getByRole("heading", { name: "Rose Lipstick", level: 2 })).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);

  await page.getByRole("button", { name: "Tambah SKU untuk Rose Lipstick" }).click();
  await expectNoHorizontalOverflow(page);
  await expectNoAxeViolations(page);
  await context.close();
});
