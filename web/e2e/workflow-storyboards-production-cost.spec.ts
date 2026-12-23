import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";
import { join } from "node:path";

import { videoEnv as serverEnv } from "../playwright.config";

// Runs first in the video group (video.setup.ts seeds what workflow-storyboards-lock.spec.ts leaves): Brand Katalog (Client "Mitra
// Katalog") has Variants 1 and 2 locked, so its production has Cost Entries. The Agency Admin sees every total and the
// Agency Overhead (ADR 0013); the Account Manager and the Client Viewer walk the same pages with no total anywhere.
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

/** Client and Brand overview for an Agency role, then Campaign list and detail: each page shows its own total to the Agency Admin and none to anyone else. */
async function walk(page: Page, tag: string, { agency, totals }: { agency: boolean; totals: boolean }) {
  const phone = (page.viewportSize()?.width ?? 1440) < 768;
  const open = async (path: string, heading: string | RegExp) => {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeVisible();
    await expectNoHorizontalOverflow(page);
  };
  const noCost = () => expect(page.getByRole("main")).not.toContainText(/biaya|US\$/i);
  if (agency) {
    await open("/clients", "Client");
    const client = page.getByRole("link", { name: /Mitra Katalog/ });
    if (totals) await expect(client).toContainText(money);
    else {
      await expect(client).toBeVisible();
      await noCost();
    }
    await expect(page.getByRole("main")).not.toContainText("Biaya US$0,00"); // a zero total shows no cost text in a list
    await shot(page, `${tag}-clients`);
    await page.getByRole("link", { name: /Mitra Katalog/ }).click();
    await expect(page.getByRole("heading", { name: "Mitra Katalog", level: 1 })).toBeVisible();
    if (totals) await expect(page.getByText(/Total biaya US\$/)).toBeVisible();
    else await noCost();
    const card = page.getByRole("main").getByRole("link", { name: /Brand Katalog/ }); // the sidebar may link the Brand too
    if (totals) await expect(card).toContainText(money);
    await expect(page.getByRole("main")).not.toContainText("Biaya US$0,00");
    await expectNoAxeViolations(page);
    await shot(page, `${tag}-client`);
    await card.click();
    await expect(page.getByRole("heading", { name: "Brand Katalog", level: 1 })).toBeVisible();
    if (totals) await expect(page.getByText("Biaya Brand", { exact: true })).toBeVisible();
    else await noCost();
    await expectNoAxeViolations(page);
    await shot(page, `${tag}-brand`);
  }
  await page.goto("/brands");
  const mine = page.getByRole("main").getByRole("link", { name: /Brand Katalog/ }); // the sidebar may link the Brand too
  if (totals) await expect(mine).toContainText(money);
  else {
    await expect(mine).toBeVisible();
    await noCost();
  }
  await mine.click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  if (phone) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
  await page.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
  const row = page.getByRole("link", { name: /Peluncuran Serum Rose/ });
  if (totals) await expect(row).toContainText(money);
  else {
    await expect(row).toBeVisible();
    await noCost();
  }
  await shot(page, `${tag}-campaigns`);
  await row.click();
  await expect(page.getByRole("heading", { name: "Peluncuran Serum Rose", level: 1 })).toBeVisible();
  if (totals) {
    await expect(page.getByText("Biaya Campaign", { exact: true })).toBeVisible();
    await expect(page.getByText("Shot bersama", { exact: true })).toBeVisible();
    await expect(page.getByText("Automated QC", { exact: true })).toBeVisible();
  } else {
    await noCost();
  }
  await expectNoAxeViolations(page);
  await shot(page, `${tag}-campaign`);
  await expectNoHorizontalOverflow(page);
}

for (const theme of themes) {
  for (const screen of screens) {
    test(`the Agency Admin sees cost totals, the Account Manager and the Client Viewer see none (${theme}, ${screen.width}px)`, async ({ browser }) => {
      test.setTimeout(120_000);
      const tag = `${theme}-${screen.width}`;
      const a = await newPerson(browser, "admin@agency.test", screen, theme);
      await walk(a, `admin-${tag}`, { agency: true, totals: true });
      // An Agency Admin alone sees Agency Overhead, on the Client list and the dashboard, and the dashboard says cost never blocks.
      await a.goto("/dashboard");
      await expect(a.getByText("Biaya hanya informasi dan tidak pernah menghentikan produksi.", { exact: false })).toBeVisible();
      await expect(a.getByText("Total biaya", { exact: true })).toBeVisible();
      await expect(a.getByText(/Overhead Agency US\$/)).toBeVisible();
      await expectNoAxeViolations(a);
      await shot(a, `admin-${tag}-dashboard`);

      const m = await newPerson(browser, "manager@katalog.test", screen, theme);
      await walk(m, `manager-${tag}`, { agency: true, totals: false });
      await m.goto("/dashboard"); // the cost tile is the Agency Admin's alone
      await expect(m.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
      await expect(m.getByText("Total biaya", { exact: true })).toHaveCount(0);
      await expect(m.getByText("Overhead Agency")).toHaveCount(0);

      const v = await newPerson(browser, "viewer@katalog.test", screen, theme);
      await walk(v, `viewer-${tag}`, { agency: false, totals: false });
      await v.goto("/dashboard");
      await expect(v.getByText("Biaya")).toHaveCount(0);
    });
  }
}

test("the Variant page shows its own Shots' cost and the shared Shots once to the Agency Admin, and each job's price but no total to the Editor", async ({ browser }) => {
  for (const [email, totals] of [["admin@agency.test", true], ["editor@katalog.test", false]] as const) {
    const p = await newPerson(browser, email);
    await p.goto("/brands");
    await p.getByRole("main").getByRole("link", { name: /Brand Katalog/ }).click();
    await p.getByRole("navigation", { name: "Produksi" }).getByRole("link", { name: "Campaign", exact: true }).click();
    await expect(p.getByRole("heading", { name: "Campaign", level: 1 })).toBeVisible();
    await p.getByRole("link", { name: /Peluncuran Serum Rose/ }).click();
    await p.getByRole("link", { name: /Serum Rose lembap 14 hari/ }).click();
    await p.getByRole("tab", { name: "Produksi", exact: true }).click(); // the page opens on the current stage, which production has moved past
    const production = p.getByRole("region", { name: "Produksi" });
    await expect(production.getByText(/Produksi berjalan otomatis sejak versi dikunci/)).toBeVisible();
    await expect(production.getByText(/Biaya Shot milik Variant ini: aktual US\$/)).toHaveCount(totals ? 1 : 0);
    await expect(production.getByText(/Shot bersama US\$.*dicatat sekali di Ad/)).toHaveCount(totals ? 1 : 0);
    await expectNoAxeViolations(p);
  }
});
