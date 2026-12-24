import { join } from "node:path";

import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";

import { approvalEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-video-versions-final-qc.spec.ts (files run alphabetically, one worker): that spec passed Variant 1's
// newest Video Version in Final Video QC, so Brand Katalog has a draft Publication Package for each account the Account
// Manager recorded (an Instagram and a TikTok account of @lumbung.oat), each with the caption the AI drafted.
const editorEmail = "editor@katalog.test";
const password = "correct horse battery";
const message = "Serum Rose lembap 14 hari";
const claimText = "Kulit terasa lembap 24 jam";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t29-<name>.png there: of `target` when given, else of the page. */
async function shot(page: Page, name: string, target?: Locator, height = 2400) {
  if (!process.env.SHOTS_DIR) return;
  if (target) {
    await target.screenshot({ path: join(process.env.SHOTS_DIR, `t29-${name}.png`) });
    return;
  }
  const size = page.viewportSize()!;
  await page.setViewportSize({ width: size.width, height });
  await page.screenshot({ path: join(process.env.SHOTS_DIR, `t29-${name}.png`) });
  await page.setViewportSize(size);
}

async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0], colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

async function openPublication(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.goto(`${page.url()}/publication`);
  await expect(page.getByRole("heading", { name: "Publikasi", level: 1 })).toBeVisible();
}

/** Opens the Variant's package tab from the Publikasi page, the way a person finds it. */
async function openPackages(page: Page) {
  await openPublication(page);
  await page.getByRole("link", { name: new RegExp(message) }).first().click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(page).toHaveURL(/tab=paket/);
}

const block = (page: Page, name: string) => page.getByRole("region", { name });
const instagram = (page: Page) => block(page, "Instagram @lumbung.oat");
const tiktok = (page: Page) => block(page, "TikTok @lumbung.oat");

test("the Publikasi page lists a draft package per account and channel, and opens the Variant's package tab", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openPublication(p);
  await expect(p.getByRole("region", { name: "Paket posting Instagram" }).getByRole("listitem")).toHaveCount(1);
  await expect(p.getByRole("region", { name: "Paket posting TikTok" }).getByRole("listitem")).toHaveCount(1);
  const row = p.getByRole("region", { name: "Paket posting Instagram" }).getByRole("listitem");
  await expect(row).toContainText(message);
  await expect(row).toContainText("Peluncuran Serum Rose, Variant 1");
  await expect(row).toContainText("Draf, versi 1");
  await expectNoAxeViolations(p);
  await expectNoHorizontalOverflow(p);
  await shot(p, "publication-1440");

  await row.getByRole("link").click();
  await expect(p.getByRole("tab", { name: "Paket posting", selected: true })).toBeVisible();
  await expect(instagram(p)).toBeVisible();
  await expect(tiktok(p)).toBeVisible();
});

test("a draft package holds the AI's caption, AI Disclosure on and fixed, and is edited and saved", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openPackages(p);
  const ig = instagram(p);
  await expect(ig.getByText("Draf, versi 1")).toBeVisible();
  const caption = ig.getByLabel("Caption", { exact: true });
  await expect(caption).toHaveValue(new RegExp(`${message}.*${claimText}`));
  await expect(ig.getByText(/Draf AI\./)).toBeVisible();
  await expect(ig.getByRole("checkbox", { name: claimText })).toBeChecked();
  const disclosure = ig.getByRole("checkbox", { name: "AI Disclosure" });
  await expect(disclosure).toBeChecked();
  await expect(disclosure).toBeDisabled();
  await expectNoAxeViolations(p);
  await shot(p, "package-draft", ig);

  // A cover outside the video is refused before anything is sent.
  await ig.getByLabel("Cover (detik ke-)").fill("999");
  await ig.getByRole("button", { name: "Simpan", exact: true }).click();
  await expect(ig.getByRole("alert")).toContainText("Isi detik cover dengan angka dari 0 sampai durasi video.");

  await caption.fill("Kulit lembap sepanjang hari. #serumrose");
  await ig.getByRole("checkbox", { name: claimText }).uncheck();
  await ig.getByLabel("Cover (detik ke-)").fill("1");
  await ig.getByRole("button", { name: "Simpan", exact: true }).click();
  await expect(p.getByText("Perubahan disimpan.")).toBeVisible();
  await p.reload();
  await expect(instagram(p).getByLabel("Caption", { exact: true })).toHaveValue("Kulit lembap sepanjang hari. #serumrose");
  await expect(instagram(p).getByRole("checkbox", { name: claimText })).not.toBeChecked();
  await expect(instagram(p).getByLabel("Cover (detik ke-)")).toHaveValue("1");
  await expect(instagram(p).getByText("Draf, versi 1")).toBeVisible();
});

test("the AI drafts the caption again, citing an Approved Claim that is valid", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openPackages(p);
  const ig = instagram(p);
  await ig.getByRole("button", { name: "Draf caption dengan AI" }).click();
  await expect(p.getByText("Draf caption dari AI siap.")).toBeVisible();
  await expect(ig.getByLabel("Caption", { exact: true })).toHaveValue(new RegExp(`${message}.*${claimText}`));
  await expect(ig.getByRole("checkbox", { name: claimText })).toBeChecked();
});

test("a submitted package cannot be edited; a change is the next version, a draft", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openPackages(p);
  const ig = instagram(p);
  await ig.getByRole("button", { name: "Ajukan" }).click();
  await expect(p.getByText("Paket posting diajukan.")).toBeVisible();
  await expect(ig.getByText("Menunggu persetujuan, versi 1")).toBeVisible();
  await expect(ig.getByLabel("Caption", { exact: true })).toHaveCount(0);
  await expect(ig.getByRole("button", { name: "Ajukan" })).toHaveCount(0);
  await expect(ig.getByText("AI Disclosure")).toBeVisible();
  await expectNoAxeViolations(p);
  await shot(p, "package-submitted", ig);

  await ig.getByRole("button", { name: "Buat versi baru" }).click();
  await expect(ig.getByText("Versi 1 sudah diajukan dan tidak berubah. Perubahan Anda disimpan sebagai versi 2.")).toBeVisible();
  await ig.getByLabel("Caption", { exact: true }).fill("Versi dua: kulit lembap sepanjang hari.");
  await ig.getByRole("button", { name: "Simpan versi baru" }).click();
  await expect(p.getByText("Versi baru tersimpan sebagai draf.")).toBeVisible();
  await expect(ig.getByText("Draf, versi 2")).toBeVisible();
  await expect(ig.getByLabel("Caption", { exact: true })).toHaveValue("Versi dua: kulit lembap sepanjang hari.");

  // The other account's package is untouched.
  await expect(tiktok(p).getByText("Draf, versi 1")).toBeVisible();
  await p.goto(p.url().replace(/\/campaigns\/.*$/, "/publication"));
  await expect(p.getByRole("heading", { name: "Publikasi", level: 1 })).toBeVisible();
  await expect(p.getByRole("region", { name: "Paket posting Instagram" }).getByRole("listitem")).toContainText("Draf, versi 2");
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the package tab and the Publikasi page are accessible and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const p = await newPerson(browser, editorEmail, screen, theme);
      await openPublication(p);
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `publication-${theme}-${screen.width}`);
      await p.getByRole("link", { name: new RegExp(message) }).first().click();
      await expect(instagram(p)).toBeVisible();
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `packages-${theme}-${screen.width}`);
    });
  }
}
