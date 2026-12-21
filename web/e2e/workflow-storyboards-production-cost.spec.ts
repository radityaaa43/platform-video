import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { videoEnv as serverEnv } from "../playwright.config";

// Runs first in the video group (video.setup.ts seeds what workflow-storyboards-lock.spec.ts leaves): Brand Katalog (Client "Mitra
// Katalog") has Variants 1 and 2 locked, so its production has Cost Entries. The Agency Admin sees every total and the
// Agency Overhead; the Account Manager the totals; the Client Viewer no cost at all.
const password = "correct horse battery";
const money = /US\$\s?\d/;

const themes = ["light", "dark"] as const;
const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t25-<name>.png there. */
async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `t25-${name}.png`), fullPage: true });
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

/** Client, Brand overview, Campaign list and detail, then the Variant page: each page shows its own total. */
async function walk(page: Page, tag: string, staff: boolean) {
  const phone = (page.viewportSize()?.width ?? 1440) < 768;
  const open = async (path: string, heading: string | RegExp) => {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeVisible();
    await expectNoHorizontalOverflow(page);
  };
  if (staff) {
    await open("/clients", "Client");
    await expect(page.getByRole("link", { name: /Mitra Katalog/ })).toContainText(money);
    await expect(page.getByRole("main")).not.toContainText("Biaya US$0,00"); // a zero total shows no cost text in a list
    await shot(page, `${tag}-clients`);
    await page.getByRole("link", { name: /Mitra Katalog/ }).click();
    await expect(page.getByRole("heading", { name: "Mitra Katalog", level: 1 })).toBeVisible();
    await expect(page.getByText(/Total biaya US\$/)).toBeVisible();
    const card = page.getByRole("main").getByRole("link", { name: /Brand Katalog/ }); // the sidebar may link the Brand too
    await expect(card).toContainText(money);
    await expect(page.getByRole("main")).not.toContainText("Biaya US$0,00");
    await expectNoAxeViolations(page);
    await shot(page, `${tag}-client`);
    await card.click();
    await expect(page.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
    await expect(page.getByText("Biaya Brand", { exact: true })).toBeVisible();
    await expectNoAxeViolations(page);
    await shot(page, `${tag}-brand`);
  }
  await page.goto("/brands");
  await page.getByRole("main").getByRole("link", { name: /Brand Katalog/ }).click(); // the sidebar may link the Brand too
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  if (phone) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
  await page.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
  const row = page.getByRole("link", { name: /Peluncuran Serum Rose/ });
  if (staff) await expect(row).toContainText(money);
  else await expect(row).not.toContainText("Biaya");
  await shot(page, `${tag}-campaigns`);
  await row.click();
  await expect(page.getByRole("heading", { name: "Peluncuran Serum Rose", level: 1 })).toBeVisible();
  if (staff) {
    await expect(page.getByText("Biaya Campaign", { exact: true })).toBeVisible();
    await expect(page.getByText("Shot bersama", { exact: true })).toBeVisible();
    await expect(page.getByText("Automated QC", { exact: true })).toBeVisible();
  } else {
    await expect(page.getByText("Biaya", { exact: false })).toHaveCount(0);
  }
  await expectNoAxeViolations(page);
  await shot(page, `${tag}-campaign`);
  await expectNoHorizontalOverflow(page);
}

for (const theme of themes) {
  for (const screen of screens) {
    test(`Agency staff see cost totals and the Client Viewer sees none (${theme}, ${screen.width}px)`, async ({ browser }) => {
      test.setTimeout(120_000);
      const tag = `${theme}-${screen.width}`;
      const a = await newPerson(browser, "admin@agency.test", screen, theme);
      await walk(a, `admin-${tag}`, true);
      // An Agency Admin alone sees Agency Overhead, on the Client list and the dashboard, and the dashboard says cost never blocks.
      await a.goto("/dashboard");
      await expect(a.getByText("Biaya hanya informasi dan tidak pernah menghentikan produksi.", { exact: false })).toBeVisible();
      await expect(a.getByText("Total biaya", { exact: true })).toBeVisible();
      await expect(a.getByText(/Overhead Agency US\$/)).toBeVisible();
      await expectNoAxeViolations(a);
      await shot(a, `admin-${tag}-dashboard`);

      const m = await newPerson(browser, "manager@katalog.test", screen, theme);
      await walk(m, `manager-${tag}`, true);
      await m.goto("/dashboard"); // the cost tile is the Agency Admin's alone
      await expect(m.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
      await expect(m.getByText("Total biaya", { exact: true })).toHaveCount(0);
      await expect(m.getByText("Overhead Agency")).toHaveCount(0);

      const v = await newPerson(browser, "viewer@katalog.test", screen, theme);
      await walk(v, `viewer-${tag}`, false);
      await v.goto("/dashboard");
      await expect(v.getByText("Biaya")).toHaveCount(0);
    });
  }
}

test("the Variant page shows its own Shots' cost and the shared Shots once", async ({ browser }) => {
  const e = await newPerson(browser, "editor@katalog.test");
  await e.goto("/brands");
  await e.getByRole("link", { name: /Brand Katalog/ }).click();
  await e.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true }).click();
  await expect(e.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
  await e.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
  await e.getByRole("link", { name: /Serum Rose lembap 14 hari/ }).click();
  await e.getByRole("tab", { name: "Produksi", exact: true }).click(); // the page opens on the current stage, which production has moved past
  const production = e.getByRole("region", { name: "Produksi" });
  await expect(production.getByText(/Biaya Shot milik Variant ini: aktual US\$/)).toBeVisible();
  await expect(production.getByText(/Shot bersama US\$.*dicatat sekali di Ad/)).toBeVisible();
  await expectNoAxeViolations(e);
});
