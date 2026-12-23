import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { campaignEnv as serverEnv } from "../playwright.config";

// Runs first in the campaign group (campaign.setup.ts seeds what the library group's specs leave): Brand Katalog exists with its
// Account Manager, its Client Viewer, the SKU "Rose Lipstick / Rose 02" and the locked Character "Nadia", version 1.
const password = "correct horse battery";
const managerEmail = "manager@katalog.test";
const viewerEmail = "viewer@katalog.test";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t18-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t18-${name}.png`), fullPage: true });
}

async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0], colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return { context, page };
}

/** From the Brands list to the Campaign list, through the sidebar's Produksi group (the menu button opens it on a phone). */
async function openCampaigns(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  if ((page.viewportSize()?.width ?? 1440) < 768) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
  await page.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
}

async function fillBrief(dialog: Locator) {
  await dialog.getByLabel("Nama Campaign").fill("Peluncuran Serum Rose");
  await dialog.getByLabel("Tujuan").fill("Naikkan penjualan serum baru di Instagram dan TikTok");
  await dialog.getByLabel("Audiens").fill("Perempuan 25-34 tahun di kota besar");
  await dialog.getByRole("checkbox", { name: "Instagram" }).check();
  await dialog.getByRole("checkbox", { name: "TikTok" }).check();
  await dialog.getByLabel("Jumlah Deliverable").fill("6");
  await dialog.getByLabel("Tenggat").fill("2027-01-31");
  await dialog.getByLabel("Tone").fill("Hangat dan jujur");
  await dialog.getByLabel("CTA").fill("Beli sekarang di toko resmi");
}
async function fillCharacterAndSku(dialog: Locator) {
  await dialog.getByRole("combobox", { name: "Character default" }).click();
  await dialog.page().getByRole("option", { name: "Nadia, versi 1" }).click();
  await dialog.getByRole("checkbox", { name: "Rose Lipstick / Rose 02" }).check();
}

test("an Account Manager creates a Campaign with the brief, sees it, and edits it", async ({ browser }) => {
  const { page: m } = await newPerson(browser, managerEmail);
  await openCampaigns(m);
  await expect(m.getByRole("navigation", { name: "Breadcrumb" })).toContainText("Brand Katalog");
  await expect(m.getByText("Belum ada Campaign")).toBeVisible();
  await expectNoAxeViolations(m);

  await m.getByRole("button", { name: "Buat Campaign" }).click();
  const dialog = m.getByRole("dialog");
  await expectNoAxeViolations(m);

  // Three steps; each field of a step is checked, with its own Indonesian message, before the next step opens.
  await expect(dialog.getByRole("heading", { name: "Langkah 1 dari 3: Brief" })).toBeVisible();
  await expect(dialog.getByRole("listitem").filter({ hasText: "Brief" })).toHaveAttribute("aria-current", "step");
  await dialog.getByLabel("Durasi target (detik)").fill("");
  await dialog.getByRole("button", { name: "Lanjut" }).click();
  for (const message of [
    "Isi nama Campaign, paling banyak 100 karakter.",
    "Isi tujuan Campaign, paling banyak 1.000 karakter.",
    "Pilih sedikitnya satu channel.",
    "Isi durasi target antara 5 dan 180 detik.",
  ]) {
    await expect(dialog.getByText(message)).toBeVisible();
  }
  await expect(dialog.getByLabel("Nama Campaign")).toBeFocused();
  await expect(dialog.getByLabel("Nama Campaign")).toHaveAttribute("aria-invalid", "true");
  await expect(dialog.getByRole("heading", { name: "Langkah 1 dari 3: Brief" })).toBeVisible();
  await expectNoAxeViolations(m);

  await dialog.getByLabel("Durasi target (detik)").fill("30");
  await fillBrief(dialog);
  await dialog.getByRole("button", { name: "Lanjut" }).click();
  await expect(dialog.getByRole("heading", { name: "Langkah 2 dari 3: Character dan SKU" })).toBeFocused();
  await expect(dialog.getByLabel("Nama Campaign")).toBeHidden();
  await dialog.getByRole("button", { name: "Lanjut" }).click();
  for (const message of ["Pilih Character yang sudah terkunci.", "Pilih sedikitnya satu SKU, paling banyak 50."]) {
    await expect(dialog.getByText(message)).toBeVisible();
  }
  await expectNoAxeViolations(m);

  await fillCharacterAndSku(dialog);
  await dialog.getByRole("button", { name: "Lanjut" }).click();
  await expect(dialog.getByRole("heading", { name: "Langkah 3 dari 3: Tinjau" })).toBeFocused();
  const review = dialog.getByRole("definition");
  for (const fact of ["Peluncuran Serum Rose", "Instagram, TikTok", "31 Januari 2027", "Nadia, versi 1", "Rose Lipstick / Rose 02"]) {
    await expect(review.filter({ hasText: fact })).toBeVisible();
  }
  await expectNoAxeViolations(m);
  await dialog.getByRole("button", { name: "Kembali" }).click();
  await expect(dialog.getByRole("heading", { name: "Langkah 2 dari 3: Character dan SKU" })).toBeFocused();
  await dialog.getByRole("button", { name: "Lanjut" }).click();
  await dialog.getByRole("button", { name: "Simpan Campaign" }).click();
  await expect(m.getByText("Campaign tersimpan.")).toBeVisible();

  const row = m.getByRole("link", { name: /Peluncuran Serum Rose/ });
  await expect(row).toContainText("0 dari 6 Deliverable");
  await expect(row).toContainText("Tenggat 31 Januari 2027");
  await expectNoAxeViolations(m);

  await row.click();
  await expect(m.getByRole("heading", { name: "Peluncuran Serum Rose", level: 1 })).toBeVisible();
  await expect(m.getByRole("navigation", { name: "Breadcrumb" })).toContainText("Campaign");
  await expect(m.getByText("0 dari 6", { exact: true })).toBeVisible();
  await expect(m.getByText("Perempuan 25-34 tahun di kota besar")).toBeVisible();
  await expect(m.getByText("Nadia, versi 1", { exact: true })).toBeVisible();
  await expect(m.getByRole("link", { name: /Rose 02/ })).toBeVisible();
  await expectNoAxeViolations(m);

  await m.getByRole("button", { name: "Ubah brief" }).click();
  await m.getByRole("dialog").getByLabel("Tujuan").fill("Perkenalkan serum Rose ke pembeli baru");
  await m.getByRole("dialog").getByLabel("Jumlah Deliverable").fill("8");
  await m.getByRole("dialog").getByRole("button", { name: "Lanjut" }).click();
  await m.getByRole("dialog").getByRole("button", { name: "Lanjut" }).click();
  await m.getByRole("dialog").getByRole("button", { name: "Simpan perubahan" }).click();
  await expect(m.getByText("Perubahan tersimpan.")).toBeVisible();
  await expect(m.getByRole("dialog")).toHaveCount(0);
  await expect(m.locator("#main").getByText("Perkenalkan serum Rose ke pembeli baru")).toBeVisible();
  await expect(m.getByText("0 dari 8", { exact: true })).toBeVisible();

});

test("a Client Viewer reads the Campaign, with no change control and no cost", async ({ browser }) => {
  const { page: v } = await newPerson(browser, viewerEmail);
  await openCampaigns(v);
  await expect(v.getByText("Anda hanya bisa melihat Campaign milik Brand Katalog.")).toBeVisible();
  await expect(v.getByRole("button", { name: "Buat Campaign" })).toHaveCount(0);
  await v.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await expect(v.getByRole("heading", { name: "Peluncuran Serum Rose", level: 1 })).toBeVisible();
  await expect(v.getByText("Hangat dan jujur")).toBeVisible();
  await expect(v.getByRole("button", { name: "Ubah brief" })).toHaveCount(0);
  await expect(v.getByText(/biaya|cost|US\$|\bRp\b/i)).toHaveCount(0);
  await expectNoAxeViolations(v);
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the Campaign pages are accessible and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const { page } = await newPerson(browser, managerEmail, screen, theme);
      await openCampaigns(page);
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `list-${theme}-${screen.width}`);

      await page.getByRole("button", { name: "Buat Campaign" }).click();
      await expectNoAxeViolations(page);
      await shot(page, `form-${theme}-${screen.width}`);
      await expectNoHorizontalOverflow(page);
      const dialog = page.getByRole("dialog");
      await fillBrief(dialog);
      await dialog.getByRole("button", { name: "Lanjut" }).click();
      await expectNoAxeViolations(page);
      await shot(page, `form-step2-${theme}-${screen.width}`);
      await fillCharacterAndSku(dialog);
      await dialog.getByRole("button", { name: "Lanjut" }).click();
      await expectNoAxeViolations(page);
      await expectNoHorizontalOverflow(page);
      await shot(page, `form-step3-${theme}-${screen.width}`);
      await page.keyboard.press("Escape");
      await page.getByRole("button", { name: "Buang perubahan" }).click();

      await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
      await expect(page.getByRole("heading", { level: 1, name: "Peluncuran Serum Rose" })).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `detail-${theme}-${screen.width}`);
    });
  }
}
