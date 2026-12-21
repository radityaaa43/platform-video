import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-zz-auto-publication.spec.ts (files run alphabetically, one worker): by then Variant 1 has several Video
// Versions with packages, so the older ones are superseded. Publikasi leads with the accounts, then the schedule, then the
// packages of each Variant's current Video Version; the older ones sit behind "Versi sebelumnya", on Publikasi and in the package tab.
const editorEmail = "editor@katalog.test";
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

/** When SHOTS_DIR is set, saves a full-page screenshot named t115-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t115-${name}.png`), fullPage: true });
}

async function newPerson(browser: Browser, viewport: { width: number; height: number }, colorScheme: "light" | "dark") {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport, colorScheme });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(editorEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.goto(`${page.url()}/publication`);
  await expect(page.getByRole("heading", { name: "Publikasi", level: 1 })).toBeVisible();
  return page;
}

for (const theme of themes) {
  for (const screen of screens) {
    test(`Publikasi puts the accounts first and folds older Video Versions away, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const p = await newPerson(browser, screen, theme);
      const top = async (name: string) => (await p.getByRole("heading", { name, level: 2 }).boundingBox())!.y;
      expect(await top("Akun media sosial")).toBeLessThan(await top("Jadwal publikasi"));
      expect(await top("Jadwal publikasi")).toBeLessThan(await top("Publication Package"));
      await expect(p.getByRole("region", { name: "Akun media sosial" }).getByText(/TikTok manual/)).toBeVisible();

      const packages = p.getByRole("region", { name: "Publication Package", exact: true });
      const older = packages.getByRole("button", { name: /Versi sebelumnya \(\d+\)/ });
      await expect(older).toHaveAttribute("aria-expanded", "false");
      // Which Video Versions got packages depends on earlier specs, so count rows instead of naming a version.
      const rows = packages.getByText(/Video Version \d+,/);
      const shown = await rows.count();
      await older.click();
      await expect.poll(() => rows.count()).toBeGreaterThan(shown);
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `publication-${theme}-${screen.width}`);
    });

    test(`the package tab shows the current Video Version and keeps the older ones behind a disclosure, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const p = await newPerson(browser, screen, theme);
      await p.getByRole("link", { name: /Serum Rose lembap 14 hari/ }).first().click();
      await expect(p).toHaveURL(/tab=paket/);
      const panel = p.getByRole("tabpanel", { name: "Paket" });
      await expect(panel).toBeVisible();
      const height = (await panel.boundingBox())!.height;
      // On a phone each form stacks to about a screen and a half by itself, so the budget is the desktop one.
      if (screen.width >= 1440) expect(height, `package tab is ${height} px tall`).toBeLessThan(screen.height * 1.5);

      const older = panel.getByRole("button", { name: /Versi sebelumnya \(\d+\)/ });
      await expect(older).toHaveAttribute("aria-expanded", "false");
      const current = await panel.getByRole("region").count();
      await older.click();
      expect(await panel.getByRole("region").count()).toBeGreaterThan(current);
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `package-tab-${theme}-${screen.width}`);
    });
  }
}
