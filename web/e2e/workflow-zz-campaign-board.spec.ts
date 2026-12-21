import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { publicationEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-zz-auto-publication.spec.ts (files run alphabetically, one worker): by then the Ad "Serum Rose lembap 14 hari" of
// Campaign "Peluncuran Serum Rose" has Variants 1 and 2 locked or with Video Versions and Variant 3 still a draft. The Campaign page is
// a production board: every Variant is a card with its stage and facts, and each card opens the Variant page on the tab that holds its work.
const editorEmail = "editor@katalog.test";
const password = "correct horse battery";
const message = "Serum Rose lembap 14 hari";

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a full-page screenshot named t122-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t122-${name}.png`), fullPage: true });
}

async function openCampaign(browser: Browser, viewport: { width: number; height: number }, colorScheme: "light" | "dark") {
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
  await page.goto(`${page.url()}/campaigns`);
  await page.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await expect(page.getByRole("heading", { name: "Peluncuran Serum Rose", level: 1 })).toBeVisible();
  return page;
}

/** The cards of the Ad: the grid that follows its header row. */
const cards = (page: Page) => page.getByRole("link", { name: new RegExp(message) }).locator("xpath=ancestor::ul[1]/following-sibling::ul[1]");

test("the Campaign page shows every Variant of the Ad as a card, and each card opens the tab that holds its work", async ({ browser }) => {
  const page = await openCampaign(browser, screens[0], "light");
  const board = cards(page);
  await expect(board.getByRole("link")).toHaveCount(3);

  // Variant 1 has a Video Version: its card says so, with QC, approval and publication, and opens the Video or Paket tab.
  const first = board.getByRole("link", { name: /^Variant 1/ });
  await expect(first).toContainText("Video Version");
  await expect(first.getByText("QC", { exact: true })).toBeVisible();
  await expect(first.getByText("Persetujuan", { exact: true })).toBeVisible();
  await expect(first.getByText("Publikasi", { exact: true })).toBeVisible();
  await expect(first).toHaveAttribute("href", /variant=\d+&tab=(video|paket)$/);
  await first.click();
  await expect(page.getByRole("tab", { selected: true })).toHaveText(/Video|Paket/);
  await page.goBack();

  // Variant 3 is still a draft: its card opens the Shot tab.
  const draft = board.getByRole("link", { name: /^Variant 3/ });
  await expect(draft).toContainText("Draf");
  await expect(draft).toHaveAttribute("href", /variant=\d+&tab=shot$/);
  await draft.click();
  await expect(page.getByRole("heading", { name: message, level: 1 })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Shot", exact: true })).toHaveAttribute("aria-selected", "true");
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`the production board is accessible and fits the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const page = await openCampaign(browser, screen, theme);
      await expect(cards(page).getByRole("link")).toHaveCount(3);
      await expectNoHorizontalOverflow(page);
      await expectNoAxeViolations(page);
      await shot(page, `board-${theme}-${screen.width}`);
    });
  }
}
