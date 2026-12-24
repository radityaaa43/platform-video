import { join } from "node:path";

import { expect, test, type Browser, type Page } from "@playwright/test";

import { shellEnv as serverEnv } from "../playwright.config";
import { expectNoAxeViolations } from "./axe";

// Runs after settings-brand-mandate.spec.ts (files run alphabetically, one worker): the Agency Admin exists.
// Builds its own Client "Mitra Shell" with Brand Shell (two Client Viewers), Brand Kosong (the admin self-assigns) and Brand Sepi (nobody assigned).
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const viewerEmail = "viewer@shell.test";
const leaverEmail = "pindah@shell.test";

const themes = ["light", "dark"] as const;
const screens = [
  { name: "desktop", width: 1440, height: 900 },
  { name: "mobile", width: 390, height: 844 },
] as const;

async function signIn(page: Page, email: string) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/); // the email is in the phone sheet, hidden
}

async function signOut(page: Page) {
  await page.getByRole("button", { name: "Keluar" }).click();
  await expect(page).toHaveURL(/\/login$/);
}

/** Axe, no horizontal overflow, and (with SHOTS_DIR set) a screenshot to look at. */
async function check(page: Page, shot: string) {
  await expectNoAxeViolations(page);
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `${shot}.png`) });
}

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

async function acceptInvitation(browser: Browser, link: string) {
  const context = await browser.newContext({ baseURL: serverEnv.PUBLIC_URL, locale: "id-ID" });
  const page = await context.newPage();
  await page.goto(link);
  await page.getByLabel("Kata sandi baru").fill(password);
  await page.getByLabel("Ulangi kata sandi").fill(password);
  await page.getByRole("button", { name: "Simpan kata sandi" }).click();
  await expect(page).toHaveURL(/\/login\?accepted=1$/);
  return { context, page };
}

async function openBrandAsAdmin(page: Page, brand: string) {
  await page.goto("/clients");
  await page.getByRole("link", { name: /^Mitra Shell/ }).click();
  await page.getByRole("link", { name: new RegExp(brand) }).click();
  await expect(page.getByRole("heading", { name: brand, level: 1 })).toBeVisible();
}

const lastOpened = (page: Page) => page.getByRole("region", { name: "Brand terakhir dibuka" });
const openBrand = (page: Page) => page.getByRole("region", { name: "Brand", exact: true });

test("the sidebar remembers each person's last opened Brand and drops it once access is gone", async ({ page, browser }) => {
  let viewerLink = "";
  let leaverLink = "";

  await test.step("the Agency Admin sets up the Client, two Brands and two Client Viewers", async () => {
    await signIn(page, adminEmail);
    await page.goto("/clients");
    await page.getByRole("button", { name: "Tambah Client" }).click();
    await page.getByRole("dialog").getByLabel("Nama Client").fill("Mitra Shell");
    await page.getByRole("dialog").getByRole("button", { name: "Simpan Client" }).click();
    await expect(page).toHaveURL(/\/clients\/\d+$/); // a saved Client opens on its own page
    for (const name of ["Brand Shell", "Brand Kosong", "Brand Sepi"]) {
      await page.getByRole("button", { name: "Tambah Brand" }).click();
      await page.getByRole("dialog").getByLabel("Nama Brand").fill(name);
      await page.getByRole("dialog").getByRole("button", { name: "Simpan Brand" }).click();
      await expect(page).toHaveURL(/\/brands\/\d+$/); // a saved Brand opens on its access page
      await page.goBack();
    }
    await page.getByRole("link", { name: /Brand Shell/ }).click();
    viewerLink = await invite(page, viewerEmail, "Client Viewer");
    leaverLink = await invite(page, leaverEmail, "Client Viewer");
  });

  const viewer = await acceptInvitation(browser, viewerLink);
  const leaver = await acceptInvitation(browser, leaverLink);
  const v = viewer.page;

  await test.step("before any Brand is opened the sidebar has no Brand slot", async () => {
    await signIn(v, viewerEmail);
    await v.getByRole("link", { name: "Dashboard", exact: true }).click();
    await expect(v.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
    await expect(lastOpened(v)).toHaveCount(0);
    await expect(v.getByText("Brand yang dibuka tampil di sini.")).toHaveCount(0);
  });

  await test.step("after opening a Brand and moving on, the sidebar offers it with its Client", async () => {
    await v.getByRole("link", { name: "Brand saya", exact: true }).click();
    await v.getByRole("link", { name: /Brand Shell/ }).click();
    await expect(v.getByRole("heading", { name: "Brand Shell", level: 1 })).toBeVisible();
    await v.getByRole("link", { name: "Dashboard", exact: true }).click();
    await expect(v.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
    const link = lastOpened(v).getByRole("link", { name: "Brand Shell Mitra Shell" });
    await expect(link).toBeVisible();
    await expectNoAxeViolations(v);
    await link.click();
    await expect(v).toHaveURL(/\/brands\/\d+$/);
  });

  await test.step("it is never shared with another person on the same browser", async () => {
    await v.getByRole("link", { name: "Dashboard", exact: true }).click();
    await expect(lastOpened(v)).toBeVisible();
    await signOut(v);
    await signIn(v, adminEmail);
    await v.getByRole("link", { name: "Dashboard", exact: true }).click();
    await expect(v.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
    await expect(lastOpened(v)).toHaveCount(0);
    await signOut(v);
    await signIn(v, viewerEmail);
    await v.getByRole("link", { name: "Dashboard", exact: true }).click();
    await expect(lastOpened(v)).toBeVisible();
  });

  await test.step("it disappears after the assignment is revoked", async () => {
    const l = leaver.page;
    await signIn(l, leaverEmail);
    await l.getByRole("link", { name: "Brand saya", exact: true }).click();
    await l.getByRole("link", { name: /Brand Shell/ }).click();
    await expect(l.getByRole("heading", { name: "Brand Shell", level: 1 })).toBeVisible();
    await l.getByRole("link", { name: "Dashboard", exact: true }).click();
    await expect(lastOpened(l)).toBeVisible();

    await openBrandAsAdmin(page, "Brand Shell");
    await page.getByRole("button", { name: `Cabut peran Client Viewer dari ${leaverEmail}` }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Cabut peran" }).click();
    await expect(page.getByRole("dialog")).toBeHidden(); // saved; until then the open dialog hides the button behind it
    await expect(page.getByRole("button", { name: `Cabut peran Client Viewer dari ${leaverEmail}` })).toHaveCount(0);

    await l.reload();
    await expect(l.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
    await expect(lastOpened(l)).toHaveCount(0);
    await expectNoAxeViolations(l);
  });

  await viewer.context.close();
  await leaver.context.close();
});

test("an Agency Admin on a Brand they are not assigned to gets no dead links and can self-assign", async ({ page }) => {
  await signIn(page, adminEmail);
  await openBrandAsAdmin(page, "Brand Kosong");

  const brandLinks = page.locator('a[href^="/brands/"]');
  await test.step("the sidebar offers self-assignment and no Brand page link", async () => {
    await expect(openBrand(page).getByText("Brand Kosong")).toBeVisible();
    await expect(openBrand(page).getByText("Anda belum ditetapkan ke Brand ini.")).toBeVisible();
    await expect(openBrand(page).getByRole("link")).toHaveCount(0);
    await expect(brandLinks).toHaveCount(0);
    await expectNoAxeViolations(page);
  });

  await test.step("self-assigning from the sidebar opens the Brand menu", async () => {
    await openBrand(page).getByRole("button", { name: "Tetapkan diri saya" }).click();
    const dialog = page.getByRole("dialog");
    await expectNoAxeViolations(page);
    await dialog.getByRole("radio", { name: "Editor" }).click();
    await dialog.getByRole("button", { name: "Tetapkan diri saya" }).click();
    await expect(dialog).toBeHidden();
    await expect(openBrand(page).getByRole("button", { name: "Tetapkan diri saya" })).toHaveCount(0);
    await expect(openBrand(page).getByRole("link", { name: "Product" })).toBeVisible();
    await expect(brandLinks.first()).toBeVisible();
    await openBrand(page).getByRole("link", { name: "Product" }).click();
    await expect(page.getByRole("heading", { name: "Product", level: 1 })).toBeVisible();
    await expect(page.getByText("Halaman tidak ditemukan")).toHaveCount(0);
    // Brand saya and the Brand menu entry for the page are not both current: only the deepest match is.
    await expect(page.locator("[data-sidebar='sidebar'] [aria-current]")).toHaveCount(1);
    await expect(page.locator("[data-sidebar='sidebar'] [aria-current]")).toHaveText("Product");
  });
});

test("the design system is for Agency staff only", async ({ page }) => {
  await test.step("an Agency Admin sees the link and opens the page", async () => {
    await signIn(page, adminEmail);
    await expect(page.getByRole("navigation", { name: "Navigasi utama" }).getByRole("link", { name: "Design system" })).toHaveCount(0);
    await page.getByRole("link", { name: "Design system" }).click();
    await expect(page.getByRole("heading", { name: "Design system", level: 1 })).toBeVisible();
    await expect(page.locator("[data-sidebar='sidebar'] [aria-current]")).toHaveCount(1);
    await expect(page.locator("[data-sidebar='sidebar'] [aria-current]")).toHaveText("Design system");
    await signOut(page);
  });

  await test.step("a Client Viewer sees no link and the page answers like any missing page", async () => {
    await signIn(page, viewerEmail);
    await expect(page.getByRole("link", { name: "Design system" })).toHaveCount(0);
    await page.goto("/design-system");
    await expect(page.getByRole("heading", { name: "Halaman tidak ditemukan", level: 1 })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Design system", level: 1 })).toHaveCount(0);
    await expectNoAxeViolations(page);
    await page.goto("/ada-yang-tidak-ada");
    await expect(page.getByRole("heading", { name: "Halaman tidak ditemukan" })).toBeVisible();
  });
});

for (const theme of themes) {
  for (const screen of screens) {
    test(`shell states, ${theme} theme, ${screen.name}`, async ({ browser }) => {
      const context = await browser.newContext({
        baseURL: serverEnv.PUBLIC_URL,
        locale: "id-ID",
        colorScheme: theme,
        viewport: { width: screen.width, height: screen.height },
      });
      const page = await context.newPage();
      const shot = (name: string) => `${name}-${theme}-${screen.width}`;
      const menu = async () => {
        if (screen.width < 768) await page.getByRole("button", { name: "Buka atau tutup navigasi" }).click();
      };

      await test.step("last opened Brand on the Dashboard", async () => {
        await signIn(page, viewerEmail);
        await page.goto("/brands");
        await page.getByRole("link", { name: /Brand Shell/ }).click();
        await expect(page.getByRole("heading", { name: "Brand Shell", level: 1 })).toBeVisible();
        await page.goto("/dashboard");
        await menu();
        await expect(lastOpened(page).getByRole("link", { name: "Brand Shell Mitra Shell" })).toBeVisible();
        await check(page, shot("shell-last-brand"));
        await context.clearCookies();
      });

      await test.step("unassigned Agency Admin on a Brand", async () => {
        await signIn(page, adminEmail);
        await openBrandAsAdmin(page, "Brand Sepi");
        await menu();
        await expect(openBrand(page).getByText("Anda belum ditetapkan ke Brand ini.")).toBeVisible();
        await check(page, shot("shell-unassigned"));
        if (screen.width < 768) await page.keyboard.press("Escape");
      });

      await test.step("design system link for Agency staff", async () => {
        await page.goto("/design-system");
        await menu();
        await expect(page.getByRole("link", { name: "Design system" })).toBeVisible();
        await check(page, shot("shell-design-system-link"));
      });
      await context.close();
    });
  }
}
