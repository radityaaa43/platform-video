import { join } from "node:path";

import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";

import { overviewEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after workflow-z-brand-overview.spec.ts (files run alphabetically, one worker): Brand Katalog has its Account Manager,
// its Editor and the two accounts recorded by hand. The development server's Instagram is its in-process fake: the login
// approves at once and answers with the account "brand.instagram", so no Meta account or secret is involved.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const password = "correct horse battery";
const account = "@brand.instagram";

const screens = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

/** When SHOTS_DIR is set, saves a screenshot named t32-<name>.png there: of `target` when given, else of the page. */
async function shot(page: Page, name: string, target?: Locator) {
  if (!process.env.SHOTS_DIR) return;
  const path = join(process.env.SHOTS_DIR, `t32-${name}.png`);
  if (target) await target.screenshot({ path });
  else await page.screenshot({ path, fullPage: true });
}

async function newPerson(browser: Browser, email: string, viewport: { width: number; height: number } = screens[0]) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID", viewport });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
  return page;
}

async function openSettings(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.goto(`${page.url()}/settings`);
  await expect(page.getByRole("heading", { name: "Pengaturan Brand", level: 1 })).toBeVisible();
}

const accounts = (page: Page) => page.getByRole("region", { name: "Akun media sosial" });
const row = (page: Page, handle: string) => accounts(page).getByRole("listitem").filter({ hasText: handle });

test("the Account Manager connects Instagram through its login, renews the token and revokes it", async ({ browser }) => {
  const p = await newPerson(browser, managerEmail);
  await openSettings(p);
  await expect(accounts(p).getByRole("listitem")).toHaveCount(2);
  await expect(row(p, "@lumbung.oat").first()).toBeVisible();
  await expect(accounts(p).getByText("Manual sampai audit TikTok lolos")).toBeVisible();

  await p.getByRole("button", { name: "Hubungkan Instagram" }).click();
  // Instagram's login (the fake) sends the person back to the Brand settings with the outcome in the address.
  await expect(p).toHaveURL(/\/brands\/\d+\/settings\?instagram=connected$/);
  await expect(p.getByText("Akun Instagram tersambung lewat API.")).toBeVisible();
  await expect(accounts(p).getByRole("listitem")).toHaveCount(3);
  await expect(row(p, account).getByText("Tersambung, lewat API")).toBeVisible();
  await expect(row(p, account).getByText(/Token berlaku sampai/)).toBeVisible();
  await expect(p.getByText("Publisher menjadwalkan pengiriman ke Instagram; TikTok menunggu unggah manual.")).toBeVisible();
  await expectNoAxeViolations(p);
  await shot(p, "connected-1440");

  await row(p, account).getByRole("button", { name: `Perbarui token ${account}` }).click();
  await expect(p.getByText("Token diperbarui.")).toBeVisible();
  await expect(row(p, account).getByText("Tersambung, lewat API")).toBeVisible();

  await row(p, account).getByRole("button", { name: `Cabut akses ${account}` }).click();
  const dialog = p.getByRole("dialog", { name: "Cabut akses akun" });
  await expect(dialog.getByText(/akun kembali manual/)).toBeVisible();
  await expectNoAxeViolations(p);
  await shot(p, "revoke-dialog", dialog);
  await dialog.getByRole("button", { name: "Cabut akses" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(row(p, account).getByText("Manual")).toBeVisible();
  await expect(row(p, account).getByRole("button")).toHaveCount(0);
  await expect(accounts(p).getByRole("listitem")).toHaveCount(3);
  await expectNoAxeViolations(p);
});

test("an Editor sees how each account is connected but has no way to change it", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openSettings(p);
  await expect(accounts(p).getByRole("listitem")).toHaveCount(3);
  await expect(accounts(p).getByText("Manual sampai audit TikTok lolos")).toBeVisible();
  await expect(p.getByRole("button", { name: "Hubungkan Instagram" })).toHaveCount(0);
  await expect(accounts(p).getByRole("button")).toHaveCount(0);
  await expectNoAxeViolations(p);
});

test("declining at Instagram connects nothing and says so", async ({ browser }) => {
  const p = await newPerson(browser, managerEmail);
  await openSettings(p);
  // The fake approves at once, so decline by returning to the callback the way Instagram does when a person says no.
  const link = await p.evaluate(async () => {
    const csrf = (await (await fetch("/api/v1/session")).json()).csrfToken as string;
    const brandId = location.pathname.split("/")[2];
    const res = await fetch(`/api/v1/brands/${brandId}/instagram-connections`, { method: "POST", headers: { "X-CSRF-Token": csrf } });
    return (await res.json()).authorizationUrl as string;
  });
  const state = new URL(link).searchParams.get("state");
  await p.goto(`/api/v1/oauth/instagram/callback?error=access_denied&state=${state}`);
  await expect(p).toHaveURL(/\/settings\?instagram=denied$/);
  await expect(p.getByRole("alert").filter({ hasText: "Anda membatalkan koneksi di Instagram" })).toBeVisible();
  await expect(accounts(p).getByRole("listitem")).toHaveCount(3);
  await expectNoAxeViolations(p);
});

for (const screen of screens) {
  test(`the Akun media sosial section fits the screen, ${screen.width} px`, async ({ browser }) => {
    const p = await newPerson(browser, managerEmail, screen);
    await openSettings(p);
    await p.getByRole("button", { name: "Hubungkan Instagram" }).click();
    await expect(row(p, account).getByText("Tersambung, lewat API")).toBeVisible();
    await expectNoHorizontalOverflow(p);
    await expectNoAxeViolations(p);
    await shot(p, `accounts-${screen.width}`);
    await row(p, account).getByRole("button", { name: `Cabut akses ${account}` }).click(); // leaves the Brand as the next test found it
    await p.getByRole("dialog").getByRole("button", { name: "Cabut akses" }).click();
    await expect(row(p, account).getByText("Manual")).toBeVisible();
  });
}
