import { join } from "node:path";

import { expect, test, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

// Runs after pilot-shape.spec.ts (files run alphabetically, one worker): the Agency Admin exists. Builds its own Client "Mitra Alur".
const email = "admin@agency.test";
const password = "correct horse battery";

async function signIn(page: Page) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).not.toHaveURL(/\/login/);
}

async function submitName(page: Page, label: string, name: string, save: string) {
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel(label).fill(name);
  await dialog.getByRole("button", { name: save }).click();
}

/** Axe, and (with SHOTS_DIR set) a screenshot to look at. */
async function check(page: Page, shot: string) {
  await expectNoAxeViolations(page);
  if (process.env.SHOTS_DIR) await page.screenshot({ path: join(process.env.SHOTS_DIR, `${shot}.png`) });
}

const visibleToasts = (page: Page) => page.locator("[data-sonner-toast][data-visible='true']");

test("saving a Client opens it, saving a Brand opens its access page, and their empty states carry the action", async ({ page }) => {
  await signIn(page);

  await test.step("a saved Client opens on its own page, with the one button to add a Brand", async () => {
    await page.goto("/clients");
    await page.getByRole("button", { name: "Tambah Client" }).click();
    await submitName(page, "Nama Client", "Mitra Alur", "Simpan Client");
    await expect(page).toHaveURL(/\/clients\/\d+$/);
    await expect(page.getByRole("heading", { name: "Mitra Alur", level: 1 })).toBeVisible();
    await expect(page.getByText("Belum ada Brand")).toBeVisible();
    await expect(page.getByRole("button", { name: "Tambah Brand" })).toHaveCount(1);
    await expect(visibleToasts(page)).toHaveCount(1);
    await expect(visibleToasts(page)).toHaveText("Client tersimpan.");
    await check(page, "client-created-empty");
  });

  await test.step("a saved Brand opens on its access page, with the one button to invite", async () => {
    await page.getByRole("button", { name: "Tambah Brand" }).click();
    await submitName(page, "Nama Brand", "Brand Alur", "Simpan Brand");
    await expect(page).toHaveURL(/\/clients\/\d+\/brands\/\d+$/);
    await expect(page.getByRole("heading", { name: "Brand Alur", level: 1 })).toBeVisible();
    await expect(page.getByText("Belum ada anggota")).toBeVisible();
    await expect(page.getByRole("button", { name: "Undang orang" })).toHaveCount(1);
    await expect(visibleToasts(page)).toHaveText("Brand tersimpan.");
    await check(page, "brand-created-empty");
  });

  await test.step("once the Client has a Brand, the add button is back in the header and the empty state is gone", async () => {
    await page.getByRole("link", { name: "Mitra Alur" }).first().click();
    await expect(page.getByRole("link", { name: /Brand Alur/ })).toBeVisible();
    await expect(page.getByText("Belum ada Brand")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Tambah Brand" })).toHaveCount(1);
  });
});

test("a navigation that takes a while shows the progress bar, which stands still with reduced motion", async ({ page }) => {
  await signIn(page);
  await page.goto("/clients");
  const link = page.getByRole("link", { name: /^Mitra Alur/ });
  await expect(link).toBeVisible();

  let release = () => {};
  const gate = new Promise<void>((resolve) => (release = resolve));
  await page.route(/\/api\/v1\/clients\/\d+$/, async (route) => {
    await gate;
    await route.continue();
  });

  const bar = page.getByRole("progressbar", { name: "Memuat halaman" });
  await expect(bar).toHaveCount(0);
  await link.click();
  await expect(bar).toBeVisible();
  await expect(bar).toHaveAttribute("aria-busy", "true");
  await check(page, "pending-navigation");
  release();
  await expect(page.getByRole("heading", { name: "Mitra Alur", level: 1 })).toBeVisible();
  await expect(bar).toHaveCount(0);

  await test.step("with reduced motion the bar does not move", async () => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/design-system");
    const demo = page.getByTestId("navigation-progress-demo").first().getByRole("progressbar"); // the page shows it in both themes
    await expect(demo).toBeVisible();
    const animation = (selector: string) => demo.locator(selector).evaluate((el) => getComputedStyle(el).animationName);
    expect(await animation(":scope > div")).toBe("none");
    await page.emulateMedia({ reducedMotion: "no-preference" });
    expect(await animation(":scope > div")).toBe("nav-progress");
  });
});

test("a cold load shows the shell as skeletons, not a lone spinner", async ({ page }) => {
  await signIn(page);
  let release = () => {};
  const gate = new Promise<void>((resolve) => (release = resolve));
  await page.route(/\/api\/v1\/session$/, async (route) => {
    await gate;
    await route.continue();
  });
  await page.goto("/dashboard");
  await expect(page.locator("[data-slot='skeleton']").first()).toBeVisible();
  await expect(page.locator("[aria-busy='true']").first()).toBeVisible();
  await expect(page.locator("[data-slot='spinner']")).toHaveCount(0);
  await expect.poll(() => page.locator("[data-slot='skeleton']").count()).toBeGreaterThan(8); // the sidebar and the page, not one block
  await check(page, "cold-load");
  release();
  await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
  await expect(page.locator("[data-slot='skeleton']")).toHaveCount(0);
});

test("only one toast shows at a time, and on a phone it stays above the page", async ({ page }) => {
  await signIn(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/design-system");
  const toastButton = page.getByRole("button", { name: "Toast", exact: true }).first();
  await toastButton.click();
  await toastButton.click();
  await toastButton.click();
  await expect(visibleToasts(page)).toHaveCount(1);

  const mainTop = (await page.locator("#main").boundingBox())!.y;
  await expect
    .poll(async () => {
      const box = await visibleToasts(page).boundingBox();
      return box ? box.y + box.height <= mainTop : false;
    })
    .toBe(true);
  await check(page, "toast-390");
});
