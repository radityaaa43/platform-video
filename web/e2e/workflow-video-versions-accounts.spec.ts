import { join } from "node:path";

import { expect, test, type Browser, type Locator, type Page } from "@playwright/test";

import { campaignEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs in the campaign group, where no Video Version passes Final Video QC: the Account Manager records Brand Katalog's
// accounts, which production.setup.ts records the same way, so each Video Version that passes Final Video QC there gets a
// Publication Package for each of them.
const managerEmail = "manager@katalog.test";
const editorEmail = "editor@katalog.test";
const password = "correct horse battery";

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

async function openSettings(page: Page) {
  await page.goto("/brands");
  await page.getByRole("link", { name: /Brand Katalog/ }).click();
  await expect(page).toHaveURL(/\/brands\/\d+$/);
  await page.goto(`${page.url()}/settings`);
  await expect(page.getByRole("heading", { name: "Pengaturan Brand", level: 1 })).toBeVisible();
}

const accounts = (page: Page) => page.getByRole("region", { name: "Akun media sosial" });

test("the Account Manager records an Instagram and a TikTok account by hand", async ({ browser }) => {
  const p = await newPerson(browser, managerEmail);
  await openPublication(p);
  await expect(p.getByText("Belum ada Publication Package")).toBeVisible();
  await expect(accounts(p).getByText("Belum ada akun")).toBeVisible();
  await expect(accounts(p).getByRole("button")).toHaveCount(0); // accounts are managed in the settings, not here
  await shot(p, "publication-empty-1440", undefined);
  await p.getByRole("link", { name: "Kelola di Pengaturan Brand" }).click();
  await expect(p.getByRole("heading", { name: "Pengaturan Brand", level: 1 })).toBeVisible();
  await expect(accounts(p).getByText("Belum ada akun")).toBeVisible();
  await expect(p.getByText("Belum ada akun media sosial, jadi video yang lolos belum punya tujuan publikasi.")).toBeVisible();

  await p.getByRole("button", { name: "Catat akun" }).click();
  const dialog = p.getByRole("dialog", { name: "Catat akun Brand" });
  // A blank name is refused with the reason on the field.
  await dialog.getByRole("button", { name: "Catat akun" }).click();
  await expect(dialog.getByText("Isi nama akun, paling banyak 100 karakter.")).toBeVisible();
  await expect(dialog.getByLabel("Nama akun")).toHaveAttribute("aria-invalid", "true");
  await expectNoAxeViolations(p);

  await dialog.getByLabel("Nama akun").fill("@lumbung.oat");
  await shot(p, "account-dialog", dialog);
  await dialog.getByRole("button", { name: "Catat akun" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(p.getByText("Akun dicatat.")).toBeVisible();
  await expect(accounts(p).getByRole("listitem")).toHaveCount(1);
  await expect(accounts(p).getByText("@lumbung.oat")).toBeVisible();
  await expect(accounts(p).getByText("Instagram", { exact: true })).toBeVisible();
  await expect(accounts(p).getByText("Manual", { exact: true })).toBeVisible();

  await p.getByRole("button", { name: "Catat akun" }).click();
  await dialog.getByRole("radio", { name: "TikTok" }).click();
  await dialog.getByLabel("Nama akun").fill("lumbung.oat");
  await dialog.getByRole("button", { name: "Catat akun" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(accounts(p).getByRole("listitem")).toHaveCount(2);
  await expect(accounts(p).getByText("TikTok", { exact: true })).toBeVisible();
  await expect(p.getByText("Instagram menunggu unggah manual; TikTok menunggu unggah manual.")).toBeVisible();

  // The same account again, in any letter case, is refused and records nothing.
  await p.getByRole("button", { name: "Catat akun" }).click();
  await dialog.getByLabel("Nama akun").fill("@Lumbung.Oat");
  await dialog.getByRole("button", { name: "Catat akun" }).click();
  await expect(dialog.getByText("Akun ini sudah tercatat di Brand ini untuk channel yang sama.")).toBeVisible();
  await dialog.getByRole("button", { name: "Batal" }).click();
  await expect(accounts(p).getByRole("listitem")).toHaveCount(2);
  await expectNoAxeViolations(p);
});

test("an Editor sees the accounts but cannot record one", async ({ browser }) => {
  const p = await newPerson(browser, editorEmail);
  await openSettings(p);
  await expect(accounts(p).getByRole("listitem")).toHaveCount(2);
  await expect(p.getByRole("button", { name: "Catat akun" })).toHaveCount(0);
  await expectNoAxeViolations(p);
});

for (const theme of ["light", "dark"] as const) {
  for (const screen of screens) {
    test(`the Brand settings list the accounts and fit the screen, ${theme} theme, ${screen.width} px`, async ({ browser }) => {
      const p = await newPerson(browser, managerEmail, screen, theme);
      await openSettings(p);
      await expect(accounts(p).getByRole("listitem")).toHaveCount(2);
      await expect(p.getByRole("note")).toContainText("Instagram menunggu unggah manual; TikTok menunggu unggah manual.");
      await expectNoHorizontalOverflow(p);
      await expectNoAxeViolations(p);
      await shot(p, `accounts-${theme}-${screen.width}`);
    });
  }
}
