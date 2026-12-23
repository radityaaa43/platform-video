import { expect, test, type Page } from "@playwright/test";
import { expectNoAxeViolations } from "./axe";

// Ticket #119. Runs after team-members.spec.ts (files run alphabetically, one worker): the admin and the other accounts exist.
const adminEmail = "admin@agency.test";
const password = "correct horse battery";
const clientName = "Klien Daftar";
// Six Brands whose monogram letters are all "BK": the six tiles must be told apart.
const brands = ["Batik Kopi", "Bumi Kopi", "Bima Kopi", "Bayu Kopi", "Bali Kopi", "Bogor Kopi"];

async function signIn(page: Page) {
  await page.goto("/clients");
  await page.getByLabel("Email").fill(adminEmail);
  await page.getByLabel("Kata sandi", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).toHaveURL(/\/clients$/);
}

async function expectNoHorizontalOverflow(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow).toBeLessThanOrEqual(0);
}

async function shot(page: Page, name: string) {
  if (process.env.SHOTS_DIR) await page.screenshot({ path: `${process.env.SHOTS_DIR}/${name}.png`, fullPage: true });
}

for (const theme of ["light", "dark"] as const) {
  for (const width of [1440, 390]) {
    test.describe(`${theme} theme, ${width} px`, () => {
      test.use({ colorScheme: theme, viewport: { width, height: width === 390 ? 844 : 900 } });
      const tag = `${theme}-${width}`;

      test("Brands are compact rows with counts and a monogram of their own", async ({ page }) => {
        await signIn(page);
        if (theme === "light" && width === 1440) {
          await page.getByRole("button", { name: "Tambah Client" }).click();
          await page.getByLabel("Nama Client").fill(clientName);
          await page.getByRole("button", { name: "Simpan Client" }).click();
          await expect(page.getByRole("heading", { name: clientName, level: 1 })).toBeVisible();
          const clientUrl = page.url();
          for (const name of brands) {
            await page.goto(clientUrl);
            await page.getByRole("button", { name: "Tambah Brand" }).first().click();
            await page.getByLabel("Nama Brand").fill(name);
            await page.getByRole("button", { name: "Simpan Brand" }).click();
            await expect(page.getByRole("heading", { name, level: 1 })).toBeVisible();
          }
        }
        await page.goto("/clients");
        await page.getByRole("link", { name: new RegExp(`^${clientName}`) }).click();
        await expect(page.getByRole("heading", { name: clientName, level: 1 })).toBeVisible();

        const rows = page.getByRole("main").getByRole("listitem").filter({ has: page.getByRole("link", { name: /Kopi/ }) });
        await expect(rows).toHaveCount(brands.length);
        await expect(rows.first()).toContainText("0 Campaign");
        const colors = await rows.locator('span[aria-hidden="true"]', { hasText: "BK" }).evaluateAll((els) => els.map((e) => getComputedStyle(e).backgroundColor));
        expect(new Set(colors).size).toBe(brands.length); // no two Brands share letters and colour

        await expectNoHorizontalOverflow(page);
        await expectNoAxeViolations(page);
        await shot(page, `t119-client-${tag}`);
      });

      test("Pengguna shows Brand roles, filters, and disables only through the row menu and a confirmation", async ({ page }) => {
        await signIn(page);
        await page.goto("/users");
        await expect(page.getByRole("heading", { name: "Pengguna", level: 1 })).toBeVisible();
        await expect(page.getByRole("button", { name: "Nonaktifkan", exact: false })).toHaveCount(0); // none sits in the row itself
        await expect(page.getByText(/Brand Undangan: .*Client Viewer/).first()).toBeVisible();

        await page.getByRole("searchbox", { name: "Cari pengguna" }).fill("viewer@mitra");
        await expect(page.getByRole("listitem").filter({ hasText: "viewer@mitra.test" })).toHaveCount(1);
        await expect(page.getByRole("listitem").filter({ hasText: adminEmail })).toHaveCount(0);
        await page.getByRole("searchbox", { name: "Cari pengguna" }).fill("tidak-ada-orang-ini");
        await expect(page.getByText("Tidak ada pengguna yang cocok")).toBeVisible();
        await expectNoAxeViolations(page);
        await page.getByRole("searchbox", { name: "Cari pengguna" }).fill("");

        const menu = page.getByRole("button", { name: "Aksi untuk viewer@mitra.test" });
        await menu.click();
        await expect(page.getByRole("dialog")).toHaveCount(0); // opening the menu disables nothing
        await expectNoAxeViolations(page);
        await shot(page, `t119-users-menu-${tag}`);
        await page.getByRole("menuitem", { name: "Nonaktifkan" }).click();
        const dialog = page.getByRole("dialog");
        await expect(dialog.getByRole("heading", { name: "Nonaktifkan viewer@mitra.test?" })).toBeVisible();
        await dialog.getByRole("button", { name: "Batal" }).click();
        await expect(dialog).toBeHidden();
        await expect(page.getByRole("listitem").filter({ hasText: "viewer@mitra.test" })).not.toContainText("Dinonaktifkan");

        await expectNoHorizontalOverflow(page);
        await expectNoAxeViolations(page);
        await shot(page, `t119-users-${tag}`);
      });
    });
  }
}
