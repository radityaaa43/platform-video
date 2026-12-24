import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { regenerationEnv as serverEnv } from "../playwright.config";

// Runs after workflow-storyboards-lock.spec.ts (files run alphabetically, one worker): Variant 1 of the Ad
// "Serum Rose lembap 14 hari" is locked and its 22 Render Jobs are done, so every voice-over Shot has used 1 of its 2
// action attempts under the default Generation Limit.
const password = "correct horse battery";
const editorEmail = "editor@katalog.test";
const message = "Serum Rose lembap 14 hari";
const shotName = "Shot 3, Demonstration";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t24-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t24-${name}.png`), fullPage: true });
}

async function newEditor(browser: Browser, viewport: { width: number; height: number } = screens[0], colorScheme: "light" | "dark" = "light") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(editorEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

async function openStoryboard(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  if ((page.viewportSize()?.width ?? 1440) < 768) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
  await page.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await page.getByRole("link", { name: new RegExp(message) }).click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await page.getByRole("tab", { name: "Produksi", exact: true }).click(); // the page opens on the current stage, which production has moved past
}

const production = (page: Page) => page.getByRole("region", { name: "Produksi" });
const group = (page: Page, name: string) => production(page).locator("[id^=shot-]").filter({ has: page.getByRole("heading", { name, level: 3 }) });
const openShot = (page: Page, name: string) => group(page, name).getByRole("button", { name, exact: true }).click(); // a Shot's jobs are folded until it is opened

test("an Editor regenerates one Shot into a new Take, and a Shot at its Generation Limit stops and notifies them", async ({ browser }) => {
  test.setTimeout(120_000);
  const e = await newEditor(browser);
  await openStoryboard(e);
  await expect(production(e).getByText("22 dari 22 proses pembuatan selesai")).toBeVisible({ timeout: 60_000 });
  const demo = group(e, shotName);
  await expect(demo.getByText("Percobaan 1 dari 2")).toBeVisible();
  await expect(demo.getByText("Perkiraan US$0,30", { exact: true })).toBeVisible(); // the estimate is information, beside the button
  await expect(e.getByRole("button", { name: "Notifikasi" })).toBeVisible();
  await expectNoAxeViolations(e);

  // Selective Regeneration: only this Shot gets a new job, so 23 jobs in all.
  await demo.getByRole("button", { name: `Buat ulang ${shotName}` }).click();
  await expect(production(e).getByText("23 dari 23 proses pembuatan selesai")).toBeVisible({ timeout: 60_000 });
  await expect(demo.getByText("Percobaan 2 dari 2")).toBeVisible();
  await openShot(e, shotName);
  await expect(demo.getByRole("listitem")).toHaveCount(5); // 2 stills, its voice and 2 videos
  await openShot(e, "Shot 2, Product reveal");
  await expect(group(e, "Shot 2, Product reveal").getByRole("listitem")).toHaveCount(4); // 2 stills, its voice and a video

  // The limit is reached: nothing is queued, the Shot waits, and the Editor is told.
  await demo.getByRole("button", { name: `Buat ulang ${shotName}` }).click();
  await expect(demo.getByText("Menunggu perpanjangan batas")).toBeVisible();
  await expect(demo.getByText(/Batas generasi tercapai/)).toBeVisible();
  await expect(demo.getByRole("button", { name: `Buat ulang ${shotName}` })).toHaveCount(0);
  await expect(production(e).getByText("23 dari 23 proses pembuatan selesai")).toBeVisible();
  const bell = e.getByRole("button", { name: "Notifikasi, 1 belum dibaca" });
  await expect(bell).toBeVisible();
  await bell.click();
  await expect(e.getByRole("link", { name: /Shot 3 mencapai batas generasi/ })).toContainText(`Variant 1, Peluncuran Serum Rose, Brand Katalog`);
  await expect(e.getByRole("link", { name: /Shot 3 mencapai batas generasi/ }).locator("time")).toHaveText(/\d{4}, \d{2}\.\d{2}/); // a date and time
  await expectNoAxeViolations(e);
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the stopped Shot and the bell are accessible and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const page = await newEditor(browser, screen, theme);
      await openStoryboard(page);
      await expect(group(page, shotName).getByText("Menunggu perpanjangan batas")).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `stopped-${theme}-${screen.width}`);

      await page.getByRole("button", { name: "Notifikasi, 1 belum dibaca" }).click();
      await expect(page.getByRole("link", { name: /mencapai batas generasi/ })).toBeVisible();
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `bell-${theme}-${screen.width}`);
      await page.keyboard.press("Escape");

      await group(page, shotName).getByRole("button", { name: `Tambah percobaan ${shotName}` }).click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await expectNoAxeViolations(page);
      await shot(page, `extend-${theme}-${screen.width}`);
    });
  }
}

test("an Editor extends the limit with no approval and the Shot resumes", async ({ browser }) => {
  test.setTimeout(120_000);
  const e = await newEditor(browser);
  await openStoryboard(e);

  // The bell's notification links to its Shot's group, focuses it, and is marked read.
  await e.getByRole("button", { name: "Notifikasi, 1 belum dibaca" }).click();
  await e.getByRole("link", { name: /mencapai batas generasi/ }).click();
  await expect(e).toHaveURL(/#shot-\d+$/);
  await expect(e.locator(":focus")).toHaveAttribute("id", /^shot-\d+$/);
  await expect(e.locator(":focus").getByRole("heading", { name: shotName, level: 3 })).toBeVisible();
  await expect(e.getByRole("button", { name: "Notifikasi", exact: true })).toBeVisible();

  await group(e, shotName).getByRole("button", { name: `Tambah percobaan ${shotName}` }).click();
  const dialog = e.getByRole("dialog");
  await expect(dialog.getByText(/dicatat di jejak audit dan tidak memerlukan persetujuan/)).toBeVisible();
  await dialog.getByLabel("Percobaan tambahan").fill("0");
  await dialog.getByRole("button", { name: "Tambah dan lanjutkan" }).click();
  await expect(dialog.getByText("Isi jumlah percobaan tambahan antara 1 dan 10.")).toBeVisible();
  await dialog.getByLabel("Percobaan tambahan").fill("1");
  await dialog.getByRole("button", { name: "Tambah dan lanjutkan" }).click();
  await expect(e.getByRole("dialog")).toHaveCount(0);

  // The waiting attempt runs: a third video, within the raised limit of 3, and the notification is resolved.
  await expect(production(e).getByText("24 dari 24 proses pembuatan selesai")).toBeVisible({ timeout: 60_000 });
  const demo = group(e, shotName);
  await expect(demo.getByText("Percobaan 3 dari 3")).toBeVisible();
  await expect(demo.getByText("Menunggu perpanjangan batas")).toHaveCount(0);
  await expect(e.getByRole("button", { name: "Notifikasi", exact: true })).toBeVisible();
  await expectNoAxeViolations(e);
});
